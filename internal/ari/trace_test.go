package ari

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/trace"
)

func TestTraceShowsLibraryCallsAndRequestsButNoPassword(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pw, _ := r.BasicAuth(); pw != "s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Bridge not found"}`))
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":"c1"}`))
	}))
	defer srv.Close()

	hub := events.NewHub(20, 20)
	m := NewManager(config.ARI{URL: srv.URL + "/ari", User: "arideck", Password: "s3cret", App: "arideck"}, hub, nil)
	m.status.Connected = true
	ctx := trace.New(context.Background(), hub)
	if err := m.CallIntoApp(ctx, "PJSIP/2001", "c1", "invite,sales", "sales", 30*time.Second); err != nil {
		t.Fatal(err)
	}
	// The library drops ARI's explanation; AriDeck must not.
	if err := m.DeleteBridge(ctx, "b 1"); !IsNotFound(err) || !strings.Contains(err.Error(), "Bridge not found") {
		t.Fatalf("DeleteBridge = %v", err)
	}

	if body["endpoint"] != "PJSIP/2001" || body["channelId"] != "c1" || body["app"] != "arideck" ||
		body["appArgs"] != "invite,sales" || body["timeout"] != 30.0 || body["callerId"] != "sales" {
		t.Fatalf("originate body = %v", body)
	}
	if _, err := m.Bridges(ctx); err == nil {
		t.Fatal("the fake's answer is not a list")
	}

	feed, _ := hub.Since(0)
	raw, _ := json.Marshal(feed)
	if strings.Contains(string(raw), "s3cret") {
		t.Fatal("password leaked into the feed")
	}
	var got []string
	for _, e := range feed {
		var c trace.Call
		_ = json.Unmarshal(e.Data, &c)
		got = append(got, fmt.Sprintf("%s %.22s %d %s", e.Type, c.Call, c.Status, c.Error))
	}
	want := []string{
		"arideck.http POST /ari/channels 200 ",
		"arideck.ari-go Channel().Originate(ni 0 ",
		"arideck.http DELETE /ari/bridges/b% 404 ",
		"arideck.ari-go Bridge().Delete(bridge 0 ARI answered 404: Bridge not found",
		"arideck.http GET /ari/bridges 200 ",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("feed = %q\nwant   %q", got, want)
	}
}
