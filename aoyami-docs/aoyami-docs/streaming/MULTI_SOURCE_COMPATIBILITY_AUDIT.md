# Multi-Source Compatibility Audit

> **Status:** audit only. No production code, schema, migration, Android code or
> deployment was modified to produce this document.
>
> **Baseline:** `aoyami-api/backend` at `36866b1` (branch `main`, 13 local commits
> ahead of `origin/main`, nothing pushed). Extension pack docs at the same
> working tree. Audit date: 2026-12-19.

## 1. What was actually inspected

| Layer | Source of truth used |
|---|---|
| Routes and middleware | `backend/internal/api/router.go` |
| Provider registration | `backend/internal/streaming/registry.go` |
| Provider fan-out, fallback, merges | `backend/internal/streaming/manager.go` |
| Ranking and dedupe | `backend/internal/streaming/resolver.go`, `docs/audit/RESOLVER-MAP.md` |
| Provider status matrix | `backend/docs/audit/PROVIDER-INVENTORY.md` |
| Provider contributor rules | `backend/docs/PROVIDERS.md` |
| Catalog and episode list | `backend/internal/api/v1/catalog.go`, `docs/audit/EPISODE-NUMBERING.md` |
| Media proxy | `backend/internal/api/v1/proxy.go`, `proxy_allowlist.go`, `internal/netguard/` |
| Persistence | `backend/docs/PERSISTENCE.md`, `docs/audit/PERSISTENCE-INVENTORY.md` |
| Object storage | `backend/internal/storage/`, `docs/audit/STORAGE-AUDIT.md` |
| Roadmap and phase prompts | `docs/roadmap/PHASE-*.md`, `README.md` |
| Client | `~/Aoyami-App` (`redesign-v2`, Kotlin/Compose/Media3) |
| CI gate | `backend/.github/workflows/ci.yml` |

Volume measured at baseline: `internal/streaming` 22,667 lines, `internal/api/v1`
14,184 lines, API + middleware 1,621 lines, storage/auth/metadata/tmdb 6,530
lines, 99 `_test.go` files.

## 2. Current state in one paragraph

One Go service (Chi, zerolog, Supabase JWT/JWKS) that resolves playback for
**AniList-keyed anime**, with 15 registered provider families behind a
compile-time registry, concurrent `/servers` fan-out, serial `/stream`
fallback, a hardened media proxy, and catalog/episode metadata read from
AniList plus TMDB for artwork. Persistence is Supabase/PostgREST only (no SQL,
no ORM, no migrations in this repository). The Android client is **not** wired
to this service (see §6).

## 3. Requirement-to-implementation matrix

| Requirement | State | Evidence |
|---|---|---|
| Anime content | **Implemented** for playback, catalogue and episode list | `registry.go`, `catalog.go` |
| Donghua content | **Partial / unverified** — catalogue can hold CN titles (AniList), provider coverage unmeasured, no CN-specific matching | `title_match.go` is AniList-title-only; no country/format filter anywhere |
| Movies | **Partial** — playable only as `episode: 1`; `POST /api/v1/stream` rejects `episode == 0` and has no media-type branch | `proxy.go:36`; `catalog.go:387` already special-cases `MOVIE` for artwork |
| OVA / specials | **Partial** — OVA entries resolve if a provider indexes them; specials are not representable in the numbering model | `docs/audit/EPISODE-NUMBERING.md` |
| API adapters | **Implemented pattern** — every family speaks an upstream JSON/playlist API today | `docs/PROVIDERS.md`, `PROVIDER-INVENTORY.md` |
| Permitted web adapters (HTML) | **No contract, no policy roll** — HTML parsing exists only inside adapters (`animegg.go`, dice-style pages), there is no separate adapter type, no robots/ToS gate in code | `docs/PROVIDERS.md` §"Review before merging" is prose, not an enforced check |
| Provider-specific implementation | **Implemented** | one `internal/streaming/<family>.go` per family |
| Common normalized source model | **Implemented** | `core.StreamResult`, `core.Server`, `core.Source`, `core.Subtitle` |
| Provider registration | **Implemented, compile-time by design** | `registry.go`; runtime plugins explicitly rejected in `PROVIDERS.md` |
| Provider configuration | **Partial** — env flags for base URLs and a few enable switches, no per-provider runtime config | `ANIRAKU_*_BASE`, `animeggEnabled`, `zokoPaused` |
| Automatic provider discovery (source discovery per episode) | **Implemented** — fan-out across enabled collectors | `FindAllServers` |
| Automatic provider discovery (onboarding new upstream at runtime) | **Not implemented, intentionally** | `docs/PROVIDERS.md` |
| Series matching | **Partial** — title matching against AniList titles only | `title_match.go` (`normTitleKey`, `pickProviderTitle`) |
| Episode matching | **Partial** — per-adapter heuristics; several guards are anime-season specific | `animegg.go` prequel-shadow and watch-page guards |
| Source validation | **Implemented** — probe helpers, language verification layers | `segment_probe.go`, `verifyMegaVidLang` |
| Quality ranking | **Implemented** — deterministic weights + verdict order | `resolver.go`, `RESOLVER-MAP.md` |
| Automatic source selection | **Implemented** — serial fallback, first hit wins | `manager.go` `getSourcesForProviderWithSlug` |
| Automatic fallback | **Implemented** | same |
| Manual selection on low confidence | **Partial** — client can pick from `/servers`; the server has no "confidence" concept to trigger it | no confidence field in `core.Server` |
| Provider health | **Implemented** — counters, EWMA, state ladder as a tie-break hint only | `health.go`, `/api/v1/metrics` |

## 4. Conceptual component → existing equivalent

The task listed ten conceptual responsibilities. Nine already exist; none needs a
new package. Mapping:

| Conceptual component | Existing equivalent | Reuse verdict |
|---|---|---|
| Provider Registry | `providerPolicies` table + `NewManager` validation | **extend** (add capability fields) |
| API Adapter | every current `internal/streaming/<family>.go` | reuse as-is |
| Web Adapter | none as a type; HTML parsing is inline in `animegg.go` | **new small piece**, only if a second HTML provider is approved |
| Content Matcher | `title_match.go` | **extend** (non-Japanese titles, year, country) |
| Episode Matcher | per-adapter guards + `docs/audit/EPISODE-NUMBERING.md` model | **extend** (`ep=1` for movies, specials) |
| Source Resolver | `manager.go` `resolveWithHealth` + per-family `try*` | reuse |
| Source Ranking | `resolver.go` `rankServer`, `playbackVerdictRank` | reuse |
| Playback Validator | `segment_probe.go`, `verifyMegaVidLang`, `probe*Lenient` | reuse |
| Fallback Engine | registry `Fallback`/`FallbackOn` + serial chain | reuse |
| Provider Health Monitoring | `health.go`, `outage.go` | reuse |
| Provider Configuration | env flags + compile-time registry | **extend** only if a real need appears |

## 5. Gaps, with severity

| ID | Gap | Evidence | Severity |
|---|---|---|---|
| G-1 | Movies needed a fake episode number — **fixed**: `/stream` and `/servers` accept an omitted episode for `MOVIE` or single-episode titles | `proxy.go` `effectiveEpisode`/`mediaInfo` | resolved |
| G-2 | No provider capability declares which content it serves (anime / donghua / movie / ova), so routing cannot prefer a CN provider for a CN title | `providerPolicy` has no such field | blocks "universal content" |
| G-3 | Donghua coverage is **measured now**: 10/10 providers on Xian Ni (137653), identical to the anime control; what remains is Indonesian subtitles, not sources | `DONGHUA_MOVIE_COVERAGE_MEASUREMENT.md` | downgraded — only matters if a CN provider is added |
| G-4 | No enforced legal/permission gate in the tree; `PROVIDERS.md` asks reviewers to record it in a PR, nothing fails a build without it | `docs/PROVIDERS.md` §Review | high — every candidate in this task is unpermissioned today |
| G-5 | No adapter abstraction for HTML/`web` sources; adding one HTML provider repeats bespoke parsing | `animegg.go` is 1,402 lines with parsing inline | medium |
| G-6 | No confidence signal surfaced to clients, so "manual selection when confidence is insufficient" has nothing to trigger on | `core.Server` has `Verification` (order hint) only | medium |
| G-7 | Specials/absolute numbering still not representable; any donghua with split cours or OVA numbering will mis-map | `docs/audit/EPISODE-NUMBERING.md` | medium |
| G-8 | Provider onboarding is a code change by design (no runtime plugins), so "automatic provider discovery" can only mean *source* discovery, not *provider* discovery | `registry.go`, `PROVIDERS.md` | informational — requirement wording must be corrected |
| G-9 | Catalogue has no local store for series/episode identity beyond AniList; anything non-AniList (TMDB-only movie) cannot be routed to providers | `docs/PERSISTENCE.md` (no DB of its own) | medium for movies/OVA |

## 6. Conflicts with the task's stated assumptions

1. **"MariaDB schema and migrations" does not exist here.** Persistence is
   Supabase/PostgREST with an external schema; this repository contains no
   `.sql`, no migrations directory and no database driver
   (`docs/PERSISTENCE.md`). Any schema work is an external, owner-approved
   action.
2. **"Existing subtitle functionality" was just removed** (`36866b1`) after a
   measured coverage audit: 12 Indonesian files for a 200-episode donghua, no
   provider complete. Only `internal/vtt` (SRT/ASS→WebVTT for the media proxy)
   remains. A future Indonesian subtitle story needs user uploads or labelled
   machine translation, not another provider adapter.
3. **"Android Media3 implementation" is a different product surface.**
   `~/Aoyami-App` talks to `https://gateway.dongha.id` /
   `gateway.epeministudio.com`, uses Directus auth and a `/api/v1/series`,
   `/api/v1/schedule`, `/api/v1/providers` contract. This backend serves
   `/api/v1/anime/{id}`, `/api/v1/servers`, `/api/v1/stream`. **The app is not a
   client of this service today.** Media3/ExoPlayer is wired for HLS/DASH; there
   is no subtitle track wiring and no provider list from this backend.
4. **"Provider discovery" cannot mean runtime onboarding.** The registry is
   compile-time at `providerContractVersion = 1` and `PROVIDERS.md` states there
   will be no runtime plugins or uploaded scripts. Source discovery per episode
   is automatic; provider discovery is deliberately a reviewed code change.
5. **Phase numbering.** `docs/roadmap/PHASE-12..18` already exist as prompts
   (user platform, admin API, admin dashboard, public API, storage/jobs,
   observability, release). New streaming work must not renumber them; the
   proposal therefore uses `Phase 11.x`.

## 7. Invariants that constrain any extension

From `AGENTS.md`, `docs/PROVIDERS.md` and `docs/audit/SECURITY-BOUNDARIES.md`:

- `internal/netguard` dial-time DNS/IP checks, no-redirect policy, CDN allowlist
  and request-header filtering stay mandatory.
- No user-supplied URLs for server-side fetches; provider URLs are treated as
  untrusted; every shipped host is probed then allowlisted.
- Provider-specific behaviour stays inside `internal/streaming`; no provider
  names leak into unrelated packages.
- JWT/JWKS verification, RLS assumptions, admin checks, rate limits and
  trusted-proxy handling must not be weakened.
- Never log credentials, cookies, tokens, signed URLs or user data.
- No DRM bypass, no CAPTCHA/anti-bot circumvention, no unauthorised scraping.

## 8. Recommended direction (smallest coherent change)

1. **Do not add packages.** Extend `providerPolicy` with `Content []string`
   (`anime|donghua|movie|ova`) and `SourceKind` (`api|html`) so routing and the
   manifest can see it; everything else already derives from the table.
2. **Make `episode` optional for movies** in `/stream` behind a media-type
   read of the AniList entry (format `MOVIE` already known in `catalog.go`), or
   document `episode: 1` as the contract and reject nothing.
3. **Extend the matcher before adding providers.** CN title coverage
   (native script + romaji + English aliases) and a year/format sanity check
   decide whether a CN provider is usable at all; without it, a new adapter just
   adds wrong-episode risk.
4. **Add one HTML adapter only after two approved providers need it**, then
   extract the shared pieces of `animegg.go` — not before.
5. **Institutionalise the legal gate as a checklist artifact** per provider
   (`docs/streaming/PROVIDER_FEASIBILITY_AUDIT.md` becomes that artifact), not
   as a runtime feature.

## 9. Open questions (blocking decisions, not code)

- Which content does the product actually promise: anime only, or anime +
  donghua + movies + OVA? **Partly answered by measurement** — donghua and
  movies play today through the existing providers
  (`DONGHUA_MOVIE_COVERAGE_MEASUREMENT.md`), so the remaining question is
  whether the product promises *Indonesian subtitles* for them.
- Is there any provider relationship with written permission? None found.
- Movies/OVA: should the catalogue stay AniList-only (AniList has MOVIE/OVA
  entries) or expand to TMDB-only identities? Only the first needs no schema
  work.
- Android: is `Aoyami-App` supposed to migrate onto this backend, or stay on the
  Dongha gateway? Without an answer, client-facing work cannot be scoped.
