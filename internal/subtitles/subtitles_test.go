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

// fakeProvider is a Provider with a call counter, so cache behaviour is
// observable without inspecting engine internals.
type fakeProvider struct {
	name  string
	cands []Candidate
	err   error
	calls int
}

func (f *fakeProvider) Name() string   { return f.name }
func (f *fakeProvider) Health() Health { return Health{Provider: f.name} }
func (f *fakeProvider) Search(context.Context, Query) ([]Candidate, error) {
	f.calls++
	return f.cands, f.err
}
func (f *fakeProvider) Download(context.Context, Candidate) (File, error) {
	return File{}, &Error{Provider: f.name, Op: "download", Code: "unused"}
}

func TestEngineMergesRanksAndCaches(t *testing.T) {
	a := &fakeProvider{name: "a", cands: []Candidate{
		{Provider: "a", ExternalID: "1", Language: "id", Release: "Show.S01E03", Format: "srt", DownloadCount: 1200},
	}}
	b := &fakeProvider{name: "b", cands: []Candidate{
		{Provider: "b", ExternalID: "2", Language: "en", Format: "srt", DownloadCount: 90000},
		{Provider: "b", ExternalID: "3", Language: "id", HashMatch: true, Format: "srt"},
	}}
	e := NewEngine(a, b)

	first, err := e.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(first.Candidates) != 3 {
		t.Fatalf("got %d candidates, want 3", len(first.Candidates))
	}
	if first.Candidates[0].ExternalID != "3" || !first.Candidates[0].HashMatch {
		t.Fatalf("hash match should rank first: %+v", first.Candidates[0])
	}
	if got := first.Candidates[0].Confidence; got < 60 || got > 100 {
		t.Fatalf("confidence = %d, want 60..100", got)
	}
	if len(first.Candidates[0].Notes) == 0 {
		t.Fatal("expected notes explaining the score")
	}

	second, err := e.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 3})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if !second.Cached {
		t.Fatal("second identical search should be served from cache")
	}
	if a.calls != 1 || b.calls != 1 {
		t.Fatalf("providers called %d/%d times, want 1 each", a.calls, b.calls)
	}
	// A different episode must not reuse the cache.
	if _, err := e.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 4}); err != nil {
		t.Fatal(err)
	}
	if a.calls != 2 {
		t.Fatalf("provider called %d times, want 2", a.calls)
	}
}

func TestEngineKeepsPartialResults(t *testing.T) {
	good := &fakeProvider{name: "good", cands: []Candidate{
		{Provider: "good", ExternalID: "1", Language: "id"},
	}}
	bad := &fakeProvider{name: "bad", err: &Error{Provider: "bad", Op: "search", Status: 503, Code: "provider_unavailable"}}

	res, err := NewEngine(good, bad).Search(context.Background(), Query{TMDBID: 9})
	if err != nil {
		t.Fatalf("Search must not fail on one provider: %v", err)
	}
	if len(res.Candidates) != 1 {
		t.Fatalf("got %d candidates, want 1", len(res.Candidates))
	}
	if len(res.Failed) != 1 || res.Failed[0].Provider != "bad" || res.Failed[0].Code != "provider_unavailable" {
		t.Fatalf("unexpected failures: %+v", res.Failed)
	}
}

func TestEngineCacheIsBounded(t *testing.T) {
	p := &fakeProvider{name: "a"}
	e := NewEngine(p)
	e.max = 2
	for i := 0; i < 6; i++ {
		if _, err := e.Search(context.Background(), Query{TMDBID: i + 1}); err != nil {
			t.Fatal(err)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.entries) != 2 || len(e.order) != 2 {
		t.Fatalf("cache holds %d entries / %d keys, want 2/2", len(e.entries), len(e.order))
	}
}

func TestEngineHonorsContextCancellation(t *testing.T) {
	block := blockingProvider{done: make(chan struct{})}
	defer close(block.done)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewEngine(block).Search(ctx, Query{TMDBID: 1}); err == nil {
		t.Fatal("want context error")
	}
}

type blockingProvider struct{ done chan struct{} }

func (blockingProvider) Name() string   { return "blocking" }
func (blockingProvider) Health() Health { return Health{Provider: "blocking"} }
func (b blockingProvider) Search(ctx context.Context, _ Query) ([]Candidate, error) {
	select {
	case <-b.done:
	case <-ctx.Done():
	}
	return nil, ctx.Err()
}
func (blockingProvider) Download(context.Context, Candidate) (File, error) { return File{}, nil }

func TestOpenSubtitlesRejectsForeignDownloadLink(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	mux.HandleFunc("/api/v1/login", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"token":"t"}`)
	})
	mux.HandleFunc("/api/v1/download", func(w http.ResponseWriter, r *http.Request) {
		// A compromised or misbehaving provider can answer any URL.
		io.WriteString(w, `{"link":"https://evil.example/sub.srt","file_name":"x.srt"}`)
	})
	ad, err := NewOpenSubtitles(OpenSubtitlesConfig{
		APIKey: "k", UserAgent: "ua", Username: "u", Password: "p",
		BaseURL: srv.URL, Client: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ad.Download(context.Background(), Candidate{Provider: "opensubtitles", ref: "7"})
	if e, ok := err.(*Error); !ok || e.Code != "host_not_allowed" {
		t.Fatalf("got %v, want host_not_allowed", err)
	}
}

func TestFetchRejectsUnsafeURLs(t *testing.T) {
	tr := newTransport(transportConfig{
		provider: "x", baseURL: "https://api.example", downloadHosts: []string{"dl.example"},
	})
	cases := []string{
		"http://dl.example/a.srt",         // scheme downgrade
		"file:///etc/passwd",              // scheme
		"https://dl.example.evil/a.srt",   // suffix confusion
		"https://user@evil.example/a.srt", // embedded host
		"https://dl.example@evil.example/a.srt",
		"https://evil.example/a.srt",
	}
	for _, raw := range cases {
		if _, err := tr.fetch(context.Background(), raw, 1024); err == nil {
			t.Errorf("%s was accepted, want rejection", raw)
		}
	}
}

func TestSubDLFallsBackToTitle(t *testing.T) {
	var tmdbCalls, titleCalls int
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	mux.HandleFunc("/api/v1/subtitles", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("tmdb_id") != "" {
			tmdbCalls++
			io.WriteString(w, `{"status":true,"subtitles":[]}`)
			return
		}
		titleCalls++
		if q.Get("film_name") != "Renegade Immortal" {
			t.Errorf("film_name = %q", q.Get("film_name"))
		}
		io.WriteString(w, `{"status":true,"subtitles":[
			{"name":"Renegade.Immortal.S01E106.id.srt","language":"ID","url":"/x/id.zip","season":1,"episode":106}]}`)
	})
	ad, err := NewSubDL(SubDLConfig{APIKey: "k", BaseURL: srv.URL, Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	cands, err := ad.Search(context.Background(), Query{
		TMDBID: 223911, Season: 1, Episode: 106, Titles: []string{"Renegade Immortal"},
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if tmdbCalls != 1 || titleCalls != 1 {
		t.Fatalf("calls tmdb=%d title=%d, want 1/1", tmdbCalls, titleCalls)
	}
	if len(cands) != 1 || cands[0].Language != "id" {
		t.Fatalf("unexpected candidates: %+v", cands)
	}
}

func TestSubDLNoRetryWhenIDHits(t *testing.T) {
	var calls int
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	mux.HandleFunc("/api/v1/subtitles", func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.WriteString(w, `{"status":true,"subtitles":[
			{"name":"Show.S01E03.id.srt","language":"ID","url":"/x/id.zip","season":1,"episode":3}]}`)
	})
	ad, err := NewSubDL(SubDLConfig{APIKey: "k", BaseURL: srv.URL, Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ad.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 3, Titles: []string{"Show"}})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

// The provider embeds its api_key in the download path. That value is ours and
// is serialised to clients as external_id, so it must be stripped.
func TestSubDLExternalIDHasNoAPIKey(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	mux.HandleFunc("/api/v1/subtitles", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"status":true,"subtitles":[
			{"name":"Show.S01E01.id.srt","language":"ID","url":"/subtitle/1-2.zip?api_key=SECRETKEY","season":1,"episode":1}]}`)
	})
	ad, err := NewSubDL(SubDLConfig{APIKey: "SECRETKEY", BaseURL: srv.URL, Client: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	cands, err := ad.Search(context.Background(), Query{TMDBID: 1, Season: 1, Episode: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 {
		t.Fatalf("candidates = %d, want 1", len(cands))
	}
	if strings.Contains(cands[0].ExternalID, "SECRETKEY") || strings.Contains(cands[0].ExternalID, "?") {
		t.Fatalf("external_id leaks query: %q", cands[0].ExternalID)
	}
	if !strings.Contains(cands[0].ref, "api_key=SECRETKEY") {
		t.Fatalf("download ref lost the key it needs: %q", cands[0].ref)
	}
}

// A mixed-case query gets a 301 to the lowercased URL, and the guarded client
// refuses redirects, so the title retry must send lowercase itself.
func TestOpenSubtitlesTitleRetryIsLowercase(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	var titleCalls int
	mux.HandleFunc("/api/v1/subtitles", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if v := q.Get("query"); v != "" {
			titleCalls++
			if v != strings.ToLower(v) {
				w.WriteHeader(http.StatusMovedPermanently)
				return
			}
			io.WriteString(w, `{"data":[{"id":"1","attributes":{"language":"id","release":"Renegade.Immortal.-.33.-.id","files":[{"file_id":9,"file_name":"a.id.srt"}]}}]}`)
			return
		}
		// The id search finds nothing, so the adapter falls back to the title.
		io.WriteString(w, `{"data":[]}`)
	})
	ad, err := NewOpenSubtitles(OpenSubtitlesConfig{
		APIKey: "k", UserAgent: "ua", BaseURL: srv.URL, Client: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	cands, err := ad.Search(context.Background(), Query{
		TMDBID: 223911, Season: 1, Episode: 1, Titles: []string{"Renegade Immortal"},
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if titleCalls != 1 {
		t.Fatalf("title calls = %d, want 1", titleCalls)
	}
	if len(cands) != 1 {
		t.Fatalf("candidates = %d, want 1", len(cands))
	}
}
