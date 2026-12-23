# Phase 09 — Metadata Aggregation Engine

## Goal

Normalize metadata from multiple upstreams with provenance and conflict handling.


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

1. Inventory existing AniList, AniZip, TMDB, AniBridge/Fribb and other metadata paths.
2. Define canonical internal metadata types without prematurely changing public JSON.
3. Implement source adapters behind narrow interfaces.
4. Store source provenance, source IDs, fetched-at time and confidence/verification state.
5. Define deterministic field-level precedence and conflict resolution.
6. Add per-source timeout, retry, circuit breaker and stale-cache behavior.
7. Keep external IDs optional; internal identity must not depend on one provider.
8. Add fixtures for missing, conflicting, malformed and stale metadata.
9. Respect upstream terms, rate limits and attribution requirements.

## Acceptance criteria

- Existing metadata endpoints retain compatibility.
- Every aggregated field can be traced to its source.
- A failed upstream does not erase verified metadata.
- No unsupported source or undocumented scraping behavior is added.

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
