// Package events is the event hub. ARI sends one stream of events; the hub
// turns it into many safe streams, one per browser:
//
//  1. Number: each event gets a sequence number and a receive time.
//  2. Update state: (done by the caller, via the state package).
//  3. Buffer: the last N events stay in a ring buffer for replay.
//  4. Filter: each subscriber sees only the event types it asked for and
//     is allowed to see.
//  5. Send with back-pressure: each subscriber has a bounded queue. A slow
//     subscriber is dropped and marked lagged instead of slowing everyone.
package events

import (
	"encoding/json"
	"sync"
	"time"
)

// Ref names a resource an event is about, such as {"bridge", "abc123"}.
type Ref struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// Envelope is the shape every event has on the wire to browsers.
type Envelope struct {
	Seq  uint64          `json:"seq"`
	Type string          `json:"type"`
	Time time.Time       `json:"time"`
	Refs []Ref           `json:"refs,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// Filter decides which envelopes a subscriber receives. A zero Filter
// receives everything.
type Filter struct {
	// Types limits delivery to these event types. Empty means all types.
	Types map[string]bool
	// Allow is an extra check, used for role-based visibility.
	Allow func(Envelope) bool
}

func (f Filter) match(e Envelope) bool {
	if len(f.Types) > 0 && !f.Types[e.Type] {
		return false
	}
	return f.Allow == nil || f.Allow(e)
}

// Hub numbers, buffers and fans out events.
type Hub struct {
	mu        sync.Mutex
	seq       uint64
	ring      []Envelope
	next      int
	full      bool
	queueSize int
	subs      map[*Subscription]struct{}
	now       func() time.Time
}

// NewHub keeps the last bufferSize events and gives each subscriber a queue
// of queueSize events.
func NewHub(bufferSize, queueSize int) *Hub {
	if bufferSize < 1 {
		bufferSize = 1
	}
	if queueSize < 1 {
		queueSize = 1
	}
	return &Hub{
		ring:      make([]Envelope, bufferSize),
		queueSize: queueSize,
		subs:      make(map[*Subscription]struct{}),
		now:       time.Now,
	}
}

// Publish numbers an event, stores it and delivers it to matching subscribers.
func (h *Hub) Publish(typ string, refs []Ref, data json.RawMessage) Envelope {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.seq++
	e := Envelope{Seq: h.seq, Type: typ, Time: h.now().UTC(), Refs: refs, Data: data}
	h.ring[h.next] = e
	h.next = (h.next + 1) % len(h.ring)
	if h.next == 0 {
		h.full = true
	}

	for s := range h.subs {
		if !s.filter.match(e) {
			continue
		}
		select {
		case s.ch <- e:
		default:
			// Queue full: drop this subscriber rather than block the hub.
			s.lagged = true
			delete(h.subs, s)
			close(s.ch)
		}
	}
	return e
}

// Since returns buffered events with a sequence number above seq, oldest
// first. ok is false when seq is older than the buffer holds, which means
// the caller missed events and should reload state instead.
func (h *Hub) Since(seq uint64) (out []Envelope, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	n := h.next
	start := 0
	if h.full {
		n = len(h.ring)
		start = h.next
	}
	oldest := uint64(0)
	if n > 0 {
		oldest = h.ring[start].Seq
	}
	ok = n == 0 || seq+1 >= oldest || !h.full
	for i := 0; i < n; i++ {
		e := h.ring[(start+i)%len(h.ring)]
		if e.Seq > seq {
			out = append(out, e)
		}
	}
	return out, ok
}

// Last returns the most recent sequence number.
func (h *Hub) Last() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.seq
}

// Subscribe starts a new filtered subscription. Call Cancel when done.
func (h *Hub) Subscribe(f Filter) *Subscription {
	s := &Subscription{hub: h, filter: f, ch: make(chan Envelope, h.queueSize)}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s
}

// Subscribers returns how many subscriptions are live.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Subscription is one consumer's view of the hub.
type Subscription struct {
	hub    *Hub
	filter Filter
	ch     chan Envelope
	lagged bool
}

// C delivers events. It is closed when the subscription is cancelled or
// when the subscriber fell behind (see Lagged).
func (s *Subscription) C() <-chan Envelope { return s.ch }

// Lagged reports whether the hub dropped this subscriber for falling behind.
// Read it after C is closed.
func (s *Subscription) Lagged() bool {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	return s.lagged
}

// Cancel stops the subscription. It is safe to call more than once.
func (s *Subscription) Cancel() {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if _, ok := s.hub.subs[s]; ok {
		delete(s.hub.subs, s)
		close(s.ch)
	}
}
