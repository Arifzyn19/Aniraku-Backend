# Episode numbering, assets and subtitle metadata

Phase 11 asked for a numbering model, asset records and validated subtitle
metadata. This page records the model the backend actually implements, the
one gap it fixes (subtitle flags), and the gaps it deliberately keeps.

## Numbering model

Three numbers are named in the phase spec. Today they collapse into one, on
purpose:

| Name | Value | Where |
|:--|:--|:--|
| display number | 1..N position in the AniList episode list | `catalog.go` `episodes[i]["number"]` |
| provider lookup number | the same integer | `POST /api/v1/stream` `episode`, `GET /api/v1/servers?episode=` |
| absolute number | the same integer | nowhere stored |

`GET /api/v1/anime/{id}/episodes` builds the list from `episodeCount` and
numbers it `1..count`; the client sends that number straight back to the
streaming manager, which passes it to every provider's
`FindEpisodeSource(ctx, providerID, episode, lang)`. Nothing rewrites it, so
a provider lookup can never overwrite canonical display numbering — there is
no second number to overwrite it with.

**Specials are not representable.** `Stream` rejects `episode == 0`, AniZip
keys and TMDB season-0 entries outside `[1, count]` are dropped, and the
routes have no notion of a season. A special that AniList numbers as its own
entry works like any other episode; a special that providers list outside the
main sequence is unreachable.

**Split cours** are two AniList entries with independent `1..N` numbering, so
the display number restarts per cour and no absolute offset is invented.
The only place a provider offset exists is inside `animegg`'s series matcher
(`animegg.go`, prequel-span offset), which is provider-private: it picks the
right provider series and never changes the number the API reports.

Deterministic ordering is structural (generate `1..count`, never sort a set),
so there is no ordering test to write. What did need bounding is `count`:
AniList `episodes`, an AniZip map key, a TMDB season length and an Anisearch
key were each trusted, and a corrupt large value reached
`make([]map[string]any, n)` and the response cache. `clampEpisodeCount`
(`catalog.go`) now maps anything outside `[0, 2000]` into range and logs a
warning; `TestClampEpisodeCount` pins the boundary.

## Episode → title and episode → source

Episode titles/thumbnails: ordered merge in `GetEpisodes` (AniZip, then TMDB,
then Anisearch), with per-source validity (`tmdb.IsPublishedTitle`,
`tmdb.HasVerifiedTmdbThumbnail`, `tmdb.IsValidAniZipThumbnail`). See
`docs/audit/METADATA-INVENTORY.md` for the precedence table and the
conflict tests.

Episode → source has no stored mapping: the streaming manager resolves
`(anilistID, episode, lang)` per request against the provider registry, and
`docs/audit/RESOLVER-MAP.md` documents the pipeline. There is no mapping
table to get stale, and no provider name enters the episode response until a
source is actually found.

## Assets

Thumbnails, posters and banners are validated URLs from a known source, never
constructed from an id: TMDB `image.tmdb.org/t/p/...`, AniZip art, or the
AniList/AniZip cover as episode fallback. A missing asset leaves the field
absent — it never invalidates the episode record, which satisfies "missing
media assets do not invalidate catalog records".

## Subtitle metadata (the Phase 11 change)

`core.Subtitle` gained three optional fields, populated at the single point
where tracks converge (`buildSubtitle`, plus the two providers that build a
track directly):

| Field | Source | Notes |
|:--|:--|:--|
| `format` | URL extension, before `?`/`#` | `vtt`, `srt`, `ass`, `ssa`, `ttml`, `dfxp`, `sub`; empty when absent |
| `forced` | label contains "forced" | structured view of a decoration that used to be prose only |
| `sdh` | label contains "sdh" / "hearing impaired" / "deaf" | same |

`lang` and `label` are unchanged byte for byte: the existing client matches
`lang` values like `"en (SDH)"`, so the flags were added *next to* the
historical suffix rather than replacing it. `format` is a player hint; the
proxy still rewrites `Content-Type` for these containers, so a wrong
extension cannot make the browser mis-render a track.

Tests: `internal/streaming/subtitle_flags_test.go` (8 cases, including a
query string that is not a format and a fragment), `subtitlelang_test.go`
(language resolution unchanged).

## Availability vs metadata

`Source.Verification` (`proxy | direct | embed | dead`) is the availability
signal, produced by the playback probe and used only for ordering. Episode
metadata is independent of it: an episode exists in the list whether or not
any provider currently serves it, and an unavailable provider never removes
an episode.

## Not implemented, on purpose

- **No absolute-number field.** No source in this stack exposes a reliable
  absolute number that disagrees with the AniList entry's own numbering;
  deriving one would be a guess surfaced as data.
- **No season/part column.** AniList already splits cours into separate
  entries, and `/episodes` takes one AniList id. Modelling seasons locally
  belongs to Phase 10's catalog schema, which is gated on storage ownership.
- **No stored episode→source mapping.** It is a live resolution; caching it
  would serve dead links after a token rotation.
- **No subtitle source-provenance field.** Tracks are rewritten through the
  proxy and providers are not exposed per track; a `provider` field here
  would leak internal provider names into the public contract.
