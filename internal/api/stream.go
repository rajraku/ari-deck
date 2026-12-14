package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"

	"github.com/rajraku/ari-deck/internal/events"
)

// streamQueue is how many events one browser may fall behind before it is
// told it lagged and must reload.
const streamQueue = 512

// stream upgrades to a WebSocket and sends live events as JSON envelopes.
// The upgrade refuses other origins (websocket.Accept checks Origin
// against Host by default), so another site can't read the stream.
//
// Query: ?since=<seq> replays buffered events first; ?type=A,B filters.
// Control messages use types starting with "arideck.": "arideck.lagged"
// means the browser fell behind and should reload from ?since=.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept already wrote the error response
	}
	defer c.CloseNow()

	ctx := c.CloseRead(r.Context()) // we only send; this notices the browser leaving
	f := filterFromQuery(r)
	sub := s.Hub.Subscribe(f)
	defer sub.Cancel()

	if v := r.URL.Query().Get("since"); v != "" {
		if since, err := strconv.ParseUint(v, 10, 64); err == nil {
			backlog, complete := s.Hub.Since(since)
			if !complete {
				_ = send(ctx, c, events.Envelope{Type: "arideck.resync", Time: time.Now().UTC()})
			}
			for _, e := range backlog {
				if len(f.Types) == 0 || f.Types[e.Type] {
					if err := send(ctx, c, e); err != nil {
						return
					}
				}
			}
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-sub.C():
			if !ok {
				if sub.Lagged() {
					_ = send(ctx, c, events.Envelope{Seq: s.Hub.Last(), Type: "arideck.lagged", Time: time.Now().UTC()})
					_ = c.Close(websocket.StatusTryAgainLater, "lagged")
				}
				return
			}
			if err := send(ctx, c, e); err != nil {
				return
			}
		}
	}
}

func send(ctx context.Context, c *websocket.Conn, e events.Envelope) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return c.Write(ctx, websocket.MessageText, b)
}
