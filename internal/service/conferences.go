package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/trace"
)

// A conference is an ARI bridge whose ID is built from its name. The fixed
// ID means two callers arriving at once can't create two "sales" bridges,
// and the one playback per conference can be found again after a restart.
const (
	bridgePrefix   = "arideck-conf-"
	playbackPrefix = "arideck-play-"
)

var conferenceName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Conference is a conference as shown in the UI.
type Conference struct {
	Name         string        `json:"name"`
	Participants []Participant `json:"participants"`
	// Ringing holds the numbers of invited phones that haven't answered.
	Ringing []string `json:"ringing"`
	// Playing is the sound being played right now, or empty.
	Playing string `json:"playing,omitempty"`
}

// Participant is one caller in a conference.
type Participant struct {
	ID     string `json:"id"`
	Number string `json:"number,omitempty"`
	Name   string `json:"name,omitempty"`
	// Channel is Asterisk's name for the call, such as PJSIP/1001-00000002.
	Channel string `json:"channel"`
}

// cleanName lowers and checks a conference name. Names are simple because
// the dialplan uses them too: Stasis(arideck,conf,sales).
func cleanName(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !conferenceName.MatchString(s) {
		return "", InputError{"Use 1 to 32 letters, digits, dashes or underscores for the conference name, starting with a letter or digit."}
	}
	return s, nil
}

// Conferences lists AriDeck's conferences by name.
func (c *Calls) Conferences(ctx context.Context) ([]Conference, error) {
	bridges, err := c.ast.Bridges(ctx)
	if err != nil {
		return nil, err
	}
	channels, err := c.ast.Channels(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]ari.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	out := []Conference{}
	for _, b := range bridges {
		name, ours := strings.CutPrefix(b.ID, bridgePrefix)
		if !ours {
			continue
		}
		conf := Conference{Name: name, Participants: []Participant{}, Ringing: ringing(name, b, channels)}
		for _, id := range b.ChannelIDs {
			if ch, live := byID[id]; live {
				p := Participant{ID: id, Number: ch.Caller.Number, Name: ch.Caller.Name, Channel: ch.Name}
				if _, number, ok := parseInviteID(id); ok {
					// The caller ID of a call AriDeck made is the conference's.
					p.Number, p.Name = number, ""
				}
				conf.Participants = append(conf.Participants, p)
			}
		}
		pb, err := c.ast.Playback(ctx, playbackPrefix+name)
		switch {
		case err == nil:
			conf.Playing = strings.TrimPrefix(pb.MediaURI, "sound:")
		case !ari.IsNotFound(err):
			return nil, err
		}
		out = append(out, conf)
	}
	slices.SortFunc(out, func(a, b Conference) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// find returns the bridge behind a conference, or ErrNotFound.
func (c *Calls) find(ctx context.Context, name string) (string, ari.Bridge, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", ari.Bridge{}, err
	}
	bridges, err := c.ast.Bridges(ctx)
	if err != nil {
		return "", ari.Bridge{}, err
	}
	for _, b := range bridges {
		if b.ID == bridgePrefix+name {
			return name, b, nil
		}
	}
	return name, ari.Bridge{}, ErrNotFound
}

// CreateConference creates an empty conference and returns its name.
func (c *Calls) CreateConference(ctx context.Context, name string) (string, error) {
	name, _, err := c.find(ctx, name)
	if err == nil {
		return "", ConflictError{fmt.Sprintf("The conference %q already exists.", name)}
	}
	if !errors.Is(err, ErrNotFound) {
		return "", err
	}
	return name, c.ast.CreateBridge(ctx, bridgePrefix+name, name)
}

// EndConference hangs up everyone in the conference, stops ringing invited
// phones and removes it.
func (c *Calls) EndConference(ctx context.Context, name string) error {
	name, b, err := c.find(ctx, name)
	if err != nil {
		return err
	}
	channels, err := c.ast.Channels(ctx)
	if err != nil {
		return err
	}
	// ARI leaves the callers on the line when a bridge goes, so hang up first.
	ids := slices.Clone(b.ChannelIDs)
	for _, ch := range channels {
		if conf, _, ok := parseInviteID(ch.ID); ok && conf == name && !slices.Contains(ids, ch.ID) {
			ids = append(ids, ch.ID)
		}
	}
	var errs []error
	for _, id := range ids {
		if err := c.ast.Hangup(ctx, id); err != nil && !ari.IsNotFound(err) {
			errs = append(errs, err)
		}
	}
	if err := c.ast.DeleteBridge(ctx, b.ID); err != nil && !ari.IsNotFound(err) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// maxSounds is the most sounds played in one go.
const maxSounds = 50

// Play plays sounds, in order, to everyone in the conference. The same sound
// may be in the list more than once.
func (c *Calls) Play(ctx context.Context, name string, sounds []string) error {
	name, b, err := c.find(ctx, name)
	if err != nil {
		return err
	}
	if len(sounds) == 0 || len(sounds) > maxSounds {
		return InputError{fmt.Sprintf("Choose 1 to %d sounds to play.", maxSounds)}
	}
	known, err := c.ast.Sounds(ctx)
	if err != nil {
		return err
	}
	for _, sound := range sounds {
		if !slices.ContainsFunc(known, func(s ari.Sound) bool { return s.ID == sound }) {
			return InputError{fmt.Sprintf("Asterisk has no sound called %q. Choose one from the list.", sound)}
		}
	}
	pb, err := c.ast.Playback(ctx, playbackPrefix+name)
	if err == nil {
		return ConflictError{fmt.Sprintf("%q is still playing. Stop it first.", strings.TrimPrefix(pb.MediaURI, "sound:"))}
	}
	if !ari.IsNotFound(err) {
		return err
	}
	return c.ast.PlayOnBridge(ctx, b.ID, playbackPrefix+name, sounds)
}

// StopPlaying stops the conference's sounds, including any still to come. Nothing playing is fine.
func (c *Calls) StopPlaying(ctx context.Context, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if err := c.ast.StopPlayback(ctx, playbackPrefix+name); err != nil && !ari.IsNotFound(err) {
		return err
	}
	return nil
}

// Run puts callers into conferences until ctx ends. The dialplan sends a
// call with Stasis(arideck,conf,<name>); the conference is created if it
// doesn't exist yet. Invited phones that answer arrive here too.
func (c *Calls) Run(ctx context.Context) {
	for ctx.Err() == nil {
		sub := c.hub.Subscribe(events.Filter{Types: map[string]bool{"StasisStart": true}})
		c.join(ctx, sub)
		sub.Cancel()
		if ctx.Err() == nil {
			c.log.Warn("fell behind on events; some callers may not have joined their conference")
		}
	}
}

func (c *Calls) join(ctx context.Context, sub *events.Subscription) {
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-sub.C():
			if !ok {
				return
			}
			c.onStasisStart(ctx, e)
		}
	}
}

func (c *Calls) onStasisStart(ctx context.Context, e events.Envelope) {
	var start struct {
		Args    []string    `json:"args"`
		Channel ari.Channel `json:"channel"`
	}
	if err := json.Unmarshal(e.Data, &start); err != nil || start.Channel.ID == "" {
		c.log.Warn("cannot read StasisStart", "err", err)
		return
	}
	if len(start.Args) < 2 || (start.Args[0] != "conf" && start.Args[0] != inviteArg) {
		return // not a conference call
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ch := start.Channel
	ctx = trace.New(ctx, c.hub)
	if err := c.joinConference(ctx, ch, start.Args[1], start.Args[0] == inviteArg); err != nil {
		// Don't leave the caller in silence.
		c.log.Warn("caller could not join; hanging up", "conference", start.Args[1], "channel", ch.Name, "err", err)
		if err := c.ast.Hangup(ctx, ch.ID); err != nil && !ari.IsNotFound(err) {
			c.log.Warn("hang up failed", "channel", ch.Name, "err", err)
		}
		return
	}
	c.log.Info("caller joined", "conference", start.Args[1], "channel", ch.Name)
}

func (c *Calls) joinConference(ctx context.Context, ch ari.Channel, name string, invited bool) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if invited {
		// Answering after the conference ended must not start it again.
		if _, _, err := c.find(ctx, name); err != nil {
			return err
		}
		return c.ast.AddChannel(ctx, bridgePrefix+name, ch.ID)
	}
	if ch.State != "Up" {
		if err := c.ast.Answer(ctx, ch.ID); err != nil {
			return err
		}
	}
	if err := c.ast.CreateBridge(ctx, bridgePrefix+name, name); err != nil {
		return err
	}
	return c.ast.AddChannel(ctx, bridgePrefix+name, ch.ID)
}
