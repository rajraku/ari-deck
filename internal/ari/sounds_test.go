package ari

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
)

func TestSoundsInTheCustomFolderKeepTheirPrefix(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[
			{"id":"beep","text":"a beep","formats":[{"language":"en","format":"gsm"}]},
			{"id":"welcome","formats":[{"language":"custom","format":"gsm"},{"language":"custom","format":"wav"}]},
			{"id":"hello","text":"Hello","formats":[{"language":"en","format":"gsm"},{"language":"custom","format":"gsm"}]},
			{"id":"custom/welcome","formats":[{"language":"en","format":"gsm"}]}
		]`)
	}))
	defer ts.Close()
	m := NewManager(config.ARI{URL: ts.URL + "/ari", User: "u", Password: "p", App: "a"}, events.NewHub(1, 1), nil)
	m.status.Connected = true

	got, err := m.Sounds(context.Background())
	want := []Sound{{"beep", "a beep"}, {ID: "custom/welcome"}, {"hello", "Hello"}, {ID: "custom/hello"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Sounds = %+v, %v", got, err)
	}
}
