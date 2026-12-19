// Command arideck is a web console for Asterisk over ARI.
//
//	arideck [serve] [-config arideck.yaml]   run the service (default)
//	arideck doctor  [-config arideck.yaml]   check the ARI connection
//	arideck admin reset                      (planned) reset the admin password on the server
//	arideck version                          print the version
//
// Settings come from ARIDECK_* environment variables, a .env file in the
// working directory, and an optional YAML file, in that order of priority.
// Only ARIDECK_ADMIN_PASSWORD is needed to start; with no Asterisk server
// set, AriDeck runs unconnected until an admin sets one.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rajraku/ari-deck/internal/api"
	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/auth"
	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/events"
	"github.com/rajraku/ari-deck/internal/secret"
	"github.com/rajraku/ari-deck/internal/service"
	"github.com/rajraku/ari-deck/web"
)

// version is set at release time: -ldflags "-X main.version=v0.1.0".
var version = "dev"

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}

	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "doctor":
		err = doctor(args)
	case "admin":
		err = adminCmd(args)
	case "version":
		fmt.Println("arideck", version)
	default:
		err = fmt.Errorf("unknown command %q (try serve, doctor or version)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "arideck:", err)
		os.Exit(1)
	}
}

func loadConfig(name string, args []string) (config.Config, error) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	envFile := fs.String("env-file", ".env", "file of ARIDECK_* settings to load if present")
	path := fs.String("config", "", "path to the YAML config file (or ARIDECK_CONFIG)")
	_ = fs.Parse(args)
	if err := config.LoadDotEnv(*envFile); err != nil {
		return config.Config{}, err
	}
	if *path == "" {
		*path = os.Getenv("ARIDECK_CONFIG")
	}
	return config.Load(*path, os.Getenv)
}

func newLogger(cfg config.Log) *slog.Logger {
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.Level))
	opts := &slog.HandlerOptions{Level: level}
	if cfg.Format == "text" {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}

func serve(args []string) error {
	cfg, err := loadConfig("serve", args)
	if err != nil {
		return err
	}
	log := newLogger(cfg.Log)
	api.Version = version

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// This key encrypts the passwords AriDeck saves. Loading it here means the
	// file exists from the first start and gets backed up.
	keyPath := cfg.SecretKeyPath()
	key, src, err := secret.Load(cfg.SecretKey, keyPath)
	if err != nil {
		return err
	}
	switch src {
	case secret.GeneratedFile:
		log.Info("generated a new secret key; back it up with the database", "path", keyPath)
	case secret.FromFile:
		log.Debug("secret key loaded", "path", keyPath)
	}
	hub := events.NewHub(cfg.Events.Buffer, 512)
	mgr := ari.NewManager(cfg.ARI, hub, log)
	settings := service.NewARISettings(cfg.ARI, cfg.SettingsPath(), key, mgr)
	if err := settings.Load(); err != nil {
		log.Error("cannot use the saved Asterisk server", "err", err) // start anyway; it can be set again
	}
	if !mgr.Status().Configured {
		log.Warn("no Asterisk server set; set it on the Settings screen, or set ari.url in the config file")
	}
	go func() {
		if err := mgr.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("ARI manager stopped", "err", err)
		}
	}()
	calls := service.NewCalls(mgr, hub, log)
	go calls.Run(ctx)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           (&api.Server{Hub: hub, ARI: mgr, UI: web.Dist(), Log: log, Settings: settings, Calls: calls}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	if !cfg.HasTLS() && !cfg.TLS.BehindProxy && !isLoopback(cfg.Listen) {
		log.Warn("listening on a non-local address without TLS; set tls.cert_file/key_file or tls.behind_proxy")
	}
	// TODO(v0.1): ask the store whether any users exist yet.
	if _, err := auth.Bootstrap(cfg.Admin, false); err != nil {
		log.Warn(err.Error()) // start anyway; the operator can add the admin later
	}
	log.Info("AriDeck listening", "addr", cfg.Listen, "version", version)
	if cfg.HasTLS() {
		err = srv.ListenAndServeTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile)
	} else {
		err = srv.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// doctor makes one ARI connection and reports what it finds.
func doctor(args []string) error {
	cfg, err := loadConfig("doctor", args)
	if err != nil {
		return err
	}
	if !cfg.ARI.Configured() {
		return errors.New("no Asterisk server set: an admin sets it on the Settings screen, or set ari.url in the config file (or ARIDECK_ARI_URL)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	fmt.Printf("ARI URL:  %s\nARI user: %s\nStasis app: %s\n", cfg.ARI.URL, cfg.ARI.User, cfg.ARI.App)
	if cfg.ARI.Password == "" {
		fmt.Println("warning: no ARI password set (ARIDECK_ARI_PASSWORD or ari.password_file)")
	}
	mgr := ari.NewManager(cfg.ARI, events.NewHub(1, 1), newLogger(cfg.Log))
	cl, v, err := mgr.Connect(ctx)
	if err != nil {
		return fmt.Errorf("cannot reach ARI: %w (is http.conf enabled and the ari.conf user correct?)", err)
	}
	defer cl.Close()
	fmt.Printf("OK: connected to Asterisk %s\n", v)
	return nil
}

func isLoopback(addr string) bool {
	return strings.HasPrefix(addr, "127.") || strings.HasPrefix(addr, "localhost:") || strings.HasPrefix(addr, "[::1]:")
}

// adminCmd is a placeholder for server-side recovery, such as
// "arideck admin reset" when the only admin is locked out. Not built yet.
func adminCmd(args []string) error {
	if len(args) > 0 && args[0] == "reset" {
		return errors.New("admin reset is planned but not built yet")
	}
	return errors.New("usage: arideck admin reset")
}
