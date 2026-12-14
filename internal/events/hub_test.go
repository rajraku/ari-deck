package events

import (
	"encoding/json"
	"testing"
)

func TestSequenceAndReplay(t *testing.T) {
	h := NewHub(3, 10)
	for _, typ := range []string{"A", "B", "C", "D"} {
		h.Publish(typ, nil, json.RawMessage(`{}`))
	}
	if h.Last() != 4 {
		t.Fatalf("last = %d", h.Last())
	}
	got, ok := h.Since(2)
	if !ok || len(got) != 2 || got[0].Seq != 3 || got[1].Seq != 4 {
		t.Fatalf("Since(2) = %+v ok=%v", got, ok)
	}
	if _, ok := h.Since(0); ok {
		t.Fatal("Since(0) should report a gap once the ring has wrapped")
	}
}

func TestFilterAndFanOut(t *testing.T) {
	h := NewHub(10, 10)
	all := h.Subscribe(Filter{})
	onlyBridge := h.Subscribe(Filter{Types: map[string]bool{"BridgeCreated": true}})
	defer all.Cancel()
	defer onlyBridge.Cancel()

	h.Publish("ChannelCreated", nil, nil)
	h.Publish("BridgeCreated", []Ref{{Kind: "bridge", ID: "b1"}}, nil)

	if e := <-all.C(); e.Type != "ChannelCreated" {
		t.Fatalf("all got %s first", e.Type)
	}
	if e := <-all.C(); e.Type != "BridgeCreated" {
		t.Fatalf("all got %s second", e.Type)
	}
	if e := <-onlyBridge.C(); e.Type != "BridgeCreated" || e.Refs[0].ID != "b1" {
		t.Fatalf("filtered got %+v", e)
	}
}

func TestSlowSubscriberIsDroppedNotBlocking(t *testing.T) {
	h := NewHub(10, 1)
	slow := h.Subscribe(Filter{})
	h.Publish("A", nil, nil) // fills the queue
	h.Publish("B", nil, nil) // overflows: slow is dropped

	if h.Subscribers() != 0 {
		t.Fatalf("subscribers = %d, want 0", h.Subscribers())
	}
	<-slow.C() // the queued event is still readable
	if _, open := <-slow.C(); open {
		t.Fatal("channel should be closed after lag")
	}
	if !slow.Lagged() {
		t.Fatal("Lagged() should be true")
	}
	slow.Cancel() // safe after lag
}
