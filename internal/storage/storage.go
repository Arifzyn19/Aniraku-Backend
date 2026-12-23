// Package storage defines the object-storage boundary for this service. The
// backend keeps no media of its own today; this is the adapter surface a
// provider (Backblaze B2 through its S3-compatible API) implements, and the
// seam a test fake replaces so nothing in unit tests touches the network.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// Object describes one stored object. SHA256 is the hex digest of its bytes:
// it is the integrity contract, the dedupe key, and the reason a client can
// verify what it downloaded.
type Object struct {
	Key         string
	ETag        string
	ContentType string
	SHA256      string
	Size        int64
	Modified    time.Time
}

// Range is a byte range for a GET. End is inclusive; End < 0 means "to the
// end of the object". A nil Range reads the whole object.
type Range struct {
	Start int64
	End   int64
}

// Part is one completed multipart part.
type Part struct {
	Number int
	ETag   string
}

// ErrNotFound is returned by any operation whose object does not exist, so a
// handler can answer 404 without parsing provider errors.
var ErrNotFound = errors.New("storage: object not found")

// Backend is the whole provider surface. It is deliberately small and
// streaming: no method returns a whole media body, and no method accepts an
// ACL (buckets stay private, so there is nothing for a caller to set).
type Backend interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string, meta map[string]string) (Object, error)
	Get(ctx context.Context, key string, rng *Range) (io.ReadCloser, Object, error)
	Head(ctx context.Context, key string) (Object, error)
	Delete(ctx context.Context, key string) error
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)

	StartMultipart(ctx context.Context, key, contentType string, meta map[string]string) (string, error)
	UploadPart(ctx context.Context, key, uploadID string, number int, r io.Reader, size int64) (string, error)
	CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) (Object, error)
	AbortMultipart(ctx context.Context, key, uploadID string) error
}

// Object kinds. The key prefix is derived from the kind, so a caller cannot
// place a video under subtitles/ or smuggle a path outside its namespace.
const (
	KindVideo    = "video"
	KindSubtitle = "subtitle"
	KindArtwork  = "artwork"
)

var kindPrefix = map[string]string{
	KindVideo:    "media/",
	KindSubtitle: "subtitles/",
	KindArtwork:  "artwork/",
}

// maxKeyLen keeps keys comfortably inside the S3 1024-byte limit while still
// bounding what a request can make us sign.
const maxKeyLen = 512

// keyChars is the only alphabet a stored key may use. It excludes percent,
// spaces, and anything that needs escaping, so the signed canonical URI is
// the path itself and two encoders cannot disagree about it.
var keyChars = regexp.MustCompile(`^[a-z0-9][a-z0-9/_.-]*$`)

// CheckKey validates a server-generated object key and returns its kind.
// Every storage operation calls this before signing or writing: a key is
// never taken from a request body or query string, and this check is what
// makes that rule enforceable rather than aspirational.
func CheckKey(key string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("storage: empty key")
	}
	if len(key) > maxKeyLen {
		return "", fmt.Errorf("storage: key longer than %d bytes", maxKeyLen)
	}
	if !keyChars.MatchString(key) {
		return "", fmt.Errorf("storage: key has characters outside [a-z0-9/_.-]")
	}
	if strings.Contains(key, "..") || strings.Contains(key, "//") ||
		strings.HasSuffix(key, "/") || strings.HasSuffix(key, ".") {
		return "", fmt.Errorf("storage: key is not a clean path")
	}
	for kind, prefix := range kindPrefix {
		if strings.HasPrefix(key, prefix) {
			// Reject a bare prefix ("media/") and a segment that is just dots.
			if rest := strings.TrimPrefix(key, prefix); rest == "" {
				return "", fmt.Errorf("storage: key is only a namespace")
			}
			return kind, nil
		}
	}
	return "", fmt.Errorf("storage: key must start with one of media/, subtitles/, artwork/")
}

// KeyFor builds a key from a kind namespace and already-safe segments. It
// validates the result, so a caller that feeds it an id containing "../" gets
// an error instead of a signed path.
func KeyFor(kind string, segments ...string) (string, error) {
	prefix, ok := kindPrefix[kind]
	if !ok {
		return "", fmt.Errorf("storage: unknown kind %q", kind)
	}
	key := prefix + strings.Join(segments, "/")
	if _, err := CheckKey(key); err != nil {
		return "", err
	}
	return key, nil
}
