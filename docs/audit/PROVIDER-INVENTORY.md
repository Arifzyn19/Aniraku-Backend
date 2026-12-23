# Provider inventory — source of truth

Built from `internal/streaming` at `14adc9a`. The contributor rules doc is `docs/PROVIDERS.md`, but its catalog table is stale; the manager below is authoritative.

## Contract

> Update (2026-12-19): `providerPolicy` now also carries `Content`
> (`anime|donghua|movie|ova`, default `anime`) and `SourceKind`
> (`api|html`, default `api`). No family declares them yet; routing does not
> consume them. See `docs/PROVIDERS.md`.

`internal/streaming/manager.go:121-126`

```go
type Provider interface {
    Name() string
    Search(ctx context.Context, title string) ([]SearchResult, error)
    FindEpisodes(ctx context.Context, providerID string) ([]Episode, error)
    FindEpisodeSource(ctx context.Context, providerID string, episode int, lang string) (*SourceResult, error)
}
```

`SourceResult` carries `Sources`, playback `Headers`, `Downloads`, `ServerName(s)`, `Intro/Outro`. Resolve results are deep-copied (`cloneSourceResult`) on cache store and load; callers never mutate shared results.

## Instantiated providers (`manager.go:178-205`)

Anikoto, AnimeX, Zoko, FlixCloud, NiN, Kaa, AnimeGG, AniWaves, MegaVid, Zenbu, NovusCloud ×4 (`hd-1`..`hd-4`), AnV, AniXo, AniPM, Miruro.

## Status matrix

| Family | File | Upstream | Fan-out | Explicit | Auto fallback | Notes |
|---|---|---|---|---|---|---|
| `miruro` | `miruro.go` | `strm.cx` / `api.strm.cx` | yes (first) | yes | 1st | newest provider; aliases `miruro`, `anmitsu` |
| `anipm` | `anipm.go` | `ani.pm`, `embed.settlar.io` | yes | yes | 2nd | aliases `anipm`, `yui`, `mochi`, `daifuku` |
| `kaa` | `kaa.go` | `kaa.lt`, `krussdomi.com` | yes | yes | 3rd | dual-audio master; `al=sub/dub` strip only here |
| `flixcloud` | `flixcloud.go` | `flixcloud.cc`, `reanime.to` | yes | yes | 4th | Reanime **embeds**; only provider allowed for hentai besides Zoko |
| `zoko` | `zoko.go` | `zokoanime.video` | yes | yes | 5th | `zokoPaused=false`; AniList → MAL fallback; aliases `zoko`, `zokoanime`, `dango` |
| `animex` | `animex.go` | `animex.one`, `pp.animex.one`, CDN variants | yes | yes | 6th | plyr API; aliases include cute server names |
| `anv` | `anv.go` | `anv.to` | yes | yes | 7th | aliases `anv`, `mikan`, `nashi`, `bana`, `senbei` |
| `anixo` | `anixo.go` | `anixo.buzz` | yes | yes | 8th | aliases `anixo`, `kohaku`, `kompeito` |
| `novuscloud` | `novuscloud.go` | `novuscloud.buzz` | yes | yes | 9th | four instances; aliases `novuscloud`, `novus`, `matcha`, `azuki`, `kinako`, `kuri` |
| `megavid` | `megavid.go` | `megavid.buzz` | yes | yes | 10th | language verification layers; aliases `megavid`, `vidy`, `dorayaki` |
| `anikoto` | `anikoto.go` | `anikototv.to`, `megaplay.buzz` | yes | yes | 11th | aliases `anikoto`, `ichigo`, `anko`; full in-process decrypt |
| `animegg` | `animegg.go` | `animegg.org`, `vidcache.net` | no (`animeggEnabled=false`) | error unless flag on | off | removed under no-embed policy |
| `aniwaves` | `aniwaves.go` | `aniwaves.ru`, `echovideo.*`, `savedly.net` | no (commented out) | error | off | disabled 2026-11-05 |
| `zenbu` | `zenbu.go` | `zen-bu.cc`, `megadown.zen-bu.cc` | no | still resolves | off | removed from lineup 2026-12-12; Cloudflare blocks server-side clients |
| `nin` / `supaplay` | `nin.go` | `supaplay.fun` | no | yes | off | collector disabled; explicit `nin`/`supaplay`/`ramune` still routes |
| `anikoto` probe binaries | `cmd/anikoto-check`, `cmd/anipmprobe` | — | — | — | — | operator tools, not in CI |

Removed families return explicit errors: `mkissa`, `heave`, `animeheaven`, `ogflix`, `zenime`, `tryembed`, and old Miruro aliases (`hop`, `bonk`, `bee`, `moo`, `ally`, `pewe`, `kiwi`, `mimi`, ...) (`manager.go:465-490`).

## Fan-out and merge order

`FindAllServers` (`manager.go:629`) runs enabled collectors concurrently under `serverFanOutLifetime=15s`; each collector gets `collectorBudget=4s`. Early barrier: `collectorSoftBudget=3s` after AniPM/Kaa/FlixCloud report with servers, or `collectorTailExitAfter=1.5s` when only Zenbu/NovusCloud remain. Outstanding collectors finish on a detached context and merge into the stability snapshot.

Launch/merge order (`manager.go:741-754`):
`miruro → anipm → kaa → flixcloud → zoko → animex → anv → anixo → novuscloud → megavid → anikoto`
then disabled entries: `supaplay`, `animegg` (flag). Zenbu is commented out.

Post-merge: Zoko download merge, NiN subtitle borrow, MegaVid language verification, download attachment (AnimeDL, not FlixCloud), verdict sort (`proxy > direct > embed > dead`, ordering only).

## Explicit and fallback behavior

- Explicit provider normalizes cute names first (`manager.go:298-321`), then resolves only that family. `slug` is accepted for API compatibility and currently unused by Anikoto.
- Empty provider walks the serial chain in the fan-out order above; first non-empty result wins.
- Hentai gate: `isHentaiTitle` (cached 10 min) rejects Anikoto, AnimeX, NiN, AnimeGG, AniWaves, MegaVid, Zenbu, AnV, AniXo, NovusCloud before any upstream call; fallback for hentai is FlixCloud then Zoko.
- Quality filtering (`auto` = all) is applied per result, not by suppressing providers.

## Known inventory issues

1. Alias collision: `"kuri"` is a NovusCloud alias and also a documented Zenbu server name; explicit `kuri` cannot reach Zenbu.
2. `docs/PROVIDERS.md` still lists AnimeGG, AniWaves, Zenbu, and Supaplay as active catalog entries, and `docs/ARCHITECTURE.md:17` shows an older order without Miruro/AniPM/NovusCloud.
3. `collectorTailProviders` still names `zenbu` although Zenbu is no longer launched in the fan-out; harmless but misleading.
