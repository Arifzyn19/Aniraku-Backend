# Media gateway audit

Scope: `internal/api/v1/proxy.go` (2306 lines), `proxy_allowlist.go`,
`proxylink.go`, `proxy_fill_limiter.go`, `internal/netguard/`. Phase 08
changed one thing here — the address classifier — because the rest already
met the phase's acceptance criteria. This page records what exists, so the
next reader does not have to re-audit it.

## Trust boundary, in order

1. **Target gate** (`validateProxyTarget`): scheme must be http/https, port
   must not be a known service port, host must be a static suffix on
   `proxy_allowlist.go` or a host learned from a provider-verified playlist.
   The self-hosted loopback proxy target is rejected like any other private
   address.
2. **Self-proxy unwrap**: a collector that hands back
   `127.0.0.1/api/v1/proxy?url=…` is unwrapped to the raw upstream URL before
   sealing, otherwise every k-link would 403 on the loopback target.
3. **Dial guard** (`netguard.Control`): runs after DNS resolution, on the
   concrete `ip:port` the OS is about to connect to. Validating there covers
   DNS rebinding, redirects and alternate IP encodings in one place.
   `ANIRAKU_PRIVATE_BRIDGE_HOSTS` is the only exception and matches an exact
   `ip:port`.
4. **No redirects** (`netguard.NoRedirects`): upstream 3xx must be resolved
   provider-side, the proxy never follows a hop to an unvetted host.
5. **Header filtering**: only allowlisted playback headers (Referer,
   Origin, UA) are forwarded; credentials and cookies from the caller are
   dropped.

## Address classifier (the Phase 08 change)

`netguard.IsPublicIP` now also rejects ranges Go does not classify:

| Range | Why |
|:--|:--|
| `198.18.0.0/15` | benchmarking (RFC 2544), non-routable |
| `192.0.0.0/24` | IETF protocol assignments |
| `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` | TEST-NET 1/2/3 |
| `192.88.99.0/24` | deprecated 6to4 relay anycast |
| `::a.b.c.d` (`::/96`) | deprecated IPv4-compatible, `To4` does not map it |
| `2002::/16` | 6to4; the embedded v4 is classified, so `2002:7f00:1::` is loopback |
| `2001:0000::/32` | Teredo; tunneled v4 has no place on this egress |

Regression coverage: `internal/netguard/rebinding_test.go`
(`TestIsPublicIPRejectsReservedRanges`, `TestIsPublicIPUnwrapsEmbeddedIPv4`)
plus `TestGuardedDialerBlocksDNSRebinding`, which runs a real in-process UDP
DNS responder, resolves a public-looking name to loopback and asserts the
guarded dialer refuses it — the guard is proven to run *after* resolution,
not on the hostname. Existing coverage (private v4/v6, CGNAT, metadata,
mapped, NAT64, ports, redirects) is in `netguard_test.go`, `ssrf_test.go`,
`proxy_allowlist_test.go`.

## Bounds

Every read path is capped, every cap is named at its declaration:

| Path | Bound |
|:--|:--|
| key-cache lookup body | `keyCacheMaxRead` 256 KiB |
| playlist (m3u8) body | `hlsMaxRead` 1 MiB (capped read routes the remainder to a join, never buffered whole) |
| subtitle body | `subtitleMaxRead` 4 MiB |
| download | `downloadMaxBytes` 200 MiB, streamed |
| VOD playlist cache (`internal/streaming/vod_cache.go`) | `vodCacheMaxBody` 256 KiB per entry, TTL 45 s, raw bytes only |
| request body (mint/admin JSON) | `http.MaxBytesReader` 4 KiB |
| segment stream | `io.CopyBuffer` with a 1 MiB buffer; no whole-body buffering |
| fill/rewrite concurrency | `proxy_fill_limiter.go` |

Request deadlines come from the request context; the write deadline is lifted
only for the streaming copy so a slow client cannot outrun the server-wide
60 s write timeout, and cancelling the request still aborts.

## Cache and content-type policy

- Segments and subtitles: `public, max-age=31536000, immutable` on a full
  200, plain `max-age=31536000` on a 206, `ACAO: *`, `Vary` dropped — the
  bytes are credentialless CDN media, so one edge variant serves everyone.
- FlixCloud sources are `private, no-store`: their bytes are bound to a
  short-lived IP-locked JWT, and a shared edge holding them past that window
  would serve a dead master.
- Everything else defaults to `no-store, private`.
- `Content-Type` is corrected server-side for `.ts`/`.m3u8`/subtitles where
  CDNs lie (`image/jpeg` for a TS segment is common), and upstream
  `Content-Length` is forwarded on full 200s.
- Request-specific wrapped URLs never enter a shared cache: the VOD cache
  stores raw upstream bytes, keyed without proxy URLs or the `rn` nonce, and
  provider resolve caches keep the copy-on-wrap invariant.

## Playback tokens

Already implemented before this phase: `/api/v1/proxy?k=<token>` carries
`base64url(iv || AES-256-GCM ciphertext || tag)` with
`{"u":url,"h":headers,"e":expiry_ms}`, key from `PROXY_LINK_KEY` (32 bytes
hex), TTL 6 h clamped to any upstream media token inside the URL. Tests:
`proxylink_test.go` (round trip, expiry, cap by media token),
`proxylink_nested_test.go` (unwrap keeps the `al=` audio strip).

Honest limits: tokens are **stateless and replayable until they expire**.
There is no per-token revocation and no authorization claim inside the token;
authorization is the mint step (a signed-in caller asks the API for sources).
A stolen link works until `e`, which is why the TTL is clamped to the upstream
token lifetime. Revocation would require server state shared with the
Cloudflare Pages shield, which mints the same token shape — out of scope
until that store exists.

## Deliberately not done

- **No transcoding in the API process.** Media is passed through byte for
  byte. Transcoding stays a separate future service if it is ever needed.
- **No new token scheme, no signed-URL rewrite of upstream links.** The
  sealed k-link already covers wrapped URLs; upstream URLs inside a playlist
  are rewritten through the same proxy.
- **No generic byte-range manipulation.** 206 passes through; ranges are
  cached per-range. Any further range handling needs a test proving
  correctness against a real CDN first.
