package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/secret"
)

// passwordLabel ties the encrypted value to its purpose.
const passwordLabel = "ari.password"

// ErrFromConfig means the server comes from the config file or environment,
// which take priority, so it can't be changed in the UI.
var ErrFromConfig = errors.New("the Asterisk server is set in the config file or environment; change it there and restart AriDeck")

// InputError is a problem with what the user entered.
type InputError struct{ msg string }

func (e InputError) Error() string { return e.msg }

// ConnectError means the entered server didn't accept the connection.
type ConnectError struct{ err error }

func (e ConnectError) Error() string { return e.err.Error() }
func (e ConnectError) Unwrap() error { return e.err }

// ARILink is the ARI connection. *ari.Manager satisfies it.
type ARILink interface {
	Check(ctx context.Context, cfg config.ARI) error
	SetServer(cfg config.ARI)
}

// ARIServer is the Asterisk server as shown in the UI. It says whether a
// password is saved, never what it is.
type ARIServer struct {
	URL         string `json:"url"`
	User        string `json:"user"`
	PasswordSet bool   `json:"password_set"`
	// FromConfig is true when the config file or environment sets the server.
	FromConfig bool `json:"from_config"`
}

// ARIServerInput is a server to save. An empty Password keeps the saved
// one, but only while URL and User stay the same.
type ARIServerInput struct {
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// ARISettings reads, saves and applies the Asterisk server. The server is
// kept in a small file until the database arrives with sign-in.
type ARISettings struct {
	path       string
	key        secret.Key
	link       ARILink
	fromConfig bool

	saving sync.Mutex // one Save at a time; held while checking the server
	mu     sync.RWMutex
	cfg    config.ARI
}

// savedFile is the settings file's JSON.
type savedFile struct {
	ARI struct {
		URL               string `json:"url"`
		User              string `json:"user"`
		PasswordEncrypted string `json:"password_encrypted"`
	} `json:"ari"`
}

// NewARISettings prepares the settings kept at path. cfg is the ARI section
// of the loaded config; if it names a server, that one is used.
func NewARISettings(cfg config.ARI, path string, key secret.Key, link ARILink) *ARISettings {
	return &ARISettings{path: path, key: key, link: link, fromConfig: cfg.Configured(), cfg: cfg}
}

// Load reads the saved server, if any, and hands it to the ARI link.
func (s *ARISettings) Load() error {
	if s.fromConfig {
		return nil
	}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read saved settings: %w", err)
	}
	var f savedFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("read saved settings %s: %w", s.path, err)
	}
	if f.ARI.URL == "" {
		return nil
	}
	password, err := s.key.Open(f.ARI.PasswordEncrypted, passwordLabel)

	s.mu.Lock()
	s.cfg.URL, s.cfg.User, s.cfg.Password = f.ARI.URL, f.ARI.User, password
	cfg := s.cfg
	s.mu.Unlock()
	if err != nil {
		// The UI still shows the address, so only the password is re-entered.
		return fmt.Errorf("saved ARI password: %w; enter it again on the Settings screen", err)
	}
	s.link.SetServer(cfg)
	return nil
}

// Get returns the current server.
func (s *ARISettings) Get() ARIServer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	shown := s.cfg.URL
	if u, err := url.Parse(shown); err == nil {
		shown = u.Redacted() // a config file URL could hold a password
	}
	return ARIServer{URL: shown, User: s.cfg.User, PasswordSet: s.cfg.Password != "", FromConfig: s.fromConfig}
}

// Save checks that the server accepts the connection, then saves it and
// switches AriDeck to it. If the check fails, nothing changes.
func (s *ARISettings) Save(ctx context.Context, in ARIServerInput) (ARIServer, error) {
	if s.fromConfig {
		return ARIServer{}, ErrFromConfig
	}
	s.saving.Lock()
	defer s.saving.Unlock()

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	addr, err := cleanURL(in.URL)
	if err != nil {
		return ARIServer{}, err
	}
	user := strings.TrimSpace(in.User)
	if user == "" || strings.Contains(user, ":") {
		return ARIServer{}, InputError{"Enter the ARI user name (it can't contain a colon)."}
	}
	if in.Password == "" {
		// Never send the saved password to a different server or user.
		if cfg.Password == "" || addr != cfg.URL || user != cfg.User {
			return ARIServer{}, InputError{"Enter the ARI password. It is needed again when the URL or user name changes."}
		}
		in.Password = cfg.Password
	}
	cfg.URL, cfg.User, cfg.Password = addr, user, in.Password

	if err := s.link.Check(ctx, cfg); err != nil {
		return ARIServer{}, ConnectError{err}
	}
	if err := s.write(cfg); err != nil {
		return ARIServer{}, fmt.Errorf("save settings: %w", err)
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	s.link.SetServer(cfg)
	return s.Get(), nil
}

func (s *ARISettings) write(cfg config.ARI) error {
	sealed, err := s.key.Seal(cfg.Password, passwordLabel)
	if err != nil {
		return err
	}
	var f savedFile
	f.ARI.URL, f.ARI.User, f.ARI.PasswordEncrypted = cfg.URL, cfg.User, sealed
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Write a new file (mode 0600) and swap it in, so a crash can't leave
	// half a file behind.
	tmp, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // does nothing after the rename
	_, err = tmp.Write(append(raw, '\n'))
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

func cleanURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", InputError{"Enter the ARI URL as http:// or https://, for example http://127.0.0.1:8088/ari."}
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", InputError{"Enter the ARI URL without a user name, password, ? or #."}
	}
	return raw, nil
}
