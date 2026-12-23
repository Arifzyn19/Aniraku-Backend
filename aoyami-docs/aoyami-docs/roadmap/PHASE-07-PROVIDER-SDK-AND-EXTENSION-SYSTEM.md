# Phase 07 — Provider SDK & Extension System

## Goal

Make adding and testing providers easier without enabling unsafe arbitrary code execution.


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

1. Define a stable internal provider contract and version compatibility policy.
2. Extract reusable safe HTTP, parsing, normalization and probe helpers.
3. Provide fixtures and `httptest` utilities for provider authors.
4. Define provider metadata/manifest schema for ID, version, capabilities, languages and configuration schema.
5. Validate manifests at startup.
6. Keep providers compiled into the Go binary initially; do not implement runtime Go plugins or execute uploaded scripts.
7. Provide a contributor template and provider test checklist.
8. Add contract tests that every provider adapter must pass.
9. Document legal, reliability and security review requirements for upstream integrations.

## Acceptance criteria

- Existing providers can use shared helpers without weakening netguard.
- Provider contract tests are reusable.
- No arbitrary uploaded code or remote executable plugin system is introduced.
- Documentation makes provider compatibility and safety requirements clear.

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
