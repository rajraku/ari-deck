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
	"regexp"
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
	hub *events.Hub
	log *slog.Logger

	mu     sync.RWMutex
	cfg    config.ARI
	cancel context.CancelFunc // ends the current server's session; nil before Run
	client lib.Client
	status Status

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
	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()
	return m.connect(ctx, cfg)
}

func (m *Manager) connect(ctx context.Context, cfg config.ARI) (lib.Client, string, error) {
	if !cfg.Configured() {
		return nil, "", ErrNotConfigured
	}
	wsURL, err := eventsURL(cfg.URL)
	if err != nil {
		return nil, "", err
	}
	httpClient := m.httpClient()
	// The library retries its WebSocket dial forever and only returns once
	// connected, so a wrong address or password would hang here. Check
	// with one REST call first to fail fast with a clear message.
	if err := probe(ctx, httpClient, cfg); err != nil {
		return nil, "", err
	}
	cl, err := m.dial(ctx, &native.Options{
		Application:  cfg.App,
		URL:          cfg.URL,
		WebsocketURL: wsURL,
		Username:     cfg.User,
		Password:     cfg.Password,
		SubscribeAll: cfg.SubscribeAll,
		HTTPClient:   httpClient,
	})
	if err != nil {
		return nil, "", err
	}
	// When ctx ends mid-dial, the library returns without an error.
	if err := ctx.Err(); err != nil {
		cl.Close()
		return nil, "", err
	}
	info, err := cl.Asterisk().Info(nil)
	if err != nil {
		cl.Close()
		return nil, "", err
	}
	return cl, info.SystemInfo.Version, nil
}

func (m *Manager) httpClient() *http.Client {
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: &TracingTransport{},
	}
}

// Check tries cfg's address and password with one REST call, without
// touching the current connection.
func (m *Manager) Check(ctx context.Context, cfg config.ARI) error {
	if !cfg.Configured() {
		return ErrNotConfigured
	}
	return probe(ctx, m.httpClient(), cfg)
}

// safeEndpoint matches the only URLs AriDeck sends ARI requests to: http or
// https, a host, and a path, with no whitespace, query or fragment.
var safeEndpoint = regexp.MustCompile(`^https?://[^\s/?#]+(/[^\s?#]*)?$`)

// infoURL turns the ARI base URL into its /asterisk/info URL, refusing
// anything that is not a plain http(s) address. The base URL can come from
// the Settings screen, so it is checked here, right before the request.
func infoURL(base string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return "", fmt.Errorf("ari.url: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("ari.url %q must be an http(s) URL such as http://127.0.0.1:8088/ari", base)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/asterisk/info"
	u.RawPath, u.RawQuery, u.Fragment = "", "", ""
	target := u.String()
	if !safeEndpoint.MatchString(target) {
		return "", fmt.Errorf("ari.url %q is not a plain http(s) address", base)
	}
	return target, nil
}

// probe makes one authenticated GET /asterisk/info.
func probe(ctx context.Context, hc *http.Client, cfg config.ARI) error {
	target, err := infoURL(cfg.URL)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(cfg.User, cfg.Password)
	res, err := hc.Do(req)
	if err != nil {
		// url.Error repeats the URL; keep only the cause.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("cannot reach ARI at %s: %w", cfg.URL, err)
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("ARI refused user %q: check the ARI user and password (ari.conf)", cfg.User)
	case res.StatusCode == http.StatusNotFound:
		return fmt.Errorf("no ARI at %s (404 Not Found): the address usually ends in /ari", cfg.URL)
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("ARI at %s answered %s", cfg.URL, res.Status)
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

// SetServer switches to another Asterisk server. A running manager drops
// its current connection and connects to the new one right away.
func (m *Manager) SetServer(cfg config.ARI) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg
	m.status = Status{App: cfg.App, Configured: cfg.Configured()}
	if m.cancel != nil {
		m.cancel()
	}
}

// Run keeps AriDeck connected to the current server until ctx is
// cancelled, starting over whenever SetServer changes it.
func (m *Manager) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		session, cancel := context.WithCancel(ctx)
		m.mu.Lock()
		cfg := m.cfg
		m.cancel = cancel
		m.mu.Unlock()
		m.runServer(session, cfg)
		cancel()
	}
	return ctx.Err()
}

// runServer connects to one server, forwards events and reconnects until
// ctx ends. Delays grow from 1s to 30s between failed attempts. With no
// server set, it waits idle.
func (m *Manager) runServer(ctx context.Context, cfg config.ARI) {
	if !cfg.Configured() {
		m.log.Info("no Asterisk server set; AriDeck runs unconnected until one is set")
		<-ctx.Done()
		return
	}
	delay := time.Second
	for {
		cl, version, err := m.connect(ctx, cfg)
		if err != nil {
			if !m.update(ctx, func() { m.status.Connected = false; m.status.LastError = err.Error() }) {
				return
			}
			m.log.Warn("ARI connect failed", "err", err.Error(), "retry_in", delay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			delay = min(delay*2, 30*time.Second)
			continue
		}

		delay = time.Second
		if !m.update(ctx, func() {
			m.client = cl
			m.status = Status{Configured: true, Connected: true, App: cfg.App, AsteriskVersion: version, Since: time.Now().UTC()}
		}) {
			cl.Close()
			return
		}
		m.log.Info("ARI connected", "asterisk", version)
		m.publishLink("connected")

		err = m.pump(ctx, cl)

		cl.Close()
		m.mu.Lock()
		m.client = nil
		m.status.Connected = false
		if ctx.Err() == nil {
			m.status.LastError = errString(err)
		}
		m.mu.Unlock()
		m.publishLink("disconnected")

		if ctx.Err() != nil {
			return
		}
		m.log.Warn("ARI link lost, reconnecting", "err", errString(err))
	}
}

// update runs f under the lock unless ctx has ended, so a server that was
// just replaced can't overwrite the new one's status. It reports whether
// f ran.
func (m *Manager) update(ctx context.Context, f func()) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	f()
	return true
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
