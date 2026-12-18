package b2

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aniraku/Aniraku-Backend/internal/storage"
)

// fakeS3 is the smallest server that behaves like the S3 subset the adapter
// uses. It does not verify signatures (the known-answer test does that); it
// verifies the shape of the request and the object lifecycle, so an adapter
// bug shows up as a wrong request, not as a mysterious 403.
type fakeS3 struct {
	mu       sync.Mutex
	objects  map[string][]byte
	meta     map[string]map[string]string
	uploads  map[string][][]byte
	requests int
}

func newFakeS3() *fakeS3 {
	return &fakeS3{objects: map[string][]byte{}, meta: map[string]map[string]string{}, uploads: map[string][][]byte{}}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests++

	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, algorithm+" Credential=test-access/") ||
		!strings.Contains(auth, "SignedHeaders=") || !strings.Contains(auth, "Signature=") {
		http.Error(w, `<Error><Code>AccessDenied</Code></Error>`, http.StatusForbidden)
		return
	}
	if r.Header.Get("X-Amz-Date") == "" {
		http.Error(w, `<Error><Code>AccessDenied</Code></Error>`, http.StatusForbidden)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/bucket/") {
		http.Error(w, `<Error><Code>NoSuchBucket</Code></Error>`, http.StatusNotFound)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/bucket/")
	q := r.URL.Query()

	switch {
	case r.Method == http.MethodPost && q.Has("uploads"):
		id := "upload-1"
		f.uploads[id] = nil
		_, _ = io.WriteString(w, `<InitiateMultipartUploadResult><UploadId>`+id+`</UploadId></InitiateMultipartUploadResult>`)
	case r.Method == http.MethodPut && q.Get("uploadId") != "":
		n, err := strconv.Atoi(q.Get("partNumber"))
		if err != nil || n < 1 {
			http.Error(w, `<Error><Code>InvalidPart</Code></Error>`, http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(r.Body)
		for len(f.uploads[q.Get("uploadId")]) < n {
			f.uploads[q.Get("uploadId")] = append(f.uploads[q.Get("uploadId")], nil)
		}
		f.uploads[q.Get("uploadId")][n-1] = body
		w.Header().Set("ETag", fmt.Sprintf(`"etag-%d"`, n))
	case r.Method == http.MethodPost && q.Get("uploadId") != "":
		parts := f.uploads[q.Get("uploadId")]
		if len(parts) == 0 {
			http.Error(w, `<Error><Code>InvalidRequest</Code></Error>`, http.StatusBadRequest)
			return
		}
		var all []byte
		for _, p := range parts {
			all = append(all, p...)
		}
		f.objects[key] = all
		delete(f.uploads, q.Get("uploadId"))
		_, _ = io.WriteString(w, `<CompleteMultipartUploadResult><Key>`+key+`</Key></CompleteMultipartUploadResult>`)
	case r.Method == http.MethodDelete && q.Get("uploadId") != "":
		delete(f.uploads, q.Get("uploadId"))
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		if r.ContentLength >= 0 && int64(len(body)) != r.ContentLength {
			http.Error(w, `<Error><Code>IncompleteBody</Code></Error>`, http.StatusBadRequest)
			return
		}
		if got, want := r.Header.Get("X-Amz-Content-Sha256"), sha256Hex(body); got != want {
			http.Error(w, `<Error><Code>XAmzContentSHA256Mismatch</Code></Error>`, http.StatusBadRequest)
			return
		}
		f.objects[key] = body
		m := map[string]string{}
		for name, vs := range r.Header {
			if lk := strings.ToLower(name); strings.HasPrefix(lk, "x-amz-meta-") {
				m[strings.TrimPrefix(lk, "x-amz-meta-")] = vs[0]
			}
		}
		f.meta[key] = m
		w.Header().Set("ETag", `"put-etag"`)
	case r.Method == http.MethodHead:
		if _, ok := f.objects[key]; !ok {
			http.Error(w, `<Error><Code>NoSuchKey</Code></Error>`, http.StatusNotFound)
			return
		}
		writeObjectHeaders(w, key, f.objects[key], f.meta[key])
	case r.Method == http.MethodGet:
		body, ok := f.objects[key]
		if !ok {
			http.Error(w, `<Error><Code>NoSuchKey</Code></Error>`, http.StatusNotFound)
			return
		}
		writeObjectHeaders(w, key, body, f.meta[key])
		if rng := r.Header.Get("Range"); rng != "" {
			start, end, err := parseTestRange(rng, int64(len(body)))
			if err != nil {
				http.Error(w, `<Error><Code>InvalidRange</Code></Error>`, http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
			w.Header().Set("Content-Length", strconv.Itoa(int(end-start+1)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(body[start : end+1])
			return
		}
		_, _ = w.Write(body)
	case r.Method == http.MethodDelete:
		if _, ok := f.objects[key]; !ok {
			http.Error(w, `<Error><Code>NoSuchKey</Code></Error>`, http.StatusNotFound)
			return
		}
		delete(f.objects, key)
		delete(f.meta, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, `<Error><Code>MethodNotAllowed</Code></Error>`, http.StatusMethodNotAllowed)
	}
}

func writeObjectHeaders(w http.ResponseWriter, key string, body []byte, meta map[string]string) {
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", `"head-etag"`)
	w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	if sum, ok := meta["sha256"]; ok {
		w.Header().Set("x-amz-meta-sha256", sum)
	}
}

func parseTestRange(header string, size int64) (int64, int64, error) {
	spec := strings.TrimPrefix(header, "bytes=")
	parts := strings.SplitN(spec, "-", 2)
	start, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, fmt.Errorf("bad range")
	}
	end := size - 1
	if len(parts) == 2 && parts[1] != "" {
		end, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || end < start || end >= size {
			return 0, 0, fmt.Errorf("bad range")
		}
	}
	return start, end, nil
}

func newTestClient(t *testing.T) (*Client, *fakeS3) {
	t.Helper()
	fake := newFakeS3()
	srv := httptest.NewTLSServer(fake)
	t.Cleanup(srv.Close)
	c, err := New(Config{
		Endpoint:  srv.URL,
		Region:    "us-west-004",
		Bucket:    "bucket",
		AccessKey: "test-access",
		SecretKey: "test-secret",
		Client:    srv.Client(),
		Now:       func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c, fake
}

func TestConfigValidation(t *testing.T) {
	base := Config{
		Endpoint:  "https://s3.us-west-004.backblazeb2.com",
		Region:    "us-west-004",
		Bucket:    "aoyami-media",
		AccessKey: "k", SecretKey: "s",
	}
	if _, err := New(base); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	for name, mutate := range map[string]func(*Config){
		"http endpoint": func(c *Config) { c.Endpoint = "http://s3.example.com" },
		"endpoint path": func(c *Config) { c.Endpoint = "https://s3.example.com/x" },
		"no region":     func(c *Config) { c.Region = "" },
		"no bucket":     func(c *Config) { c.Bucket = "" },
		"bucket with /": func(c *Config) { c.Bucket = "a/b" },
		"no access key": func(c *Config) { c.AccessKey = "" },
		"no secret key": func(c *Config) { c.SecretKey = "" },
		"not a url":     func(c *Config) { c.Endpoint = ":::" },
	} {
		cfg := base
		mutate(&cfg)
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: config accepted, want rejection", name)
		}
	}
}

func TestPutGetHeadDelete(t *testing.T) {
	c, _ := newTestClient(t)
	ctx := context.Background()
	body := []byte("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nhalo\n")

	obj, err := c.Put(ctx, "subtitles/21/3/id/abc.vtt", strings.NewReader(string(body)), int64(len(body)), "text/vtt; charset=utf-8", map[string]string{"provider": "subdl"})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if obj.SHA256 != sha256Hex(body) {
		t.Fatalf("sha256 = %q", obj.SHA256)
	}

	head, err := c.Head(ctx, "subtitles/21/3/id/abc.vtt")
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if head.Size != int64(len(body)) || head.SHA256 != obj.SHA256 {
		t.Fatalf("head = %+v", head)
	}

	rc, got, err := c.Get(ctx, "subtitles/21/3/id/abc.vtt", nil)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	read, _ := io.ReadAll(rc)
	rc.Close()
	if string(read) != string(body) || got.SHA256 != obj.SHA256 {
		t.Fatalf("body = %q", read)
	}

	if err := c.Delete(ctx, "subtitles/21/3/id/abc.vtt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := c.Head(ctx, "subtitles/21/3/id/abc.vtt"); err != storage.ErrNotFound {
		t.Fatalf("Head after delete = %v, want ErrNotFound", err)
	}
	if err := c.Delete(ctx, "subtitles/21/3/id/abc.vtt"); err != storage.ErrNotFound {
		t.Fatalf("second Delete = %v, want ErrNotFound", err)
	}
}

func TestGetHonorsRange(t *testing.T) {
	c, _ := newTestClient(t)
	ctx := context.Background()
	body := []byte("0123456789")
	if _, err := c.Put(ctx, "artwork/poster/21/abc.jpg", strings.NewReader(string(body)), int64(len(body)), "image/jpeg", nil); err != nil {
		t.Fatalf("Put: %v", err)
	}
	rc, _, err := c.Get(ctx, "artwork/poster/21/abc.jpg", &storage.Range{Start: 2, End: 4})
	if err != nil {
		t.Fatalf("Get range: %v", err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	if string(got) != "234" {
		t.Fatalf("range body = %q, want 234", got)
	}
}

func TestPutRejectsLyingSize(t *testing.T) {
	c, fake := newTestClient(t)
	before := fake.requests
	_, err := c.Put(context.Background(), "artwork/poster/21/x.jpg", strings.NewReader("abc"), 99, "image/jpeg", nil)
	if err == nil {
		t.Fatal("Put accepted a body shorter than the declared size")
	}
	if fake.requests != before {
		t.Fatal("a rejected upload still issued a request")
	}
}

func TestPutRejectsBadKeyWithoutRequest(t *testing.T) {
	c, fake := newTestClient(t)
	before := fake.requests
	if _, err := c.Put(context.Background(), "media/../../etc/passwd", strings.NewReader("x"), 1, "text/plain", nil); err == nil {
		t.Fatal("Put accepted a traversal key")
	}
	if fake.requests != before {
		t.Fatal("a rejected key still issued a request")
	}
}

func TestPresignGet(t *testing.T) {
	c, _ := newTestClient(t)
	ctx := context.Background()

	link, err := c.PresignGet(ctx, "subtitles/21/3/id/abc.vtt", 15*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatalf("presigned URL does not parse: %v", err)
	}
	q := u.Query()
	for _, want := range []string{"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date", "X-Amz-Expires", "X-Amz-SignedHeaders", "X-Amz-Signature"} {
		if q.Get(want) == "" {
			t.Errorf("presigned URL missing %s", want)
		}
	}
	if q.Get("X-Amz-Expires") != "900" {
		t.Errorf("expires = %q, want 900", q.Get("X-Amz-Expires"))
	}
	if len(q.Get("X-Amz-Signature")) != 64 {
		t.Errorf("signature is not 64 hex chars: %q", q.Get("X-Amz-Signature"))
	}
	if u.Path != "/bucket/subtitles/21/3/id/abc.vtt" {
		t.Errorf("path = %q", u.Path)
	}

	if _, err := c.PresignGet(ctx, "subtitles/21/3/id/abc.vtt", 8*24*time.Hour); err == nil {
		t.Error("ttl above the S3 ceiling accepted")
	}
	if _, err := c.PresignGet(ctx, "subtitles/21/3/id/abc.vtt", 0); err == nil {
		t.Error("zero ttl accepted")
	}
	if _, err := c.PresignGet(ctx, "../escape", time.Minute); err == nil {
		t.Error("bad key accepted for presign")
	}
}

func TestMultipartLifecycle(t *testing.T) {
	c, _ := newTestClient(t)
	ctx := context.Background()
	key := "media/00000000-0000-0000-0000-000000000000/original.mp4"

	uploadID, err := c.StartMultipart(ctx, key, "video/mp4", map[string]string{"owner": "u1"})
	if err != nil {
		t.Fatalf("StartMultipart: %v", err)
	}
	part1 := []byte("first-part-")
	part2 := []byte("second-part")
	etag1, err := c.UploadPart(ctx, key, uploadID, 1, strings.NewReader(string(part1)), int64(len(part1)))
	if err != nil {
		t.Fatalf("UploadPart 1: %v", err)
	}
	etag2, err := c.UploadPart(ctx, key, uploadID, 2, strings.NewReader(string(part2)), int64(len(part2)))
	if err != nil {
		t.Fatalf("UploadPart 2: %v", err)
	}
	obj, err := c.CompleteMultipart(ctx, key, uploadID, []storage.Part{{Number: 1, ETag: etag1}, {Number: 2, ETag: etag2}})
	if err != nil {
		t.Fatalf("CompleteMultipart: %v", err)
	}
	if obj.Size != int64(len(part1)+len(part2)) {
		t.Fatalf("completed size = %d", obj.Size)
	}

	rc, _, err := c.Get(ctx, key, nil)
	if err != nil {
		t.Fatalf("Get after complete: %v", err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if string(got) != string(part1)+string(part2) {
		t.Fatalf("assembled body = %q", got)
	}

	// Abort is idempotent, including for an unknown upload id.
	if err := c.AbortMultipart(ctx, key, uploadID); err != nil {
		t.Fatalf("AbortMultipart: %v", err)
	}
}
