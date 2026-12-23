# Phase 00 — Repository Audit & Baseline

## Goal

Establish an evidence-based baseline before changing code.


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

1. Inspect repository structure, branch, git status, recent history and upstream state.
2. Read README, CONTRIBUTING, SECURITY, architecture/provider docs, OpenAPI, go.mod, config examples, Docker/deployment files and all CI workflows.
3. Map executable entrypoints, router construction, middleware order, route groups, auth/admin gates and background goroutines.
4. Inventory streaming providers, provider interface, manager wiring, aliases, fallback order, probes, caches, host learner and proxy allowlist.
5. Trace media proxy request flow, DNS/IP guard, redirect behavior, HLS rewrite, headers, downloads and cache keys.
6. Map metadata integrations and account/Supabase flows. Identify external dependencies and resilience behavior.
7. Inventory tests by package and identify critical paths without tests.
8. Run baseline gofmt check, go test, go vet, go build, race tests and govulncheck when available. Record failures exactly.
9. Verify Go toolchain version consistency across go.mod, README, Docker, CI and deployment.
10. Produce `docs/audit/BASELINE.md`, `docs/audit/ROUTE-INVENTORY.md`, `docs/audit/PROVIDER-INVENTORY.md`, `docs/audit/SECURITY-BOUNDARIES.md` and a prioritized findings list.

## Acceptance criteria

- No application behavior changed.
- Every major package, route group and provider is inventoried from source.
- Baseline commands and environment limitations are recorded.
- Security boundaries and critical regression tests are identified.
- Findings distinguish confirmed facts, assumptions and recommendations.
- A proposed phase dependency plan is included.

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
