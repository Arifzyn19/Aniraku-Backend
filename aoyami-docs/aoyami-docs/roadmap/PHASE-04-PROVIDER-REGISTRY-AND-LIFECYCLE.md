# Phase 04 — Provider Registry & Lifecycle

## Goal

Centralize provider registration and lifecycle while preserving existing sources.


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

1. Inspect current Provider interface and all manager wiring.
2. Design a registry keyed by stable provider family ID; reject duplicate IDs and invalid manifests.
3. Move registration, aliases, capability metadata and lifecycle state into a single coherent registry.
4. Represent initialize/ready/degraded/disabled states without changing provider resolution semantics unexpectedly.
5. Keep provider ordering and current fallback order explicit and deterministic.
6. Keep hentai/content safety gates centralized and fail closed.
7. Keep host learner integration and netguard requirements mandatory for providers that make outbound requests.
8. Migrate existing providers incrementally; no provider may disappear during migration.
9. Add tests for duplicate registration, disabled providers, alias normalization, startup failures and lifecycle transitions.

## Acceptance criteria

- All currently supported providers remain registered or are explicitly documented as already removed upstream.
- Provider registration is no longer duplicated across unrelated manager switches where practical.
- Existing server ordering and content gates remain correct.
- Invalid providers cannot silently enter production registry.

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
