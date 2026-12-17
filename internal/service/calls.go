package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/events"
)

// Asterisk is what the use cases need from ARI. *ari.Manager satisfies it.
type Asterisk interface {
	Endpoints(ctx context.Context) ([]ari.Endpoint, error)
	Sounds(ctx context.Context) ([]ari.Sound, error)
	Bridges(ctx context.Context) ([]ari.Bridge, error)
	Channels(ctx context.Context) ([]ari.Channel, error)
	CreateBridge(ctx context.Context, id, name string) error
	DeleteBridge(ctx context.Context, id string) error
	AddChannel(ctx context.Context, bridgeID, channelID string) error
	Answer(ctx context.Context, channelID string) error
	CallIntoApp(ctx context.Context, endpoint, channelID, args, callerID string, ringFor time.Duration) error
	Hangup(ctx context.Context, channelID string) error
	PlayOnBridge(ctx context.Context, bridgeID, playbackID string, sounds []string) error
	Playback(ctx context.Context, id string) (ari.Playback, error)
	StopPlayback(ctx context.Context, id string) error
}

// ErrNotFound means the conference doesn't exist (any more).
var ErrNotFound = errors.New("there is no such conference")

// ConflictError means the action doesn't fit the current state.
type ConflictError struct{ msg string }

func (e ConflictError) Error() string { return e.msg }

// Calls lists phones and sounds and runs conferences. It keeps no state of
// its own: Asterisk is always asked, so a restart loses nothing.
type Calls struct {
	ast Asterisk
	hub *events.Hub
	log *slog.Logger
}

// NewCalls prepares the use cases. Call Run to let callers join conferences.
func NewCalls(ast Asterisk, hub *events.Hub, log *slog.Logger) *Calls {
	if log == nil {
		log = slog.Default()
	}
	return &Calls{ast: ast, hub: hub, log: log.With("component", "calls")}
}

// Phone is an endpoint as shown in the UI.
type Phone struct {
	Number     string `json:"number"`
	Technology string `json:"technology"`
	State      string `json:"state"` // online, offline or unknown
	Calls      int    `json:"calls"`
}

// Phones lists every endpoint, in number order.
func (c *Calls) Phones(ctx context.Context) ([]Phone, error) {
	eps, err := c.ast.Endpoints(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Phone, 0, len(eps))
	for _, e := range eps {
		out = append(out, Phone{
			Number:     e.Resource,
			Technology: e.Technology,
			State:      cmp.Or(e.State, "unknown"),
			Calls:      len(e.ChannelIDs),
		})
	}
	slices.SortFunc(out, func(a, b Phone) int {
		return cmp.Or(
			cmp.Compare(len(a.Number), len(b.Number)), // 999 before 1001
			strings.Compare(a.Number, b.Number),
			strings.Compare(a.Technology, b.Technology),
		)
	})
	return out, nil
}

// Sound is a sound as shown in the UI.
type Sound struct {
	ID   string `json:"id"`
	Text string `json:"text,omitempty"`
}

// Sounds lists every sound Asterisk can play, by name.
func (c *Calls) Sounds(ctx context.Context) ([]Sound, error) {
	list, err := c.ast.Sounds(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Sound, 0, len(list))
	for _, s := range list {
		out = append(out, Sound{ID: s.ID, Text: s.Text})
	}
	slices.SortFunc(out, func(a, b Sound) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}
