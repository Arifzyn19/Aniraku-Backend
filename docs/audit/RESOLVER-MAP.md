# Resolver map — how a source reaches a client

Phase 06 deliverable: one page that answers "where does this result come
from, and why is it first?" for both streaming entry points. Code is the
truth; file and function names below are the index into it.

## Two flows, one answer shape

| Flow | Entry point | Selection |
|:--|:--|:--|
| `/api/v1/servers` | `Manager.FindAllServers` | every enabled collector at once, merged |
| `/api/v1/stream` | `Manager.GetSourcesForProviderWithSlug` → `getSourcesForProviderWithSlug` | one family when `provider` is set, else the serial fallback chain |

Both end in `core.StreamResult{ Sources, Headers, Qualities, Downloads,
Intro, Outro }`. `/servers` returns `[]core.Server`, which adds `Name`,
`Provider`, `Lang` per server. No field was added in this phase: the
normalized model already existed, it was only undocumented.

## Pipeline stages

1. **Collect** — `providerFanOut(hentai)` from the registry table, one
   goroutine per family, `collectorBudget` (4 s) each inside
   `serverFanOutLifetime` (15 s). A collector never mutates shared state; it
   returns a fresh slice. Explicit requests call one `try*` resolver instead.
2. **Normalize** — each adapter maps its upstream into `core.Server` +
   `core.Source` (URL, type, quality, subtitles, verification). Display
   names are applied once per family (`appendNamedServers` / `cuteServerName`);
   a family with more sources than names drops the weaker duplicate instead
   of repeating a label.
3. **Provider-specific merge rules** — applied after collection, before
   ranking, in this order (`finishServerFanOut`):
   - `mergeZokoDownloads` — Anikoto download links ride on Zoko servers
     (skipped for hentai: it would route an adult title to a gated provider).
   - `mergeNiNSubtitles` — Supaplay borrows verified subtitle tracks
     (Niko → AnimeX → Zoko), because it serves none of its own.
   - `verifyMegaVidLang` — Megavid runs on a shared backend whose language
     labels lie; a probe decides whether the pool ships.
   - Dub subtitles — Sora-only, enforced centrally in `withDubSubtitles`.
   - `al=` audio strip — kaa HLS only.
4. **Dedupe** — `dedupeServers` (safe key: provider + label + language).
5. **Rank** — `sort.SliceStable` by `serverVerdictRank` (descending).
6. **Serialize** — HTTP handlers wrap every URL into `/api/v1/proxy?...`
   per request (`copy-on-wrap`). Ranking never sees a wrapped URL and caches
   never store one.

## Ranking formula (explainable, deterministic)

`rankServer(streamRankWeights, server)`:

```
ranked family:   PlayOrder × ProviderSpacing + verdict × VerdictStep + (AnimeX && "Hana" ? HanaBonus : 0)
unranked family: verdict × VerdictStep + healthHint
```

- `verdict` = best verification tag across the server's sources
  (`proxy` 3 > `direct` 2 > `embed` 1 > `dead` 0). A hint, never a filter:
  CDNs serve different clients differently.
- `ProviderSpacing` (10) is wider than the whole intra-tier spread
  (`3 × VerdictStep + HanaBonus` = 8), so a healthy low-priority provider can
  never jump above a flapping high-priority one. Guarded by
  `TestRankWeightsKeepTiersSeparated`.
- `healthHint` applies to families **without** `PlayOrder` only
  (`health.go`), so measured health reorders unranked tail providers and
  nothing else.
- Ties keep the fixed merge order because the sort is stable, so two
  identical requests return the same order.
- Weights are compile-time (`streamRankWeights`), not env config: there is no
  operational need to retune them without a deploy, and a mistyped runtime
  knob silently reorders every provider on the player screen.

## Deduplication

Key = `provider \x00 label \x00 lang`. URLs are excluded on purpose: proxy
URLs carry a per-request nonce, so a URL-keyed dedupe would never match, and
any log line counting dupes would carry a signed URL. A duplicate keeps the
first (higher-priority pool) metadata and unions the later one's unique
`type` + `quality` offers, so a second mirror survives while an exact repeat
is dropped. Different languages are never merged.

## Language, quality, content gates

- **Language** is a hard input, not a ranking input. Each adapter reads the
  sub or dub listing it was asked for; caches are keyed with `lang`, and
  cross-language borrowing exists only where documented in the adapter
  (dub subtitles come from Sora). Wrong-language results are rejected by the
  adapter that fetched them, not by a post-hoc filter.
- **Quality** filtering is `filterByQuality` over provider-returned labels
  (case-insensitive substring, `auto`/empty = all). A filter that matches
  nothing falls back to the unfiltered list rather than an empty answer.
- **Content gate** is a registry flag (`SFWOnlyExplicit` / `SFWOnlyFanout`),
  evaluated before any upstream call. Hentai titles reach FlixCloud and Zoko
  only.

## Wrong episode / season handling

No generic "episode looks wrong" heuristic was added. The evidence-based
guards that already exist stay in their adapters, where the upstream shape is
known:

- AnimeGG: title scoring, episode-coverage expectation plus prequel-offset
  rejection (`animeggPrequelOffset`, the prequel-shadow guard in
  `animegg.go`), and part-number handling.
- Kaa: positional server labels map to the master playlist the site actually
  served for that episode.
- Zoko / AnimeX: probe verification on the resolved playlist.
- Anikoto: AniList-keyed, MAL-keyed fallback for the same title.

Adding a cross-provider season/episode heuristic would fabricate certainty
from titles alone; that is deliberately out of scope until a provider exposes
episode evidence worth trusting.

## Adding to this pipeline

Provider-specific behavior belongs in the adapter or in an explicitly named
merge function above — never inline in the merge list, and never inside the
ranking formula. A new adapter that needs a shared merge rule adds a step to
`finishServerFanOut` with a test for the rule, not a special case inside the
sort.
