# Streaming providers: contributor guide

All provider code lives in `internal/streaming/`, orchestrated by
`manager.go`, played through `internal/api/v1/proxy.go`. This is the
document to read before touching any of it. It states the rules as they
are enforced in code, not as aspirations. `docs/audit/RESOLVER-MAP.md` maps
the pipeline stage by stage (collect → normalize → provider merges → dedupe →
rank → serialize) and documents the ranking formula; ranking and
deduplication live in `internal/streaming/resolver.go`.

## Provider contract

Every adapter is compiled into this binary; there are no runtime Go plugins,
uploaded scripts or remote executables, and there will not be. The contract is
a `providerPolicy` record in `registry.go` plus the adapter behind it, at
`providerContractVersion` (currently **1**). A record that declares any other
version fails `NewManager` at startup instead of running against a contract it
was not written for.

Manifest schema (`ProviderManifest`, derived from the record, never restated):

| Field | Meaning |
|:--|:--|
| `id` | stable family id, lowercase, no spaces, unique |
| `aliases` | alternate names clients may send (cute server names included) |
| `contract_version` | contract the record was written against |
| `languages` | the parameter set the resolver can ask for: `sub`, `dub` |
| `capabilities` | derived: `collect`, `explicit`, `fallback`, `sfw-only-explicit`, `sfw-only-fanout` |
| `play_order` | playback-sort priority, `0` = unranked |

Languages are a manager-contract claim, not a per-provider promise: whether a
title has a dub is discovered at resolve time, and the adapter answers with an
error for a language it cannot serve. Capabilities are computed from the
record, so the manifest can never disagree with the routing table.

Bumping the contract version is a deliberate act: change the record shape or a
resolver signature, bump `providerContractVersion`, add the version to the
history comment, and update every record in the same commit.

### Contract tests

`provider_contract_test.go` is the reusable checklist. Run it for any new
adapter:

```bash
go test ./internal/streaming/ -run 'TestProvider' -v
```

It enforces: every manifest validates, capabilities match the record, aliases
are not double-booked, a stale `contract_version` is rejected, resolvers
respect a cancelled context (no unbounded upstream call after the request is
gone) and at least one adapter implements `hostLearner`. Upstream behavior
(finds real sources, correct episode) is **not** testable here: only
`ANIRAKU_LIVE_PROBE=1` can claim that.


## Provider catalog

Resolves are AniList-keyed: `FindEpisodeSource(ctx, anilistID, episode,
lang)` with `lang` ∈ `sub`/`dub`.

Each record also declares `Content` (`anime`, `donghua`, `movie`, `ova`) and
`SourceKind` (`api` or `html`). Both are optional: an empty `Content` means
`anime` and an empty `SourceKind` means `api`, so families written before the
fields existed boot unchanged. They are declared capabilities and ordering
hints, never filters: a request is not restricted to the declared content.

Registration lives in one table,
`providerPolicies` in `internal/streaming/registry.go`: it defines the family
ID, aliases, hentai policy, fan-out and fallback participation, explicit
availability and playback priority (`PlayOrder`). That table, not this
document, is the order: `/stream` fallback order, `/servers` merge order and
sort priority all derive from it. `NewManager` panics on a malformed table
(duplicate ID, double-booked alias, two providers sharing a priority), so a
half-registered provider never boots.

State per family (2026-12-12):

| Family | State |
|:--|:--|
| `miruro`, `anipm`, `kaa`, `flixcloud`, `zoko`, `animex`, `anv`, `anixo`, `novuscloud`, `megavid`, `anikoto` | collected + fallback (Miruro first) |
| `supaplay` (aliases `nin`, `ramune`) | explicit only; collector off since 2026-12-03 (6 s hangs, 0 sources) |
| `animegg` | registered; collector/fallback only when `animeggEnabled` (off in production, no-embed policy) |
| `aniwaves` | disabled 2026-11-05; explicit requests return "temporarily unavailable" |
| `zenbu` | explicit only since 2026-12-12 (megadown blocks server-side clients); Megavid covers the same library |
| `mkissa`, `heave`/`animeheaven`, `tensho`, old Miruro lineup | removed; explicit requests return a `removed` error naming the replacement |

Hentai titles reach `flixcloud` and `zoko` only. `miruro`, `anipm` and `kaa`
answer explicit requests for adult titles but are never probed for them
(`SFWOnlyFanout` without `SFWOnlyExplicit`).

The table below is descriptive: display servers and what each family serves.

| Family (`provider`) | Display servers (`name`) | What it serves |
|:--|:--|:--|
| `anikoto` | Niko (AniList-keyed), Momo (MAL-keyed) | MegaPlay direct HLS, verified segments |
| `animex` | Mochi/yuki, Chibi/neko, Kira/zuna, Sora, Koharu/uwu, Lumi/beep, Anzu/loli, Hana/nero, Nuri (new ids) | plyr API, direct URLs |
| `zoko` | Zoko | ZokoAnime direct HLS (AniList → MAL fallback), probe-verified |
| `flixcloud` | Yuta, Syota, Mike (by access-ID order) | Reanime **embeds** for the embedded player |
| `supaplay` (alias `nin`) | NiN | Supaplay hls-proxy relay, playlist-verified; subtitles borrowed from siblings |
| `kaa` | Nico, robin, D'Luff, zoro, sanji, nami, usopp, chopper, franky, brook, jimbei, then `kaa-N` (positional) | kaa.lt krussdomi **master** playlists (dual-audio) |
| `animegg` | Sunny, Yolky, Eggy (positional per mirror tab) | animegg.org direct mp4, highest quality per tab |
| `aniwaves` | Nami (Vidplay), Coral (MyCloud), Pearl (DatSaV/savedly), Wavy/Bubbles/Shelly (fallback) | echovideo multi-rendition HLS masters + top savedly mp4 |
| `megavid` | Vidy | megavid.buzz JSON API (AnimeX-codec files + `/vid/` gateway), language-verified |
| `zenbu` | Yuzu, Ume (shorekeeper), Ringo, Budo, Kaki, Kuri (encore), Biwa, Ichijiku (roccia), Melon, Suika (carlotta) | zen-bu.cc stream index (`megadown.zen-bu.cc/episodes/<anilistId>/<ep>?provider=<id>`): one `audio`-tagged HLS master per entry on Cloudflare Worker edges, every published URL probed master → child → segment; roccia/carlotta are sub-only, dub entries come only from shorekeeper/encore; label-less sprite tracks are dropped |
| `mkissa` | — | removed (2026-11-21, operator) |

Removed providers return a `removed` error naming them explicitly
(`miruro`, `zenime`, `tryembed`, `heave`, `tensho`, …): never
silently fall through. `tensho` is gone because zangetsu.cc stopped
answering; `zenbu` replaces it with the same AniList-keyed role.

## Request flows

### `GET /api/v1/servers`: fan-out list
`FindAllServers` runs every enabled provider collector **concurrently** (15 s
total, 4 s per collector; per-collector timings logged as `collectorMs`),
then:
1. `mergeZokoDownloads`: Anikoto download links ride onto Zoko servers.
2. `mergeNiNSubtitles`: NiN borrows verified tracks (Niko → animex → Zoko).
3. `verifyMegaVidLang`: Vidy language verification (below).
4. Merge in fixed provider order; `attachDownloadLinks` (AnimeDL, all
   sources but FlixCloud); stable-sort by
   playback verdict (`proxy > direct > embed > dead`: ordering hint only,
   never a filter). After sorting, each server gets an advisory
   `confidence` (0-100) and `evidence` codes (`title_exact`,
   `probe_passed`, `lang_verified`, `multi_source`): computed, never used
   to reorder, and never carrying a URL, host or token.
5. Every source URL is wrapped into `/api/v1/proxy?...` per request
   (**copy-on-wrap**: provider resolve caches are never mutated).

Identical requests share one cold fan-out and then reuse its raw server list
for 90 seconds. An incomplete list missing kaa or zenbu is held for only 5
seconds so the next request can retry quickly. A collector that returns empty
or loses a previously verified slot reuses that slot for 10 minutes, or 2
hours for kaa and zenbu.
The keys include title, episode, language, content gate, and provider. Only raw
upstream values are stored; proxy URLs are built per request. `refresh=1`
bypasses the snapshot and last-good fallback.

Hentai titles only reach Zoko (MAL-keyed) + FlixCloud; every other
collector is skipped before any upstream call.

### Provider health (`GET /api/v1/metrics`, admin)
Every collector run and every explicit resolve records one outcome per
family: success (sources returned), empty (answered, nothing playable),
timeout or error (`internal/streaming/health.go`). Records are keyed by
registry family, so the map cannot grow with traffic, and nothing but
counters, an EWMA latency and two timestamps is stored: no URLs, titles,
tokens or user identifiers.

State ladder: `idle` (never exercised) → `ready` → `degraded` (any
consecutive failure) → `failing` (3+). An empty answer never counts as a
failure: a narrow catalog saying "not here" is not an outage. A success clears
the streak but keeps the counters, so recovery is visible.

Health is a **hint, never a filter**: it only breaks ties between families
that carry no `PlayOrder`. A ranked provider keeps its operator priority
through any amount of flapping, and no provider is ever removed from the
fallback chain because of health. The existing protections stay as they are:
concurrent fan-out, 4 s per collector, 15 s request lifetime, serial fallback
with per-provider deadlines. No extra circuit breaker is layered on top —
those bounded calls already fail an outage closed without stalling the
service.

### `POST /api/v1/stream`: explicit / fallback resolve
With `provider` set (family **or** cute name: `Sunny`, `Nami`, `Nest`,
`animegg` sub-ids like `yuki` all route), only that provider
resolves. Empty `provider` walks the fallback chain serially, first hit
wins. `quality` filters provider-returned labels (`auto` = all).

### `/api/v1/proxy`: media proxy
uTLS transport chain, SSRF dialer guard, static + dynamic CDN allowlist,
**no redirects ever** (upstream 3xx → 502, so providers must ship final
URLs), HLS rewrite (child URIs absolutized per RFC 3986, `al=sub/dub`
audio-strip, per-request nonce), VOD playlist body cache (45 s, raw bytes
only: never wrapped URLs).

## Rules (enforced, not optional)

- **Copy-on-wrap / clone-on-cache.** Provider resolve caches store *and*
  return deep copies (`cloneSourceResult`). No caller may mutate a shared
  result. (History: in-place wrapping once froze localhost URLs into every
  response.)
- **Strict per-lang.** Sub reads sub listings, dub reads dub listings, no
  cross fallback: except where a provider's dub-only/sub-only gaps are
  genuine, and explicit exceptions documented in code. Caches are
  keyed **with** lang.
- **Dub subtitles: Sora-only.** Only Sora (animex) dub carries the Nico
  (kaa) subtitle files, enforced centrally in
  `withDubSubtitles`. Every other dub keeps its defaults.
- **`al=` audio strip: kaa HLS only.** Attached solely to
  krussdomi/kaa masters (the only dual-audio in the catalog).
- **Cute names are routing aliases.** `GetSourcesForProviderWithSlug`
  normalizes them (case-insensitive) before the switch; keep the alias
  lists complete when adding servers.
- **AnimeGG dub gate.** Dub lists only at ≥720p best quality; low-quality
  dubs never surface. Each tab ships its single best mp4 (mp4 has no
  mid-stream quality switch; the player starts on the highest).
- **AnimeGG prequel-shadow rejection.** A numbered sequel query answered
  by an unnumbered slug covering exactly the prequel span is the
  prequel's listing: rejected instead of serving wrong-season content.
- **AnimeGG watch-page guard.** The watch page must name the requested
  episode number; mismatches drop instead of listing wrong content.
- **MegaVid verification** (`verifyMegaVidLang`), first decisive signal
  wins per source: (0) corroboration gate: Vidy lists only alongside
  another provider (fan-out only); (1) m3u `TYPE=AUDIO LANGUAGE`
  declarations; (2) TS PMT ISO-639 segment descriptors (ground truth);
  (3) file identity vs Anikoto (drop only with a same-lang reference).
  Unverifiable lists; every drop logs its layer reason.
- **Hentai gate.** Anikoto/AnimeX/NiN/kaa/AnimeGG/AniWaves/
  MegaVid/Zenbu never receive hentai titles.
- **Short server-list stability cache.** Raw results are snapshotted for 90
  seconds (5 seconds when kaa or zenbu is missing). Request-specific proxy
  URLs never enter the cache. Longer-lived provider resolve caches remain:
  Anikoto 5 min fresh (+stale), kaa slug 24 h + resolve 10 min
  (lang-keyed), AnimeGG/AniWaves show 24 h + resolve 10 min,
  MegaVid fresh per resolve (short-lived tokens),
  Zenbu index episode | none (fresh per resolve).
- **Upstream AniList endpoint is `https://graphql.aniraku.tech`** (zero
  rate limit): never `graphql.anilist.co`.

## Probes (verify before listing)

A source lists only if reachable **from this egress** with player-shaped
requests: `probeSegmentsLenient` (master → media → segment bytes),
`probePlaylistsLenient` (playlist depth, warms the VOD cache),
`probeMediaFileLenient` (direct files + magic bytes),
`probeSegmentsStrict` (where edge alternatives exist). Verdicts are
lenient by default: definitive blocks only. Shared helpers live in
`segment_probe.go`; TS language parsing (`tsAudioLangs`) and m3u audio
parsing (`m3uAudioLangs`) back the verification layers.

## Adding a provider: checklist

0. Start from `internal/streaming/PROVIDER-TEMPLATE.go.txt` (drop `.txt`):
   it already has the netguard client, `SetHostLearner` and the resolver
   signatures the contract expects.
1. New file `internal/streaming/<family>.go`: `Provider` interface
   (`Name/Search/FindEpisodes/FindEpisodeSource`), own `http.Client`
   with `netguard` transport, `SetHostLearner` + `learnURLHost` every
   verified host (feeds the proxy allowlist).
2. Resolve AniList-keyed; normalize `lang` to `sub`/`dub` on entry.
3. Probe every shipped URL from this egress; skip embeds unless the
   provider *is* the embed path (flixcloud); resolve redirects
   provider-side (the proxy refuses 3xx).
4. Cache with TTL + `cloneSourceResult` on store **and** load; key with
   lang; document why the TTL is safe for the token lifetimes.
5. `SourceResult{Headers}` carries playback headers (Referer/Origin);
   `Verification: "proxy"` only when probed; `ServerNames` set.
6. Wire the family in `internal/streaming/registry.go`: one
   `providerPolicy` record (ContractVersion, ID, aliases, hentai flags,
   collector + enable switch, `try*` resolver, fallback participation,
   `PlayOrder`). Nothing else: the alias map, hentai gate, fan-out list,
   fallback chain, sort weights and manifest all derive from the table.
   Never hand-count a WaitGroup.
7. `proxy_allowlist.go`: static suffixes for any new CDN host.
8. Tests: pure parsing/scoring units + `httptest` fixture end-to-end
   (override base URLs + plain client: netguard blocks fixture IPs) +
   failure/gate cases. Extend `live_probe_test.go` (env-guarded,
   never CI-blocking).
9. Contract tests: `go test ./internal/streaming/ -run 'TestProvider' -v`
   must pass unchanged. Do not weaken an assertion to make an adapter fit;
   fix the adapter or bump the contract version deliberately.
10. Update this doc's catalog table + `docs/openapi.yaml` if routes change.

### Review before merging an upstream integration

Three reviews, all required, all recorded in the PR that adds the family:

- **Legal / terms.** The upstream's terms must allow automated access and
  the content it serves must be licensable in the jurisdictions the service
  is offered in. "The API is public" is not a licence. If the answer is
  unclear, the provider stays out; a removed family keeps a `removed` error
  rather than silently disappearing. Record the answer as a provider
  eligibility record (`docs/streaming/provider-eligibility/` in the
  extension pack: permission, licensing position, hosts, takedown contact,
  robots snapshot, no-bypass attestation). A provider without a completed
  record is ineligible, not "pending".
- **Reliability.** Live probe evidence from the deployment egress
  (`ANIRAKU_LIVE_PROBE=1`), not from a laptop and not from parsing success
  alone. State the observed resolve latency, the failure shape when the
  upstream is down, and whether it needs an `outageBreaker` budget.
- **Security.** Every host the adapter fetches must be a fixed, known host
  (no user-supplied URLs), every shipped URL must be probed and its hosts fed
  to the allowlist, playback headers must not carry credentials, and nothing
  may log URLs, cookies, tokens or user identifiers. Never weaken `netguard`,
  the no-redirect proxy rule or the SSRF dial guard to make an integration
  work.

## Verification & ops runbook

- Gates (CI): `gofmt -l .` clean, `go build ./...`, `go vet ./...`,
  `go test ./... -race -count=1`, `govulncheck ./...`, `go mod tidy`
  clean. Full `-race` suite is mandatory before push.
- Live probe (needs prod-egress semantics):
  `go test -c ./internal/streaming/ -o /tmp/streaming.test`,
  copy to the server, run with
  `ANIRAKU_LIVE_PROBE=1 ANIRAKU_LIVE_PROBE_ID=.. ANIRAKU_LIVE_PROBE_EP=.. ANIRAKU_LIVE_PROBE_LANG=..`.
  The probe prints per-provider OK/FAIL: the evidence required before
  claiming a provider works.
- Deploy: CI builds and publishes the release binary; the box runs a bare
  systemd unit. Swap + restart:
  build `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath
  -ldflags="-s -w" -o aniraku-server-arm64 ./cmd/aniraku-server`,
  copy to the box, `mv` it over `~/aniraku-bin/aniraku-server`,
  `sudo -n systemctl restart aniraku-api.service`, then health `200`
  + a live `/servers` check. Always rebase before push (another actor
  commits).
- Disk: the app writes zero bytes to disk (VOD cache is RAM-only);
  journald capped at 200M. No build step runs on the box, so there is
  no build cache to grow.
- Debugging: `collectorMs` + `fan-out complete` lines show the slow
  collector; a missing `fan-out complete` with resolving providers means
  the fan-out is wedged; per-layer drop reasons log at Warn.
