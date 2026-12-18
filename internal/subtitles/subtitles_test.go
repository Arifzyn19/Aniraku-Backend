package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const srtBody = "1\n00:00:01,000 --> 00:00:02,000\nHalo dunia\n\n"

// newOStack starts a fake OpenSubtitles API. Every handler is explicit so the
// test fails loudly on an unexpected request instead of silently succeeding.
func newOStack(t *testing.T) (*httptest.Server, *OpenSubtitles) {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)

	mux.HandleFunc("/api/v1/subtitles", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("languages"); got != "id" {
			t.Errorf("languages = %q, want id", got)
		}
		if r.Header.Get("Api-Key") != "test-key" || r.Header.Get("User-Agent") == "" {
			t.Errorf("missing api key or user agent")
		}
		io.WriteString(w, `{"total_count":2,"data":[
			{"attributes":{"language":"en","download_count":9999,"release":"Show.S01.1080p",
			 "season_number":1,"episode_number":3,"files":[{"file_id":1,"file_name":"en.srt"}]}},
			{"attributes":{"language":"id","download_count":42,"release":"Show.S01.1080p",
			 "season_number":1,"episode_number":3,"files":[{"file_id":2,"file_name":"id.srt"}]}}]}`)
	})
	mux.HandleFunc("/api/v1/login", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"token":"tok-1"}`)
	})
	mux.HandleFunc("/api/v1/download", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		io.WriteString(w, `{"link":"`+srv.URL+`/f.srt","file_name":"Show.S01E03.id.srt"}`)
	})
	mux.HandleFunc("/f.srt", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, srtBody)
	})

	ad, err := NewOpenSubtitles(OpenSubtitlesConfig{
		APIKey:    "test-key",
		UserAgent: "aoyami-test/1",
		Username:  "u",
		Password:  "p",
		BaseURL:   srv.URL,
		Client:    srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewOpenSubtitles: %v", err)
	}
	return srv, ad
}

func TestOpenSubtitlesSearchOnlyIndonesian(t *testing.T) {
	srv, ad := newOStack(t)
	defer srv.Close()

	cands, err := ad.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(cands) != 1 {
		t.Fatalf("got %d candidates, want 1 (no English fallback)", len(cands))
	}
	if cands[0].Language != "id" || cands[0].ExternalID != "2" || cands[0].Format != "srt" {
		t.Fatalf("unexpected candidate: %+v", cands[0])
	}
}

func TestOpenSubtitlesDownload(t *testing.T) {
	srv, ad := newOStack(t)
	defer srv.Close()

	cands, err := ad.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 3})
	if err != nil || len(cands) == 0 {
		t.Fatalf("Search: %v (%d)", err, len(cands))
	}
	f, err := ad.Download(context.Background(), cands[0])
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if string(f.Content) != srtBody || f.Format != "srt" || f.Language != "id" {
		t.Fatalf("unexpected file: %+v", f)
	}
}

func TestOpenSubtitlesErrorsDoNotLeakSecrets(t *testing.T) {
	srv, ad := newOStack(t)
	defer srv.Close()
	srv.Close() // any call now fails at the transport

	_, err := ad.Search(context.Background(), Query{TMDBID: 1})
	if err == nil {
		t.Fatal("want error")
	}
	msg := err.Error()
	for _, bad := range []string{"test-key", "tok-1", srv.URL, "http"} {
		if strings.Contains(msg, bad) {
			t.Fatalf("error leaks %q: %s", bad, msg)
		}
	}
}

func TestOpenSubtitlesNeedsCredentialsForDownload(t *testing.T) {
	ad, err := NewOpenSubtitles(OpenSubtitlesConfig{APIKey: "k", UserAgent: "ua"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ad.Download(context.Background(), Candidate{Provider: "opensubtitles", ref: "5"})
	if e, ok := err.(*Error); !ok || e.Code != "missing_credentials" {
		t.Fatalf("got %v, want missing_credentials", err)
	}
}

func newSubDLStack(t *testing.T, body []byte) (*httptest.Server, *SubDL) {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)

	mux.HandleFunc("/api/v1/subtitles", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("languages"); got != "ID" {
			t.Errorf("languages = %q, want ID", got)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"status": true,
			"subtitles": []map[string]any{
				{"name": "Show.S01E03.en.srt", "language": "EN", "url": "/x/en.zip", "season": 1, "episode": 3},
				{"name": "Show.S01E03.id.srt", "language": "ID", "url": "/x/id.zip", "season": 1, "episode": 3},
			},
		})
	})
	mux.HandleFunc("/x/id.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	})

	ad, err := NewSubDL(SubDLConfig{
		APIKey:       "test-key",
		BaseURL:      srv.URL,
		DownloadHost: strings.TrimPrefix(srv.URL, "https://"),
		Client:       srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewSubDL: %v", err)
	}
	return srv, ad
}

func zipWith(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		f, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(f, srtBody)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSubDLUnpacksOnlyIndonesian(t *testing.T) {
	srv, ad := newSubDLStack(t, zipWith(t, "Show.S01E03.id.srt", "readme.txt"))
	defer srv.Close()

	cands, err := ad.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(cands) != 1 || cands[0].Language != "id" || cands[0].Provider != "subdl" {
		t.Fatalf("unexpected candidates: %+v", cands)
	}
	f, err := ad.Download(context.Background(), cands[0])
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if string(f.Content) != srtBody || f.Format != "srt" {
		t.Fatalf("unexpected file: %+v", f)
	}
}

func TestSubDLRejectsForeignDownloadHost(t *testing.T) {
	srv, ad := newSubDLStack(t, zipWith(t, "a.id.srt"))
	defer srv.Close()

	_, err := ad.Download(context.Background(), Candidate{Provider: "subdl", ref: "@evil.example/x.zip"})
	if e, ok := err.(*Error); !ok || e.Code != "missing_ref" {
		t.Fatalf("got %v, want missing_ref", err)
	}
	// A relative path is joined to the allowlisted host, so an attacker who
	// controls the path cannot change the host at all.
	tr := ad.t
	if _, err := tr.fetch(context.Background(), "https://evil.example/x.zip", 1024); err == nil {
		t.Fatal("want host_not_allowed")
	} else if e, ok := err.(*Error); !ok || e.Code != "host_not_allowed" {
		t.Fatalf("got %v, want host_not_allowed", err)
	}
}

func TestBreakerOpensAfterRepeatedFailures(t *testing.T) {
	var calls int
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	tr := newTransport(transportConfig{
		provider: "x", baseURL: srv.URL, attempts: 1, client: srv.Client(),
	})
	var out map[string]any
	for i := 0; i < breakerThreshold; i++ {
		if err := tr.getJSON(context.Background(), "/s", nil, &out); err == nil {
			t.Fatalf("call %d succeeded, want failure", i)
		}
	}
	before := calls
	err := tr.getJSON(context.Background(), "/s", nil, &out)
	if e, ok := err.(*Error); !ok || e.Code != "breaker_open" {
		t.Fatalf("got %v, want breaker_open", err)
	}
	if calls != before {
		t.Fatalf("breaker let %d requests through", calls-before)
	}
	if !tr.Health().Open {
		t.Fatal("health should report open")
	}
}

func TestRankDeterministicAndPrefersFit(t *testing.T) {
	cands := []Candidate{
		{Provider: "b", ExternalID: "1", Language: "en", DownloadCount: 5000},
		{Provider: "a", ExternalID: "2", Language: "id", Release: "Show.S01E03"},
		{Provider: "a", ExternalID: "3", Language: "id", HashMatch: true},
	}
	got := Rank(cands, Preference{Language: "id"})
	if got[0].ExternalID != "3" {
		t.Fatalf("hash match should win, got %+v", got[0])
	}
	again := Rank(cands, Preference{Language: "id"})
	for i := range got {
		if got[i].ExternalID != again[i].ExternalID {
			t.Fatal("ranking is not deterministic")
		}
	}
	if best, ok := Best(nil, Preference{}); ok {
		t.Fatalf("Best(nil) = %+v, want false", best)
	}
}
