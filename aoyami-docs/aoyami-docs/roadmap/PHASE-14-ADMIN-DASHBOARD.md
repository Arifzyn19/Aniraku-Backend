# Phase 14 — Admin Dashboard

## Goal

Build a separate web UI that consumes the admin API.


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

1. Confirm dashboard framework and repository placement with the user if not already specified; recommended Nuxt 4 as a separate app.
2. Inspect existing UI conventions before creating a new frontend.
3. Implement login/session handling using supported auth flow; never embed service-role keys.
4. Build overview, catalog, provider health, playback diagnostics, users and audit views incrementally.
5. Use server-side authorization as the source of truth; hiding UI controls is not security.
6. Add loading, empty, error and permission-denied states.
7. Use responsive, accessible, clean dark UI; avoid gradients, neon and decorative clutter.
8. Add API client typing from OpenAPI where practical.
9. Add frontend tests and deployment docs.

## Acceptance criteria

- Dashboard is separate from the Go request path.
- No privileged secret is shipped to the browser.
- Every mutation is enforced by backend authorization.
- UI has responsive and accessible operational states.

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
