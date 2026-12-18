package b2

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aniraku/Aniraku-Backend/internal/storage"
)

const (
	service = "s3"
	// MaxSinglePut bounds a single-PUT body. Integrity needs the SHA-256
	// before the request is signed, which means buffering; 8 MiB covers
	// subtitles, artwork and small sidecars. Anything larger goes multipart
	// and is streamed part by part.
	MaxSinglePut = 8 << 20
	// maxPresignTTL is the S3 ceiling for X-Amz-Expires.
	maxPresignTTL = 7 * 24 * time.Hour
	maxErrorBody  = 4 << 10
	// defaultTimeout bounds a whole object operation. Multipart parts are
	// sized so one part fits comfortably inside it.
	defaultTimeout = 2 * time.Minute
)

// Config is the adapter configuration. Credentials come from the process
// environment via the caller; nothing here reads os.Getenv, so the storage
// package never has an opinion about where secrets live.
type Config struct {
	Endpoint  string // https://s3.<region>.backblazeb2.com, no path
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string

	// Client is optional; nil gets a default client with a bounded timeout.
	// It carries no netguard dial hook on purpose: the endpoint is operator
	// configuration, not user input, and a test server must be reachable.
	Client *http.Client
	// Now is optional; tests pin it so signatures are reproducible.
	Now func() time.Time
}

// Client is the Backblaze B2 S3-compatible adapter.
type Client struct {
	scheme    string
	host      string
	region    string
	bucket    string
	accessKey string
	secretKey string
	http      *http.Client
	now       func() time.Time
}

var _ storage.Backend = (*Client)(nil)

// New validates the configuration and returns the adapter. It fails closed:
// a half-configured adapter must not boot, because every failure mode of a
// silently misconfigured store is a request that looks authorized and is not.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("b2: endpoint is not a URL")
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("b2: endpoint must be https")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("b2: endpoint must not carry a path")
	}
	if u.RawQuery != "" {
		return nil, fmt.Errorf("b2: endpoint must not carry a query")
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		return nil, fmt.Errorf("b2: region is required")
	}
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" || len(bucket) > 63 || strings.ContainsAny(bucket, "/?# ") {
		return nil, fmt.Errorf("b2: bucket name is invalid")
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("b2: credentials are required")
	}
	c := &Client{
		scheme:    u.Scheme,
		host:      u.Host,
		region:    region,
		bucket:    bucket,
		accessKey: cfg.AccessKey,
		secretKey: cfg.SecretKey,
		http:      cfg.Client,
		now:       cfg.Now,
	}
	if c.http == nil {
		c.http = &http.Client{Timeout: defaultTimeout}
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c, nil
}

// objectURL is the path-style URL for a key. Keys are validated before they
// reach here, so the path needs no escaping and the signed canonical URI is
// exactly this string.
func (c *Client) objectURL(key string) string {
	return c.scheme + "://" + c.host + "/" + c.bucket + "/" + key
}

func (c *Client) newRequest(ctx context.Context, method, key string, query url.Values, body []byte, contentType string, meta map[string]string) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	u := c.objectURL(key)
	if query != nil {
		u += "?" + canonicalQuery(query)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = int64(len(body))
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range meta {
		req.Header.Set("x-amz-meta-"+k, v)
	}
	return req, nil
}

// signHeader applies SigV4 header authentication. The payload hash is the hex
// SHA-256 of the body (or the empty-payload hash), so B2 rejects a body that
// was altered in flight.
func (c *Client) signHeader(req *http.Request, payloadHash string, t time.Time) {
	req.Header.Set("X-Amz-Date", t.Format(amzTimeFormat))
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	headers := map[string]string{"host": req.URL.Host}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		headers["content-type"] = trimHeaderValue(ct)
	}
	for k, vs := range req.Header {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "x-amz-meta-") {
			headers[lk] = trimHeaderValue(strings.Join(vs, ","))
		}
	}
	headers["x-amz-content-sha256"] = payloadHash
	headers["x-amz-date"] = req.Header.Get("X-Amz-Date")

	signed := make([]string, 0, len(headers))
	for k := range headers {
		signed = append(signed, k)
	}
	sort.Strings(signed)

	creq := canonicalRequest(req.Method, uriEncode(req.URL.Path, false),
		canonicalQuery(req.URL.Query()), headers, signed, payloadHash)
	sig := sign(c.secretKey, t, c.region, service, creq)
	req.Header.Set("Authorization", fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		algorithm, c.accessKey, credentialScope(t, c.region, service), strings.Join(signed, ";"), sig))
}

// PresignGet returns a query-signed GET URL. The client fetches bytes straight
// from B2, so this service never proxies media. ttl is clamped to the S3
// ceiling at 7 days; callers set much shorter lifetimes (see storage callers).
func (c *Client) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 || ttl > maxPresignTTL {
		return "", fmt.Errorf("b2: presign ttl out of range")
	}
	t := c.now()
	q := url.Values{}
	q.Set("X-Amz-Algorithm", algorithm)
	q.Set("X-Amz-Credential", c.accessKey+"/"+credentialScope(t, c.region, service))
	q.Set("X-Amz-Date", t.Format(amzTimeFormat))
	q.Set("X-Amz-Expires", strconv.Itoa(int(ttl.Seconds())))
	q.Set("X-Amz-SignedHeaders", "host")

	headers := map[string]string{"host": c.host}
	creq := canonicalRequest(http.MethodGet, uriEncode("/"+c.bucket+"/"+key, false),
		canonicalQuery(q), headers, []string{"host"}, unsignedPayload)
	sig := sign(c.secretKey, t, c.region, service, creq)
	return c.objectURL(key) + "?" + canonicalQuery(q) + "&X-Amz-Signature=" + sig, nil
}

// Put stores one object. The body is hashed before signing, which is why the
// size is bounded; a caller with a larger body uses multipart.
func (c *Client) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string, meta map[string]string) (storage.Object, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return storage.Object{}, err
	}
	body, err := io.ReadAll(io.LimitReader(r, MaxSinglePut+1))
	if err != nil {
		return storage.Object{}, fmt.Errorf("b2: read body: %w", err)
	}
	if len(body) > MaxSinglePut {
		return storage.Object{}, fmt.Errorf("b2: body exceeds %d bytes, use multipart", MaxSinglePut)
	}
	if size >= 0 && int64(len(body)) != size {
		return storage.Object{}, fmt.Errorf("b2: body is %d bytes, declared %d", len(body), size)
	}
	sum := sha256Hex(body)

	req, err := c.newRequest(ctx, http.MethodPut, key, nil, body, contentType, withSHA(meta, sum))
	if err != nil {
		return storage.Object{}, err
	}
	c.signHeader(req, sum, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return storage.Object{}, fmt.Errorf("b2: put: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return storage.Object{}, c.providerError("put", key, resp)
	}
	return storage.Object{
		Key:         key,
		ETag:        strings.Trim(resp.Header.Get("ETag"), `"`),
		ContentType: contentType,
		SHA256:      sum,
		Size:        int64(len(body)),
	}, nil
}

// Get returns a streaming body and the object metadata. rng is passed through
// as an HTTP Range header, so B2 serves the slice and this process never reads
// a whole file.
func (c *Client) Get(ctx context.Context, key string, rng *storage.Range) (io.ReadCloser, storage.Object, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return nil, storage.Object{}, err
	}
	req, err := c.newRequest(ctx, http.MethodGet, key, nil, nil, "", nil)
	if err != nil {
		return nil, storage.Object{}, err
	}
	if rng != nil {
		if rng.Start < 0 || (rng.End >= 0 && rng.End < rng.Start) {
			return nil, storage.Object{}, fmt.Errorf("b2: invalid range")
		}
		req.Header.Set("Range", formatRange(*rng))
	}
	c.signHeader(req, emptyPayload, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, storage.Object{}, fmt.Errorf("b2: get: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, storage.Object{}, storage.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		err := c.providerError("get", key, resp)
		resp.Body.Close()
		return nil, storage.Object{}, err
	}
	return resp.Body, objectFromHeaders(key, resp.Header), nil
}

// Head reads metadata only. This is the integrity check: size and the
// x-amz-meta-sha256 the uploader declared.
func (c *Client) Head(ctx context.Context, key string) (storage.Object, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return storage.Object{}, err
	}
	req, err := c.newRequest(ctx, http.MethodHead, key, nil, nil, "", nil)
	if err != nil {
		return storage.Object{}, err
	}
	c.signHeader(req, emptyPayload, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return storage.Object{}, fmt.Errorf("b2: head: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return storage.Object{}, storage.ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return storage.Object{}, c.providerError("head", key, resp)
	}
	return objectFromHeaders(key, resp.Header), nil
}

// Delete removes an object. A missing object is ErrNotFound, so a caller can
// distinguish "already gone" from "the delete failed".
func (c *Client) Delete(ctx context.Context, key string) error {
	if _, err := storage.CheckKey(key); err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodDelete, key, nil, nil, "", nil)
	if err != nil {
		return err
	}
	c.signHeader(req, emptyPayload, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("b2: delete: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return storage.ErrNotFound
	default:
		return c.providerError("delete", key, resp)
	}
}

func (c *Client) StartMultipart(ctx context.Context, key, contentType string, meta map[string]string) (string, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return "", err
	}
	req, err := c.newRequest(ctx, http.MethodPost, key, url.Values{"uploads": {""}}, nil, contentType, meta)
	if err != nil {
		return "", err
	}
	c.signHeader(req, emptyPayload, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("b2: start multipart: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", c.providerError("start multipart", key, resp)
	}
	var out struct {
		UploadID string `xml:"UploadId"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out); err != nil {
		return "", fmt.Errorf("b2: decode initiate response: %w", err)
	}
	if out.UploadID == "" {
		return "", fmt.Errorf("b2: initiate response carried no upload id")
	}
	return out.UploadID, nil
}

func (c *Client) UploadPart(ctx context.Context, key, uploadID string, number int, r io.Reader, size int64) (string, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return "", err
	}
	if uploadID == "" || number < 1 || number > 10000 {
		return "", fmt.Errorf("b2: invalid part request")
	}
	body, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("b2: read part: %w", err)
	}
	if size >= 0 && int64(len(body)) != size {
		return "", fmt.Errorf("b2: part is %d bytes, declared %d", len(body), size)
	}
	sum := sha256Hex(body)
	q := url.Values{"partNumber": {strconv.Itoa(number)}, "uploadId": {uploadID}}
	req, err := c.newRequest(ctx, http.MethodPut, key, q, body, "", nil)
	if err != nil {
		return "", err
	}
	c.signHeader(req, sum, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("b2: upload part: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", c.providerError("upload part", key, resp)
	}
	etag := strings.Trim(resp.Header.Get("ETag"), `"`)
	if etag == "" {
		return "", fmt.Errorf("b2: part response carried no ETag")
	}
	return etag, nil
}

func (c *Client) CompleteMultipart(ctx context.Context, key, uploadID string, parts []storage.Part) (storage.Object, error) {
	if _, err := storage.CheckKey(key); err != nil {
		return storage.Object{}, err
	}
	if uploadID == "" || len(parts) == 0 {
		return storage.Object{}, fmt.Errorf("b2: incomplete part list")
	}
	type xmlPart struct {
		Number int    `xml:"PartNumber"`
		ETag   string `xml:"ETag"`
	}
	payload := struct {
		XMLName xml.Name  `xml:"CompleteMultipartUpload"`
		Parts   []xmlPart `xml:"Part"`
	}{}
	for _, p := range parts {
		payload.Parts = append(payload.Parts, xmlPart{Number: p.Number, ETag: `"` + strings.Trim(p.ETag, `"`) + `"`})
	}
	body, err := xml.Marshal(payload)
	if err != nil {
		return storage.Object{}, fmt.Errorf("b2: encode complete request: %w", err)
	}
	q := url.Values{"uploadId": {uploadID}}
	req, err := c.newRequest(ctx, http.MethodPost, key, q, body, "application/xml", nil)
	if err != nil {
		return storage.Object{}, err
	}
	c.signHeader(req, sha256Hex(body), c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return storage.Object{}, fmt.Errorf("b2: complete multipart: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return storage.Object{}, c.providerError("complete multipart", key, resp)
	}
	// The complete response is not a reliable metadata source (size and hash
	// live on the object), so read them back once.
	return c.Head(ctx, key)
}

func (c *Client) AbortMultipart(ctx context.Context, key, uploadID string) error {
	if _, err := storage.CheckKey(key); err != nil {
		return err
	}
	if uploadID == "" {
		return fmt.Errorf("b2: empty upload id")
	}
	req, err := c.newRequest(ctx, http.MethodDelete, key, url.Values{"uploadId": {uploadID}}, nil, "", nil)
	if err != nil {
		return err
	}
	c.signHeader(req, emptyPayload, c.now())
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("b2: abort multipart: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return c.providerError("abort multipart", key, resp)
}

// providerError turns an S3 error body into a stable error. It never includes
// the URL: a presigned query would leak a signature into logs, and a header
// signed request would leak nothing useful anyway.
func (c *Client) providerError(op, key string, resp *http.Response) error {
	var parsed struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	_ = xml.Unmarshal(raw, &parsed)
	if resp.StatusCode == http.StatusNotFound {
		return storage.ErrNotFound
	}
	code := parsed.Code
	if code == "" {
		code = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("b2: %s %s: %s (status %d)", op, key, code, resp.StatusCode)
}

func objectFromHeaders(key string, h http.Header) storage.Object {
	size, _ := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	modified, _ := http.ParseTime(h.Get("Last-Modified"))
	return storage.Object{
		Key:         key,
		ETag:        strings.Trim(h.Get("ETag"), `"`),
		ContentType: h.Get("Content-Type"),
		SHA256:      h.Get("x-amz-meta-sha256"),
		Size:        size,
		Modified:    modified,
	}
}

func withSHA(meta map[string]string, sum string) map[string]string {
	out := make(map[string]string, len(meta)+1)
	for k, v := range meta {
		out[strings.ToLower(k)] = v
	}
	out["sha256"] = sum
	return out
}

func formatRange(r storage.Range) string {
	if r.End < 0 {
		return fmt.Sprintf("bytes=%d-", r.Start)
	}
	return fmt.Sprintf("bytes=%d-%d", r.Start, r.End)
}
