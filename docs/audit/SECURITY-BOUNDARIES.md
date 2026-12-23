# Security boundaries — audit

Evidence from source at `14adc9a`. This file records what the code enforces; it does not propose weakening anything.

## Layer order

1. **Transport / proxy trust** — `middleware.RealIP`.
   - Socket peer is the client IP by default.
   - `X-Forwarded-For` is read only when the peer is inside `ANIRAKU_TRUSTED_PROXY_CIDRS`; scanning right-to-left, the first untrusted entry wins.
   - No CIDRs configured ⇒ XFF ignored. Prevents spoofed buckets.
2. **Edge gate** — `middleware.InternalToken` (optional).
   - Active only with `ANIRAKU_INTERNAL_ENFORCE=1` **and** `ANIRAKU_INTERNAL_TOKEN` or `BACKEND_INTERNAL_TOKEN`.
   - Exempts health paths, trusted UA prefixes, trusted Origin/Referer substrings.
   - Threat model is anti-scraping, not authentication: UA/Origin are client-controlled. Never treat this as an auth boundary.
3. **Rate limiting** — `middleware.RateLimiter`.
   - Default 30 tokens/s, burst 60, per derived IP, map capped at 10,000 with oldest eviction, 10-minute cleanup.
   - Applies to public, auth and admin groups, including `/api/v1/proxy` and `/api/v1/download`.
4. **Authentication** — `internal/auth`.
   - Bearer JWT only. Algorithms restricted to RS256/ES256; `kid` required.
   - Audience exact match, issuer exact match, `exp` required and strict, `nbf` with 30s skew, blank `sub` rejected.
   - JWKS: 1h TTL, single-flight refresh, 60s refresh rate limit, previous keys kept on refresh failure, key set never wiped by an empty response.
5. **Admin authorization** — `auth.RequireAdmin`.
   - Re-checks server-side via Supabase RPC `is_admin` with `apikey: anon` + the caller's bearer JWT; RLS/`auth.uid()` still apply.
   - Missing anon key ⇒ 500 fail-closed; non-200 or non-true ⇒ 403. Client cannot self-declare admin.
6. **Handler authorization** — account handlers must scope by `auth.GetUserID(ctx)`; Supabase calls use the caller's JWT (`supabaseRequest`). No service-role bypass in request paths.
7. **CORS** — fixed origin allowlist plus `ANIRAKU_CORS_ORIGINS`; credentials allowed only for exact matches. Media proxy answers `*` only for unknown/absent origins because it is not credentialed.

## Media proxy / download boundary

`internal/api/v1/proxy.go`, `proxy_allowlist.go`, `ssrf.go`, `internal/netguard/`

Request order for `GET|HEAD /api/v1/proxy`:

1. `Cache-Control: no-store` by default; explicit cache headers only on cacheable branches.
2. Optional opaque link `?k=` (`PROXY_LINK_KEY`, AES-256-GCM, ~6h expiry). Resolving a self-minted token learns its host; legacy `?url=` + `headers=` still works.
3. Scheme must be `http`/`https`; blocked ports (`blockedProxyPorts`); nuisance-ad host suffixes rejected; `validateProxyTarget` rejects localhost/internal names and non-public literal IPs.
4. Static CDN suffix allowlist + dynamic learned-host allowlist. Static entries match host or subdomain; dynamic entries match **exact host only**.
5. Upstream fetch through uTLS transports built on a dialer whose `Control` hook validates the concrete post-DNS IP (`netguard.Control`). Private, loopback, link-local, CGNAT, ULA, multicast, unspecified, metadata and reserved ranges are rejected. This is the authoritative SSRF boundary.
6. Redirects are never followed: all clients use `netguard.NoRedirects` (`ErrUseLastResponse`). The proxy has an explicit, narrowly-scoped same-site redirect follower for media (`followMediaRedirect`); verify its predicates before touching it.
7. Client-supplied `headers` JSON is filtered (`applyProxyQueryHeaders`): `host`, `x-*`, hop-by-hop headers dropped; per-CDN Referer/UA defaults applied.
8. HLS rewrite absolutizes child URIs, strips audio renditions for `al=sub/dub`, adds a per-request nonce removed before upstream.
9. Server-wide fill limiter (`ANIRAKU_PROXY_MAX_STREAMS`, default 512, 10s queue) bounds concurrent upstream fills and sheds with 503.

`GET /api/v1/download` uses the same scheme/port/nuisance/host/allowlist gate, the guarded client, redirect refusal and the same fill limiter.

Dynamic allowlist: learned only from playlists fetched from an already-allowlisted host (`LearnHostFromPlaylist`), 24h TTL enforced on read, 500-entry cap, persisted to `data/dynamic_cdn.json` (`ANIRAKU_DYNAMIC_CDN_FILE`), best-effort write.

## Network guard exception

`ANIRAKU_PRIVATE_BRIDGE_HOSTS` is an exact `ip:port` allowlist checked in `netguard.Control` after DNS. It exists for the collocated AniList mirror. Any entry widens the SSRF boundary for that exact socket only; keep it empty unless the operator explicitly needs it. The media proxy allowlist path does not consult it.

## Secrets and logging

- `.env` is loaded with process env taking precedence; `.env.example` contains placeholders only.
- No real credentials observed in the tracked config/docs reviewed; no full-history secret scan was run in this phase.
- Request logging records request id, method, path, status, duration, remote address — not headers or query strings. Successful proxy requests log at Debug.
- Sensitive runtime material: `PROXY_LINK_KEY`, `ANIRAKU_SEGMENT_PROXY`/`ANIRAKU_SEGMENT_RELAY_*`, Supabase keys, OAuth client secrets, `ANIRAKU_OAUTH_STATE_SECRET`, `ANIRAKU_INTERNAL_TOKEN`. Never log or echo these.
- `internal/auth` and Supabase callers build guarded clients rather than ad-hoc clients.

## Risks to keep visible

1. **Static allowlist breadth.** `defaultCDNSuffixes` includes shared platforms (`workers.dev`, `pages.dev`, `googleapis.com`, `cloudfront.net`, `akamaized.net`, `fastly.net`, `bunnycdn.com`) and many provider CDN domains. Combined with `?url=`, the proxy can fetch arbitrary paths on those hosts. The dial-time public-IP guard limits SSRF but does not make this a tight destination boundary. Do not add broad suffixes; prefer exact hosts.
2. **Proxy rate-limit intent is unresolved.** Code rate-limits proxy requests; comments/docs claim it does not. Resolve the policy explicitly before changing either.
3. **Two URL-fetch endpoints.** Proxy and download must stay on the same validation/allowlist path; any new fetch route must reuse it.
4. **Opaque-link key optional.** Without `PROXY_LINK_KEY`, raw provider URLs and sealed-header flow degrade to legacy behavior. Treat the key as a production requirement, not a nice-to-have.
5. **External Supabase schema.** RLS and `is_admin()` are not in this repo. Any claim about their behavior is unverified until the schema is inspected.

## Critical regression tests (existing)

- `internal/netguard`: `netguard_test.go`, `ssrf_bridge_test.go`.
- Proxy: `ssrf_test.go`, `proxy_allowlist_test.go`, `proxy_allowlist_persist_test.go`, `proxy_redirect_test.go`, `proxy_headers_test.go`, `proxy_nonce_test.go`, `proxy_learning_test.go`, `proxy_playlist_range_test.go`, `proxy_audio_test.go`, `proxylink_test.go`, `proxylink_nested_test.go`.
- Auth: `verifier_test.go`, `middleware_test.go`; middleware: `realip_test.go`, `internal_token_test.go`, `ratelimit*_test.go`, `router_test.go`.
- Must be exercised from CI or linux/amd64; `-race` cannot run on the current Android host.

## Missing coverage to add before security-sensitive phases

- Account ownership/RLS request construction (`account.go`, `supabase.go`).
- Admin rejection paths (`RequireAdmin` non-admin, RPC failure, missing key) beyond generic middleware tests.
- Import/export job authorization and status leakage.
- OAuth state signing/verification and callback replay handling in `sync.go`.
- `followMediaRedirect` predicates and segment-relay header forwarding.
