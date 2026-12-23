# Phase 03 — Database & Persistence Layer

## Goal

Prepare durable domain persistence without breaking current Supabase-backed account flows.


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

1. Audit current Supabase/PostgREST usage, schemas, RLS assumptions and actual database ownership.
2. Do not assume PostgreSQL or MariaDB; verify the live project's intended database from source/config/docs and ask if unclear.
3. Introduce repository interfaces only for domain areas that need alternate persistence or test isolation.
4. Keep existing Supabase JWT and RLS behavior intact.
5. If a new database is approved, add migrations, connection pooling, transaction boundaries and health checks incrementally.
6. Define ownership and synchronization rules before duplicating user/account data.
7. Add migration forward/rollback guidance and backup prerequisites.
8. Use test databases or mocks; never point tests at production.
9. Document data classification, retention and deletion behavior.

## Acceptance criteria

- No unapproved database replacement or dual-write.
- Existing account authorization/RLS behavior is preserved.
- Migrations are repeatable and tested against disposable databases.
- Repository interfaces solve demonstrated needs, not speculative abstraction.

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
