# Phase 13 — Admin API & Management

## Goal

Provide safe operational controls and auditable administration.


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

1. Inventory current admin routes and `RequireAdmin` behavior.
2. Define roles and permissions explicitly; do not assume every admin should perform every action.
3. Add catalog review, provider state/config metadata, diagnostics and safe operational endpoints.
4. Require server-side validation and strict allowlists for mutable configuration.
5. Add audit events for privileged mutations with actor, action, target and timestamp.
6. Require confirmation or two-step safeguards for destructive operations.
7. Never return secrets; redact sensitive provider configuration.
8. Add pagination, rate limits and tests for every admin endpoint.
9. Update OpenAPI and admin authorization docs.

## Acceptance criteria

- Every privileged route is protected server-side.
- Mutations are validated, attributable and auditable.
- Secrets never appear in API responses or logs.
- Destructive operations have explicit safeguards.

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
