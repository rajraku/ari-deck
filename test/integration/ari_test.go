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

	lib "github.com/CyCoreSystems/ari/v6"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/service"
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

// TestConference has a caller dial 8000 (the sales conference), plays a
// sound to them, stops it and ends the conference.
func TestConference(t *testing.T) {
	cfg, err := config.Load("", os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ARI.Password == "" {
		t.Skip("ARIDECK_ARI_PASSWORD not set")
	}
	hub := events.NewHub(1000, 1000)
	m := ari.NewManager(cfg.ARI, hub, nil)
	calls := service.NewCalls(m, hub, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	go func() { _ = m.Run(ctx) }()
	go calls.Run(ctx)

	wait := func(what string, ok func() bool) {
		t.Helper()
		for !ok() {
			if ctx.Err() != nil {
				t.Fatalf("timed out waiting for %s", what)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	sales := func() (service.Conference, bool) {
		t.Helper()
		list, err := calls.Conferences(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.Name == "sales" {
				return c, true
			}
		}
		return service.Conference{}, false
	}
	wait("ARI", func() bool { return m.Status().Connected })
	if _, running := sales(); running {
		t.Skip("a sales conference is already running; not touching it")
	}

	caller, err := m.Client().Channel().Originate(nil, lib.OriginateRequest{
		Endpoint: "Local/8000@arideck-dev", Extension: "echo", Context: "arideck-dev", Priority: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	wait("the caller to join", func() bool { c, _ := sales(); return len(c.Participants) == 1 })

	if err := calls.Play(ctx, "sales", []string{"beep", "demo-congrats"}); err != nil {
		t.Fatal(err)
	}
	wait("the second sound to start", func() bool { c, _ := sales(); return c.Playing == "demo-congrats" })
	if err := calls.StopPlaying(ctx, "sales"); err != nil {
		t.Fatal(err)
	}
	wait("the sounds to stop", func() bool { c, _ := sales(); return c.Playing == "" })

	if err := calls.EndConference(ctx, "sales"); err != nil {
		t.Fatal(err)
	}
	wait("the conference to end", func() bool { _, running := sales(); return !running })
	wait("the caller to be hung up", func() bool {
		chans, err := m.Channels(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range chans {
			if c.ID == caller.ID() {
				return false
			}
		}
		return true
	})
}
