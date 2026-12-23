package b2

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
	"time"
)

// AWS Signature Version 4, implemented against the published signing
// algorithm with no SDK. Two request shapes are needed:
//
//   - header auth, for PUT/GET/HEAD/DELETE/multipart (credentials never leave
//     the process, the URL carries no signature);
//   - query auth ("presigned GET"), for handing a client a time-limited URL
//     that B2 serves directly, without this service in the byte path.
//
// The adapter signs S3 only, but the service/region/date are parameters so the
// published AWS examples can be replayed as tests.

const (
	algorithm       = "AWS4-HMAC-SHA256"
	unsignedPayload = "UNSIGNED-PAYLOAD"
	amzTimeFormat   = "20060102T150405Z"
	amzDateFormat   = "20060102"
	emptyPayload    = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

func hmacSHA256(key []byte, msg string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(msg))
	return h.Sum(nil)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// signingKey is the AWS4 derived key: date, region, service, then the literal
// "aws4_request" terminator.
func signingKey(secret, date, region, service string) []byte {
	k := hmacSHA256([]byte("AWS4"+secret), date)
	k = hmacSHA256(k, region)
	k = hmacSHA256(k, service)
	return hmacSHA256(k, "aws4_request")
}

// uriEncode is RFC 3986 escaping as SigV4 defines it: unreserved characters
// stay, everything else becomes %XX with uppercase hex. Slashes are escaped in
// query components and preserved in the canonical path.
func uriEncode(s string, encodeSlash bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && !encodeSlash:
			b.WriteByte(c)
		default:
			const hexDigits = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&0x0f])
		}
	}
	return b.String()
}

// canonicalQuery renders url.Values the way SigV4 requires: keys sorted, then
// encoded key, '=', encoded value, joined with '&'. Repeated keys are sorted
// by value.
func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	type kv struct{ k, v string }
	pairs := make([]kv, 0, len(q))
	for k, vs := range q {
		ek := uriEncode(k, true)
		for _, v := range vs {
			pairs = append(pairs, kv{ek, uriEncode(v, true)})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k != pairs[j].k {
			return pairs[i].k < pairs[j].k
		}
		return pairs[i].v < pairs[j].v
	})
	var b strings.Builder
	for i, p := range pairs {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(p.k)
		b.WriteByte('=')
		b.WriteString(p.v)
	}
	return b.String()
}

// canonicalRequest assembles the string that is actually signed. signed holds
// lowercased header names in sorted order; headers maps them to their already
// normalized values.
func canonicalRequest(method, canonicalURI, query string, headers map[string]string, signed []string, payloadHash string) string {
	var b strings.Builder
	b.WriteString(method)
	b.WriteByte('\n')
	b.WriteString(canonicalURI)
	b.WriteByte('\n')
	b.WriteString(query)
	b.WriteByte('\n')
	for _, h := range signed {
		b.WriteString(h)
		b.WriteByte(':')
		b.WriteString(headers[h])
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(strings.Join(signed, ";"))
	b.WriteByte('\n')
	b.WriteString(payloadHash)
	return b.String()
}

// stringToSign builds the second signing stage: algorithm, request timestamp,
// credential scope, and the hash of the canonical request.
func stringToSign(t time.Time, region, service, canonicalReq string) string {
	scope := t.Format(amzDateFormat) + "/" + region + "/" + service + "/aws4_request"
	return algorithm + "\n" + t.Format(amzTimeFormat) + "\n" + scope + "\n" + sha256Hex([]byte(canonicalReq))
}

// sign completes both signing stages for a canonical request.
func sign(secret string, t time.Time, region, service, canonicalReq string) string {
	key := signingKey(secret, t.Format(amzDateFormat), region, service)
	return hex.EncodeToString(hmacSHA256(key, stringToSign(t, region, service, canonicalReq)))
}

// credentialScope is the scope segment embedded in X-Amz-Credential.
func credentialScope(t time.Time, region, service string) string {
	return t.Format(amzDateFormat) + "/" + region + "/" + service + "/aws4_request"
}

// trimHeaderValue collapses the whitespace runs SigV4 normalizes away.
func trimHeaderValue(v string) string {
	return strings.Join(strings.Fields(v), " ")
}
