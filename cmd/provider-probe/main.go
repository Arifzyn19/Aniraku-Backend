// Command provider-probe performs ONE documented request against a candidate
// provider host and reports whether it is reachable and its payload parseable.
//
// It is an operator tool, never CI: the hosts below are candidates whose
// eligibility is recorded in docs/streaming/provider-eligibility/. It sends no
// credentials, follows no redirects, reads a bounded body, prints no query
// string and performs no scraping loop. An "ineligible" provider still probes:
// reaching a host says nothing about permission to use it.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Aniraku/Aniraku-Backend/internal/netguard"
)

const (
	userAgent   = "Aoyami-Provider-Probe/0.1 (operator tool; single request)"
	maxBody     = 512 << 10
	defaultTime = 20 * time.Second
)

// target is one candidate host and the single request the probe is allowed to
// make. Path and query are fixed here, not supplied by the caller: the caller
// only supplies the search text.
type target struct {
	ID    string
	Host  string
	Path  string
	Param string // query parameter carrying the search text, "" = none
	Extra url.Values
	Kind  string // "json" or "html"
	Note  string
}

var targets = []target{
	{
		ID: "animexin", Host: "animexin.dev", Path: "/wp-json/wp/v2/search",
		Param: "search", Extra: url.Values{"per_page": {"1"}}, Kind: "json",
		Note: "WordPress REST, donghua catalogue",
	},
	{
		ID: "donghive", Host: "donghive.vip", Path: "/wp-json/wp/v2/search",
		Param: "search", Extra: url.Values{"per_page": {"1"}}, Kind: "json",
		Note: "WordPress REST, donghua aggregator",
	},
	{
		ID: "anichin", Host: "anichin.moe", Path: "/",
		Param: "s", Kind: "html",
		Note: "HTML search page behind Cloudflare",
	},
	{
		ID: "otakudesu", Host: "otakudesu.show", Path: "/",
		Param: "s", Kind: "html",
		Note: "HTML search page, WordPress REST locked (401)",
	},
}

func resolveTarget(id string) (target, bool) {
	for _, t := range targets {
		if t.ID == id {
			return t, true
		}
	}
	return target{}, false
}

func targetIDs() []string {
	ids := make([]string, 0, len(targets))
	for _, t := range targets {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)
	return ids
}

// probeURL builds the one request URL. It is the only place the search text
// enters, and the URL is never printed.
func probeURL(t target, query string) string {
	u := url.URL{Scheme: "https", Host: t.Host, Path: t.Path}
	q := url.Values{}
	for k, v := range t.Extra {
		q[k] = v
	}
	if t.Param != "" && query != "" {
		q.Set(t.Param, query)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// verdict judges the payload shape only; it never claims playback works.
func verdict(kind string, body []byte) string {
	switch kind {
	case "json":
		var v any
		if err := json.Unmarshal(body, &v); err != nil {
			return "unparseable json"
		}
		if arr, ok := v.([]any); ok {
			return fmt.Sprintf("parseable json (%d items)", len(arr))
		}
		return "parseable json"
	case "html":
		low := strings.ToLower(string(body))
		if !strings.Contains(low, "<html") {
			return "unparseable html"
		}
		if strings.Contains(low, "<title") {
			return "parseable html"
		}
		return "html without title"
	default:
		return "unknown payload kind"
	}
}

// summarize renders the report. It receives no query string by design, so the
// output cannot leak the search text or any credential a future target adds.
func summarize(t target, status int, latency time.Duration, contentType string, size int, v string) string {
	return fmt.Sprintf(
		"provider=%s host=%s path=%s status=%d latency=%s content-type=%q bytes=%d verdict=%q",
		t.ID, t.Host, t.Path, status, latency.Round(time.Millisecond), contentType, size, v)
}

func main() {
	provider := flag.String("provider", "", "candidate id: "+strings.Join(targetIDs(), ", "))
	query := flag.String("query", "one piece", "search text sent to the provider")
	timeout := flag.Duration("timeout", defaultTime, "whole-request timeout")
	flag.Parse()

	t, ok := resolveTarget(*provider)
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown provider %q (want one of: %s)\n", *provider, strings.Join(targetIDs(), ", "))
		os.Exit(2)
	}

	client := netguard.NewHTTPClient(*timeout)
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probeURL(t, *query), nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build request: %v\n", err)
		os.Exit(2)
	}
	req.Header.Set("User-Agent", userAgent)

	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("provider=%s host=%s path=%s verdict=%q error=%q\n",
			t.ID, t.Host, t.Path, "unreachable", err.Error())
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	latency := time.Since(started)
	v := verdict(t.Kind, body)
	if readErr != nil {
		v = "truncated read: " + readErr.Error()
	}

	fmt.Println(summarize(t, resp.StatusCode, latency, resp.Header.Get("Content-Type"), len(body), v))
	fmt.Printf("note=%q permission=see-docs (reaching a host is not permission)\n", t.Note)

	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(v, "parseable") {
		os.Exit(1)
	}
}
