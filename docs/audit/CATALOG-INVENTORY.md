# Catalog engine: inventory and decision gate

Phase 10 asks for a first-class catalog domain with local ownership. The
repository does not have one, and cannot get one until someone owns a
database schema. This page records the current catalog surface, the exact
blockers, and a concrete design that can start the day those are answered.

## What exists today (routed)

| Endpoint | Source | Cache |
|:--|:--|:--|
| `GET /api/v1/anime/{id}` | AniList Media | 5 min `CacheShort` + client cache |
| `GET /api/v1/anime/{id}/episodes` | AniList count, AniZip map, AniBridge/Fribb→TMDB, Anisearch | 90 s response cache, `EpisodeTTL` 5 min |
| `GET /api/v1/anime/{id}/track` | provider + AniList `streamingEpisodes` | `CacheShort` |
| `GET /api/v1/anime/{id}/logo` | TMDB images | `CacheShort` |
| `GET /api/v1/anime/{id}/similar` | AniList recommendations | `CacheShort` |
| `GET /api/v1/anime/{id}/relations` | AniList relations | `CacheShort` |

Identity is the AniList media id, taken from the request path. There is no
local record: every response is a live (cached) projection of external
metadata. An AniList outage degrades via the client's 1 h stale cache and the
circuit breaker; a cold outage has nothing to serve.

Media types are not modelled. `format` is read only to special-case
`MOVIE` in the episode-count chain (`catalog.go:isMovie`); series, season,
OVA, special, ONA and music share one path. Genres, studios, status,
season/year and external ids exist only as raw AniList fields passed through
`internal/metadata/anilist.Anime`.

## Search/browse: they were removed, not forgotten

`internal/api/v1/catalog.go` still contains `Search`, `Browse`, `GetTrending`,
`GetSeasonal`, `GetGenres` and `GetSchedule`, and `docs/openapi.yaml` does not
route them: they were deliberately unregistered in commit `708a66f`
("fix: subtitle on/off, quality selector…"), and `README.md` still advertises
them. So today:

- 6 handlers, ~250 lines of handler bodies, are unreachable dead code.
- `README.md`'s catalog row (`search`, `trending`, `seasonal`, `browse`,
  `genres`, `schedule`) is false. Fixed in this phase.
- The 15 routed catalog-ish paths in `docs/openapi.yaml` are the truth.

This is the real Phase 10 gap: there is no catalog *surface*, not just no
catalog *store*.

## What blocks an independent engine

1. **Schema ownership.** The only database is the externally managed Supabase
   project; its schema, RLS policies, triggers and migrations live outside this
   repository (Phase 03 inventory). Creating a second store means choosing:
   same Supabase project (new schema + migrations in-repo, connection via
   PostgREST), a separate Postgres (needs a driver, a connection pool and a
   migration tool — three dependencies and a new failure domain), or SQLite
   (single-writer, incompatible with the horizontally scaled media proxy).
2. **Migration tooling.** The repo has none. "Add schema migrations" cannot be
   satisfied without picking one and granting it credentials.
3. **Backfill and legal basis.** Importing 20k+ AniList records into a local
   store is a licensing question (AniList terms, per-field attribution), not
   only an engineering one.
4. **Moderation/ownership rules** (task 4) require a human process: who may
   edit a record, how a correction is reviewed, what happens to records that
   collide with an external id.
5. **Query patterns are unmeasured** (task 6). Indexing without evidence is
   guesswork, and the production traffic numbers are not in this repo.

Per the phase's own stop conditions ("a migration would be destructive or
requires production credentials"; "required external services are
unavailable"), implementation stops here. The design below is ready to execute
once (1)-(5) are answered.

## Proposed design (not implemented)

- **Identity**: `catalog_id` (internal, opaque, stable, never reused) plus
  `external_ids` (`anilist`, `mal`, `tmdb`, `anizip`, `kitsu`, `anidbid`).
  Public JSON keeps exposing the AniList id as `id`, so no client breaks;
  `catalog_id` lives server-side only until a versioned surface needs it.
- **Media types**: `series | season | movie | ova | ona | special | music`,
  derived from AniList `format` + `relations`, stored explicitly, with the
  rule "unknown stays unknown" rather than defaulting to `series`.
- **Titles**: `title_romaji`, `title_english`, `title_native` plus an alias
  table (`alias`, `kind`, `source`), unique per normalized alias. Search
  normalizes case, punctuation and romanization diacritics; no fuzzy match
  without a deterministic tiebreak.
- **Attributes**: genres, studios, release status, season, year as join
  tables or arrays (measure first), relations as a typed edge table
  (`source`, `target`, `relation_type`) so a season→series link is not a
  string.
- **Provenance**: `source`, `source_id`, `fetched_at`, `verified_at` per
  record and per field group, so a stale field can be refreshed without
  rewriting the row.
- **Precedence**: local edits > verified external > cached external > nothing.
  Same ordered-list model as `docs/audit/METADATA-INVENTORY.md`, never a vote.
- **Import/export**: streaming JSON/CSV importer with three modes
  (`validate`, `dry-run`, `apply`), conflict report (missing id, id mismatch,
  duplicate alias, conflicting external id), idempotent by external id,
  never deleting on absence.
- **Migrations**: expand/contract only; forward migration + tested rollback,
  backup before apply, no destructive rewrite of user data (the Phase 03 rule).
- **Fallback**: AniList-backed endpoints stay mounted during migration, and
  every catalog response reports which source answered (`source` field on a
  new versioned endpoint, not on the existing one).
- **Indexing**: start with the primary keys and the alias uniqueness index
  required by correctness, then add indexes only for queries measured in
  production (task 6).

## Cheap interim option (needs a product decision, not code)

Re-mount the six existing handlers behind `CacheShort` + the existing
rate-limited AniList client. That restores the documented catalog surface with
no new storage, no migrations, and zero new dependencies — but it re-adds the
AniList request load the handlers were removed to shed, and it is still not an
independent catalog. It is a one-line-per-route change plus OpenAPI rows;
say the word and it is Phase 10a.
