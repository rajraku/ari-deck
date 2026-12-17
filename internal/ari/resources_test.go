package ari

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rajraku/ari-deck/internal/events"
)

func TestRESTCalls(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, p, _ := r.BasicAuth(); p != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.EscapedPath() + " " + strings.TrimSpace(string(b))
		switch r.URL.Path {
		case "/ari/endpoints":
			_, _ = w.Write([]byte(`[{"technology":"PJSIP","resource":"2001","state":"online","channel_ids":["c1"]}]`))
		case "/ari/playbacks/gone":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Playback not found"}`))
		case "/ari/bridges/a/b/play/p":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"p"}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	cfg := testARI()
	cfg.URL, cfg.Password = srv.URL+"/ari/", "secret"
	m := NewManager(cfg, events.NewHub(10, 10), nil)
	ctx := context.Background()

	if _, err := m.Endpoints(ctx); !errors.Is(err, ErrNotConnected) || got != "" {
		t.Fatalf("while disconnected: %v, sent %q", err, got)
	}
	m.status.Connected = true

	eps, err := m.Endpoints(ctx)
	if err != nil || len(eps) != 1 || eps[0].Resource != "2001" || eps[0].State != "online" || len(eps[0].ChannelIDs) != 1 {
		t.Fatalf("Endpoints = %+v, %v", eps, err)
	}
	if _, err := m.Playback(ctx, "gone"); !IsNotFound(err) {
		t.Fatalf("Playback = %v", err)
	}
	if err := m.PlayOnBridge(ctx, "a/b", "p", []string{"digits/1", "beep"}); err != nil {
		t.Fatal(err)
	}
	if want := `POST /ari/bridges/a%2Fb/play/p {"media":["sound:digits/1","sound:beep"]}`; got != want {
		t.Fatalf("sent %q, want %q", got, want)
	}
}
