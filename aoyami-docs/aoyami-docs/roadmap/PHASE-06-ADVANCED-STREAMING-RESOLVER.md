# Phase 06 — Advanced Streaming Resolver

## Goal

Make source selection explainable and extensible.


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

1. Map current `Stream` and `GetServers` flows and all provider-specific merge rules.
2. Define a normalized resolution model with provider family, server label, language, quality, media type, headers policy, subtitles, intro/outro and verification status.
3. Separate collection, normalization, validation, ranking and response serialization.
4. Preserve provider-specific exceptions as explicit adapters/rules with tests.
5. Add deterministic deduplication using safe stable fields; never log or persist signed URLs as identifiers.
6. Add configurable ranking for language, quality, verification and health, with stable tie-breaking.
7. Detect likely wrong episode/season mapping where source evidence supports it; do not fabricate certainty.
8. Keep explicit-provider requests deterministic and preserve documented aliases.
9. Test sub/dub isolation, quality filtering, fallback, partial collectors, cache copy safety and content gates.

## Acceptance criteria

- Existing client response shape remains compatible.
- Ranking is deterministic and transparent.
- Provider-specific behavior is not lost in generic abstractions.
- Wrong-language or wrong-episode results are rejected only when evidence is decisive.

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
