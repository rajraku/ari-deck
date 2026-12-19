package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rajraku/ari-deck/internal/service"
)

// ARISettings reads and saves the Asterisk server. *service.ARISettings
// satisfies it.
type ARISettings interface {
	Get() service.ARIServer
	Save(ctx context.Context, in service.ARIServerInput) (service.ARIServer, error)
}

func (s *Server) getARISettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Settings.Get())
}

// putARISettings saves the server and reconnects. The answer never holds
// the password. TODO(v0.1): admins only, once sign-in exists.
func (s *Server) putARISettings(w http.ResponseWriter, r *http.Request) {
	var in service.ARIServerInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		problem(w, http.StatusBadRequest, "Bad request", "the body must be JSON with url, user and password")
		return
	}
	out, err := s.Settings.Save(r.Context(), in)
	var bad service.InputError
	var refused service.ConnectError
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, out)
	case errors.As(err, &bad):
		problem(w, http.StatusUnprocessableEntity, "Check the settings", bad.Error())
	case errors.As(err, &refused):
		problem(w, http.StatusBadGateway, "Could not connect", refused.Error())
	case errors.Is(err, service.ErrFromConfig):
		problem(w, http.StatusConflict, "Set in the config file", err.Error())
	default:
		s.Log.Error("cannot save settings", "err", err)
		problem(w, http.StatusInternalServerError, "Could not save", "AriDeck could not write its settings file; see its log")
	}
}
