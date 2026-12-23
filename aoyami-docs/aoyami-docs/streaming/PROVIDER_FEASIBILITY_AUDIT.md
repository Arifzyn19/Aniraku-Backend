# Provider Feasibility Audit

> **Status:** audit only. No adapter, scraper, route, config key or dependency was
> added. No protected content was fetched: this audit used DNS, HTTP status,
> `robots.txt`, `llms.txt` and public API error codes only.

Audit date: **2026-12-19**. Egress: single host (Termux/Android, Indonesian
residential IP). Baseline commit `36866b1`.

## 1. Method and its limits

For each candidate, four questions were asked in this order:

1. **Identity** — which host is the real site? (DNS resolution + page title)
2. **Reachability** — does it answer from this egress? (HTTP status, TLS chain)
3. **Policy** — what does `robots.txt` / `llms.txt` say about automated access?
4. **Access path** — is there a documented API, or only HTML? Any DRM, CAPTCHA,
   signed request or Cloudflare challenge in the way?

Limits, stated so the table is not over-read:

- A `000` result means *this egress failed to complete a request* (timeout, TLS,
  Cloudflare), **not** that the site is down for everyone.
- Country and licence status were not tested; both are legal questions, not HTTP.
- Whether a host is reachable says nothing about whether using it is permitted.
- No API key exists for any candidate; no account was created anywhere.

## 2. Measured results

| Candidate | Host tested | DNS | HTTP | `robots.txt` | Public API | Verdict |
|---|---|---|---|---|---|---|
| **Anichin** | `anichin.id`, `anichin.co` | ok | 200, title `ANICHIN - FANSUB DONGHUA SUBTITLE INDONESIA` | `.co`: `nginx` 404 (no policy served); `.id` not fetched | `/wp-json/wp/v2/posts` → 404 on `.id` (not WordPress REST) | Technically plausible HTML; **blocked on permission** |
| **Donghub** | `donghub.id` | **NXDOMAIN** | — | — | — | **Not verifiable** — no address for this name |
| **Animexin** | `animexin.com`, `animexin.xyz` | ok | 200 | `Allow: /`, `LLM-Policy: /llms.txt` | — | **Dead name** — `llms.txt` says the domain is for sale on GoDaddy; `.xyz` is a parked page ("This domain may be for sale") |
| **HiAnime** | `hianime.to`, `hianimez.to` | ok | `curl (28)` timeout after 15 s; `hianimez.to` answers `301` via Cloudflare | not retrievable | none documented | **Blocked** — Cloudflare/geo edge, plus permission |
| **OtakuDesu** | `otakudesu.cloud`, `otakudesu.care` | `.care` NXDOMAIN | `523` (Cloudflare origin unreachable), retry `000` | not retrievable | `/wp-json/...` → 523 | **Unreachable now** — domain churn; cannot verify |
| **Oploverz** | `oploverz.xyz`, `oploverz.now` | ok | `.xyz` 200 but empty `llms.txt`, same IP as the parked `animexin.com` (99.83.224.181); `.now` no answer | `Allow: /`, `LLM-Policy` | none found | **Unverified / possibly parked** — operator must supply the live host |
| **Gomunime** | `gomunime.com`, `gomunime.top`, `gomunime.net` | `.net` NXDOMAIN | `.com` TLS chain incomplete (OpenSSL 20); `.top` 200, title `Gomunime — Nonton Anime Sub Indo` | `.top`: `User-agent: * Allow: /`, `Content-Signal: search=yes, ai-train=no, use=reference` | `/wp-json/...` → 410 | Technically plausible HTML; **crawling for search allowed, AI use restricted**; ToS/copyright unresolved |
| **Bilibili** (official) | `bilibili.com`, `api.bilibili.com` | ok | site `301`; `api.bilibili.com/x/web-interface/view` → **412** (signature/anti-bot required) | n/a | documented Open Platform, requires app key + signed (WBI) requests | **Blocked** — official access needs an agreement and key; playback is DRM |
| **iQIYI** (official) | `iqiyi.com` | ok | `301` | n/a | partner API only | **Blocked** — licensing agreement + Widevine DRM; no public stream API |

## 2b. Second pass — operator supplied the live domains (2026-12-19)

The operator reported that three names had moved. Re-measured, same method and
same egress. **Rows below supersede the matching rows in §2, which are kept as
history.**

| Candidate | Host tested | HTTP | Title served | Machine-readable surface | Verdict |
|---|---|---|---|---|---|
| **Anichin** | `anichin.moe` (replaces `.co`/`.id`) | 200 via Cloudflare (172.67.205.227) | `Anichin - Nonton Donghua Sub Indo Terbaru` | `/wp-json/wp/v2/posts` → **403**, `/feed/` → 403; `/?s=<q>` → 200 HTML | Live, **HTML-only** behind a Cloudflare edge; blocked on permission |
| **Animexin** | `animexin.dev` (replaces the for-sale `.com`/parked `.xyz`) | 200 (172.67.146.193) | `AnimeXin - Streaming Download Donghua Subtitle Indonesia English` | **WordPress REST open**: `/wp-json/wp/v2/posts` → 200 JSON, `/wp-json/wp/v2/search?search=` → 200, `/wp-json/wp/v2/types` exposes an `anime` post type; categories are per series (`wu-dong-qian-kun-s3`, …) | **Best technical candidate** — a real API, donghua catalogue, episode slugs carry `indonesia-english-sub` |
| **Oploverz** | `oploverz.xin` (replaces `.xyz`/`.now`) | 200 (104.21.38.99) | `Oploverz Plus: Nonton Anime Sub Indo Terlengkap` | `sitemap.xml` → 200 XML; `/wp-json/...` → 404; `?feed=rss2` → 200 but returns SPA HTML; homepage ships `/api/account`, `/api/uc-browser-block` only | Live but **JS-rendered SPA**, no content API found; needs a JS-capable path — worst fit for a server adapter |

Policy text changed with the domains, so read it per host:

- `anichin.moe` and `oploverz.xin` now serve `Content-Signal: search=yes,
  ai-train=no, use=reference` with `Allow: /` for `User-agent: *`.
- `animexin.dev` has **no `User-agent: *` rule at all** — it only disallows named
  AI bots (`GPTBot`, `ClaudeBot`, `CCBot`, `Bytespider`, `PerplexityBot`,
  `MistralAI-User`, `DuckAssistBot`, …). A plain client is not addressed either
  way.

Neither reading grants a playback licence. `Content-Signal: use=reference`
permits *reference-style* consumption, not redistributing streams; a missing
`User-agent: *` block is the absence of a restriction, not permission. §4 still
applies unchanged: **all three stay blocked on written permission**, but two of
the three are no longer technically dead ends.

Consequence for §5: Anichin, Animexin and Oploverz each move from "unverifiable
— supply a domain" to "domain confirmed; unblock needs the §4 record". Donghub,
HiAnime, OtakuDesu, Bilibili and iQIYI verdicts are unchanged.

## 2c. Third pass — second operator-supplied batch (2026-12-19)

Same method, same egress. Three more hosts, one of them the apparent successor
to a name that was NXDOMAIN in §2.

| Candidate | Host tested | HTTP | Title served | Machine-readable surface | Verdict |
|---|---|---|---|---|---|
| **OtakuDesu** | `otakudesu.show` (replaces `.cloud`/`.care`) | 200 (104.21.50.18) | `Otaku Desu \| Nonton dan Streaming Anime Subtitle Indonesia` | WordPress, but `/wp-json/...` → **401**, `/?feed=rss2` → 403; `sitemap_index.xml` (Yoast) → 200; `/?s=<q>` → 200 HTML. Stable URL shapes `/anime/<slug>-sub-indo/`, `/episode/<slug>-sub-indo/`; current content (BTR ep 284) | Live, **HTML-only with REST locked**; blocked on permission |
| **Donghive** | `donghive.vip` | 200 (104.21.16.16) | `Donghive - Nonton Anime Anichin, Auratail, Donghub, Donghive, Anixverse, Animexin, Kazefuri Donghua …` | **WordPress REST open**: `/wp-json/wp/v2/posts` → 200 JSON, `/wp-json/wp/v2/types` → 200; posts are donghua episodes (`lord-of-the-ancient-god-grave-episode-510…`, `a-record-of-mortals-journey-to-immortality-episode-205…`) | **New best technical candidate.** Its own title claims to aggregate Anichin / Donghub / Animexin / Auratail / Anixverse / Kazefuri — i.e. the Donghub content that was NXDOMAIN now sits here |
| **HiAnime** | `hianime.ms` (replaces `.to`) | 200 (104.21.56.85) | `Hianime - Watch Anime Online Free in HD Sub & Dub` | Custom PHP template (`/templates/hianimev2/assets/js/`), not WordPress: `/wp-json/...` → 404, `?feed=rss2` → 403, `sitemap.xml` → 200 but only **20 static routes** (no per-title URLs), `main.js` contains no `fetch`/API call, `/search?q=` returns an identical shell for any query | Live, but **no machine-readable content path found in one pass**; content mapping would need deeper reverse engineering |

Robots policy for this batch:

- `donghive.vip` and `hianime.ms`: `User-agent: *` → `Allow: /`,
  `Content-Signal: search=yes,ai-train=no,use=reference`.
- `otakudesu.show`: `User-agent: *` with **no `Allow`/`Disallow` path rules**
  (only `Allow: *.js` / `*.css` under a separate `Googlebot` block) — i.e. no
  stated restriction, which is the same non-permission as §2b.

Unchanged conclusion: none of these publishes terms allowing this service to
redistribute playback. `search=yes` covers indexing, not stream delivery.
**All three remain blocked at the §4 gate.**

Ranking of the whole candidate set after three passes, by *technical* fit to the
existing `api` adapter contract (permission excluded, because all are zero):

1. `donghive.vip` — WordPress REST, donghua-first, aggregates several brands
2. `animexin.dev` — WordPress REST, donghua + English subs
3. `anichin.moe` — HTML behind Cloudflare
4. `otakudesu.show` — HTML, WordPress but REST locked, stable URL shapes
5. `oploverz.xin` — SPA, no content API
6. `hianime.ms` — no machine-readable path found
7. Bilibili / iQIYI — contract + DRM, out of scope without a licence

## 3. What each verdict means for this codebase

The provider contract (`internal/streaming/registry.go` +
`docs/PROVIDERS.md`) assumes: one fixed upstream host set, JSON or playlist
responses, no CAPTCHA, no login, playback URLs that can be probed and
allowlisted, and a legal review recorded before merge.

- **Plausible HTML candidates** (Anichin, Oploverz): would need a `web` adapter
  kind — HTML parsing, host allowlisting, per-episode page → embed → playlist
  chain, and a Cloudflare-safe transport. Oploverz is additionally an SPA, so it
  would need a JS-rendered page, which is a larger ask. `animegg.go` already does
  the HTML shape for one site; a second one is where a shared `web` adapter
  becomes justified (see compatibility audit gap G-5). They are **not** cleared
  to integrate: neither publishes terms permitting this use, and both serve
  unlicensed copies.
- **API-shaped candidate** (Animexin, `animexin.dev`): open WordPress REST —
  `wp-json/wp/v2/posts`, `/search`, per-series categories, `anime` post type.
  Technically it fits the existing `api` adapter contract far better than the
  HTML ones. It is still **not eligible**: REST being reachable is not
  permission. If it ever clears §4, this is the first one to build.
- **Dead / unverifiable names** (Animexin, Donghub, Oploverz, OtakuDesu): an
  adapter cannot be written against a domain that does not answer. Domain churn
  is the norm in this category; any integration would need operator monitoring
  and a "removed" error path, which the registry already supports.
- **Blocked by edge** (HiAnime): Cloudflare challenge/timeout from a plain
  client. Circumventing it is out of scope by rule, and there is no documented
  API. **Rejected**, not deferred.
- **Official platforms** (Bilibili, iQIYI): the only legally clean path, and the
  only one that requires a business relationship. Unsigned API calls are already
  rejected (`412`), playback is DRM-protected. **Rejected until a licence
  exists**; if one exists later, the integration is a new `api` adapter with a
  token refresh and a DRM-free output, which is a product decision, not an
  adapter task.

## 4. Permission gate (proposed, not implemented)

The task says "permitted web adapter". No candidate is permitted today; nothing
in this repository can manufacture permission. Before any adapter work, the
following must be recorded per provider:

1. Written statement (or published terms) allowing automated access from our
   infrastructure, with the date and URL archived.
2. Content licensing position for the jurisdictions the service is offered in —
   "the site is public" is not a licence. `docs/PROVIDERS.md` already states this
   rule for existing families.
3. Contactable operator and a takedown path.
4. Confirmation that no DRM, paywall, CAPTCHA or login is bypassed.

Until 1–4 exist, the verdict stays **blocked** and the roadmap phase that would
add the adapter stays closed. A provider without this record is not "pending
implementation"; it is "not eligible".

## 5. Evidence needed to change a verdict

| Candidate | Would unblock if |
|---|---|
| Anichin (`anichin.moe`) | written permission; host now confirmed (HTML only, Cloudflare edge) |
| Animexin (`animexin.dev`) | written permission; host and open WordPress REST now confirmed |
| Donghive (`donghive.vip`) | written permission; open WordPress REST confirmed — likely the Donghub successor, so **also** needs a statement covering the brands it aggregates |
| Oploverz (`oploverz.xin`) | written permission **and** a non-JS content path or a documented content API (site is an SPA) |
| OtakuDesu (`otakudesu.show`) | written permission; host confirmed, but REST is locked (401), so HTML parsing is the only path |
| HiAnime (`hianime.ms`) | written permission **and** a machine-readable content path; none was found in one pass |
| Gomunime | written permission (its `Content-Signal` reserves AI use; scraping for playback is not covered by `search=yes`) |
| Donghub (`.id`) | still NXDOMAIN; its content appears to have moved to `donghive.vip` |
| Bilibili / iQIYI | partnership/licence agreement, then a DRM-free playback path is specified |

## 6. Consequence

The "add 7 providers" part of the request was **not actionable** on the first
pass: four names were dead or unverifiable from this egress, one was behind an
edge that must not be bypassed, two were official platforms requiring contracts,
and the rest were unlicensed HTML sites with no permission. After the operator
supplied live domains (§2b, §2c) every candidate except Donghub now answers, two
expose open WordPress REST (Animexin, Donghive) and one aggregates the brands
that previously looked dead — but *legally* nothing changed: still zero
permitted providers. Writing adapters now would produce code that cannot ship
and would rot on the next domain change.

The productive sequencing is therefore reversed: fix the content-identity gaps
(movies, OVA, donghua matching) and the permission record **first**, then add a
provider the moment one clears §4. That ordering is encoded in
`ROADMAP_INTEGRATION_PROPOSAL.md`.
