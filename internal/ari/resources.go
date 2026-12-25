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

	lib "github.com/CyCoreSystems/ari/v6"
	"github.com/CyCoreSystems/ari/v6/client/native"

	"github.com/rajraku/ari-deck/internal/trace"
)

// This file has the ARI calls the web UI needs. Actions go through the
// library. Lists call ARI's REST API directly: the library returns only names
// from its list calls, so showing every phone's state would take one request
// per phone. Both kinds show up in the
// event feed.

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
	err = m.get(ctx, "/endpoints", &out)
	return out, err
}

// customDir is the usual folder for added sounds. Directly under sounds/,
// Asterisk takes it for a language and leaves it out of the sound's ID.
const customDir = "custom"

// Sounds lists every sound Asterisk has indexed, by the ID that plays it.
func (m *Manager) Sounds(ctx context.Context) ([]Sound, error) {
	var list []struct {
		Sound
		Formats []struct {
			Language string `json:"language"`
		} `json:"formats"`
	}
	if err := m.get(ctx, "/sounds", &list); err != nil {
		return nil, err
	}
	out := make([]Sound, 0, len(list))
	seen := make(map[string]bool, len(list))
	add := func(s Sound) {
		if !seen[s.ID] {
			seen[s.ID] = true
			out = append(out, s)
		}
	}
	for _, s := range list {
		custom := 0
		for _, f := range s.Formats {
			if f.Language == customDir {
				custom++
			}
		}
		// The same name may exist both in a language folder and in custom/.
		if custom == 0 || custom < len(s.Formats) {
			add(s.Sound)
		}
		if custom > 0 {
			add(Sound{ID: customDir + "/" + s.ID})
		}
	}
	return out, nil
}

// Bridges lists every bridge, including ones AriDeck didn't create.
func (m *Manager) Bridges(ctx context.Context) (out []Bridge, err error) {
	err = m.get(ctx, "/bridges", &out)
	return out, err
}

// Channels lists every live channel.
func (m *Manager) Channels(ctx context.Context) (out []Channel, err error) {
	err = m.get(ctx, "/channels", &out)
	return out, err
}

// CreateBridge creates a mixing bridge. If id exists already, ARI keeps it.
func (m *Manager) CreateBridge(ctx context.Context, id, name string) error {
	return m.lib(ctx, fmt.Sprintf("Bridge().Create(bridge:%s, %q, %q)", id, "mixing", name), func(cl lib.Client) error {
		_, err := cl.Bridge().Create(key(lib.BridgeKey, id), "mixing", name)
		return err
	})
}

// DeleteBridge removes a bridge. Its channels are not hung up.
func (m *Manager) DeleteBridge(ctx context.Context, id string) error {
	return m.lib(ctx, fmt.Sprintf("Bridge().Delete(bridge:%s)", id), func(cl lib.Client) error {
		return cl.Bridge().Delete(key(lib.BridgeKey, id))
	})
}

// AddChannel puts a channel into a bridge.
func (m *Manager) AddChannel(ctx context.Context, bridgeID, channelID string) error {
	return m.lib(ctx, fmt.Sprintf("Bridge().AddChannel(bridge:%s, %q)", bridgeID, channelID), func(cl lib.Client) error {
		return cl.Bridge().AddChannel(key(lib.BridgeKey, bridgeID), channelID)
	})
}

// Answer answers a channel.
func (m *Manager) Answer(ctx context.Context, channelID string) error {
	return m.lib(ctx, fmt.Sprintf("Channel().Answer(channel:%s)", channelID), func(cl lib.Client) error {
		return cl.Channel().Answer(key(lib.ChannelKey, channelID))
	})
}

// CallIntoApp rings an endpoint, such as PJSIP/2001. If it answers, the call
// enters AriDeck's Stasis app with args. channelID names the new channel;
// ARI refuses one that is in use.
func (m *Manager) CallIntoApp(ctx context.Context, endpoint, channelID, args, callerID string, ringFor time.Duration) error {
	req := lib.OriginateRequest{
		Endpoint:  endpoint,
		ChannelID: channelID,
		App:       m.Status().App,
		AppArgs:   args,
		CallerID:  callerID,
		Timeout:   int(ringFor.Seconds()),
	}
	call := fmt.Sprintf("Channel().Originate(nil, {Endpoint: %q, ChannelID: %q, App: %q, AppArgs: %q, CallerID: %q, Timeout: %d})",
		req.Endpoint, req.ChannelID, req.App, req.AppArgs, req.CallerID, req.Timeout)
	return m.lib(ctx, call, func(cl lib.Client) error {
		_, err := cl.Channel().Originate(nil, req)
		return err
	})
}

// Hangup ends a channel.
func (m *Manager) Hangup(ctx context.Context, channelID string) error {
	return m.lib(ctx, fmt.Sprintf("Channel().Hangup(channel:%s, %q)", channelID, "normal"), func(cl lib.Client) error {
		return cl.Channel().Hangup(key(lib.ChannelKey, channelID), "normal")
	})
}

// PlayOnBridge plays sounds, one after another, to everyone in a bridge.
// Stopping the playback stops the whole list.
func (m *Manager) PlayOnBridge(ctx context.Context, bridgeID, playbackID string, sounds []string) error {
	media := make([]string, len(sounds))
	shown := ""
	for i, s := range sounds {
		media[i] = "sound:" + s
		shown += fmt.Sprintf(", %q", media[i])
	}
	return m.lib(ctx, fmt.Sprintf("Bridge().Play(bridge:%s, %q%s)", bridgeID, playbackID, shown), func(cl lib.Client) error {
		_, err := cl.Bridge().Play(key(lib.BridgeKey, bridgeID), url.PathEscape(playbackID), media...)
		return err
	})
}

// Playback returns a playback. It stops existing once the sound ends.
func (m *Manager) Playback(ctx context.Context, id string) (out Playback, err error) {
	err = m.lib(ctx, fmt.Sprintf("Playback().Data(playback:%s)", id), func(cl lib.Client) error {
		d, err := cl.Playback().Data(key(lib.PlaybackKey, id))
		if err == nil {
			out = Playback{ID: d.ID, MediaURI: d.MediaURI, State: d.State}
		}
		return err
	})
	return out, err
}

// StopPlayback stops a playback.
func (m *Manager) StopPlayback(ctx context.Context, id string) error {
	return m.lib(ctx, fmt.Sprintf("Playback().Stop(playback:%s)", id), func(cl lib.Client) error {
		return cl.Playback().Stop(key(lib.PlaybackKey, id))
	})
}

// key names a resource for the library, which puts IDs into URLs unescaped.
func key(kind, id string) *lib.Key { return lib.NewKey(kind, url.PathEscape(id)) }

const callTimeout = 10 * time.Second

// lib makes one library call on the current server. The event feed shows it
// as call.
//
// The library takes no context, so each call gets a client of its own whose
// requests carry ctx. That client only builds requests; connections are
// shared, and the one event WebSocket stays with the manager's client.
func (m *Manager) lib(ctx context.Context, call string, f func(lib.Client) error) (err error) {
	m.mu.RLock()
	cfg, connected := m.cfg, m.status.Connected
	m.mu.RUnlock()
	if !connected {
		return ErrNotConnected
	}
	done := trace.Start(ctx, trace.Library, call)
	defer func() { done(0, err) }()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	t := &callTransport{ctx: ctx}
	err = f(native.New(&native.Options{
		Application: cfg.App,
		URL:         strings.TrimRight(cfg.URL, "/"),
		Username:    cfg.User,
		Password:    cfg.Password,
		HTTPClient:  &http.Client{Transport: t},
	}))
	if err != nil && t.refused != nil {
		return t.refused // says more than the library's error
	}
	return err
}

// callTransport sends a library call's requests under ctx and keeps ARI's
// explanation when it refuses one.
type callTransport struct {
	ctx     context.Context
	refused *RESTError
}

func (t *callTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := (&TracingTransport{}).RoundTrip(req.Clone(t.ctx))
	if err != nil || res.StatusCode < 300 {
		return res, err
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	res.Body = io.NopCloser(bytes.NewReader(raw))
	t.refused = restError(res.StatusCode, raw)
	return res, nil
}

// restError reads ARI's error answer.
func restError(status int, body []byte) *RESTError {
	var e struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &e)
	if e.Message == "" {
		e.Message = http.StatusText(status)
	}
	return &RESTError{Status: status, Message: e.Message}
}

// get makes one direct GET on the current server and decodes the answer
// into out.
func (m *Manager) get(ctx context.Context, path string, out any) error {
	m.mu.RLock()
	cfg, connected := m.cfg, m.status.Connected
	m.mu.RUnlock()
	if !connected {
		return ErrNotConnected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(cfg.URL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(cfg.User, cfg.Password)
	res, err := m.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		return restError(res.StatusCode, raw)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("read ARI answer: %w", err)
	}
	return nil
}
