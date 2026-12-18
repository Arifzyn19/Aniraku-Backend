package api

import (
	"context"
	"net/http"
	"os"
	"regexp"
	"sort"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"github.com/Aniraku/Aniraku-Backend/internal/config"
)

// openapiPathLine matches the two-space-indented keys under `paths:`.
// ponytail: regexp instead of a YAML parser; the spec is one flat paths map.
// Swap for yaml.v3 if paths ever nest.
var openapiPathLine = regexp.MustCompile(`(?m)^ {2}(/[^:\s]+):\s*$`)

// TestRouterMatchesOpenAPI keeps docs/openapi.yaml and the live router in
// lockstep: every served path is documented and every documented path is
// served. Adding a route now requires the spec change in the same commit;
// removing one leaves a failing test rather than a stale contract.
func TestRouterMatchesOpenAPI(t *testing.T) {
	cfg := &config.Config{}
	r, rl, h := NewRouter(cfg, zerolog.Nop())
	defer rl.Stop()
	defer func() { h.Stop(context.Background()) }()

	served := map[string]bool{}
	err := chi.Walk(r, func(method, route string, h http.Handler, mw ...func(http.Handler) http.Handler) error {
		served[route] = true
		return nil
	})
	if err != nil {
		t.Fatalf("walk router: %v", err)
	}

	spec, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi: %v", err)
	}
	documented := map[string]bool{}
	for _, m := range openapiPathLine.FindAllStringSubmatch(string(spec), -1) {
		documented[m[1]] = true
	}
	if len(documented) == 0 {
		t.Fatal("no paths parsed from docs/openapi.yaml")
	}

	for _, p := range missing(documented, served) {
		t.Errorf("documented but not served: %s", p)
	}
	for _, p := range missing(served, documented) {
		t.Errorf("served but not documented: %s", p)
	}
}

// missing returns the keys of want absent from got, sorted.
func missing(want, got map[string]bool) []string {
	var out []string
	for k := range want {
		if !got[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
