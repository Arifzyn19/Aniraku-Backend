package kitsu

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
)

// TestDoRejectsOversizedBody: the client buffers a whole response, so an
// upstream that answers an unbounded body must fail instead of allocating it.
func TestDoRejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		_, _ = w.Write(bytes.Repeat([]byte("a"), maxResponseBytes+1024))
	}))
	defer srv.Close()

	c := &Client{
		baseURL: srv.URL,
		http:    srv.Client(),
		log:     zerolog.Nop(),
		idMap:   map[int]int{},
		cache:   map[string]ce{},
		pending: map[string]chan struct{}{},
	}
	var out any
	if err := c.do(context.Background(), "/anime/1", &out); err == nil {
		t.Fatal("oversized body accepted, want a decode/limit error")
	}
}

// TestDoAcceptsNormalBody keeps the limit from being accidentally lowered
// into the range a real payload needs.
func TestDoAcceptsNormalBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		_, _ = w.Write([]byte(`{"data":{"id":"1"}}`))
	}))
	defer srv.Close()

	c := &Client{
		baseURL: srv.URL,
		http:    srv.Client(),
		log:     zerolog.Nop(),
		idMap:   map[int]int{},
		cache:   map[string]ce{},
		pending: map[string]chan struct{}{},
	}
	var out map[string]any
	if err := c.do(context.Background(), "/anime/1", &out); err != nil {
		t.Fatalf("normal body rejected: %v", err)
	}
	if out["data"] == nil {
		t.Fatalf("decoded body lost: %v", out)
	}
}
