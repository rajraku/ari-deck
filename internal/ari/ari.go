// Package ari owns AriDeck's single connection to Asterisk's REST Interface.
// It wraps CyCoreSystems/ari, reconnects with growing delays, and forwards
// every ARI event into the event hub. Nothing outside this package imports
// the ARI library directly, so swapping or patching it touches one place.
package ari

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	lib "github.com/CyCoreSystems/ari/v6"
	"github.com/CyCoreSystems/ari/v6/client/native"

	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
)

// Status is a snapshot of the ARI link, safe to show in the UI.
type Status struct {
	// Configured is false until an Asterisk server has been set.
	Configured      bool      `json:"configured"`
	Connected       bool      `json:"connected"`
	App             string    `json:"app"`
	AsteriskVersion string    `json:"asterisk_version,omitempty"`
	Since           time.Time `json:"since,omitzero"`
	LastError       string    `json:"last_error,omitempty"`
}

// ErrNotConfigured means no Asterisk server has been set yet.
var ErrNotConfigured = errors.New("no Asterisk server set")

// Manager keeps the ARI connection alive and publishes its events.
type Manager struct {
	cfg config.ARI
	hub *events.Hub
	log *slog.Logger

	mu     sync.RWMutex
	client lib.Client
	status Status

	// recorder receives traced ARI HTTP calls; nil records nothing.
	recorder Recorder

	// dial is swapped in tests.
	dial func(ctx context.Context, opts *native.Options) (lib.Client, error)
}

// NewManager prepares a manager. Call Run to connect.
func NewManager(cfg config.ARI, hub *events.Hub, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{
		cfg:    cfg,
		hub:    hub,
		log:    log.With("component", "ari"),
		status: Status{App: cfg.App, Configured: cfg.Configured()},
		dial:   native.ConnectWithContext,
	}
}

// SetRecorder sends every ARI HTTP call to r, for the call trace view.
// Call it before Run.
func (m *Manager) SetRecorder(r Recorder) { m.recorder = r }

// Status returns the current link status.
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.status
}

// Client returns the live ARI client, or nil while disconnected.
func (m *Manager) Client() lib.Client {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.client
}

// Connect makes one connection attempt and reads the Asterisk version.
// It is used by "arideck doctor" and by Run. The client stays connected
// until ctx is cancelled or Close is called.
func (m *Manager) Connect(ctx context.Context) (lib.Client, string, error) {
	if !m.cfg.Configured() {
		return nil, "", ErrNotConfigured
	}
	wsURL, err := eventsURL(m.cfg.URL)
	if err != nil {
		return nil, "", err
	}
	httpClient := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &TracingTransport{Recorder: m.recorder},
	}
	// The library retries its WebSocket dial forever and only returns once
	// connected, so a wrong address or password would hang here. Check
	// with one REST call first to fail fast with a clear message.
	if err := m.probe(ctx, httpClient); err != nil {
		return nil, "", err
	}
	cl, err := m.dial(ctx, &native.Options{
		Application:  m.cfg.App,
		URL:          m.cfg.URL,
		WebsocketURL: wsURL,
		Username:     m.cfg.User,
		Password:     m.cfg.Password,
		SubscribeAll: m.cfg.SubscribeAll,
		HTTPClient:   httpClient,
	})
	if err != nil {
		return nil, "", err
	}
	info, err := cl.Asterisk().Info(nil)
	if err != nil {
		cl.Close()
		return nil, "", err
	}
	return cl, info.SystemInfo.Version, nil
}

// probe makes one authenticated GET /asterisk/info.
func (m *Manager) probe(ctx context.Context, hc *http.Client) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(m.cfg.URL, "/")+"/asterisk/info", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(m.cfg.User, m.cfg.Password)
	res, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach ARI at %s: %w", m.cfg.URL, err)
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("ARI refused user %q: check the ARI user and password (ari.conf)", m.cfg.User)
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("ARI at %s answered %s", m.cfg.URL, res.Status)
	}
	return nil
}

// eventsURL turns the ARI base URL into its WebSocket events URL:
// http://pbx:8088/ari becomes ws://pbx:8088/ari/events. The library
// would otherwise default to ws://localhost:8088/ari/events.
func eventsURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("ari.url: %w", err)
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("ari.url %q must start with http:// or https://", base)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/events"
	u.RawQuery, u.Fragment = "", ""
	return u.String(), nil
}

// Run connects, forwards events and reconnects until ctx is cancelled.
// Delays grow from 1s to 30s between failed attempts.
//
// With no server set, Run waits idle until ctx is cancelled.
// TODO(v0.1): the Settings screen hands Run a new server without a restart.
func (m *Manager) Run(ctx context.Context) error {
	if !m.cfg.Configured() {
		m.log.Info("no Asterisk server set; AriDeck runs unconnected until an admin sets one")
		<-ctx.Done()
		return ctx.Err()
	}
	delay := time.Second
	for {
		cl, version, err := m.Connect(ctx)
		if err != nil {
			m.setStatus(func(s *Status) { s.Connected = false; s.LastError = err.Error() })
			m.log.Warn("ARI connect failed", "err", err.Error(), "retry_in", delay)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			delay = min(delay*2, 30*time.Second)
			continue
		}

		delay = time.Second
		m.mu.Lock()
		m.client = cl
		m.status = Status{Configured: true, Connected: true, App: m.cfg.App, AsteriskVersion: version, Since: time.Now().UTC()}
		m.mu.Unlock()
		m.log.Info("ARI connected", "asterisk", version)
		m.publishLink("connected")

		err = m.pump(ctx, cl)

		cl.Close()
		m.mu.Lock()
		m.client = nil
		m.status.Connected = false
		if err != nil && !errors.Is(err, context.Canceled) {
			m.status.LastError = err.Error()
		}
		m.mu.Unlock()
		m.publishLink("disconnected")

		if ctx.Err() != nil {
			return ctx.Err()
		}
		m.log.Warn("ARI link lost, reconnecting", "err", errString(err))
	}
}

// pump forwards events until the link drops or ctx ends.
func (m *Manager) pump(ctx context.Context, cl lib.Client) error {
	sub := cl.Bus().Subscribe(nil, lib.Events.All)
	defer sub.Cancel()

	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			if !cl.Connected() {
				return errors.New("websocket closed")
			}
		case e, ok := <-sub.Events():
			if !ok {
				return errors.New("event subscription closed")
			}
			data, err := json.Marshal(e)
			if err != nil {
				m.log.Warn("cannot encode ARI event", "type", e.GetType(), "err", err)
				continue
			}
			m.hub.Publish(e.GetType(), refs(e), data)
		}
	}
}

// publishLink tells browsers the ARI link changed, so they can resync.
func (m *Manager) publishLink(state string) {
	data, _ := json.Marshal(m.Status())
	m.hub.Publish("arideck.ari."+state, nil, data)
}

func (m *Manager) setStatus(f func(*Status)) {
	m.mu.Lock()
	f(&m.status)
	m.mu.Unlock()
}

// refs lists the resources an event is about, for per-resource filters.
func refs(e lib.Event) []events.Ref {
	var out []events.Ref
	for _, k := range e.Keys() {
		out = append(out, events.Ref{Kind: k.Kind, ID: k.ID})
	}
	return out
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
