//go:build integration

// Package integration runs AriDeck against a real Asterisk 24 started with
// the optional test server in deploy/asterisk. Run with: make integration
package integration

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
)

func connect(t *testing.T) *ari.Manager {
	t.Helper()
	cfg, err := config.Load("", os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ARI.Password == "" {
		t.Skip("ARIDECK_ARI_PASSWORD not set; start the test Asterisk with make pbx-up, then make integration")
	}
	return ari.NewManager(cfg.ARI, events.NewHub(100, 100), nil)
}

func TestConnectsToAsterisk24(t *testing.T) {
	m := connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var (
		version string
		err     error
	)
	for ctx.Err() == nil { // Asterisk may still be starting
		var cl interface{ Close() }
		cl, version, err = m.Connect(ctx)
		if err == nil {
			cl.Close()
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if !strings.HasPrefix(version, "24.") {
		t.Fatalf("expected Asterisk 24, got %q", version)
	}
}

func TestListsEndpointsAndSounds(t *testing.T) {
	m := connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cl, _, err := m.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()

	eps, err := cl.Endpoint().List(nil)
	if err != nil {
		t.Fatalf("list endpoints: %v", err)
	}
	if len(eps) < 2 {
		t.Fatalf("expected the dev phones 1001 and 1002, got %d endpoints", len(eps))
	}
	sounds, err := cl.Sound().List(nil, nil)
	if err != nil {
		t.Fatalf("list sounds: %v", err)
	}
	if len(sounds) == 0 {
		t.Fatal("expected core sounds to be installed")
	}
}
