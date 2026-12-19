package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rajraku/ari-deck/internal/ari"
)

const (
	// inviteArg is the first Stasis argument of calls AriDeck makes itself.
	inviteArg = "invite"
	// invitePrefix starts their channel IDs: arideck-invite.sales.PJSIP.2001.
	// The ID says which conference a phone is ringing for, so nothing has to
	// be remembered, and a phone can't be invited twice at once.
	invitePrefix = "arideck-invite."
	ringFor      = 30 * time.Second
)

// Invited says what happened to each phone invited.
type Invited struct {
	Ringing []string       `json:"ringing"`
	Failed  []InviteFailed `json:"failed"`
}

// InviteFailed is a phone that could not be called, and why.
type InviteFailed struct {
	Phone  string `json:"phone"`
	Reason string `json:"reason"`
}

// Invite rings phones, each given as technology/number such as PJSIP/2001.
// Run puts the ones that answer into the conference.
func (c *Calls) Invite(ctx context.Context, name string, phones []string) (Invited, error) {
	name, _, err := c.find(ctx, name)
	if err != nil {
		return Invited{}, err
	}
	if len(phones) == 0 {
		return Invited{}, InputError{"Choose at least one phone to invite."}
	}
	eps, err := c.ast.Endpoints(ctx)
	if err != nil {
		return Invited{}, err
	}
	// Only call phones Asterisk lists: other dial strings could reach
	// outside lines.
	state := make(map[string]string, len(eps))
	for _, e := range eps {
		state[e.Technology+"/"+e.Resource] = e.State
	}

	out := Invited{Ringing: []string{}, Failed: []InviteFailed{}}
	seen := map[string]bool{}
	for _, p := range phones {
		if seen[p] {
			continue
		}
		seen[p] = true
		if reason := c.ring(ctx, name, p, state); reason != "" {
			out.Failed = append(out.Failed, InviteFailed{Phone: p, Reason: reason})
		} else {
			out.Ringing = append(out.Ringing, p)
		}
	}
	return out, nil
}

// ring calls one phone and returns why it couldn't, or "".
func (c *Calls) ring(ctx context.Context, name, phone string, state map[string]string) string {
	switch st, known := state[phone]; {
	case !known:
		return "no such phone"
	case st == "offline":
		return "offline"
	}
	tech, number, _ := strings.Cut(phone, "/")
	id := invitePrefix + name + "." + tech + "." + number
	callerID := fmt.Sprintf("%q <%s>", "Conference "+name, name)
	err := c.ast.CallIntoApp(ctx, phone, id, inviteArg+","+name, callerID, ringFor)
	var re *ari.RESTError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &re) && re.Status == http.StatusConflict:
		return "already invited"
	default:
		c.log.Warn("cannot call phone", "phone", phone, "conference", name, "err", err)
		return err.Error()
	}
}

// parseInviteID splits a channel ID made by ring.
func parseInviteID(id string) (conf, number string, ok bool) {
	rest, ok := strings.CutPrefix(id, invitePrefix)
	parts := strings.SplitN(rest, ".", 3)
	if !ok || len(parts) != 3 {
		return "", "", false
	}
	return parts[0], parts[2], true
}

// ringing lists the numbers invited to a conference but not in it yet.
func ringing(conf string, b ari.Bridge, channels []ari.Channel) []string {
	out := []string{}
	for _, ch := range channels {
		if name, number, ok := parseInviteID(ch.ID); ok && name == conf && !slices.Contains(b.ChannelIDs, ch.ID) {
			out = append(out, number)
		}
	}
	slices.Sort(out)
	return out
}
