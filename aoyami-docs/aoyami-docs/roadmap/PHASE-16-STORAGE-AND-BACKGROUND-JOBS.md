# Phase 16 — Storage & Background Jobs

## Goal

Add object storage and asynchronous processing with clear ownership.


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

1. Identify which assets belong in object storage versus relational metadata.
2. Add an S3-compatible abstraction supporting Cloudflare R2 without coupling domain logic to one vendor.
3. Define upload authorization, object key naming, content-type validation, size limits and lifecycle policy.
4. Prefer presigned uploads/downloads where safe; constrain expiry and object scope.
5. Add background jobs only for work that should not block API requests.
6. If using Asynq/Redis, confirm dependency fit and operational requirements before adoption.
7. Define retries, idempotency keys, dead-letter handling and job observability.
8. Add cleanup jobs with dry-run and retention safeguards.
9. Test storage failures, expired signatures and duplicate job delivery.

## Acceptance criteria

- Object storage is provider-independent at the domain boundary.
- Uploads are authenticated, size-limited and content-validated.
- Jobs are idempotent and bounded.
- Cleanup cannot delete active assets accidentally.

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
