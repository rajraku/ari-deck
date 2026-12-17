package api

import (
	"net/http"
	"strings"

	"github.com/rajraku/ari-deck/internal/trace"
)

// traced shows each API call that changes something, and the ARI calls it
// leads to, in the event feed. Reads pass through untouched: the screens
// poll, which would drown everything else.
func (s *Server) traced(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			next.ServeHTTP(w, r)
			return
		}
		if s.Hub == nil || !strings.HasPrefix(r.URL.Path, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		ctx := trace.New(r.Context(), s.Hub)
		done := trace.Start(ctx, trace.Action, r.Method+" "+r.URL.Path)
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r.WithContext(ctx))
		done(sw.status, nil)
	})
}

// statusWriter remembers the status sent.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
