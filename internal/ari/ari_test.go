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

func TestRunRecordsFailureAndStopsOnCancel(t *testing.T) {
	m := NewManager(config.Default().ARI, events.NewHub(10, 10), nil)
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
