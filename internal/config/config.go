// Package config loads AriDeck's settings from a YAML file, then applies
// ARIDECK_* environment variables on top. Secrets (passwords and the secret
// key) are read from the environment or from a file path, never from the
// YAML, so the YAML file can be committed safely.
//
// Only one setting is needed to start: the first admin's password. Every
// other value has a default, and the Asterisk connection may be left empty:
// AriDeck then runs unconnected until an admin sets the server.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the full AriDeck configuration.
type Config struct {
	Listen string `yaml:"listen"`
	// DataDir holds the database and the generated secret key.
	DataDir string `yaml:"data_dir"`
	// SecretKey encrypts passwords AriDeck saves, such as the ARI password
	// entered on the Settings screen. Never read from YAML: use
	// ARIDECK_SECRET_KEY or SecretKeyFile. If neither is set, AriDeck
	// generates one in DataDir on first start (see internal/secret).
	SecretKey     string `yaml:"-"`
	SecretKeyFile string `yaml:"secret_key_file"`
	TLS           TLS    `yaml:"tls"`
	ARI           ARI    `yaml:"ari"`
	Admin         Admin  `yaml:"admin"`
	Users         Users  `yaml:"users"`
	AMI           AMI    `yaml:"ami"`
	Events        Events `yaml:"events"`
	Store         Store  `yaml:"store"`
	Log           Log    `yaml:"log"`
}

// TLS controls HTTPS. Leave both files empty and set BehindProxy when a
// reverse proxy terminates TLS.
type TLS struct {
	CertFile    string `yaml:"cert_file"`
	KeyFile     string `yaml:"key_file"`
	BehindProxy bool   `yaml:"behind_proxy"`
}

// ARI holds the connection to Asterisk's REST Interface. URL may be empty:
// AriDeck then starts unconnected and an admin sets the server in the UI.
type ARI struct {
	URL          string `yaml:"url"`
	App          string `yaml:"app"`
	SubscribeAll bool   `yaml:"subscribe_all"`
	User         string `yaml:"user"`
	// Password is never read from YAML. Use ARIDECK_ARI_PASSWORD or PasswordFile.
	Password     string `yaml:"-"`
	PasswordFile string `yaml:"password_file"`
	// ReadOnlyUser is an optional second ARI user with read_only=yes, used
	// for lists and events so a bug in a read path cannot change anything.
	ReadOnlyUser         string `yaml:"read_only_user"`
	ReadOnlyPassword     string `yaml:"-"`
	ReadOnlyPasswordFile string `yaml:"read_only_password_file"`
}

// Admin is the bootstrap administrator. AriDeck creates this one user on
// first start; every other user is managed in the web UI. The password
// comes only from ARIDECK_ADMIN_PASSWORD (usually via .env) or a file.
type Admin struct {
	User         string `yaml:"user"`
	Password     string `yaml:"-"`
	PasswordFile string `yaml:"password_file"`
}

// Users controls whether admins may add more accounts in the UI.
// With Enabled false, the bootstrap admin is the only account.
type Users struct {
	Enabled bool `yaml:"enabled"`
}

// AMI is the optional Asterisk Manager Interface link (later phase).
type AMI struct {
	Enabled bool `yaml:"enabled"`
}

// Events sizes the event hub.
type Events struct {
	Buffer      int `yaml:"buffer"`
	HistoryDays int `yaml:"history_days"`
}

// Store is where users, settings, the audit log and event history live.
// An empty Path means arideck.db inside DataDir.
type Store struct {
	Path string `yaml:"path"`
}

// Log controls logging output.
type Log struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// Default returns the built-in defaults. They keep the service on localhost.
func Default() Config {
	return Config{
		Listen:  "127.0.0.1:8080",
		DataDir: "data",
		ARI: ARI{
			App:          "arideck",
			SubscribeAll: true,
			User:         "arideck",
		},
		Admin:  Admin{User: "admin"},
		Users:  Users{Enabled: true},
		Events: Events{Buffer: 10000, HistoryDays: 7},
		Log:    Log{Level: "info", Format: "json"},
	}
}

// Load reads the YAML file at path (if path is not empty), applies the
// environment from getenv, resolves secret files and validates the result.
// Pass os.Getenv for getenv in production; tests pass a map lookup.
func Load(path string, getenv func(string) string) (Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return cfg, fmt.Errorf("read config: %w", err)
		}
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
			return cfg, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	if err := applyEnv(&cfg, getenv); err != nil {
		return cfg, err
	}
	if err := resolveSecrets(&cfg); err != nil {
		return cfg, err
	}
	return cfg, cfg.Validate()
}

func applyEnv(cfg *Config, getenv func(string) string) error {
	str := func(key string, dst *string) {
		if v := getenv(key); v != "" {
			*dst = v
		}
	}
	boolean := func(key string, dst *bool) error {
		if v := getenv(key); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			*dst = b
		}
		return nil
	}
	integer := func(key string, dst *int) error {
		if v := getenv(key); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			*dst = n
		}
		return nil
	}

	str("ARIDECK_LISTEN", &cfg.Listen)
	str("ARIDECK_DATA_DIR", &cfg.DataDir)
	str("ARIDECK_SECRET_KEY", &cfg.SecretKey)
	str("ARIDECK_SECRET_KEY_FILE", &cfg.SecretKeyFile)
	str("ARIDECK_TLS_CERT_FILE", &cfg.TLS.CertFile)
	str("ARIDECK_TLS_KEY_FILE", &cfg.TLS.KeyFile)
	str("ARIDECK_ARI_URL", &cfg.ARI.URL)
	str("ARIDECK_ARI_APP", &cfg.ARI.App)
	str("ARIDECK_ARI_USER", &cfg.ARI.User)
	str("ARIDECK_ARI_PASSWORD", &cfg.ARI.Password)
	str("ARIDECK_ARI_PASSWORD_FILE", &cfg.ARI.PasswordFile)
	str("ARIDECK_ARI_READ_ONLY_USER", &cfg.ARI.ReadOnlyUser)
	str("ARIDECK_ARI_READ_ONLY_PASSWORD", &cfg.ARI.ReadOnlyPassword)
	str("ARIDECK_ARI_READ_ONLY_PASSWORD_FILE", &cfg.ARI.ReadOnlyPasswordFile)
	str("ARIDECK_ADMIN_USER", &cfg.Admin.User)
	str("ARIDECK_ADMIN_PASSWORD", &cfg.Admin.Password)
	str("ARIDECK_ADMIN_PASSWORD_FILE", &cfg.Admin.PasswordFile)
	str("ARIDECK_STORE_PATH", &cfg.Store.Path)
	str("ARIDECK_LOG_LEVEL", &cfg.Log.Level)
	str("ARIDECK_LOG_FORMAT", &cfg.Log.Format)
	for _, f := range []func() error{
		func() error { return boolean("ARIDECK_TLS_BEHIND_PROXY", &cfg.TLS.BehindProxy) },
		func() error { return boolean("ARIDECK_ARI_SUBSCRIBE_ALL", &cfg.ARI.SubscribeAll) },
		func() error { return boolean("ARIDECK_USERS_ENABLED", &cfg.Users.Enabled) },
		func() error { return boolean("ARIDECK_AMI_ENABLED", &cfg.AMI.Enabled) },
		func() error { return integer("ARIDECK_EVENTS_BUFFER", &cfg.Events.Buffer) },
		func() error { return integer("ARIDECK_EVENTS_HISTORY_DAYS", &cfg.Events.HistoryDays) },
	} {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func resolveSecrets(cfg *Config) error {
	read := func(file string, dst *string) error {
		if *dst != "" || file == "" {
			return nil
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read secret file: %w", err)
		}
		*dst = strings.TrimSpace(string(b))
		return nil
	}
	if err := read(cfg.ARI.PasswordFile, &cfg.ARI.Password); err != nil {
		return err
	}
	if err := read(cfg.ARI.ReadOnlyPasswordFile, &cfg.ARI.ReadOnlyPassword); err != nil {
		return err
	}
	return read(cfg.Admin.PasswordFile, &cfg.Admin.Password)
}

// Validate checks the settings that would otherwise fail later and confusingly.
func (c Config) Validate() error {
	var errs []error
	if c.Listen == "" {
		errs = append(errs, errors.New("listen must not be empty"))
	}
	if c.DataDir == "" {
		errs = append(errs, errors.New("data_dir must not be empty"))
	}
	if c.ARI.URL != "" {
		u, err := url.Parse(c.ARI.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("ari.url %q must be an http(s) URL such as http://127.0.0.1:8088/ari", c.ARI.URL))
		}
	}
	if c.ARI.App == "" {
		errs = append(errs, errors.New("ari.app must not be empty"))
	}
	if (c.TLS.CertFile == "") != (c.TLS.KeyFile == "") {
		errs = append(errs, errors.New("tls.cert_file and tls.key_file must be set together"))
	}
	if c.Admin.User == "" {
		errs = append(errs, errors.New("admin.user must not be empty"))
	}
	if c.Events.Buffer < 1 {
		errs = append(errs, errors.New("events.buffer must be at least 1"))
	}
	return errors.Join(errs...)
}

// Configured reports whether an Asterisk server has been set.
func (a ARI) Configured() bool { return a.URL != "" }

// StorePath is the database file: store.path, or arideck.db in DataDir.
func (c Config) StorePath() string {
	if c.Store.Path != "" {
		return c.Store.Path
	}
	return filepath.Join(c.DataDir, "arideck.db")
}

// SettingsPath is where settings saved in the UI are kept, in DataDir. They
// move into the database when it arrives.
func (c Config) SettingsPath() string { return filepath.Join(c.DataDir, "settings.json") }

// SecretKeyPath is where a generated secret key is kept: secret_key_file,
// or secret.key in DataDir.
func (c Config) SecretKeyPath() string {
	if c.SecretKeyFile != "" {
		return c.SecretKeyFile
	}
	return filepath.Join(c.DataDir, "secret.key")
}

// HasTLS reports whether the service terminates TLS itself.
func (c Config) HasTLS() bool { return c.TLS.CertFile != "" && c.TLS.KeyFile != "" }
