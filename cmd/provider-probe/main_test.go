package main

import (
	"strings"
	"testing"
	"time"
)

// TestResolveTargetRefusesUnknown: the probe is an allowlist. Nothing outside
// the fixed table can be probed, so an operator typo can never become a
// request to an arbitrary host.
func TestResolveTargetRefusesUnknown(t *testing.T) {
	if _, ok := resolveTarget(""); ok {
		t.Fatal("empty id resolved")
	}
	if _, ok := resolveTarget("evil.example"); ok {
		t.Fatal("unknown id resolved")
	}
	for _, id := range targetIDs() {
		if _, ok := resolveTarget(id); !ok {
			t.Fatalf("listed id %q does not resolve", id)
		}
	}
}

// TestProbeURLEncodesQuery: the search text travels as an encoded parameter,
// so it cannot inject another path or parameter.
func TestProbeURLEncodesQuery(t *testing.T) {
	donghive, _ := resolveTarget("donghive")
	got := probeURL(donghive, "a&b=c/d?e")
	if !strings.HasPrefix(got, "https://donghive.vip/wp-json/wp/v2/search?") {
		t.Fatalf("unexpected base: %s", got)
	}
	if strings.Contains(got, "a&b=c/d?e") {
		t.Fatalf("query not encoded: %s", got)
	}
	if !strings.Contains(got, "per_page=1") {
		t.Fatalf("fixed parameters lost: %s", got)
	}
}

// TestSummarizeLeaksNoQuery: the report is built from fields that exclude the
// request URL, so no search text (or future credential) can appear in output.
func TestSummarizeLeaksNoQuery(t *testing.T) {
	donghive, _ := resolveTarget("donghive")
	out := summarize(donghive, 200, 120*time.Millisecond, "application/json", 42, "parseable json (1 items)")
	for _, forbidden := range []string{"?", "search=", "http://", "https://"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("summary contains %q: %s", forbidden, out)
		}
	}
	for _, want := range []string{"provider=donghive", "host=donghive.vip", "status=200", "parseable json"} {
		if !strings.Contains(out, want) {
			t.Fatalf("summary missing %q: %s", want, out)
		}
	}
}

func TestVerdict(t *testing.T) {
	cases := []struct {
		kind string
		body string
		want string
	}{
		{"json", `[{"id":1}]`, "parseable json (1 items)"},
		{"json", `{"ok":true}`, "parseable json"},
		{"json", `<html>no</html>`, "unparseable json"},
		{"html", `<html><head><title>x</title></head></html>`, "parseable html"},
		{"html", `<html><body>no title</body></html>`, "html without title"},
		{"html", `not html`, "unparseable html"},
		{"xml", `<a/>`, "unknown payload kind"},
	}
	for _, c := range cases {
		if got := verdict(c.kind, []byte(c.body)); got != c.want {
			t.Errorf("verdict(%q, %q) = %q, want %q", c.kind, c.body, got, c.want)
		}
	}
}
