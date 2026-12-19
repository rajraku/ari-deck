package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/secret"
	"github.com/rajraku/ari-deck/internal/service"
)

type fakeLink struct{ err error }

func (f *fakeLink) Check(context.Context, config.ARI) error { return f.err }
func (f *fakeLink) SetServer(config.ARI)                    {}

func TestARISettingsNeverReturnPassword(t *testing.T) {
	link := &fakeLink{}
	s := &Server{
		Hub:      events.NewHub(10, 10),
		ARI:      fakeARI{ari.Status{}},
		Settings: service.NewARISettings(config.Default().ARI, filepath.Join(t.TempDir(), "s.json"), secret.Key{1}, link),
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	do := func(method, body, origin string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+"/api/v1/settings/ari", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if strings.Contains(string(b), "topsecret") {
			t.Fatalf("%s answer holds the password", method)
		}
		return res.StatusCode, string(b)
	}

	const body = `{"url":"http://pbx:8088/ari","user":"arideck","password":"topsecret"}`
	if code, _ := do("PUT", body, "https://evil.example"); code != http.StatusForbidden {
		t.Fatalf("cross-origin PUT = %d", code)
	}
	if code, _ := do("PUT", "nope", ""); code != http.StatusBadRequest {
		t.Fatalf("bad JSON = %d", code)
	}
	if code, _ := do("PUT", `{"url":"x"}`, ""); code != http.StatusUnprocessableEntity {
		t.Fatalf("bad URL = %d", code)
	}
	link.err = errors.New("ARI refused user")
	if code, b := do("PUT", body, ""); code != http.StatusBadGateway || !strings.Contains(b, "ARI refused user") {
		t.Fatalf("refused = %d %s", code, b)
	}
	link.err = nil
	if code, _ := do("PUT", body, ts.URL); code != http.StatusOK {
		t.Fatalf("PUT = %d", code)
	}
	if code, b := do("GET", "", ""); code != http.StatusOK || !strings.Contains(b, `"password_set":true`) {
		t.Fatalf("GET = %d %s", code, b)
	}
}
