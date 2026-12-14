package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/events"
)

type fakeARI struct{ st ari.Status }

func (f fakeARI) Status() ari.Status { return f.st }

func newTestServer(t *testing.T) (*httptest.Server, *events.Hub) {
	t.Helper()
	hub := events.NewHub(100, 10)
	s := &Server{
		Hub: hub,
		ARI: fakeARI{ari.Status{Connected: true, App: "arideck", AsteriskVersion: "24.0.0"}},
		UI:  fstest.MapFS{"index.html": {Data: []byte("<html>ui</html>")}},
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, hub
}

func TestHealthAndCapabilities(t *testing.T) {
	ts, _ := newTestServer(t)

	res, err := http.Get(ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		t.Fatalf("health = %d", res.StatusCode)
	}

	res, err = http.Get(ts.URL + "/api/v1/system/capabilities")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		ARI ari.Status `json:"ari"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.ARI.Connected || body.ARI.AsteriskVersion != "24.0.0" {
		t.Fatalf("capabilities = %+v", body)
	}
}

func TestUIFallbackAndUnknownAPI(t *testing.T) {
	ts, _ := newTestServer(t)
	res, _ := http.Get(ts.URL + "/conferences/abc")
	b := make([]byte, 64)
	n, _ := res.Body.Read(b)
	if !strings.Contains(string(b[:n]), "ui") {
		t.Fatalf("client route should serve index.html, got %q", b[:n])
	}
	res, _ = http.Get(ts.URL + "/api/v1/nope")
	if res.StatusCode != http.StatusNotFound || res.Header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("unknown API route = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

func TestStreamDeliversEventsAndRejectsOtherOrigins(t *testing.T) {
	ts, hub := newTestServer(t)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/v1/stream"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Another site's page must not be able to open the stream.
	_, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"https://evil.example"}},
	})
	if err == nil {
		t.Fatal("cross-origin WebSocket should be refused")
	}

	c, _, err := websocket.Dial(ctx, wsURL+"?type=BridgeCreated", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()

	// Wait until the server has subscribed before publishing.
	for hub.Subscribers() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	hub.Publish("ChannelCreated", nil, nil)
	hub.Publish("BridgeCreated", nil, json.RawMessage(`{"bridge":{"id":"b1"}}`))

	_, msg, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var e events.Envelope
	if err := json.Unmarshal(msg, &e); err != nil {
		t.Fatal(err)
	}
	if e.Type != "BridgeCreated" || e.Seq != 2 {
		t.Fatalf("got %+v", e)
	}
}
