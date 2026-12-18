package storage

import (
	"strings"
	"testing"
)

// TestCheckKeyRejectsTraversalAndEscape is the path-manipulation guard: every
// key is server-generated, and this is the check that makes that a rule
// instead of a convention.
func TestCheckKeyRejectsTraversalAndEscape(t *testing.T) {
	bad := []string{
		"",
		"media/../../etc/passwd",
		"media/..%2fescape",
		"media//double",
		"/media/leading",
		"media/trailing/",
		"media/trailing.",
		"media/Upper",
		"media/with space",
		"media/with%20percent",
		"media/with\x00nul",
		"media/with?query",
		"media/with#hash",
		"other/not-a-namespace",
		"media/",
		"subtitles/",
		"artwork/",
		"media/" + strings.Repeat("a", maxKeyLen),
	}
	for _, key := range bad {
		if _, err := CheckKey(key); err == nil {
			t.Errorf("CheckKey(%q) accepted, want rejection", key)
		}
	}
}

func TestCheckKeyAcceptsNamespaceKeys(t *testing.T) {
	cases := map[string]string{
		"media/00000000-0000-0000-0000-000000000000/original.mp4": KindVideo,
		"subtitles/21/3/id/8f14e45fceea167a.vtt":                  KindSubtitle,
		"artwork/poster/21/8f14e45fceea167a.jpg":                  KindArtwork,
	}
	for key, kind := range cases {
		got, err := CheckKey(key)
		if err != nil {
			t.Errorf("CheckKey(%q) = %v", key, err)
			continue
		}
		if got != kind {
			t.Errorf("CheckKey(%q) = %q, want %q", key, got, kind)
		}
	}
}

func TestKeyForBuildsAndValidates(t *testing.T) {
	key, err := KeyFor(KindSubtitle, "21", "3", "id", "8f14e45fceea167a.vtt")
	if err != nil {
		t.Fatalf("KeyFor: %v", err)
	}
	if key != "subtitles/21/3/id/8f14e45fceea167a.vtt" {
		t.Fatalf("key = %q", key)
	}

	// A segment carrying traversal must fail, not silently become a path.
	if _, err := KeyFor(KindSubtitle, "21", "../secret"); err == nil {
		t.Fatal("KeyFor accepted a traversal segment")
	}
	// An unknown kind has no namespace and must not be guessed.
	if _, err := KeyFor("avatar", "1", "x.png"); err == nil {
		t.Fatal("KeyFor accepted an unknown kind")
	}
}
