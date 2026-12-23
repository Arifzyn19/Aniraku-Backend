package b2

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestSignatureMatchesAWSTestSuite replays the official SigV4 test suite's
// "get-vanilla" case (vendored by botocore at
// tests/unit/auth/aws4_testsuite/get-vanilla). The canonical request and the
// expected signature are the suite's own bytes, so this fails the moment the
// hand-rolled signing drifts.
func TestSignatureMatchesAWSTestSuite(t *testing.T) {
	at := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)

	wantCanonical := "GET\n/\n\n" +
		"host:example.amazonaws.com\n" +
		"x-amz-date:20150830T123600Z\n\n" +
		"host;x-amz-date\n" +
		emptyPayload

	headers := map[string]string{
		"host":       "example.amazonaws.com",
		"x-amz-date": "20150830T123600Z",
	}
	got := canonicalRequest("GET", "/", "", headers, []string{"host", "x-amz-date"}, emptyPayload)
	if got != wantCanonical {
		t.Fatalf("canonical request drifted:\n got:\n%s\nwant:\n%s", got, wantCanonical)
	}

	const wantSig = "5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"
	if sig := sign("wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", at, "us-east-1", "service", got); sig != wantSig {
		t.Fatalf("signature = %s, want %s", sig, wantSig)
	}
}

// TestCanonicalQuerySortsAndEncodes pins the two rules that are easy to get
// subtly wrong: keys are sorted after encoding, and the credential slash is
// percent-encoded.
func TestCanonicalQuerySortsAndEncodes(t *testing.T) {
	q := url.Values{
		"uploadId":   {"b/c"},
		"partNumber": {"2"},
		"uploads":    {""},
	}
	got := canonicalQuery(q)
	want := "partNumber=2&uploadId=b%2Fc&uploads="
	if got != want {
		t.Fatalf("canonicalQuery = %q, want %q", got, want)
	}
}

func TestURIEncodePreservesPathSlashes(t *testing.T) {
	if got := uriEncode("/bucket/a b/c", false); got != "/bucket/a%20b/c" {
		t.Fatalf("path encoding = %q", got)
	}
	if got := uriEncode("a/b", true); got != "a%2Fb" {
		t.Fatalf("query encoding = %q", got)
	}
	if got := uriEncode("a~b-c_d.e", false); got != "a~b-c_d.e" {
		t.Fatalf("unreserved characters changed: %q", got)
	}
}

// TestSignatureDependsOnEveryInput guards against a constant accidentally
// falling out of the canonical request.
func TestSignatureDependsOnEveryInput(t *testing.T) {
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	headers := map[string]string{"host": "examplebucket.s3.amazonaws.com"}
	q := url.Values{"X-Amz-Date": {"20130524T000000Z"}}
	base := canonicalRequest("GET", "/k", canonicalQuery(q), headers, []string{"host"}, unsignedPayload)
	first := sign("secret", at, "us-east-1", "s3", base)
	if len(first) != 64 || strings.Contains(first, "placeholder") {
		t.Fatalf("signature is not a hex digest: %q", first)
	}
	for _, variant := range []string{
		canonicalRequest("PUT", "/k", canonicalQuery(q), headers, []string{"host"}, unsignedPayload),
		canonicalRequest("GET", "/k2", canonicalQuery(q), headers, []string{"host"}, unsignedPayload),
		canonicalRequest("GET", "/k", canonicalQuery(q), headers, []string{"host"}, emptyPayload),
	} {
		if sign("secret", at, "us-east-1", "s3", variant) == first {
			t.Fatal("signature did not change when the request changed")
		}
	}
}
