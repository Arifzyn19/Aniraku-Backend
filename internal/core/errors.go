package core

import (
	"encoding/json"
	"errors"
	"net/http"
)

// WriteError emits the one JSON error shape every gate and handler in this
// service returns. Keeping it here (not in internal/api/v1) lets the auth,
// admin, recover and handler layers share it without importing each other.
func WriteError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

var (
	ErrNotFound     = errors.New("not found")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrBadRequest   = errors.New("bad request")
	ErrInternal     = errors.New("internal server error")
	ErrNoSource     = errors.New("no streaming source found")
	ErrRateLimited  = errors.New("rate limited")
	ErrProviderDown = errors.New("provider unavailable")
)
