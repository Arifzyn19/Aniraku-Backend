# Phase 08 — Media Gateway 2.0

## Goal

Improve media delivery while treating the proxy as a high-risk security boundary.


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

1. Audit proxy.go, HLS rewriting, download handling, allowlists and netguard before changes.
2. Preserve dial-time IP validation, blocked address ranges, no-redirect policy and header filtering.
3. Review URL parsing/canonicalization, playlist child URI resolution and nested playlist behavior.
4. Add bounded response sizes, timeouts, concurrency and cache limits to every media path.
5. Handle HLS variants, audio renditions, subtitles and byte ranges only where tests demonstrate correctness.
6. Keep request-specific wrapped URLs out of shared caches; retain copy-on-wrap/clone-on-cache.
7. Add cache-control and content-type correctness.
8. Add signed, short-lived playback tokens only with replay, expiry and authorization tests.
9. Add SSRF regression tests for DNS rebinding, IPv4/IPv6, redirects, private ranges and malformed URLs.
10. Do not transcode media in the API process; treat transcoding as a separate future service only if required.

## Acceptance criteria

- No SSRF or open-proxy regression.
- HLS nested URIs resolve correctly and remain within trusted policy.
- Cache memory and response sizes are bounded.
- Existing playback clients continue to work.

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
