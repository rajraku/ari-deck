package ari

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	lib "github.com/CyCoreSystems/ari/v6"
	"github.com/CyCoreSystems/ari/v6/client/native"

	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
)

func TestRunWaitsIdleWithoutServer(t *testing.T) {
	m := NewManager(config.Default().ARI, events.NewHub(10, 10), nil)
	m.dial = func(ctx context.Context, _ *native.Options) (lib.Client, error) {
		t.Fatal("dialled with no server set")
		return nil, nil
	}
	if st := m.Status(); st.Configured || st.Connected {
		t.Fatalf("status = %+v", st)
	}
	if _, _, err := m.Connect(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Connect = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := m.Run(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run returned %v", err)
	}
}

func testARI() config.ARI {
	c := config.Default().ARI
	c.URL = "http://127.0.0.1:8088/ari"
	return c
}

// fakeARI answers GET /ari/asterisk/info, accepting only arideck:secret.
func fakeARI(t *testing.T) config.ARI {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "arideck" || p != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/ari/asterisk/info" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	c := testARI()
	c.URL = srv.URL + "/ari"
	c.Password = "secret"
	return c
}

func TestEventsURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://asterisk:8088/ari":    "ws://asterisk:8088/ari/events",
		"http://10.0.0.5:8088/ari/":   "ws://10.0.0.5:8088/ari/events",
		"https://pbx.example/ari?x=1": "wss://pbx.example/ari/events",
	} {
		got, err := eventsURL(in)
		if err != nil || got != want {
			t.Errorf("eventsURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := eventsURL("ftp://pbx/ari"); err == nil {
		t.Error("expected an error for a non-http URL")
	}
}

func TestConnectUsesServerEventsURL(t *testing.T) {
	cfg := fakeARI(t)
	m := NewManager(cfg, events.NewHub(10, 10), nil)
	var got string
	m.dial = func(ctx context.Context, o *native.Options) (lib.Client, error) {
		got = o.WebsocketURL
		return nil, errors.New("stop here")
	}
	_, _, _ = m.Connect(context.Background())
	if want := "ws://" + strings.TrimPrefix(cfg.URL, "http://") + "/events"; got != want {
		t.Fatalf("WebsocketURL = %q, want %q", got, want)
	}
}

func TestConnectFailsFastOnWrongPassword(t *testing.T) {
	cfg := fakeARI(t)
	cfg.Password = "wrong"
	m := NewManager(cfg, events.NewHub(10, 10), nil)
	m.dial = func(ctx context.Context, _ *native.Options) (lib.Client, error) {
		t.Fatal("dialled after ARI refused the password")
		return nil, nil
	}
	_, _, err := m.Connect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("Connect = %v", err)
	}
}

func TestRunRecordsFailureAndStopsOnCancel(t *testing.T) {
	m := NewManager(fakeARI(t), events.NewHub(10, 10), nil)
	attempts := 0
	m.dial = func(ctx context.Context, _ *native.Options) (lib.Client, error) {
		attempts++
		return nil, errors.New("connection refused")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := m.Run(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run returned %v", err)
	}
	st := m.Status()
	if st.Connected || st.LastError != "connection refused" || st.App != "arideck" {
		t.Fatalf("status = %+v", st)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (backoff starts at 1s)", attempts)
	}
}

func TestCheck(t *testing.T) {
	good := fakeARI(t)
	m := NewManager(config.Default().ARI, events.NewHub(10, 10), nil)
	if err := m.Check(context.Background(), good); err != nil {
		t.Fatalf("Check = %v", err)
	}
	bad := good
	bad.Password = "wrong"
	if err := m.Check(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("wrong password: %v", err)
	}
	bad = good
	bad.URL = strings.TrimSuffix(good.URL, "/ari")
	if err := m.Check(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "/ari") {
		t.Fatalf("missing /ari: %v", err)
	}
	if m.Status().Configured {
		t.Fatal("Check must not change the current server")
	}
}

func TestSetServerSwitchesWithoutRestart(t *testing.T) {
	m := NewManager(config.Default().ARI, events.NewHub(10, 10), nil)
	dialled := make(chan string, 10)
	m.dial = func(ctx context.Context, o *native.Options) (lib.Client, error) {
		dialled <- o.URL
		return nil, errors.New("stop here")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- m.Run(ctx) }()

	// From idle, then again while the first server waits to retry.
	for range 2 {
		cfg := fakeARI(t)
		m.SetServer(cfg)
		for deadline := time.After(5 * time.Second); ; {
			select {
			case got := <-dialled:
				if got != cfg.URL {
					continue // a last attempt at the previous server
				}
			case <-deadline:
				t.Fatalf("never dialled %s", cfg.URL)
			}
			break
		}
		if !m.Status().Configured {
			t.Fatal("status should say a server is set")
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run returned %v", err)
	}
}

func TestInfoURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://asterisk:8088/ari":     "http://asterisk:8088/ari/asterisk/info",
		"https://10.0.0.5:8089/ari/":   "https://10.0.0.5:8089/ari/asterisk/info",
		"http://pbx.example/ari?x=1#y": "http://pbx.example/ari/asterisk/info",
	} {
		got, err := infoURL(in)
		if err != nil || got != want {
			t.Errorf("infoURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "ftp://pbx/ari", "file:///etc/passwd", "http:///ari", "gopher://pbx:70/"} {
		if got, err := infoURL(in); err == nil {
			t.Errorf("infoURL(%q) = %q; want an error", in, got)
		}
	}
}
