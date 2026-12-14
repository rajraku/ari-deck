package ari

import (
	"context"
	"errors"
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

func TestRunRecordsFailureAndStopsOnCancel(t *testing.T) {
	m := NewManager(testARI(), events.NewHub(10, 10), nil)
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
