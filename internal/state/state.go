// Package state keeps an in-memory picture of what is live in Asterisk:
// bridges, channels and endpoints. The event hub feeds it every ARI event,
// so list pages stay current without asking Asterisk again. On reconnect
// the ari package reloads everything and calls Reset.
//
// v0.1 work: fill Apply with BridgeCreated/Destroyed, ChannelEnteredBridge,
// ChannelLeftBridge, EndpointStateChange and friends.
package state

import (
	"sync"

	"github.com/rajraku/ari-deck/internal/events"
)

// Cache is the live model. All methods are safe for concurrent use.
type Cache struct {
	mu      sync.RWMutex
	lastSeq uint64
}

// New returns an empty cache.
func New() *Cache { return &Cache{} }

// Apply updates the model from one event.
func (c *Cache) Apply(e events.Envelope) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastSeq = e.Seq
	// TODO(v0.1): update bridges, channels and endpoints by e.Type.
}

// Reset clears the model before a full reload from ARI.
func (c *Cache) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastSeq = 0
}

// LastSeq is the sequence number of the last applied event.
func (c *Cache) LastSeq() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastSeq
}
