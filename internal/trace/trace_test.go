package trace

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rajraku/ari-deck/internal/events"
)

func TestCallsGoToTheFeed(t *testing.T) {
	hub := events.NewHub(10, 10)
	Start(context.Background(), HTTP, "GET /polling")(200, nil) // no trace

	ctx := New(context.Background(), hub)
	lib := Start(ctx, Library, "Bridge().Create(x)")
	Start(ctx, HTTP, "POST /ari/bridges/x")(500, nil)
	lib(0, errors.New("refused"))

	got, _ := hub.Since(0)
	if len(got) != 2 || got[0].Type != HTTP || got[1].Type != Library {
		t.Fatalf("feed = %+v", got)
	}
	var req, call Call
	_ = json.Unmarshal(got[0].Data, &req)
	_ = json.Unmarshal(got[1].Data, &call)
	if req.Status != 500 || call.Error != "refused" || req.TraceID == "" || req.TraceID != call.TraceID || req.Start.Before(call.Start) {
		t.Fatalf("request = %+v, call = %+v", req, call)
	}
}
