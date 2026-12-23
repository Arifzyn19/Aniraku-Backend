# Phase 18 — Production Readiness & Release

## Goal

Validate the integrated system and prepare a controlled release.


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

1. Freeze feature scope and review all phase completion reports.
2. Run formatting, unit, integration, race, vet, build and vulnerability checks.
3. Run database migration tests and backup/restore rehearsal in a disposable environment.
4. Run load tests against representative endpoints with safe test fixtures.
5. Verify provider fan-out limits, cancellation and degraded-upstream behavior.
6. Verify media gateway security tests and playback compatibility.
7. Build reproducible production artifacts and scan container/dependencies.
8. Prepare deployment, rollback and migration runbooks.
9. Verify health/readiness endpoints, graceful shutdown and logs/metrics.
10. Produce release notes, known limitations and a staged rollout plan.
11. Do not deploy or modify production until the user explicitly approves.

## Acceptance criteria

- All release gates pass or have a documented, approved exception.
- Rollback and database restore procedures are rehearsed.
- Production artifact and configuration are reproducible.
- Release notes and known limitations are complete.
- No deployment occurs without explicit approval.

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
