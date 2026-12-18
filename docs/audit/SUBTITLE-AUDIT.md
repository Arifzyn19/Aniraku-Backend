# Auto subtitle aggregation audit (Indonesian) — Phase A

Audited at `846e69b` (backend) and `1c875dc` (Aoyami-App), source only. Verdict:
the backend already **discovers, normalizes and serves** subtitle tracks that
providers ship with their streams, but it never *searches* for subtitles, never
stores them, and the Android client does not attach a single subtitle track to
Media3. Everything from "find an Indonesian subtitle for this episode" onward
is new work.

## 1. What exists (reusable)

| Capability | Where | State |
|:--|:--|:--|
| Track discovery from providers | `internal/streaming/*.go` via `buildSubtitle` (13 call sites + 2 direct) | works, live per request |
| Language resolution | `internal/streaming/subtitlelang.go` | priority: explicit lang → label → filename → provider hint; ISO 639-1 output; unknown stays empty (never guessed "en") |
| Track flags | `core.Subtitle` (`format`, `forced`, `sdh`) + `subtitlelang.go` | added in Phase 11, additive JSON |
| Bitmap rejection | `playableSubtitle`, `isImageSubtitlePath` (`subtitle_vtt.go`) | `.sup/.pgs/.sub/.idx` dropped (ExoPlayer cannot render them) |
| SRT → WebVTT | `srtToVTT` (`subtitle_vtt.go:123`) | handles `,`→`.` ms, cue numbering, BOM |
| ASS/SSA → WebVTT | `assToVTT` (`subtitle_vtt.go:180`) | reads `[Events]`, `Format:` line, strips override tags, styles intentionally flattened |
| Format sniffing | `sniffSubtitleKind`, `subtitleContentKind` | covers extension-less `/captions` endpoints |
| On-the-fly normalization | `proxy.go` ~line 1026 | any text subtitle, `subtitleMaxRead` 4 MiB, served as `text/vtt; charset=utf-8`, `max-age=86400` |
| Per-user key/value settings | `user_settings` table, `GET/PUT /api/v1/settings/{key}` | usable for subtitle preferences without a new table |
| Admin gate | `auth.RequireAdmin` + `/api/v1/admin/stats`, `/api/v1/metrics` | no admin UI, JSON only |
| Outbound HTTP safety | `internal/netguard` (post-DNS IP guard, no redirects, allowlist) | must gate every provider fetch |

No subtitle content is cached anywhere today. The proxy's VOD cache is
playlists-only (`internal/streaming/vod_cache.go`, 256 KiB, 45 s).

## 2. What does not exist

- No subtitle provider API integration. No OpenSubtitles, no SubDL, no
  search, no download.
- No storage of any kind, so no subtitle objects, no dedupe, no signed URLs.
- No matching/ranking engine, confidence, or "insufficient confidence" state.
- No per-user language preference, no manual selection, no invalidation.
- No retry/backoff/circuit breaker for a subtitle source (a bounded token
  bucket + breaker exists for AniList only, `anilist_client.go`).
- Android: **zero subtitle wiring.** No `SubtitleConfiguration`, no
  `addSubtitle`/`setSubtitleConfigurations`, no `TrackSelectionParameters`,
  no `preferredTextLanguage`, no caption styling. `PlaybackDto.kt` mentions a
  `subtitles` field that is not mapped to a model. `Aoyami-App` has no test
  source set at all (only `app/src/main`).

## 3. Provider feasibility (verified today)

### OpenSubtitles.com — REST, viable

| Fact | Value |
|:--|:--|
| Base | `https://api.opensubtitles.com/api/v1` (login may answer `vip-api.opensubtitles.com`; follow `base_url`) |
| Auth | `Api-Key` header; **`User-Agent` is mandatory** (`AppName vX.Y.Z`) or 403 |
| Search | `GET /subtitles` — `imdb_id`, `parent_imdb_id` (shows), `tmdb_id`, `moviehash`, `query`, `season_number`, `episode_number`, `languages`, `hearing_impaired`, `foreign_parts_only`, `ai_translated`, `order_by` |
| Download | `POST /download` with `file_id` → JSON with a temporary `link`, `file_name`, `remaining`; the file itself is fetched from that link (410 if expired) |
| Quota | per-account daily downloads (docs show 20/24 h on the free tier, VIP differs); `remaining` returned; `requests`/`remaining` in error bodies |
| Login | `POST /login` returns a JWT token; login is rate-limited 1/s, 10/min, 30/h — do not log in per request |
| Errors | 406 invalid `file_id` / quota exceeded, 429 throttle (honor headers), 5xx retry after 1 s |
| Hash | `moviehash` match adds `moviehash_match` and ranks those first — but our playback sources are provider streams, so we usually have no local file to hash |

Deprecated OpenSubtitles.org XML-RPC is out of scope by instruction and does
not appear anywhere in this repo.

### SubDL — REST, viable

| Fact | Value |
|:--|:--|
| Base | `https://api.subdl.com/api/v1/subtitles` (GET); v2 docs exist and are newer |
| Auth | `api_key` query param (also `X-API-Key` / bearer for paid endpoints) |
| Search | `film_name`, `file_name`, `sd_id`, `imdb_id`, `tmdb_id`, `type` (`movie|tv`), `season_number`, `episode_number`, `year`, `languages` (e.g. `EN,ID`), `hi`, `full_season`, `unpack=1`, `subs_per_page` (max 30) |
| Response | `results[]` (imdb/tmdb/sd ids, year) + `subtitles[]` (`release_name`, `url`, `season`, `episode`, `fps`, `hi`, `format`, `md5`, `size`) |
| Download | `https://dl.subdl.com` + the returned `url`; per-file inside a pack: `/subtitle/{n_id}/{file_n_id}`; paid keys can authenticate with `api_key`/`x-api-key` and use account quota |
| Quota | free key 2,000 requests/day; anonymous downloads 300/day/IP; Pro adds 2,000 keyed downloads/day; `GET /api/v1/me` reports usage |
| Language codes | must follow their `language_list.json` — mapping to ISO 639-1 (`id`, `en`) has to be verified against that list, not assumed |

### Not adopted without evidence

No third provider is proposed. Anything else (Podnapisi, Anime Tosho-style
trackers, aggregator scrapers) would need its API/terms checked; unlicensed
scraping is excluded by the brief.

### Quota reality check

Both providers meter downloads. A full-catalog backfill (20k+ titles × N
episodes) is impossible under these quotas and would breach terms. Therefore:
**on-demand discovery per episode, cached forever after the first successful
download.** That is the only design that fits.

## 4. Proposed architecture

### Provider adapter framework (`internal/subtitles`)

```go
type Provider interface {
    Name() string
    Health(ctx context.Context) Health
    Search(ctx context.Context, q Query) ([]Candidate, error)
    Download(ctx context.Context, c Candidate) (File, error) // bytes + declared meta
}
```

`Query` carries: AniList id, MAL id, TMDB id (if resolved), season, episode,
canonical/romaji/english/native titles, alternative titles, release name when
known, and `Languages []string`. Every adapter maps to that shape; nothing
provider-specific leaks out.

Shared plumbing, one instance per provider: timeout (per call 10 s, total 20 s),
bounded exponential backoff (3 attempts, jitter, cap 8 s, no retry on 4xx),
token bucket built from the provider's own limits, and a circuit breaker
(5 failures → open 60 s) reused conceptually from `anilist_client.go`, but
written as its own small type since the existing one is private to `api/v1`.

Downloads go through a **guarded client** (`netguard` dial guard + explicit
host allowlist for `dl.opensubtitles.com`/`dl.subdl.com`), no redirects beyond
the declared download host, `Accept` restricted, body capped (2 MiB subtitle
hard cap; packs are zip → refuse or unzip with entry-count and size caps).

### Ranking engine

Deterministic weighted score with named constants, and an explanation string
per selected candidate:

| Signal | Points |
|:--|:--|
| `moviehash` match (only when a hash exists) | 100 |
| exact release name match (normalized) | 70 |
| same season + episode | 60 (replaces, never adds to, release match) |
| series identity (imdb/tmdb/sd id equality) | 50 |
| Indonesian language | required (see policy) |
| `fps`/format compatibility, trusted uploader, download count | up to 15 |
| provider health/priority | tiebreak only |

Rejections, not penalties: wrong season/episode when the query had one, series
id mismatch, language mismatch, `full_season` pack without `unpack` match,
score below threshold. Ties break on provider priority then external id, so
the result is stable across runs. If the best score is below the threshold, the
API returns `confidence: low` with candidates and **no default** — the client
shows manual selection instead of guessing.

### Language policy

`id` is the only automatic choice. `en` is used only when the user preference
`allow_fallback_en` is on. Nothing else auto-selects. Unavailable Indonesian
returns an explicit `id_unavailable` state to the client; English is never
substituted silently.

### Processing pipeline (reuses Phase 11 code)

1. Validate: non-empty, under 2 MiB, not zip/PGS/Sup image, decodes as text.
2. Normalize encoding to UTF-8: BOM strip, `utf8.Valid` check, then a single
   fallback decode (`golang.org/x/text/encoding/charmap` Windows-1252 — already
   in the module graph as an indirect dependency, promoted to direct; no new
   module).
3. Detect language from the text (stopword/script heuristic) and reject when it
   contradicts the provider's declared language for `id` candidates.
4. Convert SRT/ASS→WebVTT with the existing `srtToVTT`/`assToVTT`; timing is
   untouched (no shift, no fps resample) — ASS styling is flattened today, and
   that limitation is inherited, not newly introduced.
5. SHA-256 the normalized bytes; the hash is the dedupe key.

## 5. Storage layout (depends on the storage project, Phase B–F)

```
subtitles/{anilist_id}/{episode}/{lang}/{sha256[:16]}.vtt
```

Content lives only in B2 (`text/vtt; charset=utf-8`). The database stores
metadata and the object key, never the subtitle body. Dedupe: identical hash ⇒
reuse the object, add a row only for a new (episode, provider, external id)
pair. Replacement/invalidation: mark the mapping row invalid, keep the object
while any other row references it, delete asynchronously otherwise.

Access: presigned GET with a short TTL (15 min proposed), minted after
authorization, exactly like video objects — not through `/api/v1/proxy`.

## 6. Proposed migration set (schema owner applies; this repo cannot)

Aligned with existing conventions (snake_case, `user_id` + `auth.uid()` RLS,
`created_at`/`updated_at`):

| Table | Purpose | Key columns |
|:--|:--|:--|
| `subtitle_providers` | registry + admin toggles | `id`, `slug unique`, `enabled`, `priority`, `config jsonb` (non-secret), `created_at`, `updated_at` |
| `subtitle_files` | one downloaded/normalized file | `id`, `provider_id fk`, `external_id`, `language`, `format`, `object_key unique`, `sha256`, `size_bytes`, `release_name`, `fps`, `hi`, `forced`, `attribution`, `created_at` |
| `episode_subtitles` | episode ↔ file with verdict | `id`, `anilist_id`, `season`, `episode`, `subtitle_file_id fk`, `score`, `match_reason jsonb`, `verification` (`auto|manual|rejected`), `created_at`, unique `(anilist_id, season, episode, subtitle_file_id)` |
| `subtitle_search_cache` | negative/positive search result cache | `query_hash pk`, `provider_id`, `response jsonb`, `fetched_at`, `expires_at` |
| `subtitle_download_jobs` | async discovery state | `id`, `anilist_id`, `episode`, `language`, `status`, `attempts`, `error_code`, `created_at`, `updated_at` |
| `user_subtitle_preferences` | per-user policy | `user_id pk`, `language default 'id'`, `allow_fallback_en bool default false`, `auto_select bool default true`, `updated_at` |

RLS: preferences by `user_id = auth.uid()`; `episode_subtitles`/`subtitle_files`
readable by `authenticated` (they are content metadata, not user data);
`subtitle_providers` readable by `authenticated`, writable via admin RPC only;
`subtitle_download_jobs` by owner, or service-role for the background worker
(same pattern and same test guard as `notify.go`).

Rate limits: discovery endpoint per-user (e.g. 10 episodes/hour, 50/day) on top
of the global IP limiter, because each miss can cost a provider quota unit.

## 7. API design (additive, `/api/v1`, existing conventions)

| Route | Auth | Purpose |
|:--|:--|:--|
| `GET /api/v1/anime/{id}/episodes/{n}/subtitles` | public (rate limited) | cached options for an episode + `default` + confidence |
| `POST /api/v1/anime/{id}/episodes/{n}/subtitles/discover` | auth | trigger discovery (202 + job), deduped while a job is running |
| `GET /api/v1/subtitles/{subtitleId}/url` | auth | presigned playback URL, short TTL |
| `PUT /api/v1/me/subtitle-preferences` | auth | language, `allow_fallback_en`, auto-select |
| `POST /api/v1/anime/{id}/episodes/{n}/subtitles/{subtitleId}/select` | auth | manual pin for this episode |
| `GET /api/v1/admin/subtitle-providers` | admin | enable/priority/health, no secrets |
| `PATCH /api/v1/admin/subtitle-providers/{slug}` | admin | enable, priority |
| `GET /api/v1/admin/subtitle-jobs` | admin | failures, retry counts, error codes |
| `POST /api/v1/admin/subtitle-jobs/{id}/retry` | admin | re-trigger |
| `DELETE /api/v1/admin/episode-subtitles/{id}` | admin | invalidate a bad match |
| `GET /api/v1/admin/subtitles/coverage` | admin | per-series/episode coverage counts |

No provider credentials, raw provider errors, or signed URLs in any response
body or log line. `openapi.yaml` gets the same rows; `contract_test.go` enforces
router equality.

## 8. Android state and required work (separate repo)

- `PlayerScreen.kt` (Media3 1.11.1, HLS) builds `MediaItem`s from the resolved
  stream but never attaches subtitles. Required: `MediaItem.SubtitleConfiguration`
  per returned track (`MimeTypes.TEXT_VTT`, `language="id"`, `label`,
  `selectionFlags` for forced), plus `TrackSelectionParameters.preferredTextLanguage`
  = user preference, and a `Player.Listener` that reports `id` unavailability
  without stopping playback.
- Subtitle delay adjustment has no Media3 API; it needs a custom `TextOutput`
  wrapper that offsets cue times before `SubtitleView.setCues`. That is app
  work, and the honest cost is a small custom renderer path.
- The app has no test source set today; "Android subtitle loading" tests mean
  creating `app/src/test` with a mocked player/track selection, not extending
  something that exists.
- **Critical**: `Aoyami-App` currently talks to the Dongha gateway, and its
  `PlaybackDto` mentions `subtitles` without mapping it. This backend's routes
  are the `aoyami v1` legacy base. Which backend owns subtitles for the app must
  be decided before any client work.

## 9. Phases (gated)

| Phase | Scope | Gate |
|:--|:--|:--|
| A | this audit + provider feasibility | approval, decisions below |
| B | domain model + migrations proposal + RLS | migration owner |
| C | adapter framework + OpenSubtitles/SubDL adapters + fake-server tests — **done**, see §12 | provider keys for live use only |
| D | search aggregation + ranking + confidence/explanations, cache — **done**, see §12 | C |
| E | processing pipeline (UTF-8, language detect, SRT/ASS→VTT reuse, validation) — **done**, see §12 | D |
| F | B2 persistence, dedupe, invalidation (depends on storage project) | storage Phase B–E |
| G | playback API routes + `episode_subtitles` default resolution — **routes done without persistence**, see §12 | E, F |
| H | Android Media3 wiring + delay + preference UI | app repo decision |
| I | admin providers/jobs/coverage/invalidate | G |
| J | hardening: quotas, per-user rate limits, SSRF regressions, orphan sweep — **partial**, see §12 | all |

## 10. Security and compliance requirements mapped

- Credentials backend-only (`ANIRAKU_OPENSUBTITLES_*`, `ANIRAKU_SUBDL_API_KEY`),
  never in a response, never logged; provider errors mapped to stable codes.
- Download URLs validated before fetching: host allowlist + `netguard` dial
  guard + no redirects; size cap; MIME and content sniff; zip refused unless
  explicitly unpacked with entry caps.
- Object keys server-generated and validated (see `STORAGE-AUDIT.md`).
- Per-user discovery limits so one client cannot burn the daily provider quota.
- Attribution: provider name, external id and release name stored per file and
  returned in the API; subtitles are re-served only to the requesting client
  session, never redistributed in bulk.
- Terms: OpenSubtitles requires a real `User-Agent` and honors per-account
  download quotas; SubDL free keys are 2,000 req/day. Both must be accepted by
  the operator before the adapters are enabled.

## 11. Open questions (answer before Phase B)

1. **Provider accounts**: OpenSubtitles API key (+ account for quota) and SubDL
   key — free tier or paid? This sets the discovery budget.
2. **Caching legality**: may downloaded subtitle files be stored in our own B2
   and re-served to our own users, or must we always redirect to the provider's
   temporary link? The brief says store in B2; the providers' terms need an
   explicit read.
3. **Storage project**: subtitle persistence depends on the B2 work
   (`STORAGE-AUDIT.md` decisions 1–3). If storage is not approved, subtitles can
   still be served provider-direct with no cache — say so and Phase F shrinks.
4. **Client ownership**: which app/backend pair consumes these routes
   (`Aoyami-App` → Dongha vs this backend).
5. **Language detection policy**: heuristic rejection of a file that claims `id`
   but is clearly English — should that be a hard reject or a
   `verification: suspect` flag?
6. **Anime/donghua naming**: accept romaji + english + native + known aliases as
   separate search calls (4× quota) or one best-title call? Proposed: two
   calls max (canonical + native), because quota is the scarce resource.

## 12. Phase C status (implemented)

`internal/subtitles` now holds the adapter framework and both adapters. No
route, no table, no storage call — the package cannot be reached from a handler
yet, deliberately.

| File | Contents |
|:--|:--|
| `provider.go` | `Provider` interface, `Query`, `Candidate`, `File`, `Health`, `*Error`, `AutoLanguage = "id"`, 2 MiB file / 512 KiB search caps |
| `transport.go` | shared client: timeout, 3 attempts, exponential backoff honoring `Retry-After`, per-provider token bucket, 5-failure circuit breaker (60 s), body cap, redirect refusal, download-host allowlist |
| `opensubtitles.go` | REST adapter: anonymous search, login-token download, one retry after `401`, token never logged |
| `subdl.go` | REST adapter: single query per episode, relative download path only, zip unpacked to the first subtitle entry |
| `rank.go` | deterministic scoring: language > hash match > release > format > explicit HI/forced > popularity |
| `subtitles_test.go` | fake TLS servers for both providers, zip and language-filter cases, breaker test, secret-leak assertions |

Behaviour decisions taken while implementing:

- **No English fallback in code, not just in policy.** `Search` filters to the
  requested languages, which default to `id`; a provider with only English
  results returns an empty slice. Test `TestOpenSubtitlesSearchOnlyIndonesian`
  pins it.
- **The adapter cannot emit a URL.** `Candidate.ref` is unexported, and
  `Download` resolves it. A handler that serialises a `Candidate` cannot leak a
  signed link.
- **Download host is the SSRF boundary.** `fetch` rejects any scheme but HTTPS,
  any host outside the per-adapter allowlist, and any body over the cap;
  SubDL paths are joined to a fixed host, so a provider-controlled path cannot
  change the origin.
- **Errors carry no URL.** `http.Client` embeds the full request URL (with API
  key in the query string) in transport errors; `redactError` strips it, and a
  test asserts neither the key nor the host appears in an error string.
- **Decision 6 resolved:** one search call per episode using the canonical
  title (or an external id when present), not four title variants. Quota is the
  scarce resource, and rank already prefers exact release matches.
- **Decision 5 deferred:** no language heuristic yet; Phase E must decide
  hard-reject vs `suspect` flag before caching a claimed-`id` file.

### Phase D (implemented)

| File | Contents |
|:--|:--|
| `engine.go` | `Engine`: concurrent fan-out to every adapter (goroutine per provider, bounded to `maxProviders`), merge, rank, partial-failure reporting, bounded TTL cache |
| `rank.go` | `Rank` now also fills `Candidate.Confidence` (0..100) and `Candidate.Notes` (stable codes, e.g. `language:id`, `hash_match`, `format:srt`, `downloads:1k+`) |

Behaviour decisions:

- **A failed provider does not fail the search.** `Result.Failed` carries
  `{provider, code}` only, so the caller can tell "no Indonesian subtitle
  exists" from "one provider was down". The raw error is never copied, because
  it may embed a URL.
- **Cache holds search results, never files.** TTL 6 h, 512 entries, oldest
  evicted first, keyed by a canonical order-independent description of the
  query including languages. Downloaded subtitle bytes are never cached in
  memory.
- **One behaviour, one owner.** Adapters describe wire formats; the engine owns
  fan-out, ranking, caching and failure policy, so OpenSubtitles and SubDL can
  never diverge in how a partial answer is treated.

### Phase E (implemented)

| File | Contents |
|:--|:--|
| `internal/subtitles/vtt/vtt.go` | the gateway's SRT/ASS→WebVTT converter, `Sniff`, `Kind`, `IsImagePath`, `MaxRead`, extracted verbatim so both consumers share one implementation |
| `internal/subtitles/pipeline.go` | `Process(File) (Processed, error)`: decode (UTF-8, UTF-16 with or without BOM), reject binary/non-UTF-8, convert to WebVTT, validate cue timings, count cues and duration, flag a language mismatch |
| `internal/api/v1/subtitle_vtt.go` | now a thin wrapper over `vtt`; ~280 lines deleted, gateway behaviour and tests unchanged |

Behaviour decisions:

- **Decision 5 resolved as a flag, not a reject.** A file claiming `id` whose
  text is confidently English is stored with `LanguageSuspect` and
  `Warnings = ["language_suspect:en"]`; the claim is never rewritten. The
  detector needs 12 recognised stopwords and a margin of 3 before it has an
  opinion, so short cue lists are left unflagged.
- **Only two languages are detected.** Indonesian vs English is the only
  decision the product makes; a real classifier would be a dependency plus a
  model file for a question nobody else asks.
- **Validation is structural only.** Timings must parse, end must not precede
  start, and a file with zero cues is rejected. Overlapping or out-of-order cues
  are legal in the wild and are not rejected.
- **Rejection is a reason code** (`empty_body`, `body_too_large`, `binary`,
  `not_utf8`, `image_subtitle`, `unsupported_format`, `malformed_timing`,
  `invalid_timing_range`, `no_cues`), never a prose error, so the caller can
  record why a provider file was discarded.

### Phase G, stateless half (implemented)

Two routes exist and neither touches a table or a bucket:

| Route | Auth | Behaviour |
|:--|:--|:--|
| `GET /api/v1/subtitles/search` | public, rate limited | `anilist_id` / `tmdb_id` / `imdb_id` / `title` + `season`/`episode`/`lang`; returns ranked candidates with `confidence` and `notes`, plus `failed` provider codes |
| `POST /api/v1/subtitles/file` | bearer | echoes `provider` + `external_id` from a search result; the server re-resolves the candidate and returns WebVTT |

Decisions:

- **The client never holds a provider URL or a ref.** `file` re-runs the search
  and matches `provider + external_id`, so a stale id fails as
  `candidate_gone` (404) instead of fetching an arbitrary path.
- **Download is authenticated, search is not.** Search is cheap and cacheable;
  a download consumes provider quota, so it sits behind the existing auth
  middleware.
- **Rejection reasons are headers.** `X-Subtitle-Reason` carries the code,
  `X-Subtitle-Provider`/`-Language` carry attribution, and
  `X-Subtitle-Suspect: true` marks a language mismatch found by Phase E.
- **No `episode_subtitles` default resolution yet.** Choosing a default per
  episode means caching a decision, which needs the tables from Phase B and the
  storage decision. Until then the client asks and picks.
- **No provider keys means 503**, not an empty 200: "not configured" and "no
  Indonesian subtitle exists" must stay distinguishable.

### Phase J, hardening subset (implemented)

- **Per-account download quota.** `subtitleQuota` (fixed one-hour window,
  default 30/hour, `ANIRAKU_SUBTITLE_DOWNLOAD_LIMIT`) counts *downloads*, not
  searches, keyed by the authenticated user id. Exhausted → 429 with
  `Retry-After` and `X-Subtitle-Reason: user_quota`. The map is capped and
  swept by the existing janitor; a nil quota in a unit test is permissive.
- **Cache janitor.** `Engine.Sweep` drops expired search results from the
  five-minute handler ticker, so an idle process does not hold stale answers
  until the next search.
- **SSRF regressions.** Tests now pin: a provider-supplied download link to a
  non-allowlisted host is rejected (`host_not_allowed`), and the fetcher
  refuses `http://`, `file://`, suffix-confusion hosts
  (`dl.example.evil`), and userinfo tricks (`dl.example@evil.example`).
- **Probe command.** `cmd/subtitle-probe` runs a real search against the
  configured keys and prints candidates, failures and breaker state without
  ever printing a key. It is the evidence step before enabling the routes.

Still open: provider keys (decision 1), cache legality (2), storage project
(3), client ownership (4). Heuristic policy (5) is closed: flag, never reject.

## 13. Known limitations of this audit

- No provider API key was used; endpoint shapes come from public docs, not from
  a live call. Field coverage for Indonesian anime titles is unmeasured.
- SubDL language codes for Indonesian are unconfirmed against
  `language_list.json`.
- The existing ASS→VTT conversion flattens styling; "preserve ASS styling" is
  only possible by serving ASS to a player that renders it, which ExoPlayer does
  not. That requirement cannot be met for the Android client without a custom
  renderer.
- Android findings are read-only from a different repository; no build or test
  was run there.

## 14. Live measurement, TMDB 223911 (Renegade Immortal)

Measured against real provider traffic with keys, not from docs.

| Source | Language | Episodes found |
|---|---|---|
| SubDL | `id` | 97-106, 158 |
| OpenSubtitles | `id` | 33, 34 |
| OpenSubtitles | `en` | 8-34 |
| SubDL | `en` | 1-8, 108 |

Conclusions that changed the code:

- **No public provider is complete.** Twelve Indonesian files exist for a
  ~200-episode series. Adding another aggregator cannot create files nobody
  uploaded; only user-supplied subtitles or labelled machine translation can
  fill the gap, and both are product decisions, not adapter work.
- **The provider's episode field cannot be trusted.** SubDL lists
  `Renegade.Immortal.S01E108` as season 1 episode 1; OpenSubtitles leaves
  `episode_number` null for the whole series and then filters server-side on it,
  so an episode-33 request returned nothing while the file existed. Both
  adapters now omit server-side episode filters and let `reconcile` parse the
  release name instead.
- **A title search returns other shows.** `Immortals`, `El inmortal`,
  `Immortal Samsara`, `CXRX` all came back for "Renegade Immortal". `reconcile`
  now requires every distinctive word of at least one known title to appear in
  the release name.
- **`external_id` leaked the provider key.** SubDL returns its download path as
  `/subtitle/x.zip?api_key=...`; that string was serialised to clients. It is
  stripped now, while the download ref keeps it.
- **OpenSubtitles answers a mixed-case `query` with a 301**, which the redirect
  -refusing client treats as an error; the title is lower-cased before sending.

Still open: whether to add a user upload route (cheapest real fix), a Wyzie
adapter (wider net, same holes), or labelled machine translation.
