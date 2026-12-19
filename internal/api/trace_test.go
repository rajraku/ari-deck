package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/service"
	"github.com/rajraku/ari-deck/internal/trace"
)

func TestActionsShowInTheFeed(t *testing.T) {
	hub := events.NewHub(10, 10)
	s := &Server{Hub: hub, ARI: fakeARI{ari.Status{}}, Calls: &fakeCalls{err: service.ErrNotFound}}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	if _, err := http.Get(ts.URL + "/api/v1/phones"); err != nil { // polled, so not shown
		t.Fatal(err)
	}
	if _, err := http.Post(ts.URL+"/api/v1/conferences", "application/json", strings.NewReader(`{"name":"sales"}`)); err != nil {
		t.Fatal(err)
	}
	got, _ := hub.Since(0)
	if len(got) != 1 || got[0].Type != trace.Action || !strings.Contains(string(got[0].Data), `"call":"POST /api/v1/conferences","status":404`) {
		t.Fatalf("feed = %+v", got)
	}
}
