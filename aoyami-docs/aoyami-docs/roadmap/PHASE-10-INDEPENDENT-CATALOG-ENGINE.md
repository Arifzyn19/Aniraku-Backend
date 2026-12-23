# Phase 10 — Independent Catalog Engine

## Goal

Add a first-class catalog domain while preserving external catalog compatibility.


## Agent operating instructions

You are working inside the existing Aniraku-Backend repository. First inspect the current branch, git status and relevant source. Treat repository code and docs as authoritative; this roadmap is a proposal, not proof that a feature exists.

Before editing:
- Read the relevant source files, tests, docs, `go.mod`, CI workflows and configuration examples.
- Identify existing patterns and reuse them.
- Check for uncommitted user changes. Never overwrite or discard them.
- Write a short implementation plan and list likely files before making changes.

Implementation rules:
- Make the smallest coherent change that meets the phase outcome.
- Preserve existing API contracts unless the phase explicitly calls for a backward-compatible extension.
- Preserve all security boundaries and add regression tests around them.
- Do not invent provider endpoints, credentials, source behavior, or production infrastructure.
- Do not add dependencies if the standard library or existing dependencies are sufficient.
- Do not create placeholder implementations that return fake success.
- Do not silently skip tests, disable linting, or weaken assertions.
- Do not commit, push, merge, deploy, or mutate production unless the user explicitly asks.
- If a requirement conflicts with the current code, stop and explain the conflict instead of forcing the roadmap onto the repository.

After implementation, run applicable validation and produce the required completion report from the pack README.


## Tasks

1. Define title identity and internal IDs; distinguish series, season, movie, OVA, special and other supported media types.
2. Support romanized, English and original titles plus aliases.
3. Model genres, studios, relations, release status, season/year and external IDs.
4. Define catalog ownership, moderation and import rules.
5. Add search/filter/browse APIs with pagination and bounded query cost.
6. Add indexing strategy only after measuring query patterns.
7. Keep AniList-backed endpoints available during migration; provide explicit source/fallback behavior.
8. Add import/export with validation, deduplication and dry-run mode.
9. Add schema migrations and fixture-based tests.

## Acceptance criteria

- Catalog records have stable internal IDs.
- External metadata outages do not make locally stored catalog data unavailable.
- Import operations support dry-run and report conflicts.
- Existing API consumers are not silently broken.

## Required validation

- Run focused tests for every changed package.
- Run `gofmt` check, `go test ./...`, `go vet ./...` and `go build ./...`.
- Run `go test ./... -race -count=1` where supported.
- Run `govulncheck ./...` where installed and compatible.
- Update relevant docs and OpenAPI contract if applicable.

## Stop conditions

Stop and report before proceeding if:
- the current source contradicts a key assumption in this phase;
- a migration would be destructive or requires production credentials;
- a security control must be weakened to make the implementation work;
- required external credentials/services are unavailable;
- user changes or uncommitted work would be overwritten.

## Completion report

Use the required phase completion report in the root `README.md`.
