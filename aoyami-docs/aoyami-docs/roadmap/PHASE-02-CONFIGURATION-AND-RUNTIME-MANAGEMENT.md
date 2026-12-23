# Phase 02 — Configuration & Runtime Management

## Goal

Make configuration predictable, validated and safe.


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

1. Inventory all config sources and precedence: file, environment, flags and defaults.
2. Consolidate parsing and validation using the repository's current config approach.
3. Add startup validation for required values and invalid combinations; redact secret values from errors.
4. Standardize timeout, concurrency, retry and cache settings with safe bounds.
5. Add explicit feature flags only for capabilities that need staged rollout.
6. Define provider-specific config without hardcoding secrets or exposing them in admin responses.
7. Implement graceful shutdown for HTTP server and owned background goroutines.
8. Ensure reload behavior is explicit: immutable-at-start settings must not pretend to hot reload.
9. Update `.env.example`, sample config and docs.

## Acceptance criteria

- Invalid configuration fails early with actionable, non-secret errors.
- Defaults preserve current behavior unless a change is explicitly documented.
- Shutdown cancels and joins owned goroutines within a bounded deadline.
- Config precedence and mutability are documented and tested.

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
