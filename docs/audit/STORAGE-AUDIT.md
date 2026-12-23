# Cloud-first storage audit (B2 / S3) — Phase A

Audited at `846e69b`, source only. Verdict: **there is no object storage in
this service, and no code path that writes a byte of media.** Every required
component is new work; nothing exists to extend. This page records what is
there, what the proposed additions cost, and the decisions that must be
answered before any code is written.

## What exists today

| Area | Reality |
|:--|:--|
| Object storage | None. No `aws-sdk`, no S3/B2 client, no `minio`, no bucket reference anywhere in `go.mod` or the code. |
| Uploads | None. No `multipart`, no `FormFile`, no admin upload handler, no `PUT`/`POST` media route. The only `POST` bodies are small JSON (`Stream`, `ANIRAKU_*` admin, account writes) capped at 4 KiB. |
| Video files | Never stored, never produced. `/api/v1/proxy` and `/api/v1/download` stream bytes from third-party provider CDNs; `download` caps at `downloadMaxBytes` 200 MiB. `/api/v1/stream` and `/api/v1/servers` return provider URLs. |
| Database | Supabase PostgREST only, per-request JWT, RLS is the boundary. No SQL, no ORM, no migrations in the repo (`supabase/config.toml` is CLI boilerplate; there is no `supabase/migrations/`). Schema is external. |
| Secrets | `ANIRAKU_*` env + viper config. Existing precedent for a binary secret: `PROXY_LINK_KEY` (32-byte hex, AES-256-GCM sealed proxy links). |
| Signed URLs | Only the sealed `/api/v1/proxy?k=` token (`proxylink.go`): AES-GCM over `{u,h,e}`, 6 h TTL, clamped to upstream token lifetime. It is a *proxy* link, not a provider presigned URL. |
| Admin surface | `GET /api/v1/admin/stats`, `GET /api/v1/metrics` behind `auth.RequireAdmin`. No dashboard UI; the service is a pure JSON API. |
| Range requests | Handled by passing upstream `Range`/`206`/`Accept-Ranges` through the proxy. Nothing serves ranges from local storage because nothing is stored. |
| Integrity | No checksums. `crypto/sha256` is used nowhere for content. |

## The scope question that blocks everything

The request says "2–5 TB" and "media variants". Today Aoyami owns **no
content**: catalog metadata is AniList/AniZip/TMDB, video is provider CDN HLS,
images are AniZip/TMDB URLs. A 2–5 TB bucket therefore implies a new product
decision, not a refactor: *which files do we host, who uploads them, and under
what rights?*

Three distinguishable scopes, in ascending cost:

1. **Derived assets only** (subtitles, artwork, cached posters/logos).
   Megabytes, not terabytes. No legal question: these are small sidecars we
   fetch and re-serve for playback, not video.
2. **User-owned library** (a user uploads their own files, plays them back).
   Needs per-object ownership, quotas, and a delete/retention policy; the
   storage numbers become per-user.
3. **Service-hosted video library** (we host anime episodes and stream them
   to every client). This is the only scope where 2–5 TB of video is real, and
   it is a licensing decision that no code can settle — the backend currently
   deliberately never touches video bytes for exactly that reason.

The proposed schema below covers all three (`storage_objects.kind`,
`owner_id`) so the phase does not have to be redone, but **no upload path will
be implemented until the scope is chosen**.

## Constraint conflict to note

"Never proxy complete video files through the Go backend" is already the rule
for provider playback (clients fetch provider HLS directly; the proxy only
rewrites playlists and small segments). The existing `/api/v1/download`
*does* stream a provider file through the backend, capped at 200 MiB, for
explicit user downloads. Storage media must not reuse that route: B2 objects
are served by presigned GET direct from B2.

## Proposed design (nothing implemented)

### Provider abstraction

`internal/storage` with one interface, one implementation:

```go
type Backend interface {
    Put(ctx context.Context, key string, r io.Reader, size int64, contentType string, meta map[string]string) (Object, error)
    Get(ctx context.Context, key string, rng *Range) (io.ReadCloser, Object, error)
    Head(ctx context.Context, key string) (Object, error)
    Delete(ctx context.Context, key string) error
    PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
    StartMultipart(ctx context.Context, key string, contentType string, meta map[string]string) (uploadID string, err error)
    UploadPart(ctx context.Context, key, uploadID string, n int, r io.Reader, size int64) (etag string, err error)
    CompleteMultipart(ctx context.Context, key, uploadID string, parts []Part) (Object, error)
    AbortMultipart(ctx context.Context, key, uploadID string) error
}
```

An interface with one implementation is normally a smell; here it is the
adapter boundary the requirement asks for and the thing the test fake
replaces (no network in unit tests).

### B2 S3 adapter, without an SDK

B2 exposes an S3-compatible API; the only hard part is AWS SigV4. That is
~200 lines of `crypto/hmac` + `crypto/sha256` + `net/http` with published test
vectors, versus `aws-sdk-go-v2` (three modules, a credential provider chain
and config loader this service does not need). Recommendation: **hand-rolled
SigV4 in `internal/storage/b2`, pinned by the AWS SigV4 test vectors**, no new
dependency. If the team prefers the SDK, that is a one-file swap behind the
interface — say so before implementation.

Key facts the adapter depends on: endpoint
`https://s3.<region>.backblazeb2.com`, path-style addressing
(`/<bucket>/<key>`), region-scoped signing, `UNSIGNED-PAYLOAD` acceptable over
TLS, `x-amz-content-sha256` for integrity, native `Range` and
`x-amz-meta-*` support.

### Presigned URLs vs the existing sealed link

| Option | Pros | Cons |
|:--|:--|:--|
| B2 presigned GET (SigV4 query auth) | bytes leave B2 directly, no backend egress, native Range, no Go in the media path | TTL is fixed at mint time; revocation only by deleting/rotating the object; URL is a bearer token |
| Existing `?k=` sealed proxy link | already deployed, 6 h, header sealing, works for providers | every byte flows through the Go proxy — explicitly forbidden for video |

Decision: **presigned for B2 objects**, sealed link stays for provider media.
Presigned TTL is bounded per kind (e.g. subtitle 15 min, video 30 min) and
minted only after authorization.

### Key format and validation

```
subtitles/{anilist_id}/{episode}/{lang}/{sha256-prefix}.vtt
artwork/{kind}/{anilist_id}/{sha256-prefix}.{ext}
media/{owner_id}/{object_id}/original.{ext}
media/{owner_id}/{object_id}/{variant}.m3u8
```

Validation on every key, before signing or writing: lowercase ASCII
`[a-z0-9][a-z0-9/_.-]*`, no `..`, no `//`, no leading `/`, no trailing `/`,
no control chars, max 512 bytes, and a per-kind prefix allowlist. Keys are
server-generated; a client-supplied key is never accepted.

### Integrity

SHA-256 is computed while streaming the upload (single pass, `io.TeeReader`),
sent as `x-amz-content-sha256`, stored in `x-amz-meta-sha256` and in
`storage_objects.sha256`. Verification = `HEAD`, compare metadata and length;
a mismatch marks the row `corrupt` and the object is re-fetched, never served.
Size is required up front (B2 needs `Content-Length`), so unknown-length
uploads must be buffered to a temp file first — accepted, with the temp file
bounded by a per-upload quota.

### Multipart and recovery

Multipart for anything above 100 MiB, part size fixed at 64 MiB. Upload state
lives in `storage_uploads` (upload id, key, part size, completed parts with
etags, sha256, status). Recovery = resume from the stored part list; abort +
retry = `AbortMultipart` then a fresh attempt, and an orphan sweeper aborts
upload ids older than 24 h. This is the only place upload state is persisted,
and it is small.

### Proposed migrations (cannot be applied from this repo)

Supplied as `supabase/migrations/*.sql` for the schema owner to apply —
additive only, RLS enabled on every table, no policy for anon:

| Table | Purpose | Key columns |
|:--|:--|:--|
| `storage_objects` | one row per object | `id uuid pk`, `bucket`, `object_key unique`, `kind` (`video/subtitle/artwork`), `sha256`, `size_bytes`, `content_type`, `owner_id uuid null`, `source`, `created_at`, `updated_at`, `deleted_at null` |
| `storage_variants` | renditions of a video object | `id`, `object_id fk`, `variant` (`original/hls_1080p/...`), `object_key`, `width`, `height`, `bitrate`, `created_at` |
| `storage_uploads` | in-flight multipart | `id`, `object_key`, `upload_id`, `part_size`, `parts jsonb`, `sha256`, `status`, `expires_at`, `created_at` |
| `storage_usage` | view over `storage_objects` | totals per `owner_id`/`kind`, for quotas and the admin metric |

RLS: owner-scoped select for `owner_id = auth.uid()`; `kind='artwork'` and
`kind='subtitle'` rows readable by `authenticated`; no policy for anonymous.
The service never needs the service-role key for storage metadata: writes ride
the caller's JWT, and only a background sweeper would need a privileged path —
that gets the same `supabase_rls_test.go` treatment as `notify.go`.

### Admin API (additive)

`GET /api/v1/admin/storage/usage` (counts, bytes by kind/owner),
`GET /api/v1/admin/storage/orphans` (B2 listing minus `storage_objects`,
bounded page size), `DELETE /api/v1/admin/storage/objects/{id}` (soft delete
then async hard delete), `POST /api/v1/admin/storage/verify/{id}`. All behind
`RequireAdmin`; no credentials in any response, signed URLs never logged.

## Phased plan

| Phase | Scope | Gate |
|:--|:--|:--|
| A | this audit | approval + the 5 decisions below |
| B | **done** — `internal/storage` interface + B2 SigV4 adapter + presign + key validation + unit tests with a fake server (AWS test-suite vector, key rejection table) | B2 credentials for a live check |
| C | migrations proposal + `storage_objects`/`storage_variants` reads/writes on the caller's JWT | migration owner |
| D | upload path: single PUT + multipart + `storage_uploads` recovery + SHA-256 + size/temp bounds | scope decision (what is uploaded) |
| E | presigned playback: mint after auth, TTL policy, Range verified against real B2, HEAD-verify size/hash before serving | D |
| F | subtitle/artwork storage on top of D (small objects, no multipart) | subtitle project |
| G | admin usage/orphan/verify endpoints + sweeper + metrics | E |
| H | Android: play presigned URLs directly, no new backend route | app repo decision |

Android work is not in this repository (`Aoyami-App` is a separate repo and
currently talks to a different gateway); it is phase H, out of scope for this
backend audit.

## Security notes (for the phases above)

- Credentials only in env/viper; never in a response, never logged, never in a
  URL. The adapter redacts `Authorization`/`X-Amz-*`/query signatures in any
  error it returns.
- Bucket stays private; the adapter sends no ACL headers at all, and a test
  asserts no request ever carries `x-amz-acl`.
- Signed URL minting requires an authenticated caller and a row the caller may
  read; nothing signs a key straight from a request parameter.
- Deletion is soft then hard, with `storage_objects` as the index — never a
  blind B2 `DeleteObject` from a request.
- Uploads: size quota per owner, Content-Type allowlist, extension-to-MIME
  check, and the resulting object is never served under a
  `text/html`-renderable type.

## Open questions (answer before Phase B)

1. **What is stored?** Derived assets only / user-owned library / service-hosted
   video. This decides whether 2–5 TB is real and whether the upload path
   exists at all.
2. **B2 account details**: region endpoint, bucket name(s), key scope
   (read+write vs presign-only), and permission to create private buckets.
3. **Migration ownership**: who applies `supabase/migrations/*.sql`, and is
   there a disposable project to test policies against?
4. **Presigned TTL policy**: subtitle 15 min / video 30 min proposed; a client
   that caches a URL past TTL gets 403 by design.
5. **Client**: is `Aoyami-App` the consumer of these routes, given it currently
   targets the Dongha gateway instead of this backend?

## Known limitations of this audit

- No B2 account was touched; endpoint/region/permission facts are unverified.
- SigV4-by-hand is implemented and pinned by the official `get-vanilla` test
  vector; the fake-S3 tests cover the request lifecycle but not a live B2
  endpoint, chunked signing, clock skew, or retry behaviour on 5xx.
- Cost figures for 2–5 TB are not estimated here — that is a B2 pricing lookup,
  not a code fact.
