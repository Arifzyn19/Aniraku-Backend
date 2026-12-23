# Phase 17 — Observability & Security Hardening

## Goal

Make production behavior measurable and security controls verifiable.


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

1. Inventory existing request IDs, structured logs, metrics and pprof controls.
2. Add metrics for route latency/error, provider outcomes, cache behavior and job health with bounded labels.
3. Add OpenTelemetry tracing only where context propagation can be maintained end-to-end.
4. Redact tokens, signed URLs, authorization headers, user secrets and sensitive query parameters.
5. Review rate limits, trusted proxy CIDRs, CORS, security headers and admin gates.
6. Run dependency and secret scanning in CI.
7. Add security regression tests for SSRF, authz, API keys, upload validation and rate-limit bypass.
8. Review pprof exposure and ensure it remains disabled or admin-restricted by default.
9. Document incident response, secret rotation and backup restore drills.

## Acceptance criteria

- Telemetry is useful without leaking sensitive data.
- Metric labels have bounded cardinality.
- Security regressions are covered by automated tests.
- Operational runbooks explain alert response and secret rotation.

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
