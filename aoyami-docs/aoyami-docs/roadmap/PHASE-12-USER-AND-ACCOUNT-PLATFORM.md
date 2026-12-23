# Phase 12 — User & Account Platform

## Goal

Expand account capabilities without bypassing Supabase security.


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

1. Audit current JWT verification, Supabase PostgREST calls and RLS policies.
2. Preserve user-scoped access and never trust client-supplied user IDs for ownership.
3. Review profile, favorites, progress, ratings, notifications and logs for consistent validation.
4. Add device/session management only with secure revocation and minimal data retention.
5. Add custom lists and continue-watching improvements with pagination and indexes.
6. Define import/sync conflict rules for MAL/AniList and idempotent sync operations.
7. Add privacy export/deletion flows where supported by the underlying schema and policy.
8. Add per-user rate limits for expensive sync operations.
9. Test cross-user access denial and token expiry/revocation behavior.

## Acceptance criteria

- RLS and user ownership boundaries remain intact.
- Sync operations are idempotent and have clear conflict rules.
- User data is not exposed in admin or logs unnecessarily.
- New account features have authorization regression tests.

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
