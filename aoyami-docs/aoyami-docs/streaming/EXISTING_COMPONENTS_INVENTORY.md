# Existing Components Inventory

> **Status:** audit only, read-only inspection. Baseline `aoyami-api/backend` at
> `36866b1`, audit date 2026-12-19.
>
> Purpose: answer one question per requirement — *does the code already do this,
> and if so, where?* This is the "reuse before build" map for
> `ROADMAP_INTEGRATION_PROPOSAL.md`.

## 1. Service shape

| Fact | Value | Source |
|---|---|---|
| Language / runtime | Go 1.27.5 (`go.mod`) | `go.mod` |
| HTTP | Chi v5 + zerolog + chi middleware | `internal/api/router.go` |
| Entrypoint | `cmd/aniraku-server` | `cmd/` |
| Durable store | Supabase/PostgREST over HTTPS; no SQL, no ORM, **no migrations in repo** | `docs/PERSISTENCE.md` |
| Object storage | Boundary + Backblaze B2 SigV4 adapter, no AWS SDK | `internal/storage/storage.go`, `internal/storage/b2/` |
| Total Go tests | 99 `_test.go` files | repo |
| CI gate | `gofmt -l`, `go build`, `go vet`, `go test ./... -race -count=1`, `govulncheck`, `go mod tidy` clean-free | `.github/workflows/ci.yml` |

Line counts measured: `internal/streaming` 22,667 · `internal/api/v1` 14,184 ·
`internal/api` + middleware 1,621 · storage/auth/metadata/tmdb 6,530.

## 2. Provider subsystem (the core reusable asset)

| Component | File | Lines | Responsibility | Reuse for multi-source work |
|---|---|---|---|---|
| Registry / manifest | `internal/streaming/registry.go` | 441 | One `providerPolicy` record per family: id, aliases, hentai flags, collector, enable switch, resolver, fallback participation, `PlayOrder`. Validated at startup; malformed table panics. | **extend** — add content and source-kind capabilities |
| Manager / orchestration | `internal/streaming/manager.go` | 2,105 | Fan-out (`FindAllServers`), explicit resolve, serial fallback, per-family `try*`, merges (Zoko downloads, NiN subtitles, MegaVid language verification) | reuse as-is |
| Ranking | `internal/streaming/resolver.go` | 133 | Deterministic weights, playback verdict order (`proxy > direct > embed > dead`), stable identity for dedupe | reuse as-is |
| Health | `internal/streaming/health.go` | 192 | Per-family outcome counters, EWMA latency, state ladder, hint-not-filter | reuse as-is |
| Outage breaker | `internal/streaming/outage.go` | 67 | Per-provider pause + probe budget | reuse as-is |
| Server-list stability cache | `internal/streaming/servers_stability.go` | 511 | 90 s snapshot (5 s if kaa/zenbu missing), last-good slot reuse, partial fan-out detach | reuse as-is |
| VOD playlist cache | `internal/streaming/vod_cache.go` | 122 | 45 s raw-bytes playlist cache | reuse as-is |
| Title matcher | `internal/streaming/title_match.go` | 158 | AniList title fetch, `normTitleKey`, `pickProviderTitle` | **extend** — CJK/pinyin aliases, year/format sanity |
| Probes / validation | `internal/streaming/segment_probe.go` | 375 | `probeSegmentsLenient`, `probePlaylistsLenient`, `probeMediaFileLenient`, `probeSegmentsStrict`, TS/m3u audio language parsing | reuse as-is |
| Subtitle language handling | `internal/streaming/subtitlelang.go` | 388 | Track language normalization for provider subtitles | reuse as-is |
| Provider template | `internal/streaming/PROVIDER-TEMPLATE.go.txt` | — | Starting point with netguard client + host learner | reuse |
| Contract tests | `provider_contract_test.go` + `live_probe_test.go` | — | Manifest/aliases/version/cancellation checks in CI; live probes gated by `ANIRAKU_LIVE_PROBE=1` | reuse; extend for content capability |

### Registered families (15) and state

`miruro` (play order 110), `anipm` (100), `kaa` (90), `flixcloud` (80), `zoko`
(70), `animex` (60), `anv` (50), `anixo` (40), `novuscloud` (30), `megavid` (20),
`anikoto` (10), `supaplay`/`nin` (unranked, collector off), `animegg`
(flag-gated, off), `aniwaves` (disabled, explicit error), `zenbu` (explicit only).

Authoritative per-family detail: `docs/audit/PROVIDER-INVENTORY.md`.
Contributor rules and the 10-step checklist: `docs/PROVIDERS.md`.

## 3. Content identity and catalogue

| Component | File | What it does | Reuse |
|---|---|---|---|
| Catalogue reads | `internal/api/v1/catalog.go` (1,134) | AniList detail, episodes (`1..count`), similar, relations, browse, genres, schedule; 90 s episode cache, 5 min browse cache | reuse |
| Episode numbering | `docs/audit/EPISODE-NUMBERING.md` + `episode_numbering_test.go` | Display == provider == absolute by design; specials not representable | **extend** only if the product needs specials |
| Artwork | `internal/api/v1/logo.go` | TMDB for logos, `MOVIE` vs `TV` branch already exists | reuse |
| Streaming request | `internal/api/v1/proxy.go` (2,306) | `POST /api/v1/stream` requires `animeId` + `episode != 0`; `GET /api/v1/servers` fan-out; opaque link minting; HLS rewrite | **extend** for `episode`-less movies if required |
| Subtitles (provider side) | — | **Removed** at `36866b1` after coverage audit | do not rebuild as a provider adapter |
| Subtitle conversion | `internal/vtt/` | SRT/ASS → WebVTT for the media proxy | reuse |

## 4. Safety and infrastructure

| Component | File | Reuse |
|---|---|---|
| Dial-time SSRF guard | `internal/netguard/ssrf.go`, `client.go` | mandatory, untouched |
| CDN allowlist (static + dynamic) | `internal/api/v1/proxy_allowlist.go` (410) + `data/dynamic_cdn.json` | **extend** per approved host |
| Media proxy | `internal/api/v1/proxy.go` | reuse; no redirects, per-request nonce, copy-on-wrap |
| Auth | `internal/auth/` (JWKS, verifier, middleware) | reuse |
| Rate limiting / internal token / security headers | `internal/api/middleware/` | reuse |
| Config | `internal/config/config.go` + `config.yaml` + `.env.example` | **extend** only for genuinely new knobs |
| Metrics / admin surface | `internal/api/v1/metrics.go`, `/api/v1/metrics`, `/api/v1/admin/stats` | reuse |
| B2 storage | `internal/storage/`, `internal/storage/b2/` | reuse when storage phase resumes |

## 5. Client

| Fact | Value |
|---|---|
| Repo | `~/Aoyami-App`, branch `redesign-v2` |
| Stack | Kotlin 2.1, Compose, Material 3, Media3/ExoPlayer (HLS/DASH/UI/OkHttp datasource) |
| Backend it targets | `https://gateway.dongha.id` / `gateway.epeministudio.com`; Directus login; contract `/api/v1/series`, `/schedule`, `/providers` |
| Relation to this service | **none today** — different routes, different auth, different gateway |
| Subtitle wiring | none (only UI label fields named `subtitle`) |

Consequence: any client-facing change (manual source selection, confidence
display, donghua UI) cannot be validated against a real client until the app's
target backend is decided.

## 6. Documentation set (existing, do not overwrite)

| Doc | Role |
|---|---|
| `backend/docs/PROVIDERS.md` | provider contract, catalog, checklist, review rules |
| `backend/docs/ARCHITECTURE.md` | implemented architecture |
| `backend/docs/PERSISTENCE.md` | storage contract, ownership, schema change policy |
| `backend/docs/CONFIG.md` | env/config reference |
| `backend/docs/openapi.yaml` | HTTP contract, checked by `TestRouterMatchesOpenAPI` |
| `backend/docs/audit/*` | baseline, provider inventory, resolver map, route inventory, episode numbering, security boundaries, storage, persistence, catalogue, metadata |
| `docs/roadmap/PHASE-*.md` | phase prompts 00–18 (proposal, not state) |
| `docs/streaming/*` | this audit set |

## 7. Coverage verdict per new requirement

| Requirement | Covered by existing code? | Where it would extend |
|---|---|---|
| Anime | yes | — |
| Donghua | catalogue yes, providers unmeasured, matching no | `title_match.go`, then registry `Content` |
| Movies | partial (`episode: 1` hack) | `proxy.go` stream validation, `core.Server` |
| OVA | partial (depends on provider indexing) | episode model, registry `Content` |
| API adapters | yes | — |
| Permitted web adapters | no type, no gate | new shared `web` adapter + permission record |
| Normalized models | yes (`core.StreamResult`/`Server`/`Source`/`Subtitle`) | add capability/confidence fields only |
| Registry | yes | add fields |
| Discovery (sources) | yes | — |
| Discovery (providers, runtime) | deliberately no | not planned |
| Series matching | partial | `title_match.go` |
| Episode matching | partial | per-adapter + numbering model |
| Validation | yes | reuse probes |
| Ranking / selection / fallback | yes | reuse |
| Manual selection on low confidence | client-side only, no signal | add confidence/verification surfacing |
| Health monitoring | yes | reuse |
| Provider configuration | env flags only | only if a real need appears |

## 8. Bottom line

Roughly 80% of the requested capability already exists as working, tested code in
`internal/streaming`. The genuinely missing pieces are **content identity**
(movies/OVA/donghua), **one permissioned upstream**, and **a confidence signal**.
Any proposal that adds a parallel provider system would duplicate 2,000+ lines of
orchestration and break `docs/PROVIDERS.md` guarantees; none is recommended.
