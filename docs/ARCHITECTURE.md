# Aniraku Backend: Architecture

Single Go binary: Chi v5 router, Zerolog, Supabase JWT/JWKS, provider-based playback resolution, hardened media proxy. No Node/Python sidecar in the request path. The authoritative runtime facts are `go.mod`, `internal/api/router.go` and `internal/streaming/manager.go`; this document describes them, not a target design.

Baseline audit for commit `14adc9a`: `docs/audit/BASELINE.md`.

```
Client (web / Android)
   │  Bearer JWT (Supabase)
   ▼
Chi router ─ RealIP → CleanPath → RequestID → Recover → Logging → SecurityHeaders → CORS → InternalToken
   │
   ├─ public group:       rate limit → gzip(JSON) → handler
   ├─ authenticated:      rate limit → gzip(JSON) → JWT → handler
   └─ admin:              rate limit → gzip(JSON) → JWT → RequireAdmin → handler
   │
   ├── internal/api/v1/catalog.go      AniList ⇄ AniZip ⇄ TMDB
   ├── internal/api/v1/proxy.go        uTLS media proxy · HLS rewrite · download
   ├── internal/api/v1/account.go      progress · favorites · settings · notifications
   ├── internal/api/v1/importexport.go MAL/AniList import, export, sync
   └── internal/streaming              provider fan-out · resolver · probes
```

## Package responsibilities

| Package | Owns | Must not own |
|---|---|---|
| `cmd/aniraku-server` | flags, config load, logger, `http.Server`, signal shutdown | business rules |
| `internal/api` | router construction, middleware order, route groups, pprof mount | provider or Supabase logic |
| `internal/api/middleware` | RealIP, request ID, recover, logging, security headers, CORS, rate limit, optional internal token | auth decisions |
| `internal/api/v1` | HTTP handlers, response/error mapping, Supabase request construction, proxy gate | concrete provider internals |
| `internal/auth` | JWT verification, JWKS refresh, admin RPC gate | routing or account data |
| `internal/streaming` | provider contract, registry, fan-out, resolver, probes, provider adapters | HTTP status codes or JSON shapes |
| `internal/netguard` | dial-time IP guard, no-redirect policy, guarded client factory | allowlist policy |
| `internal/config` | typed config, defaults, env overrides | runtime validation of upstreams |
| `internal/core` | shared models/errors | transport or vendor SDKs |
| `internal/metadata/*`, `internal/tmdb` | external metadata adapters and normalization | routing or auth |
| `supabase/` | local Supabase CLI config only; schema/RLS/RPC live outside this repo | application code |

## Dependency direction

- Handlers depend on `streaming.Manager`, `auth`, `config` and adapter packages; providers never import `internal/api`.
- `internal/streaming` depends on `internal/core` and `internal/netguard`, not on handlers.
- `internal/netguard` has no project-internal dependencies; it is the bottom of the network stack.
- `internal/auth` depends on `internal/netguard` for outbound clients; it does not import `internal/api/v1`.
- `internal/config` is imported by the entrypoint and handlers; it does not import handlers.

Compile-time guarantees: `streaming.NewManager` builds a `[]Provider` literal, so any provider that stops satisfying `Provider` fails compilation; `auth.Middleware` and `auth.RequireAdmin` are the only gates wired into the auth/admin groups by `router.go`.

## Request flow

1. `middleware.RealIP` derives the client IP. `X-Forwarded-For` is honored only when the socket peer is in `ANIRAKU_TRUSTED_PROXY_CIDRS`; otherwise it is ignored.
2. `RateLimiter` applies to every group, including media proxy and download: default 30 tokens/s, burst 60, per derived IP (`ANIRAKU_RATE_LIMIT`, `ANIRAKU_RATE_BURST`). There is no separate proxy bucket; concurrent upstream fills are separately bounded by the proxy fill limiter.
3. `Compress(5)` applies only to JSON groups. Media proxy and streaming bytes are never re-compressed.
4. `auth.Middleware` verifies the Supabase bearer token (RS256/ES256, `kid`, exact audience/issuer, strict `exp`, `nbf` skew, non-empty `sub`).
5. `auth.RequireAdmin` calls Supabase `is_admin()` with the project anon key plus the caller's JWT; RLS and `auth.uid()` still apply. Failure is 401/403/500, never pass-through.
6. Handlers validate input, call the manager/service, and map errors through `respondJSON`/`respondError` in `handlers.go`.
7. Account handlers scope Supabase calls with `auth.GetUserID(ctx)` and the caller's JWT; no service-role request path exists.

## Streaming boundary

`internal/streaming/registry.go` is the single source of provider truth: one `providerPolicy` record per family (stable ID, aliases, hentai policy, fan-out and fallback participation, explicit availability, playback priority). The alias index, hentai gate, fan-out list, fallback chain and `providerPlayOrder` are all derived from that table, and `NewManager` panics on a malformed registry so a half-registered provider cannot boot. `internal/streaming/manager.go` owns resolution mechanics, the stability snapshot and verdict ordering. `internal/api/v1/proxy.go` owns client-facing URLs, HLS rewrite, the proxy gate and downloads. Provider adapters live beside them as `internal/streaming/<family>.go`.

Current lineup, states and order are documented in `docs/PROVIDERS.md` (descriptive) and `docs/audit/PROVIDER-INVENTORY.md`; the executable truth is the registry table. Rules that matter architecturally:

- Collectors run concurrently under a 15s fan-out lifetime and 4s per collector; priority-three early exit at 3s, tail exit at 1.5s, missing results finish in the background and merge into the stability snapshot.
- Explicit `provider` resolves one family; empty `provider` walks the serial fallback chain. Hentai titles reach only FlixCloud and Zoko, and the gate lives on the registry record, not in the request path.
- Host learning is an optional interface (`hostLearner`): every provider that exposes `SetHostLearner` is wired automatically, so a provider that makes outbound requests must implement it or its verified hosts never reach the proxy allowlist.
- Provider health is measured, not acted on: `internal/streaming/health.go` keeps one bounded record per family (counters, EWMA latency, timestamps) and exposes it through the admin-only `/api/v1/metrics` as `providers`. It is an ordering tiebreak for unranked families only, never a filter and never a change to the fallback chain.
- Provider caches store and return deep copies; proxy URLs are minted per request and never cached.
- Ranking and deduplication are isolated in `internal/streaming/resolver.go`: provider priority, then playback verdict, then the AnimeX/Hana bonus; unranked families add a health hint. Duplicates are keyed on provider + label + language (never URLs) and merged before the sort. `docs/audit/RESOLVER-MAP.md` is the stage-by-stage map.
- Providers are compiled in: no runtime plugins, no uploaded scripts, no remote code. The contract is `providerContractVersion` + the `providerPolicy` record, and `NewManager` refuses a record written against another version. `docs/PROVIDERS.md` documents the schema and the review requirements.
- Episode number and subtitle metadata: `docs/audit/EPISODE-NUMBERING.md`. Display number equals the provider lookup number (1..N of the AniList entry), episode count is clamped to `maxEpisodeCount`, and `core.Subtitle` carries `format`/`forced`/`sdh` beside the unchanged `lang`/`label` so existing client matching keeps working.
- `docs/PROVIDERS.md` is the contributor checklist for adding a provider.

## Catalog boundary

There is no local catalog store. The routed catalog surface is six AniList-backed reads (`/anime/{id}`, `/episodes`, `/track`, `/logo`, `/similar`, `/relations`), cached at the edge and in-process; identity is the AniList media id. `docs/audit/CATALOG-INVENTORY.md` records what exists, the six unrouted handlers that `README.md` used to advertise, and the schema/migration decisions that block an independent catalog. `docs/audit/METADATA-INVENTORY.md` records the source precedence behind `/episodes`.

## Storage boundary

`internal/storage` is the object-storage seam: one `Backend` interface (streaming `Put`/`Get` with `Range`, `Head`, `Delete`, `PresignGet`, four multipart calls) and `internal/storage/b2` as the Backblaze B2 S3-compatible adapter. Nothing is wired to a handler yet; there is no route, no bucket and no credential in this service until Phase C of `docs/audit/STORAGE-AUDIT.md`.

Rules the package enforces rather than documents: keys are server-generated and validated (`media/`, `subtitles/`, `artwork/` namespaces, `[a-z0-9/_.-]` only, no `..`, no `//`, no trailing slash) before anything is signed; no method accepts an ACL, so a bucket cannot be made public by a caller; `Put` verifies the declared size and sends the SHA-256 of the body as both `X-Amz-Content-Sha256` and `x-amz-meta-sha256`, so `Head` is the integrity check; a body above `MaxSinglePut` (8 MiB) must use multipart instead of being buffered; provider errors carry the operation, key and S3 error code, never the URL (a presigned query would leak a signature into logs). SigV4 is implemented on the standard library (`sigv4.go`) and pinned by the official AWS test-suite `get-vanilla` vector, so no SDK dependency was added.

## Subtitle provider boundary

`internal/subtitles` is the discovery seam: one `Provider` interface (`Name`, `Search`, `Download`, `Health`), an OpenSubtitles.com REST adapter, a SubDL adapter, a deterministic ranker, an `Engine` that fans out, merges and caches, a processing pipeline (`Process`: decode, convert, validate, flag a language mismatch) and a shared transport. SRT/ASS→WebVTT conversion lives in `internal/subtitles/vtt` and is shared with the media gateway, which now merely wraps it. Two routes are wired: `GET /api/v1/subtitles/search` (public) and `POST /api/v1/subtitles/file` (bearer). Both are stateless — the file route re-resolves the candidate server-side, so no provider URL or ref is accepted from or returned to a client — and both answer 503 when no provider key is configured. Nothing is wired to a route yet; there is no table, no bucket and no key in this service until the later phases of `docs/audit/SUBTITLE-AUDIT.md`.

Rules the package enforces rather than documents: Indonesian (`id`) is the only automatic target and an adapter returns nothing when a provider has no Indonesian result, so English is never a silent substitution; `Candidate.ref` is unexported, so a result cannot carry a signed download URL to a client; every provider download URL is checked against a per-adapter HTTPS host allowlist before the request, and a SubDL path is joined to a fixed host so a provider cannot change the origin; the shared transport bounds timeout, attempts, backoff (`Retry-After` honored), a per-provider token bucket and a 5-failure circuit breaker; provider errors carry operation, status and reason code, never a URL, an API key or a response body; and the legacy OpenSubtitles XML-RPC endpoint is not implemented.

## Media gateway boundary


The proxy is the most sensitive surface. Defense in depth, in order:

1. Scheme/port/nuisance-host fast fail, then static CDN suffix allowlist and dynamic exact-host allowlist.
2. Dial-time IP validation in `netguard.Control` after DNS; loopback, private, CGNAT, link-local, metadata, multicast and reserved ranges are refused.
3. Redirects refused by every client; only a narrow same-registrable-site media follow (max 3 hops, still allowlist/dial checked) exists.
4. Client-supplied headers filtered; Referer/UA defaults per CDN class.
5. HLS child URIs absolutized, `al=` audio strip only for kaa masters, per-request nonce stripped before upstream.
6. Server-wide fill limiter (`ANIRAKU_PROXY_MAX_STREAMS`, default 512) sheds with 503.

Dynamic hosts are learned only from playlists fetched from an allowlisted host, expire after 7 days on read, and persist to `data/dynamic_cdn.json`.

## Response and error mapping

- `internal/api/v1` uses `respondJSON` and `respondError` (`handlers.go`) for all API responses; `respondError` delegates to `core.WriteError`.
- `core.WriteError` is the single writer of the API error body (`{"error":"..."}`, `application/json`). Auth gates, the admin gate, the panic recoverer, the router's 404 and every handler route through it, so status/body/content type cannot drift between layers.
- Unknown routes return JSON `{"error":"not found"}` with 404. There is no embedded UI.
- Contract: `docs/openapi.yaml` documents all 42 registered paths; `internal/api/contract_test.go` fails if the router and the spec disagree in either direction.

## Background work and lifecycle

| Work | Owner / start | Stop |
|---|---|---|
| HTTP server | `cmd/aniraku-server/main.go` | `SIGINT`/`SIGTERM` → `Shutdown` with 10s deadline |
| Rate-limiter cleanup | `middleware.NewRateLimiter` | `rl.Stop()` deferred in `main` |
| Dynamic CDN cleanup (hourly) | `main` goroutine | main signal context |
| Cache janitor (5 min: keys, browse, AniList cache) | `v1.NewHandlers` | `handlers.Stop` (worker context) |
| Source notifier | `v1.NewHandlers`, needs Supabase service key | `handlers.Stop` (worker context) |
| Import/export fan-out | per-request goroutines in `importexport.go` | request/job state; no global registry |
| JWKS refresh | detached goroutine per refresh | single-flight + 60s cooldown; process exit |
| Provider fan-out tail | detached context bounded by 15s lifetime | its own deadline |
| Proxy fill slots | `proxyFills` semaphore per request | request context / 10s queue |

Shutdown order in `main`: signal → `http.Server.Shutdown` (drains in-flight requests) → `handlers.Stop` (cancels and joins the janitor and notifier) → wait for the dynamic-CDN janitor. All four share one 10s deadline; a worker that overruns it is reported, not awaited forever. Import/export and JWKS-refresh goroutines are still detached; they are bounded by their own contexts and die with the process.

## Configuration and deployment

- `config.yaml` supplies non-secret defaults; `.env` (loaded by `config.Load`) and process env supply secrets and overrides. Precedence: process env > `.env` > `--config` file > built-in defaults. `config.Load` validates everything before the server starts and fails with every problem at once, naming keys but never echoing secret values.
- Configuration is immutable at runtime. Nothing re-reads `config.yaml`, `.env` or `ANIRAKU_*` after startup, so there is no hot reload to document or support; change a value, restart.
- Default bind `127.0.0.1:43211`; `PORT` implies `0.0.0.0` unless `ANIRAKU_SERVER_HOST` is set. `ANIRAKU_SERVER_PORT` overrides the port.
- Full precedence, mutability and env inventory: `docs/CONFIG.md`.
- Docker: multi-stage build to a non-root runtime; CI publishes a linux/amd64 binary and the production box runs it under systemd.
- Toolchain truth is `go.mod` (currently 1.27.5). README/CONTRIBUTING/Dockerfile still show older versions; treat that as drift until updated.
- Schema, RLS and the `is_admin()` RPC are Supabase-side. Never assume migrations exist in this repository. What the code assumes is inventoried in `docs/audit/PERSISTENCE-INVENTORY.md`; the data contract (classification, retention, schema-change rules, why there is one privileged client) is `docs/PERSISTENCE.md`.
