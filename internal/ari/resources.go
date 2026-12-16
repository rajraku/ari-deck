package ari

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// This file calls ARI's REST API directly for the lists and actions the web
// UI needs. The library returns only names from its list calls, so showing
// every phone's state would take one request per phone.

// ErrNotConnected means there is no live ARI connection to send a call to.
var ErrNotConnected = errors.New("not connected to Asterisk")

// RESTError is an answer from ARI other than success.
type RESTError struct {
	Status  int
	Message string
}

func (e *RESTError) Error() string {
	return fmt.Sprintf("ARI answered %d: %s", e.Status, e.Message)
}

// IsNotFound reports whether ARI said the resource doesn't exist.
func IsNotFound(err error) bool {
	var re *RESTError
	return errors.As(err, &re) && re.Status == http.StatusNotFound
}

// Endpoint is a phone or trunk known to Asterisk.
type Endpoint struct {
	Technology string   `json:"technology"`
	Resource   string   `json:"resource"`
	State      string   `json:"state"` // online, offline or unknown
	ChannelIDs []string `json:"channel_ids"`
}

// Sound is a sound file Asterisk can play.
type Sound struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Bridge mixes the audio of its channels.
type Bridge struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	ChannelIDs []string `json:"channels"`
}

// Channel is one call leg.
type Channel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Caller struct {
		Name   string `json:"name"`
		Number string `json:"number"`
	} `json:"caller"`
}

// Playback is a sound being played.
type Playback struct {
	ID       string `json:"id"`
	MediaURI string `json:"media_uri"`
	State    string `json:"state"`
}

// Endpoints lists every endpoint with its state.
func (m *Manager) Endpoints(ctx context.Context) (out []Endpoint, err error) {
	err = m.call(ctx, http.MethodGet, "/endpoints", nil, &out)
	return out, err
}

// Sounds lists every sound Asterisk has indexed.
func (m *Manager) Sounds(ctx context.Context) (out []Sound, err error) {
	err = m.call(ctx, http.MethodGet, "/sounds", nil, &out)
	return out, err
}

// Bridges lists every bridge, including ones AriDeck didn't create.
func (m *Manager) Bridges(ctx context.Context) (out []Bridge, err error) {
	err = m.call(ctx, http.MethodGet, "/bridges", nil, &out)
	return out, err
}

// Channels lists every live channel.
func (m *Manager) Channels(ctx context.Context) (out []Channel, err error) {
	err = m.call(ctx, http.MethodGet, "/channels", nil, &out)
	return out, err
}

// CreateBridge creates a mixing bridge. If id exists already, ARI keeps it.
func (m *Manager) CreateBridge(ctx context.Context, id, name string) error {
	body := map[string]string{"type": "mixing", "name": name}
	return m.call(ctx, http.MethodPost, "/bridges/"+url.PathEscape(id), body, nil)
}

// DeleteBridge removes a bridge. Its channels are not hung up.
func (m *Manager) DeleteBridge(ctx context.Context, id string) error {
	return m.call(ctx, http.MethodDelete, "/bridges/"+url.PathEscape(id), nil, nil)
}

// AddChannel puts a channel into a bridge.
func (m *Manager) AddChannel(ctx context.Context, bridgeID, channelID string) error {
	body := map[string]string{"channel": channelID}
	return m.call(ctx, http.MethodPost, "/bridges/"+url.PathEscape(bridgeID)+"/addChannel", body, nil)
}

// Answer answers a channel.
func (m *Manager) Answer(ctx context.Context, channelID string) error {
	return m.call(ctx, http.MethodPost, "/channels/"+url.PathEscape(channelID)+"/answer", nil, nil)
}

// CallIntoApp rings an endpoint, such as PJSIP/2001. If it answers, the call
// enters AriDeck's Stasis app with args. channelID names the new channel;
// ARI refuses one that is in use.
func (m *Manager) CallIntoApp(ctx context.Context, endpoint, channelID, args, callerID string, ringFor time.Duration) error {
	body := map[string]any{
		"endpoint":  endpoint,
		"channelId": channelID,
		"app":       m.Status().App,
		"appArgs":   args,
		"callerId":  callerID,
		"timeout":   int(ringFor.Seconds()),
	}
	return m.call(ctx, http.MethodPost, "/channels", body, nil)
}

// Hangup ends a channel.
func (m *Manager) Hangup(ctx context.Context, channelID string) error {
	return m.call(ctx, http.MethodDelete, "/channels/"+url.PathEscape(channelID), nil, nil)
}

// PlayOnBridge plays a sound to everyone in a bridge.
func (m *Manager) PlayOnBridge(ctx context.Context, bridgeID, playbackID, sound string) error {
	body := map[string]any{"media": []string{"sound:" + sound}}
	return m.call(ctx, http.MethodPost, "/bridges/"+url.PathEscape(bridgeID)+"/play/"+url.PathEscape(playbackID), body, nil)
}

// Playback returns a playback. It stops existing once the sound ends.
func (m *Manager) Playback(ctx context.Context, id string) (out Playback, err error) {
	err = m.call(ctx, http.MethodGet, "/playbacks/"+url.PathEscape(id), nil, &out)
	return out, err
}

// StopPlayback stops a playback.
func (m *Manager) StopPlayback(ctx context.Context, id string) error {
	return m.call(ctx, http.MethodDelete, "/playbacks/"+url.PathEscape(id), nil, nil)
}

// call makes one ARI request on the current server and decodes the answer
// into out, unless out is nil.
func (m *Manager) call(ctx context.Context, method, path string, body, out any) error {
	m.mu.RLock()
	cfg, connected := m.cfg, m.status.Connected
	m.mu.RUnlock()
	if !connected {
		return ErrNotConnected
	}
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(cfg.URL, "/")+path, r)
	if err != nil {
		return err
	}
	req.SetBasicAuth(cfg.User, cfg.Password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := m.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e)
		if e.Message == "" {
			e.Message = http.StatusText(res.StatusCode)
		}
		return &RESTError{Status: res.StatusCode, Message: e.Message}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("read ARI answer: %w", err)
	}
	return nil
}
