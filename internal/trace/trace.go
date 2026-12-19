// Package trace shows the calls AriDeck makes in the event feed, next to the
// ARI events they cause: what the user did, the ari-go library calls that
// led to, and the raw ARI HTTP requests behind them.
//
// The trace travels on the context, so the layers need no knowledge of each
// other. Work without a trace, such as a screen polling its data, publishes
// nothing.
//
// Passwords are never included: no headers or bodies are kept, only methods,
// paths, queries, arguments, statuses and timings.
package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/rajraku/ari-deck/internal/events"
)

// Event types in the feed.
const (
	Action  = "arideck.action" // an API call from the browser that changes something
	Library = "arideck.ari-go" // a call to the ARI library
	HTTP    = "arideck.http"   // one raw ARI request
)

// Call is the data of these events. They are published once finished, so
// sort by Start to see them in order.
type Call struct {
	TraceID string `json:"trace_id"`
	// Call is the library call, or the request's method and path.
	Call       string    `json:"call"`
	Status     int       `json:"status,omitempty"` // HTTP status, if there is one
	Error      string    `json:"error,omitempty"`
	Start      time.Time `json:"start"`
	DurationMS float64   `json:"duration_ms"`
}

type ctxKey struct{}

type active struct {
	hub *events.Hub
	id  string
}

// New starts a trace: calls made under the returned context go to hub.
func New(ctx context.Context, hub *events.Hub) context.Context {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return context.WithValue(ctx, ctxKey{}, active{hub: hub, id: hex.EncodeToString(b)})
}

// Start times a call of type typ. Call done when it finishes, with the HTTP
// status (0 if none) and error (nil if none).
func Start(ctx context.Context, typ, call string) (done func(status int, err error)) {
	a, ok := ctx.Value(ctxKey{}).(active)
	if !ok {
		return func(int, error) {}
	}
	start := time.Now()
	return func(status int, err error) {
		c := Call{
			TraceID:    a.id,
			Call:       call,
			Status:     status,
			Start:      start.UTC(),
			DurationMS: float64(time.Since(start).Microseconds()) / 1000,
		}
		if err != nil {
			c.Error = err.Error()
		}
		data, _ := json.Marshal(c)
		a.hub.Publish(typ, nil, data)
	}
}
