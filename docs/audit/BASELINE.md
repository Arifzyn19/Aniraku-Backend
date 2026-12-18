# Phase 00 baseline — 2026-12-18

Repository: `https://github.com/Aniraku/Aniraku-Backend`
Branch: `main` at `14adc9a` (`fix(proxy): proxy+normalize subtitles, follow safe CDN 307s, retry 429 with backoff`), clean working tree at audit start.
Scope: audit only. No application code changed by this phase.

## Environment and command results

Executed on Termux, Android/arm64, local Go `go1.27.4`.

| Command | Result |
|---|---|
| `gofmt -l .` | no output (clean) |
| `go build ./...` | pass (see toolchain note) |
| `go vet ./...` | pass, no output |
| `go test ./... -count=1` | pass, exit 0; all packages with tests `ok` |
| `go test ./... -race -count=1` | **not runnable**: `-race is not supported on android/arm64` (exit 2) |
| `govulncheck ./...` | **not run**: binary not installed |
| `go mod tidy` | no dependency change; only the temporary `go` directive edit below differs |

Package test results: `internal/api` 15.1s, `internal/api/middleware` 0.5s, `internal/api/v1` 1.3s, `internal/auth` 0.7s, `internal/config` 0.05s, `internal/netguard` 10.1s, `internal/streaming` 11.4s, `internal/tmdb` 0.1s. No test files: `cmd/*`, `internal/core`, `internal/metadata/{anilist,kitsu,mal}`.

### Toolchain limitation (confirmed)
- `go.mod` declares `go 1.27.5`.
- The Go 1.27.5 toolchain is not published for `android/arm64`; `go` auto-download fails with `toolchain not available`.
- `GOTOOLCHAIN=local go build ./...` fails with `go.mod requires go >= 1.27.5 (running go 1.27.4; GOTOOLCHAIN=local)`.
- Baseline build/test therefore ran in a throwaway copy at `/data/data/com.termux/files/usr/tmp/opencode/aniraku-baseline` with only `go 1.27.5` lowered to `go 1.27.4`. No source file was modified. First module download failed on transient `proxy.golang.org` stream errors and succeeded on retry.
- Consequence for later phases: source-only changes can be reviewed here, but the full gate (`-race`, `govulncheck`) must run in CI or a linux/amd64 environment. Do not edit `go.mod` to work around this.

## Toolchain consistency (confirmed)

| Source | Go version |
|---|---|
| `go.mod` / all CI workflows (`go-version-file`) | 1.27.5 |
| `README.md` | 1.26 |
| `CONTRIBUTING.md` | 1.25 |
| `Dockerfile` builder | `golang:1.26-alpine` |

`go.mod` is authoritative. The Dockerfile pins a builder older than the module requirement; official alpine images set `GOTOOLCHAIN=local`, so `docker build` is expected to fail with `go.mod requires go >= 1.27.5`. Not executed here (no Docker); inference from `Dockerfile:5` plus the `GOTOOLCHAIN=local` behavior observed locally.

## Runtime shape (confirmed from source)

- Single binary entrypoint `cmd/aniraku-server/main.go`: config load → logger → router → `http.Server` (`Read 30s`, `Write 60s`, `Idle 120s`) → signal shutdown (10s).
- `internal/api/router.go` builds one Chi router; three groups: public, authenticated, admin (see `ROUTE-INVENTORY.md`).
- Background work: rate-limiter cleanup and dynamic-CDN cleanup (`cmd/aniraku-server/main.go`), cache janitor and source notifier (`internal/api/v1/handlers.go`), notification scheduler (`notify.go`), import fan-out goroutines (`importexport.go`), per-request proxy fill goroutines.
- No local database. Account/sync/notification state is Supabase PostgREST under the caller's JWT; the repo contains `supabase/config.toml` but **no SQL migrations, RLS policies, or RPC definitions** (`get is_admin` is called at `internal/auth/middleware.go:107`, defined remotely).
- Media state is in-memory except the learned-CDN file `data/dynamic_cdn.json` (`internal/api/v1/proxy_allowlist.go:285`), which is the only disk write found in the request path.

## Code and test surface

`155` Go files, `333` test functions. Tests are concentrated in `internal/streaming` (37 files) and `internal/api/v1` (26 files). `internal/api/v1` tests cover proxy, SSRF/allowlist, opaque links, rate limiting, playback progress and small helpers. No tests target `account.go`, `catalog.go`, `supabase.go`, `sync.go`, admin handlers, or most import/export logic.

## Prioritized findings

### P0 — deployment blocker
1. **Docker builder cannot satisfy `go.mod`.** `Dockerfile:5` uses `golang:1.26-alpine` while `go.mod` requires 1.27.5. Raise the builder (or pin a matching toolchain). Evidence: `Dockerfile:1-5`, `go.mod:3`, CI uses `go-version-file`.

### P1 — correctness / contract drift
2. **Proxy rate-limit comments contradict code.** `router.go:66-74` states the media proxy has no per-IP limiter, but `/api/v1/proxy` is registered inside the rate-limited group (`router.go:91-113`). `docs/ARCHITECTURE.md:39-41` additionally claims a separate `10 req/s, burst 20` proxy bucket that does not exist. Decide the intended policy before changing limiter code.
3. **OpenAPI misses three registered paths**: `GET /health`, `GET /api/v1/anime/{id}/track`, `GET /api/v1/anime/{id}/logo`. `docs/openapi.yaml` has 39 paths; router has 42 unique paths.
4. **No schema/RLS/migration source in repo.** Phase 03/12/13 must treat Supabase as externally owned; any local migration assumption is unverifiable. This is a stop-and-confirm condition, not a task to invent schema.
5. **Provider docs are stale relative to the manager.** `docs/ARCHITECTURE.md:17` and the `docs/PROVIDERS.md` catalog omit/incorrectly order current providers (Miruro, AniPM, NovusCloud; AnimeGG/AniWaves/Supaplay disabled; Zenbu no longer in the fan-out). Source of truth is `manager.go:178-205`, `:741-761`, `:500-561`.
6. **Test gap on account/catalog/sync surfaces.** Ownership checks, Supabase request construction, import/export job behavior and catalog caching have little or no direct coverage; regressions here would not be caught by the current suite.

### P2 — maintenance
7. README advertises catalog endpoints (`search`, `trending`, `seasonal`, `browse`, `genres`, `schedule`) that the router does not register; only `/api/v1/anilist` proxy and the anime-by-id routes exist.
8. `server.ui_dist` is parsed and defaulted to `"embedded"` but never read; the router intentionally serves JSON 404 for unknown paths (`router.go:171-179`). Dead config.
9. `cmd/anikoto-check`, `cmd/anipmprobe`, `cmd/miruro-proxy`, plus `deploy/*.py`, are outside CI and have no tests.
10. Alias collision: `"kuri"` routes to NovusCloud (`manager.go:311`) while the Zenbu catalog documents a server named `Kuri`. Explicit requests for the Zenbu display name cannot resolve; only `zenbu`/`z-b` aliases do.

## Proposed phase dependency plan

1. Phase 01/02 first: stabilise router/config boundaries and fix the toolchain/Docker mismatch; these unblock every later gate.
2. Phase 04/05/06: provider registry, health and resolver. Reconcile `manager.go` order/flags and stale provider docs in the same phase.
3. Phase 08: media gateway. Treat the current proxy as the reference boundary; update comments and OpenAPI together.
4. Phase 03 before Phase 09/10/12/13: persistence decisions block metadata, catalog, account and admin work. Requires the external Supabase schema before implementation.
5. Phase 07/11/14/15/16/17/18 follow only after the core resolver and gateway are stable.
6. Every phase must re-run `docs/openapi.yaml` against the route table; no phase should edit `go.mod` merely to make local tooling work.
