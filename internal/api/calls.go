package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rajraku/ari-deck/internal/ari"
	"github.com/rajraku/ari-deck/internal/service"
)

// Calls lists phones and sounds and runs conferences. *service.Calls
// satisfies it.
type Calls interface {
	Phones(ctx context.Context) ([]service.Phone, error)
	Sounds(ctx context.Context) ([]service.Sound, error)
	Conferences(ctx context.Context) ([]service.Conference, error)
	CreateConference(ctx context.Context, name string) (string, error)
	EndConference(ctx context.Context, name string) error
	Invite(ctx context.Context, name string, phones []string) (service.Invited, error)
	Play(ctx context.Context, name string, sounds []string) error
	StopPlaying(ctx context.Context, name string) error
}

// callRoutes adds the routes. TODO(v0.1): roles, once sign-in exists.
func (s *Server) callRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/phones", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Calls.Phones(r.Context())
		s.answer(w, http.StatusOK, map[string]any{"phones": out}, err)
	})
	mux.HandleFunc("GET /api/v1/sounds", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Calls.Sounds(r.Context())
		s.answer(w, http.StatusOK, map[string]any{"sounds": out}, err)
	})
	mux.HandleFunc("GET /api/v1/conferences", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Calls.Conferences(r.Context())
		s.answer(w, http.StatusOK, map[string]any{"conferences": out}, err)
	})
	mux.HandleFunc("POST /api/v1/conferences", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name string `json:"name"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		name, err := s.Calls.CreateConference(r.Context(), in.Name)
		s.answer(w, http.StatusCreated, map[string]any{"name": name}, err)
	})
	mux.HandleFunc("DELETE /api/v1/conferences/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.answer(w, http.StatusNoContent, nil, s.Calls.EndConference(r.Context(), r.PathValue("name")))
	})
	mux.HandleFunc("POST /api/v1/conferences/{name}/invitations", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Phones []string `json:"phones"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		out, err := s.Calls.Invite(r.Context(), r.PathValue("name"), in.Phones)
		s.answer(w, http.StatusOK, map[string]any{"ringing": out.Ringing, "failed": out.Failed}, err)
	})
	mux.HandleFunc("POST /api/v1/conferences/{name}/playback", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Sounds []string `json:"sounds"`
		}
		if !readJSON(w, r, &in) {
			return
		}
		s.answer(w, http.StatusNoContent, nil, s.Calls.Play(r.Context(), r.PathValue("name"), in.Sounds))
	})
	mux.HandleFunc("DELETE /api/v1/conferences/{name}/playback", func(w http.ResponseWriter, r *http.Request) {
		s.answer(w, http.StatusNoContent, nil, s.Calls.StopPlaying(r.Context(), r.PathValue("name")))
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(into); err != nil {
		problem(w, http.StatusBadRequest, "Bad request", "the body must be JSON")
		return false
	}
	return true
}

// answer writes v, or explains err.
func (s *Server) answer(w http.ResponseWriter, status int, v map[string]any, err error) {
	var bad service.InputError
	var clash service.ConflictError
	switch {
	case err == nil && v == nil:
		w.WriteHeader(status)
	case err == nil:
		writeJSON(w, status, v)
	case errors.As(err, &bad):
		problem(w, http.StatusUnprocessableEntity, "Check the request", bad.Error())
	case errors.As(err, &clash):
		problem(w, http.StatusConflict, "Not possible right now", clash.Error())
	case errors.Is(err, service.ErrNotFound):
		problem(w, http.StatusNotFound, "Not found", "That conference has ended.")
	case errors.Is(err, ari.ErrNotConnected):
		problem(w, http.StatusServiceUnavailable, "Not connected", "AriDeck is not connected to Asterisk.")
	default:
		s.Log.Warn("ARI request failed", "err", err)
		problem(w, http.StatusBadGateway, "Asterisk refused", err.Error())
	}
}
