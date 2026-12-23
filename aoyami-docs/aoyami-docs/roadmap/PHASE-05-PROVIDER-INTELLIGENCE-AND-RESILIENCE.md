# Phase 05 — Provider Intelligence & Resilience

## Goal

Add measured health and resilience, not speculative automatic behavior.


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

1. Define provider health signals: resolve success, probe verdict, latency, timeout and error class.
2. Keep health metrics bounded and avoid storing raw sensitive URLs or credentials.
3. Add per-provider circuit breaker only if current behavior lacks equivalent protection.
4. Add bounded concurrency and per-provider timeouts; preserve total request deadlines.
5. Introduce scoring as an ordering hint, never as an unconditional source filter.
6. Make score inputs explainable and configurable; avoid feedback loops and stale health domination.
7. Preserve last-known-good semantics with explicit TTL and content/language keys.
8. Add admin diagnostics that expose safe aggregate state only.
9. Test flapping providers, partial results, timeout storms and recovery.

## Acceptance criteria

- One provider outage cannot take down the entire streaming service.
- Health scoring cannot hide all sources due to one transient probe.
- Metrics are bounded and do not leak signed URLs, tokens or user identifiers.
- Current fallback behavior remains available as a safe fallback.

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
