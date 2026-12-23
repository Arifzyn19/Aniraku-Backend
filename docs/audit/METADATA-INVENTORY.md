# Metadata aggregation inventory

Scope: every path that turns an external metadata source into what the API
returns. Phase 09 changed three things here — bounded bodies on Kitsu, Jikan
and AniZip, conflict tests for the episode merge, and this page. The
aggregation architecture was **not** rewritten: see "Not implemented, on
purpose" at the end.

## Identity

`AniList media id` is the internal key everywhere. Everything else is a
cross-mapping resolved from it or to it:

| Mapping | Source | Direction |
|:--|:--|:--|
| AniList → MAL | AniList `idMal` | identity |
| AniList → AniZip episode map | `api.ani.zip/mappings?anilist_id=` | episodes |
| AniList → AniBridge TMDB mapping | `mappings.anibridge.eliasbenb.dev/api/v3/mappings` | season/episode → TMDB |
| AniList ↔ Fribb | Fribb mapping list, 24 h cache | fallback season mapping |
| AniList → Kitsu | Kitsu `/mappings`, cached in `idMap` | bridged catalog |
| MAL → AniList | Jikan `/anime/{id}/mappings` (or local mirror) | bridged catalog |

No public response field depends on a single external provider being up: the
AniList id comes from the client request, and a missing mapping degrades to a
lower-precedence source rather than an error.

## Sources, bounds and failure behavior

| Source | Where | Timeout | Cache | On failure |
|:--|:--|:--|:--|:--|
| AniList GraphQL | `internal/api/v1/anilist_client.go` | per-request ctx, 3 retries with backoff | 5 min fresh + 1 h stale, 5000 entries, token bucket 8 burst / 0.4 s | circuit breaker (5 failures → open 30 s), stale cache served |
| AniZip episodes/meta/cover | `internal/tmdb/resolver.go` | `RequestTimeout` 30 s | `EpisodeTTL` 5 min, `episodeCacheTTL` 30 min for resolved sets | episode count falls to the next source |
| AniBridge mappings | `internal/tmdb/resolver.go` | `RequestTimeout` | `MappingTTL` 24 h | Fribb, then title search |
| Fribb mappings | `internal/tmdb/resolver.go` | `RequestTimeout` | 24 h in-process | AniBridge only |
| TMDB API | `internal/tmdb/*` | `RequestTimeout` | `SeasonTTL` 24 h, `seasonFreshTTL` 5 min | next source, then no artwork |
| Anisearch | `internal/tmdb/anisearch.go` | 15 s wraps at call sites | `AnisearchTTL` 24 h | no titles |
| Kitsu | `internal/metadata/kitsu` | 10 s client timeout, body capped 4 MiB | 24 h for entities, 30 s–6 h for list views | bridged catalog error |
| Jikan (MAL) | `internal/metadata/mal` | 10 s client timeout, body capped 4 MiB | 24 h per key, throttled | id mapping error |

Every buffered body is bounded: 4 MiB (Kitsu, Jikan), 8 MiB (AniZip),
`io.LimitReader` on error bodies (4 KiB). An oversized body fails the decode
instead of allocating it (`TestDoRejectsOversizedBody`).

## Field-level precedence

Deterministic, first rule that yields a valid value wins. "Valid" is per
source, not per field: a generic label or a non-TMDB thumbnail is not a value.

**Episode count** (`api/v1/catalog.go`, in this order):

1. AniList `episodes` when positive — authoritative for finished shows.
2. AniBridge verified max episode (airing shows where AniList says `null`).
3. AniList `nextAiringEpisode.episode - 1`.
4. `12` for `RELEASING` / `NOT_YET_RELEASED` with nothing else known.
5. TMDB direct season length, only when AniList has no total, the title is
   not a movie, AniZip has no episode map and a TMDB token is configured.
6. AniZip `episodeCount`, then the max key of the AniZip episode map.
7. TMDB inferred count.
8. Anisearch episode map max (last resort, covers hentai missing everywhere).

**Episode title / thumbnail** (`tmdb.MergeEpisode`):

1. TMDB title when it is not a generic label (`Episode 1`, `Ep 3`, `TBA`).
2. AniZip `en` → `x-jat` → `ja` when TMDB has no usable title.
3. Empty title, which the handler renders as `Episode N`.
   Thumbnails: TMDB `image.tmdb.org/t/p/...` only, else any `https://` AniZip
   image, else nothing.

**Artwork**: AniList cover, else AniZip cover, else TMDB fallback poster,
else logo/TMDB image derived from the season.

Tests: `TestMergeEpisodePrecedence` (8 conflicting/missing cases),
`TestMergeEpisodeIsDeterministic`, `TestAniZipBestTitlePrecedence`,
`TestEpisodeCacheRoundTrip`, `anilist_stale_cache_test.go`.

## Provenance and confidence

Not stored as response fields. The pipeline already logs the deciding stage
(`collectorMs`-style stage marks, `list`/`count` marks in the episode path)
and an absent value is unambiguous: each field's precedence order means "no
value" only when every source failed. Adding `source`/`confidence` per field
would change the public JSON for a debugging need that logs already cover;
if an admin diagnostic needs it later, it belongs on an admin-only endpoint.

## Terms, rate limits, attribution

- AniList: 30 req/min per IP (down from 90) — enforced by the client's token
  bucket; cache-first and stale-serve keep a page load inside the budget.
- Jikan: 350 ms minimum spacing between calls (~2.8 req/s), 24 h cache per
  key (cached responses do not count against the quota).
- Kitsu: 10 s timeout, no documented rate limit, cache-first to stay polite.
- TMDB: attribution required by their terms. `README.md` names TMDB as a
  metadata source; any future surface that displays TMDB artwork must keep
  that credit visible.
- AniZip, AniBridge, Fribb, Anisearch: public mapping services, cached 24 h,
  one request per title, no bulk crawling.

## Not implemented, on purpose

- **No parallel canonical metadata type.** `anilist.Anime` already is the
  canonical shape every adapter returns (Kitsu and Jikan both decode into
  it). A second type plus mapping layer would be two truths to keep in sync.
- **No source-adapter interfaces.** Each source is one concrete client with
  one caller. An interface with a single implementation hides nothing and
  costs a test fake that lies; when a second implementation per source
  appears, extract it then.
- **No cross-source field voting.** Precedence is an ordered list, not an
  average: metadata is not a measurement that benefits from consensus, and a
  "confidence" score derived from disagreement would be invented precision.
- **No stale-while-revalidate for AniZip/TMDB mappings.** They change at
  most per season; a 24 h TTL plus the next-source fallback is enough.
