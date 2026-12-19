// Package api serves AriDeck's HTTP API under /api/v1, the browser event
// WebSocket, and the embedded web UI, all from one origin.
//
// Handlers stay thin: they decode the request, call the service package,
// and encode the answer. They never import the ARI library.
package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/auth"
	"github.com/rajraku/ari-deck/internal/events"
)

// Version is set by main from build flags.
var Version = "dev"

// StatusSource reports the ARI link. *ari.Manager satisfies it.
type StatusSource interface {
	Status() ari.Status
}

// Server wires handlers to their dependencies.
type Server struct {
	Hub *events.Hub
	ARI StatusSource
	UI  fs.FS // built frontend; may hold no index.html in dev builds
	Log *slog.Logger
	// Settings adds the settings routes; nil leaves them out.
	Settings ARISettings
	// Calls adds the phone, sound and conference routes; nil leaves them out.
	Calls Calls
}

// Handler returns the full HTTP handler.
func (s *Server) Handler() http.Handler {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/system/capabilities", s.capabilities)
	mux.HandleFunc("GET /api/v1/events", s.listEvents)
	mux.HandleFunc("GET /api/v1/stream", s.stream)
	if s.Settings != nil {
		mux.HandleFunc("GET /api/v1/settings/ari", s.getARISettings)
		mux.HandleFunc("PUT /api/v1/settings/ari", s.putARISettings)
	}
	if s.Calls != nil {
		s.callRoutes(mux)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		problem(w, http.StatusNotFound, "Not found", "no such API route")
	})
	mux.Handle("/", s.ui())
	return securityHeaders(auth.SameOrigin(s.traced(mux)))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": Version})
}

// capabilities tells the UI which Asterisk it talks to. Later phases add
// per-feature flags based on the Asterisk version and the user's role.
func (s *Server) capabilities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version": Version,
		"ari":     s.ARI.Status(),
	})
}

// listEvents returns buffered events after ?since=<seq>, optionally
// limited to comma-separated ?type= values.
func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	var since uint64
	if v := r.URL.Query().Get("since"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			problem(w, http.StatusBadRequest, "Bad since", "since must be a sequence number")
			return
		}
		since = n
	}
	f := filterFromQuery(r)
	all, complete := s.Hub.Since(since)
	out := make([]events.Envelope, 0, len(all))
	for _, e := range all {
		if len(f.Types) == 0 || f.Types[e.Type] {
			out = append(out, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out, "complete": complete, "last": s.Hub.Last()})
}

func filterFromQuery(r *http.Request) events.Filter {
	var f events.Filter
	if v := r.URL.Query().Get("type"); v != "" {
		f.Types = map[string]bool{}
		for _, t := range strings.Split(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				f.Types[t] = true
			}
		}
	}
	return f
}

// ui serves the single-page app, falling back to index.html for client routes.
func (s *Server) ui() http.Handler {
	if s.UI == nil {
		return http.NotFoundHandler()
	}
	files := http.FileServerFS(s.UI)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(s.UI, path); err == nil {
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(s.UI, "index.html")
		if errors.Is(err, fs.ErrNotExist) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("AriDeck API is running. The web UI was not built into this binary; run \"make web\" and rebuild.\n"))
			return
		}
		if err != nil {
			http.Error(w, "cannot read UI", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// problem writes an RFC 9457 application/problem+json error.
func problem(w http.ResponseWriter, status int, title, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "title": title, "detail": detail})
}
