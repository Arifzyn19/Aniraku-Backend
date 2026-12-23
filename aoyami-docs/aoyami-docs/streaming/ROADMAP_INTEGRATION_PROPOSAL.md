# Roadmap Integration Proposal

> **Status:** proposal only. No phase prompt was renamed, reordered or rewritten;
> no code was changed. Baseline `36866b1`, audit date 2026-12-19.
>
> Read with `MULTI_SOURCE_COMPATIBILITY_AUDIT.md` (gaps),
> `PROVIDER_FEASIBILITY_AUDIT.md` (which providers are eligible) and
> `EXISTING_COMPONENTS_INVENTORY.md` (what to reuse).

## 1. Actual Phase 11 state

`docs/roadmap/PHASE-11-EPISODE-AND-MEDIA-METADATA.md` asks for nine things.
What exists (commit `f3935d3`, plus later work):

| Phase 11 task | State | Evidence |
|---|---|---|
| Numbering rules documented, specials considered | **Done as documentation, not as capability** — specials still unrepresentable | `docs/audit/EPISODE-NUMBERING.md` |
| Display ≠ provider ≠ absolute number | **Deliberately collapsed to one number** | same doc, §Numbering model |
| Explicit episode-to-title / episode-to-source mapping | **Not implemented** (no table, no store) | — |
| Thumbnail/poster/banner as metadata records | **Not implemented** — URL passthrough from AniList/TMDB | `catalog.go`, `logo.go` |
| Subtitle language/format/label/forced/SDH + provenance | **Partial** — flags added to `core.Subtitle`; provider-side discovery later removed at `36866b1` after a coverage audit | `core/models.go`, `docs/audit/SUBTITLE-AUDIT.md` |
| Availability separate from metadata existence | **Not implemented** | — |
| Validation for duplicate/orphan/mismatched numbering | **Partial** — episode count clamped to `[0, 2000]` | `catalog.go` `clampEpisodeCount` |
| Asset storage provider-independent | **Boundary exists**, nothing uses it yet | `internal/storage/` |
| Tests for ambiguous numbering and refresh | **Partial** | `episode_numbering_test.go` |

**Verdict: Phase 11 is partially complete** (≈3 of 9 tasks, rest documented as
deliberate gaps). Its two headline outcomes — deterministic ordering that can
represent specials, and traceable asset records — are **not** achieved. Nothing
in this proposal claims Phase 11 is done.

Next phase in the existing roadmap is **Phase 12 (user/account platform)**.
That is unrelated to streaming, so this proposal does **not** replace it.

## 2. Why `Phase 11.x` and not new numbers 19+

- `PHASE-12..18` already exist as prompts and must not be renamed or reordered.
- The requested work is a continuation of streaming/catalogue identity, which is
  Phase 11's subject; inserting `11.x` keeps dependency order intact and leaves
  the release phase last.
- If the operator prefers strict linear numbering, the same content can be
  appended as `PHASE-19..` — that is a naming decision, not a design one. It is
  **not** made here.

## 3. Decision gates before any implementation

| Gate | Blocks | Cleared by |
|---|---|---|
| **D1 — Content promise** | 11.1, 11.3, 11.7 | Operator states whether the product promises anime only, or anime + donghua + movies + OVA |
| **D2 — Permission record** | 11.4, 11.5 | At least one candidate clears `PROVIDER_FEASIBILITY_AUDIT.md` §4 (written permission + licensing position) |
| **D3 — Client target** | 11.6 | Decision on whether `Aoyami-App` migrates to this backend or stays on the Dongha gateway |
| **D4 — Catalogue identity source** | 11.1 | AniList-only identities (no schema work) vs adding TMDB-only identities (external schema change, owner approval) |

Gate answers (2026-12-19, operator): **D1** anime + donghua + movies + OVA;
**D3** `Aoyami-App` migrates to this backend; **D4** add TMDB-only identities.
**D2 stays blocked**: "go ahead" is not written permission, and no provider has
one, so 11.5 remains unstartable (see `provider-eligibility/INDEX.md`).

No phase below starts before its gate is cleared.

## 4. Proposed continuation phases

### Phase 11.0 — Stop advertising episodes nobody has

- **Objective:** `/api/v1/anime/{id}/episodes` should not list episodes that
  have not aired, because clients will offer them and every request returns an
  empty server list.
- **Evidence:** Xian Ni (137653) reports `episodes: 180` RELEASING with
  `nextAiringEpisode.episode: 172`; `/episodes` returns all 180; `/servers`
  returns 0 for 172–180. Measured in `DONGHUA_MOVIE_COVERAGE_MEASUREMENT.md` §5.
- **Scope:** episode list construction only. No provider, no schema, no route
  shape change beyond fewer entries.
- **Dependencies:** none — do it first.
- **Tasks:**
  1. Cap the synthetic episode list at `nextAiringEpisode.episode - 1` when
     `status == RELEASING`, keeping `episodes` as the announced total.
  2. Keep finished titles untouched (announced == aired).
  3. If a series has no `nextAiringEpisode` and `episodes` is set, keep the
     current behaviour.
- **Files:** `internal/api/v1/catalog.go` (`GetEpisodes`, `clampEpisodeCount`
  neighbourhood), tests beside it, `backend/docs/openapi.yaml` if the response
  description mentions the total.
- **Security:** none touched.
- **Tests:** RELEASING with `nextAiringEpisode` → list length is `next-1`;
  FINISHED → unchanged; missing data → unchanged; cached 90 s path still works.
- **Acceptance:** a client can no longer page into guaranteed-empty episodes.
- **Done when:** CI green and the change is a single function plus tests.

### Phase 11.1 — Universal content identity (no schema change)

> **Status 2026-12-19:** implemented (pending review): `POST /stream` and
> `GET /servers` accept an omitted/0 `episode` for a `MOVIE` **or any
> single-episode title** (many Chinese "movies" are 1-episode ONA), resolving it
> to 1 and leaving every other title's validation unchanged. The effective
> number is not echoed in the response — it was dropped as unnecessary contract
> surface; the client already knows the title is a movie.

- **Objective:** `/api/v1/stream` and `/api/v1/servers` answer correctly for
  movies and OVA without inventing episode numbers or breaking TV clients.
- **Scope:** request validation + serialization only; catalogue stays AniList.
- **Dependencies:** D1, D4.
- **Tasks:**
  1. Make `episode` optional for `format == "MOVIE"`: accept `0`/absent, resolve
     as episode 1 internally, echo the effective number in the response.
  2. Reject `episode > 0` for movies only when it contradicts known metadata.
  3. Keep `episode == 0` an error for TV/OVA (unchanged behaviour).
  4. Document the contract in `docs/openapi.yaml` and note compat in `README`.
- **Files:** `internal/core/models.go`, `internal/api/v1/proxy.go`,
  `internal/api/v1/catalog.go` (format lookup), `backend/docs/openapi.yaml`,
  `backend/docs/CONFIG.md` if a knob appears (prefer none).
- **Security:** unchanged — no new outbound call, no new host, no auth change.
- **Tests:** handler table tests for movie/TV/OVA × `episode` 0/1/absent;
  regression test that a TV request with `episode: 0` still returns 400;
  `TestRouterMatchesOpenAPI`.
- **Acceptance:** a movie resolves with no episode number from the client; every
  existing TV test passes unmodified.
- **Done when:** gate green in CI and the OpenAPI diff is reviewed.

### Phase 11.2 — Capability-aware registry and routing

> **Status 2026-12-19:** implemented (pending review): `providerPolicy` gained
> `Content` and `SourceKind` with backward-compatible defaults (`anime`,
> `api`), closed-vocabulary validation in `NewManager`/manifest, derived
> manifest fields, and contract tests for defaults, unknown values and
> manifest ↔ record agreement. No provider record declares them yet and
> routing does not consume them, exactly as scoped.

- **Objective:** the registry can say what content a family serves, and routing
  can use that instead of assuming "everything is anime".
- **Scope:** `providerPolicy` fields + manifest derivation + selection hints.
  No new provider.
- **Dependencies:** 11.1 (content vocabulary), D1.
- **Tasks:**
  1. Add `Content []string` (`anime`, `donghua`, `movie`, `ova`) and
     `SourceKind` (`api`, `html`) to `providerPolicy`; derive manifest fields
     the same way `capabilities` is derived today.
  2. Validate: unknown content value fails `NewManager`; empty `Content` means
     `anime` for backward compatibility.
  3. Use `Content` only as an ordering hint when the query's format is known —
     never as a hard filter that could empty the list.
  4. Extend contract tests: manifest ↔ record agreement, unknown content
     rejection, backward-compatible default.
- **Files:** `internal/streaming/registry.go`, `provider_contract_test.go`,
  `backend/docs/PROVIDERS.md`, `docs/audit/PROVIDER-INVENTORY.md`.
- **Security:** none touched; no upstream call added.
- **Tests:** table-driven registry validation + contract suite unchanged.
- **Acceptance:** existing 15 records boot unchanged (all default to `anime`);
  a CN-only record can be declared without touching the manager.
- **Done when:** `NewManager` still panics on malformed tables and CI is green.

### Phase 11.3 — Matcher hardening for CJK and donghua titles

> **Status 2026-12-19:** matcher part implemented: `normTitleKey` folds
> full-width forms and keeps Unicode letters/digits, and `pickProviderTitle`
> refuses containment once either side carries CJK (exact equality only).
> No pinyin table: AniList synonyms already carry romaji/English, a
> transliteration dependency would add nothing. Year sanity is skipped because
> `SearchResult` has no year field; add it when a provider returns one.

- **Objective:** stop wrong-show matches for Chinese titles before adding any CN
  provider.
- **Scope:** `title_match.go` + normalization; no network policy change.
- **Dependencies:** D1, 11.2 (to exercise content hints).
- **Tasks:**
  1. Normalize CJK titles (native script, romaji, English) plus pinyin
     transliteration of the query only; never invent upstream identifiers.
  2. Add year/format sanity checks to `pickProviderTitle`.
  3. Keep current AniList-title path as the first strategy; CJK is additive.
  4. Fixture tests using recorded, non-live payload shapes (no live calls in CI).
- **Files:** `internal/streaming/title_match.go`, new fixture files,
  `docs/audit/PROVIDER-INVENTORY.md` (matching section).
- **Security:** no new host, no user-supplied URL.
- **Tests:** positive/negative pairs for 仙逆 / `Xian Ni` / `Renegade Immortal`;
  wrong-show rejection stays asserted.
- **Acceptance:** a CN title no longer matches a Japanese title with a shared
  word; existing anime matches are unchanged (pinned by golden tests).
- **Done when:** no regression in `go test ./internal/streaming/`.

### Phase 11.4 — Provider eligibility record and probe harness

> **Status 2026-12-19:** implemented (pending review): `cmd/provider-probe`
> (allowlisted hosts, netguard client, no redirects, bounded body, redacted
> output, unit tests) plus `docs/streaming/provider-eligibility/`
> (`TEMPLATE.md`, `INDEX.md` with every candidate dated ineligible,
> `donghive-vip.md` as the worked record). Live probe verified from this
> egress: donghive/animexin `parseable json (1 items)`, anichin/otakudesu
> `parseable html`.

- **Objective:** make "permitted" a checkable artifact instead of prose, and make
  a candidate's viability measurable before any adapter exists.
- **Scope:** docs + one env-gated probe command. No adapter, no route.
- **Dependencies:** D2 is *what this phase produces*, so it can start without it.
- **Tasks:**
  1. Add `docs/streaming/provider-eligibility/<id>.md` template: permission
     statement, licensing position, host list, takedown contact, robots snapshot
     date, "no DRM/CAPTCHA/login bypass" attestation.
  2. Add an env-gated `cmd/provider-probe` that performs **one** documented
     search request against a host from the eligibility record and prints
     status, latency and whether an episode payload is parseable — no scraping
     loops, no cookies, no bypass. Mirrors the existing `live_probe_test.go`
     philosophy. First targets are the operator-confirmed hosts
     `donghive.vip` and `animexin.dev` (WordPress REST), then `anichin.moe`
     (HTML) and `otakudesu.show` (HTML, REST locked); `oploverz.xin` (SPA) and
     `hianime.ms` (no content path found) are out of the first batch — see
     `PROVIDER_FEASIBILITY_AUDIT.md` §2b/§2c.
  3. Wire the probe into nothing else: it is an operator tool, never CI.
- **Files:** `docs/streaming/provider-eligibility/`, `cmd/provider-probe/`,
  `backend/docs/PROVIDERS.md` (link the record requirement into the checklist).
- **Security:** fixed hosts only, `netguard` client, no credentials, redacted
  output, bounded size and timeouts.
- **Tests:** probe refuses an unlisted host; output contains no query strings
  with credentials (fixture test).
- **Acceptance:** an empty eligibility record blocks merge by review, and the
  probe answers "reachable / blocked / parseable" for one candidate.
- **Done when:** at least one candidate has a completed record — or every
  candidate is recorded as ineligible with a date.

### Phase 11.5 — Shared HTML (`web`) adapter, only if 11.4 clears one

- **Objective:** add the first *permitted* HTML provider without duplicating
  1,400 lines of `animegg.go`.
- **Scope:** extract shared HTML fetch/parse helpers; one new family registered.
- **Dependencies:** 11.4 (record complete), 11.2 (`SourceKind: html`).
- **Tasks:**
  1. Extract from `animegg.go`: page fetch (netguard client), selector helpers,
     episode-link discovery, embed → playlist resolution, with tests.
  2. Implement the approved family behind the existing `Provider` interface.
  3. Register it with `Content`, `SourceKind: html`, `PlayOrder` and fallback
     participation; keep it **off** in fan-out until live evidence exists.
  4. Add every verified host to `proxy_allowlist.go`; probe every shipped URL.
  5. Update `docs/PROVIDERS.md` catalog + `docs/audit/PROVIDER-INVENTORY.md`.
- **Files:** `internal/streaming/webhtml.go` (shared helpers),
  `internal/streaming/<family>.go`, `registry.go`, `proxy_allowlist.go`, docs.
- **Security:** robots/ToS evidence linked from the eligibility record; no
  Cloudflare challenge solving; no login or paywall; no user-supplied URL;
  allowlist only fixed hosts; headers must not carry credentials.
- **Tests:** fixture end-to-end (httptest + plain client), parse failures,
  wrong-episode guard, contract suite, allowlist assertions.
- **Acceptance:** one family resolves real sources from the deployment egress
  (`ANIRAKU_LIVE_PROBE=1` evidence recorded), and removing it is a one-record
  change.
- **Done when:** CI green + live probe evidence + review record all attached.

### Phase 11.6 — Confidence signal and manual selection

> **Status 2026-12-19:** implemented for the `/servers` path:
> `core.Server` gained `confidence` (0-100) and `evidence` (closed code
> vocabulary), computed by `serverConfidence` after the verdict sort so it
> can never reorder anything. `year_match` was dropped (no year is available
> at merge time); weights sum to 100. `/stream` sources are not scored yet:
> they are a short list with no per-server competition.

- **Objective:** give clients a reason to ask the user when automatic choice is
  weak.
- **Scope:** additive response field + docs; no ranking change.
- **Dependencies:** D3 (client target decided).
- **Tasks:**
  1. Add `Confidence int` (0–100) and `Evidence []string` (stable codes, e.g.
     `title_exact`, `year_match`, `lang_verified`, `probe_passed`) to
     `core.Server`; compute in `resolver.go` from data already at hand.
  2. Never use confidence as a filter; automatic selection keeps first-hit
     fallback, with confidence surfaced so the client can offer "pick another".
  3. Document the contract and the codes in `docs/openapi.yaml` + `PROVIDERS.md`.
- **Files:** `internal/core/models.go`, `internal/streaming/resolver.go`,
  `internal/api/v1/proxy.go` (serialization), `backend/docs/openapi.yaml`.
- **Security:** codes must not encode provider URLs or tokens.
- **Tests:** deterministic confidence for fixed inputs; no URL in codes;
  OpenAPI contract test.
- **Acceptance:** `/servers` and `/stream` return confidence that does not change
  ordering, and existing clients ignore it harmlessly.
- **Done when:** compatibility note written and CI green.

### Phase 11.7 — Phase 11 closure (specials, assets, availability)

> **Status 2026-12-19:** availability part implemented: each `/episodes` entry
> carries `available` (aired or not) while the metadata stays for every
> announced episode; the field is omitted when the aired frontier is unknown.
> Specials/absolute numbering and asset records are **not** implemented: they
> need an external schema change (owner) or the storage phase.

- **Objective:** finish what Phase 11 originally asked for, if the product needs
  it.
- **Scope:** numbering model extension, asset records, availability flag.
- **Dependencies:** D1, D4 (schema decision), 11.1.
- **Tasks:** specials/absolute numbering model; asset metadata records
  (provider-independent, storage-backed only when the storage phase resumes);
  availability separate from metadata; duplicate/orphan validation.
- **Files:** `internal/core/models.go`, `internal/api/v1/catalog.go`,
  docs, and — only with owner approval — an external schema change.
- **Security:** schema changes follow `docs/PERSISTENCE.md` expand/contract;
  never a destructive migration.
- **Tests:** ambiguous numbering fixtures, refresh behaviour, availability
  false-but-metadata-true cases.
- **Acceptance:** specials representable without changing display numbers for
  existing titles; missing assets never invalidate a catalogue record.
- **Done when:** owner-approved schema step is documented and reversible.

## 5. Sequencing and conflicts

```
11.0 (no gate) ── D1 ─┬─ 11.1 ── 11.2 ── 11.3 ── 11.6 (D3) ── 11.7 (D4)
                      └─ 11.4 ── 11.5 (only if a record clears D2)
```

11.3 (CJK matcher) is only needed once a **CN provider** exists; the
AniList-keyed path already resolves CN titles today
(`DONGHUA_MOVIE_COVERAGE_MEASUREMENT.md`). Treat it as conditional, not as
sequencing work after 11.2.

- **No conflict with Phase 12–18:** those add user platform, admin API,
  dashboard, public API, storage/jobs, observability, release. 11.x touches
  `internal/streaming` + catalogue identity only. The one shared item is object
  storage: 11.7 must wait for Phase 16 rather than inventing a store.
- **Conflict with the original request:** "add 7 providers" is not a phase that
  can start today — see `PROVIDER_FEASIBILITY_AUDIT.md` §6. 11.4 exists to make
  that decision evidence-based instead of optimistic. If a permission record
  ever clears, build **Donghive first**, then **Animexin** (both open WordPress
  REST, donghua-first), and leave the HTML (`anichin.moe`, `otakudesu.show`) and
  SPA (`oploverz.xin`) ones for 11.5.
- **D4 answered (2026-12-19):** the operator chose to add TMDB-only identities.
  That needs an external schema decision (Supabase project owner) before any
  code: the catalogue is AniList-keyed today and `docs/PERSISTENCE.md` forbids
  in-repo migrations. Until the schema owner acts, nothing changes here.
- **D3 answered (2026-12-19):** `Aoyami-App` migrates to this backend. Nothing
  in this repo changes for it; the app-side switch is a separate project.
- **Provider permission: still absent.** No candidate has written permission,
  so no adapter is written. "Just do it" does not create a permission record
  (`provider-eligibility/INDEX.md`), and bypassing provider restrictions is
  out of scope.
- **Conflict with old subtitle work:** provider-side subtitle discovery was
  removed; no phase here reintroduces it. If Indonesian subtitles return, the
  path is user uploads or labelled machine translation (product decision).

## 6. What this proposal deliberately does not do

- No new Go package for "provider registry", "matcher", "resolver", "ranker",
  "validator" or "fallback engine" — all exist.
- No runtime provider plugins (forbidden by `PROVIDERS.md`).
- No scraping of any candidate site, no DRM/anti-bot work, no account creation.
- No database, no migration, no storage change.
- No change to `netguard`, proxy no-redirect rule, auth, RLS or rate limits.

## 7. Approval needed

1. Whether to use `11.x` naming or append `19+`.
2. Which phase to author as an executable prompt first — recommendation:
   **11.0** (no gate, fixes a visible defect, one function + tests), then
   **11.1**.

## 8. What the coverage measurement already removed from the queue

Donghua and movies are playable through the current providers, so "add CN/movie
providers to unlock donghua" is not the next step — see
`DONGHUA_MOVIE_COVERAGE_MEASUREMENT.md`. The remaining donghua problem is
Indonesian subtitles, which no provider phase solves.
