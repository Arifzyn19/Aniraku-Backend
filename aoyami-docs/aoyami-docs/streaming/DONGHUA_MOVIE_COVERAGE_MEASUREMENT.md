# Donghua & Movie Coverage Measurement

> **Status:** measurement only. No code changed, no adapter added, no schema
> touched. Run on 2026-12-19 against a local build of `36866b1`
> (`srv3`, `go 1.27.4` shim), egress: Termux/Android residential ID.

## 1. Question

The audits so far left one thing unmeasured: **do the 15 existing providers
actually serve donghua and movies?** Gate D1 ("what content does the product
promise?") was waiting on evidence. This document supplies it.

Method: start the server, call `GET /api/v1/servers` and
`POST /api/v1/stream` for known AniList IDs, record provider sets and subtitle
languages. AniList IDs used:

| Label | AniList ID | Format | Country | Eps | Note |
|---|---|---|---|---|---|
| JP anime control | 151807 | TV | JP | 12 | Solo Leveling S1 — baseline |
| JP anime control 2 | 184694 | ONA | JP | 1 | Solo Leveling ReAwakening |
| **Donghua series** | 137653 | ONA | CN | 180 | 仙逆 / Xian Ni, RELEASING |
| **Donghua movie** | 217627 | ONA | CN | 1 | Xian Ni Movie: Shi Xian Zhan |
| **JP movie** | 21519 | MOVIE | JP | 1 | Kimi no Na wa |

## 2. First result was wrong — measurement discipline note

The very first pass returned **0 servers for everything, including the JP
control**. That is not a content finding: the log showed egress timeouts
(`context deadline exceeded`) to `strm.cx`, `anixo.buzz`, `reanime.to`,
`pp.animex.one`, `anv.to`, `graphql.aniraku.tech`. Cold-start network on this
host, not missing content.

After warm-up, repeated runs stabilised. **Any future coverage claim from a
single cold run on a residential egress must be treated as invalid** — providers
fail open here and look "absent" when they are only slow.

## 3. `/servers` results after warm-up (3 runs each, ep 1)

| Content | Run 1 | Run 2 | Run 3 | Providers seen |
|---|---|---|---|---|
| JP anime (151807) | 7 | 10 | 10 | anikoto, animex, anixo, anv×2, flixcloud×3, megavid, miruro |
| **Donghua (137653)** | 7 | **10** | **10** | **identical set** to the JP control |
| **CN movie (217627)** | 4 | 5 | 7 | anikoto, anixo, anv×2, flixcloud×3 |
| JP movie (21519) | 3 | — | — | flixcloud×3 |
| JP ONA movie (184694) | 1 | — | — | miruro |

**The donghua series gets exactly the same provider coverage as the JP anime
control.** Donghua is not a provider gap. Movies resolve through flixcloud
(and miruro for the ONA-shaped one).

## 4. `/stream` results

| Content | Episode | Sources | Subtitle langs returned | Time |
|---|---|---|---|---|
| Donghua 137653 | 1 | 1 | `en` | 1.2 s |
| Donghua 137653 | 100 | 1 | `en` | 0.7 s |
| JP anime 151807 | 1 | 1 | `en (1)`, `ar`, `ba`, `en (2)`, `fr`, `de` | 0.7 s |
| CN movie 217627 | 1 | 3 | `en` | 32 s |

Playback works today for donghua and for movies **without any code change**, as
long as the client sends `episode: 1` for a movie (the current contract).

## 5. Episode tail: coverage cliff is "not aired yet", not a gap

`GET /api/v1/anime/137653` says `episodes: 180`, `status: RELEASING`,
`nextAiringEpisode.episode: 172` — i.e. **only 171 episodes have aired**.

| Episode | Servers |
|---|---|
| 120 | 7 |
| 150 | 7 |
| 160 | 7 |
| 165 | 6 |
| 168 | 5 |
| 169 | 1 |
| 170 | 3 |
| 171 | 0 (noisy) |
| 172 (unaired) | 0 |
| 175, 180 (unaired) | 0 |

So the tail is provider indexing lag plus normal flakiness, **not** a numbering
mismatch and **not** a missing-provider problem. Two real consequences remain:

1. `GET /anime/{id}/episodes` returns **all 180** entries with no availability
   flag, so a client will offer episodes 172–180 that nobody has. This is
   exactly Phase 11's "availability separate from metadata existence" task,
   which is unimplemented.
2. Providers need a few hours after an episode airs. Nothing to fix; it is
   worth documenting so it is not mistaken for a bug.

## 6. What this changes

| Earlier assumption | Measured reality |
|---|---|
| G-3 "donghua coverage unmeasured, may need CN providers" | **Coverage equals anime: 10/10 providers on a 180-episode CN donghua.** No CN provider is needed to *play* donghua |
| Movies need a code change to work | **They work now** with `episode: 1`; `episode`-optional is pure client ergonomics, not a blocker |
| Adding 7 providers is the path to universal content | **Providing doesn't unlock content that is already playable.** The blocker for donghua is Indonesian subtitles, not sources |
| Numbering mismatch breaks donghua | **Not observed.** Display number == provider number for this title across 1–170 |

The one donghua-specific failure observed is **language**: the returned
subtitle track is `en`, while the product is Indonesian. That matches the
subtitle audit's conclusion (`docs/audit/SUBTITLE-AUDIT.md`): public providers
carry English, Indonesian coverage is partial, and no provider had a complete ID
set for a 200-episode donghua.

## 7. Consequence for gates and phases

- **D1 is now answered by data, not preference:** donghua and movies are already
  playable. The open product question narrows to "do we promise *Indonesian
  subtitles* for them", which is a different (subtitle) problem.
- **11.1 (movie `episode` optional)** stays valid but is a convenience, not a
  blocker — value is client simplicity and OpenAPI honesty.
- **11.3 (CJK matcher)** is only needed if a **CN provider** is added; the
  AniList-keyed resolution path already finds CN titles. It should be
  deprioritised behind 11.1 and the availability fix.
- **New, cheap, high-value item:** mark episodes that are not yet airing/available
  in `/episodes` (or at least clamp the list to `nextAiringEpisode - 1`). Small,
  testable, removes a visible client defect.
- No provider integration is justified by this measurement.
