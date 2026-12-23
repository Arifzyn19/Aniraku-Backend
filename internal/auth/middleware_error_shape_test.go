package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// TestMiddlewareErrorIsJSON pins the gate's error shape: the body was always
// JSON but http.Error labelled it text/plain, so clients that branched on
// Content-Type saw a mismatch. core.WriteError is now the single writer.
func TestMiddlewareErrorIsJSON(t *testing.T) {
	gate := Middleware(nil, zerolog.Nop())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler ran without credentials")
	}))

	rec := httptest.NewRecorder()
	gate.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/favorites", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"error":"missing authorization header"}` {
		t.Fatalf("body = %s", body)
	}
}
