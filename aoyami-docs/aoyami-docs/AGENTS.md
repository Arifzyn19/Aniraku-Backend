# Agent instructions — Aniraku Extended Backend

## Repo context
- Backend source: `https://github.com/Aniraku/Aniraku-Backend` (Go, one binary), checked out at `aoyami-api/backend/` (git history and `origin` intact). `aoyami-api/` itself is the docs-only extension pack (`README.md`, `docs/`), no Go source.
- Work on backend code in `aoyami-api/backend/`. `docs/ARCHITECTURE.md`, `docs/PRD.md` in the pack describe a **target** direction; `backend/docs/ARCHITECTURE.md` describes what is implemented.
- The project is being renamed to Aoyami. Renaming the module path, binary or folder is a separate, explicit task — do not do it as a drive-by.
- Version truth is `go.mod` (`go 1.27.5`), not the README/CONTRIBUTING, which still say Go 1.26/1.25.
- Only `docs/roadmap/PHASE-*.md` here are task specs. Filenames differ from the table in `README.md`; there is no `docs/roadmap/README.md`. Start with `OPENCode-MASTER-PROMPT.md` + `PHASE-00-REPOSITORY-AUDIT-AND-BASELINE.md`.

## Roadmap workflow
1. One phase at a time, in order. Do not auto-continue to Phase 01 after Phase 00.
2. Report using the format at the end of `README.md`, then stop for review.
3. Preserve current behavior unless a phase explicitly changes it; document compatibility and update `docs/openapi.yaml`.

## Backend layout (verified from upstream `main`)
| Area | Location |
|---|---|
| Entrypoint / graceful shutdown | `cmd/aniraku-server/main.go` |
| Chi router, middleware wiring | `internal/api/router.go`, `internal/api/middleware/` |
| Handlers (stream, servers, proxy, download, account, catalog, sync) | `internal/api/v1/` |
| Provider fan-out, fallback, verification | `internal/streaming/manager.go`; providers are sibling `*.go` files |
| Media gateway SSRF/allowlist/HLS rewrite | `internal/api/v1/proxy.go`, `proxy_allowlist.go` |
| Network safety | `internal/netguard/` (`Control`, `NoRedirects`, guarded client) |
| Auth | `internal/auth/` (Supabase JWT/JWKS) |
| Config | `internal/config/config.go`, `config.yaml`, `.env.example` |
| Metadata | `internal/metadata/{anilist,kitsu,mal}`, `internal/tmdb/` |

Legacy route `GET /ani/v1/epsrc` must stay; versioned routes live under `/api/v1`.

## Commands (in backend checkout)
```bash
go mod download
cp .env.example .env                    # fill ANIRAKU_SUPABASE_*, TMDB_READ_ACCESS_TOKEN
go run ./cmd/aniraku-server/ --config config.yaml   # 127.0.0.1:43211

# CI gate, in this order
gofmt -l .                              # must print nothing
go mod tidy && git diff --exit-code go.mod go.sum
go build ./...
go vet ./...
go test ./... -race -count=1
govulncheck ./...
```
No Makefile; `go test` is the only test runner. `internal/streaming` has env-gated live probes (CI runs none):
```bash
go test -c ./internal/streaming/ -o /tmp/streaming.test
ANIRAKU_LIVE_PROBE=1 ANIRAKU_LIVE_PROBE_ID=<anilist-id> ANIRAKU_LIVE_PROBE_EP=<n> ANIRAKU_LIVE_PROBE_LANG=<sub|dub> /tmp/streaming.test -test.run TestLiveProviderProbe -v
```
Provider fixtures use `httptest` with base-URL overrides; `netguard` blocks fixture IPs, so pass a plain client in tests. Adding a provider requires the 9-step checklist in `docs/PROVIDERS.md`, plus CDN allowlist entries.

## Security invariants (never weaken to make tests pass)
- Preserve `internal/netguard`, dial-time DNS/IP validation, no-redirect behavior, CDN allowlists, and request-header filtering.
- No user-provided URLs for unrestricted server-side fetches. Treat provider HTML, JSON, playlists, subtitles and URLs as untrusted.
- Do not weaken JWT/JWKS verification, RLS, admin checks, rate limits or trusted-proxy handling. `X-Forwarded-For` is ignored unless `ANIRAKU_TRUSTED_PROXY_CIDRS` is set.
- Never log credentials, authorization headers, signed URLs or user data. Never commit secrets, cookies, keys or binaries.
- Security-sensitive changes need a threat note and regression tests.

## Engineering constraints
- Extend in place; no fresh scaffold, no microservices without measured justification.
- Provider-specific behavior stays inside `internal/streaming/` behind the manager contract; do not leak provider names into unrelated packages.
- Bound concurrency, timeouts, response sizes, caches and retries; honor context cancellation.
- No speculative dependencies, fake implementations, or destructive migrations.
- Root-cause evidence before fixing provider behavior; never claim a provider works from parsing success alone.

## Git / deploy
- Never deploy, push, merge, reset, force-push or rewrite history without explicit approval. Rebase before push; others commit to `main`.
