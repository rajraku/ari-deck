package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/events"
)

// fakeAsterisk records actions and holds just enough state to answer lists.
type fakeAsterisk struct {
	bridges  []ari.Bridge
	channels []ari.Channel
	playing  map[string]string // playback ID to media URI
	did      chan string
}

func newFake() *fakeAsterisk {
	return &fakeAsterisk{playing: map[string]string{}, did: make(chan string, 50)}
}

func (f *fakeAsterisk) log(parts ...string) { f.did <- strings.Join(parts, " ") }

// actions returns what was done since the last call.
func (f *fakeAsterisk) actions() []string {
	var out []string
	for {
		select {
		case a := <-f.did:
			out = append(out, a)
		default:
			return out
		}
	}
}

var errGone = &ari.RESTError{Status: 404, Message: "not found"}

func (f *fakeAsterisk) Endpoints(context.Context) ([]ari.Endpoint, error) {
	return []ari.Endpoint{
		{Technology: "PJSIP", Resource: "2001", State: "online", ChannelIDs: []string{"c"}},
		{Technology: "PJSIP", Resource: "999"},
		{Technology: "PJSIP", Resource: "1002", State: "offline"},
		{Technology: "PJSIP", Resource: "2003", State: "online"},
	}, nil
}

func (f *fakeAsterisk) Sounds(context.Context) ([]ari.Sound, error) {
	return []ari.Sound{{ID: "digits/1"}, {ID: "beep", Text: "a beep"}}, nil
}

func (f *fakeAsterisk) Bridges(context.Context) ([]ari.Bridge, error) { return f.bridges, nil }

func (f *fakeAsterisk) Channels(context.Context) ([]ari.Channel, error) { return f.channels, nil }

func (f *fakeAsterisk) CreateBridge(_ context.Context, id, _ string) error {
	f.log("create", id)
	return nil
}

func (f *fakeAsterisk) DeleteBridge(_ context.Context, id string) error {
	f.log("delete", id)
	return nil
}

func (f *fakeAsterisk) AddChannel(_ context.Context, bridge, channel string) error {
	f.log("add", bridge, channel)
	return nil
}

func (f *fakeAsterisk) Answer(_ context.Context, channel string) error {
	f.log("answer", channel)
	return nil
}

func (f *fakeAsterisk) CallIntoApp(_ context.Context, endpoint, id, args, _ string, _ time.Duration) error {
	f.log("call", endpoint, id, args)
	if endpoint == "PJSIP/2003" {
		return &ari.RESTError{Status: 409, Message: "in use"}
	}
	return nil
}

func (f *fakeAsterisk) Hangup(_ context.Context, channel string) error {
	f.log("hangup", channel)
	return errGone // already hung up: must not count as a failure
}

func (f *fakeAsterisk) PlayOnBridge(_ context.Context, bridge, playback string, sounds []string) error {
	f.log("play", bridge, playback, strings.Join(sounds, "+"))
	return nil
}

func (f *fakeAsterisk) Playback(_ context.Context, id string) (ari.Playback, error) {
	if uri, ok := f.playing[id]; ok {
		return ari.Playback{ID: id, MediaURI: uri}, nil
	}
	return ari.Playback{}, errGone
}

func (f *fakeAsterisk) StopPlayback(_ context.Context, id string) error {
	f.log("stop", id)
	return errGone
}

func expect(t *testing.T, f *fakeAsterisk, want ...string) {
	t.Helper()
	if got := f.actions(); !slices.Equal(got, want) {
		t.Fatalf("did %q, want %q", got, want)
	}
}

func TestPhonesAndSoundsAreSorted(t *testing.T) {
	c := NewCalls(newFake(), events.NewHub(1, 1), nil)
	phones, err := c.Phones(context.Background())
	want := []Phone{
		{Number: "999", Technology: "PJSIP", State: "unknown"},
		{Number: "1002", Technology: "PJSIP", State: "offline"},
		{Number: "2001", Technology: "PJSIP", State: "online", Calls: 1},
		{Number: "2003", Technology: "PJSIP", State: "online"},
	}
	if err != nil || !slices.Equal(phones, want) {
		t.Fatalf("Phones = %+v, %v", phones, err)
	}
	sounds, err := c.Sounds(context.Background())
	if err != nil || len(sounds) != 2 || sounds[0].ID != "beep" {
		t.Fatalf("Sounds = %+v, %v", sounds, err)
	}
}

func TestConferenceLifecycle(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	c := NewCalls(f, events.NewHub(1, 1), nil)

	var bad InputError
	for _, n := range []string{"", "../x", "a b", "a/b", strings.Repeat("x", 33)} {
		if _, err := c.CreateConference(ctx, n); !errors.As(err, &bad) {
			t.Errorf("name %q: %v", n, err)
		}
	}
	if name, err := c.CreateConference(ctx, " Sales "); err != nil || name != "sales" {
		t.Fatalf("create = %q, %v", name, err)
	}
	expect(t, f, "create arideck-conf-sales")

	f.bridges = []ari.Bridge{
		{ID: "someone-elses"},
		{ID: "arideck-conf-sales", ChannelIDs: []string{"c1", "gone"}},
	}
	f.channels = []ari.Channel{{ID: "c1", Name: "PJSIP/1001-1"}}
	f.channels[0].Caller.Number = "1001"
	f.playing["arideck-play-sales"] = "sound:beep"

	var clash ConflictError
	if _, err := c.CreateConference(ctx, "sales"); !errors.As(err, &clash) {
		t.Fatalf("second create: %v", err)
	}
	list, err := c.Conferences(ctx)
	if err != nil || len(list) != 1 || list[0].Playing != "beep" ||
		len(list[0].Participants) != 1 || list[0].Participants[0].Number != "1001" {
		t.Fatalf("Conferences = %+v, %v", list, err)
	}

	if err := c.Play(ctx, "sales", []string{"beep"}); !errors.As(err, &clash) {
		t.Fatalf("play while playing: %v", err)
	}
	delete(f.playing, "arideck-play-sales")
	if err := c.Play(ctx, "sales", []string{"beep", "/etc/passwd"}); !errors.As(err, &bad) || !strings.Contains(bad.Error(), "/etc/passwd") {
		t.Fatalf("unknown sound: %v", err)
	}
	if err := c.Play(ctx, "sales", nil); !errors.As(err, &bad) {
		t.Fatalf("no sounds: %v", err)
	}
	if err := c.Play(ctx, "nope", []string{"beep"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown conference: %v", err)
	}
	if err := c.Play(ctx, "sales", []string{"digits/1", "beep", "digits/1"}); err != nil {
		t.Fatal(err)
	}
	if err := c.StopPlaying(ctx, "sales"); err != nil {
		t.Fatal(err)
	}
	if err := c.EndConference(ctx, "sales"); err != nil {
		t.Fatal(err)
	}
	expect(t, f, "play arideck-conf-sales arideck-play-sales digits/1+beep+digits/1", "stop arideck-play-sales",
		"hangup c1", "hangup gone", "delete arideck-conf-sales")
}

func TestCallersJoinTheirConference(t *testing.T) {
	f := newFake()
	hub := events.NewHub(10, 10)
	c := NewCalls(f, hub, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for hub.Subscribers() == 0 {
		time.Sleep(time.Millisecond)
	}
	start := func(data string) { hub.Publish("StasisStart", nil, json.RawMessage(data)) }
	next := func(want ...string) {
		t.Helper()
		for _, w := range want {
			select {
			case got := <-f.did:
				if got != w {
					t.Fatalf("did %q, want %q", got, w)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("never did %q", w)
			}
		}
	}

	start(`{"args":["phone","2001"],"channel":{"id":"x"}}`) // not for a conference
	start(`{"args":["conf","sales"],"channel":{"id":"c1","state":"Up"}}`)
	next("create arideck-conf-sales", "add arideck-conf-sales c1")
	start(`{"args":["conf","sales"],"channel":{"id":"c2","state":"Ring"}}`)
	next("answer c2", "create arideck-conf-sales", "add arideck-conf-sales c2")
	start(`{"args":["conf","bad name"],"channel":{"id":"c3","state":"Up"}}`)
	next("hangup c3")
}

func TestInvite(t *testing.T) {
	ctx := context.Background()
	f := newFake()
	c := NewCalls(f, events.NewHub(1, 1), nil)
	if _, err := c.Invite(ctx, "sales", []string{"PJSIP/2001"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no conference: %v", err)
	}
	f.bridges = []ari.Bridge{{ID: "arideck-conf-sales", ChannelIDs: []string{"arideck-invite.sales.PJSIP.2002"}}}
	var bad InputError
	if _, err := c.Invite(ctx, "sales", nil); !errors.As(err, &bad) {
		t.Fatalf("no phones: %v", err)
	}

	got, err := c.Invite(ctx, "sales", []string{"PJSIP/2001", "PJSIP/1002", "PJSIP/2003", "Local/8000@x", "PJSIP/2001"})
	if err != nil || !slices.Equal(got.Ringing, []string{"PJSIP/2001"}) || len(got.Failed) != 3 {
		t.Fatalf("Invite = %+v, %v", got, err)
	}
	// Only known, online phones are called, and each one once.
	expect(t, f, "call PJSIP/2001 arideck-invite.sales.PJSIP.2001 invite,sales",
		"call PJSIP/2003 arideck-invite.sales.PJSIP.2003 invite,sales")

	f.channels = []ari.Channel{
		{ID: "arideck-invite.sales.PJSIP.2001"},
		{ID: "arideck-invite.sales.PJSIP.2002"},
		{ID: "arideck-invite.sales-east.PJSIP.2004"}, // another conference's
	}
	f.channels[1].Caller.Number = "sales"
	list, err := c.Conferences(ctx)
	if err != nil || !slices.Equal(list[0].Ringing, []string{"2001"}) || list[0].Participants[0].Number != "2002" {
		t.Fatalf("Conferences = %+v, %v", list, err)
	}
	if err := c.EndConference(ctx, "sales"); err != nil {
		t.Fatal(err)
	}
	expect(t, f, "hangup arideck-invite.sales.PJSIP.2002", "hangup arideck-invite.sales.PJSIP.2001", "delete arideck-conf-sales")

	// Answered in time, and answered after the conference ended.
	answered := events.Envelope{Data: json.RawMessage(`{"args":["invite","sales"],"channel":{"id":"c9","state":"Up"}}`)}
	c.onStasisStart(ctx, answered)
	expect(t, f, "add arideck-conf-sales c9")
	f.bridges = nil
	c.onStasisStart(ctx, answered)
	expect(t, f, "hangup c9")
}
