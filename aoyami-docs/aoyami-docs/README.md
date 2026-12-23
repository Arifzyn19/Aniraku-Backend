# Aniraku Extended Backend — Full Development Pack

Roadmap for extending `Aniraku/Aniraku-Backend` in place. This is an implementation plan, not a claim that every proposed capability already exists.

## Starting point

- Upstream: https://github.com/Aniraku/Aniraku-Backend
- Base branch: `main` (verify before starting)
- Language/runtime: Go; verify exact toolchain version from `go.mod` and CI.
- Existing documented areas include Chi HTTP routing, streaming provider orchestration, media proxy, `netguard`, AniList/TMDB/AniZip metadata integration, Supabase JWT/JWKS and account features.
- The existing project documentation describes significant proxy and provider safeguards. Preserve them.

## How to use

1. Clone the repository and create a working branch from the latest upstream `main`.
2. Read `AGENTS.md` if present, then `CONTRIBUTING.md`, `SECURITY.md`, `docs/ARCHITECTURE.md`, `docs/PROVIDERS.md`, `docs/openapi.yaml`, `go.mod`, CI workflows and `.env.example`.
3. Run Phase 00 first. Do not start feature work until the baseline audit is complete.
4. Run phases in order. Each phase prompt is designed to be pasted into OpenCode as a standalone task.
5. After each phase, review the diff, run all required checks, commit the work, and only then proceed.
6. Do not deploy automatically. Production changes require an explicit operator approval.

## Phase index

| Phase | File | Outcome |
|---|---|---|
| 00 | `PHASE-00-AUDIT.md` | Repository audit and baseline |
| 01 | `PHASE-01-ARCHITECTURE.md` | Stabilized modular boundaries |
| 02 | `PHASE-02-CONFIGURATION.md` | Validated config and runtime lifecycle |
| 03 | `PHASE-03-PERSISTENCE.md` | Persistence abstraction and DB readiness |
| 04 | `PHASE-04-PROVIDER-REGISTRY.md` | Provider registry and lifecycle |
| 05 | `PHASE-05-PROVIDER-INTELLIGENCE.md` | Health, scoring and resilience |
| 06 | `PHASE-06-STREAMING-RESOLVER.md` | Resolver pipeline and source quality |
| 07 | `PHASE-07-PROVIDER-SDK.md` | Provider SDK and test kit |
| 08 | `PHASE-08-MEDIA-GATEWAY.md` | Media gateway improvements |
| 09 | `PHASE-09-METADATA-AGGREGATION.md` | Metadata adapters and provenance |
| 10 | `PHASE-10-CATALOG-ENGINE.md` | Internal catalog capabilities |
| 11 | `PHASE-11-EPISODE-METADATA.md` | Episode and asset metadata |
| 12 | `PHASE-12-USER-PLATFORM.md` | User and synchronization features |
| 13 | `PHASE-13-ADMIN-API.md` | Admin API and audit controls |
| 14 | `PHASE-14-ADMIN-DASHBOARD.md` | Separate admin web dashboard |
| 15 | `PHASE-15-PUBLIC-API.md` | API key and developer platform |
| 16 | `PHASE-16-STORAGE-JOBS.md` | Object storage and background jobs |
| 17 | `PHASE-17-OBSERVABILITY-SECURITY.md` | Observability and security hardening |
| 18 | `PHASE-18-RELEASE.md` | Production readiness and release |

> **Continuation proposal (not part of the phases above).** An audit of the
> actual Phase 11 state and a multi-source/universal-content continuation lives
> in `docs/streaming/`:
> `MULTI_SOURCE_COMPATIBILITY_AUDIT.md`, `PROVIDER_FEASIBILITY_AUDIT.md`,
> `EXISTING_COMPONENTS_INVENTORY.md`, `ROADMAP_INTEGRATION_PROPOSAL.md`.
> The proposal adds `Phase 11.1–11.7` **after** Phase 11 and does not rename,
> reorder or replace phases 00–18; nothing in it is implemented. The table
> above is unchanged.

## Global non-negotiable rules

- Extend the existing codebase; do not replace it with a fresh scaffold.
- Do not delete or silently disable existing providers, routes, account features or metadata integrations.
- Do not change public API behavior without documenting compatibility, migration and deprecation.
- Preserve SSRF protection, DNS/IP validation at dial time, redirect blocking, CDN allowlisting, request-header filtering, and proxy safety boundaries.
- Never weaken authentication, authorization, rate limits, or admin checks to make tests pass.
- Never commit secrets, tokens, private URLs, real user data, or production configuration.
- Do not run destructive migrations, production commands, or deployments without explicit approval.
- Use context cancellation, bounded concurrency, bounded caches, explicit timeouts and defensive parsing.
- Avoid introducing microservices unless a measured requirement justifies them. Prefer the existing modular Go service.
- Keep provider-specific behavior behind interfaces/adapters; avoid spreading provider names and aliases across unrelated packages.
- Add tests for every behavior change, including failure paths.
- Do not claim a provider works based only on parsing success. Use safe, environment-gated live probes where applicable.
- Update relevant docs and OpenAPI whenever contracts change.

## Standard validation gate

Run the checks supported by the repository and its documented CI. At minimum:

```bash
gofmt -w <changed-go-files>
go test ./...
go vet ./...
go build ./...
```

Run race tests and vulnerability checks where available:

```bash
go test ./... -race -count=1
govulncheck ./...
```

Also run `go mod tidy` only when dependencies changed, then inspect the `go.mod` and `go.sum` diff. Never run `go mod tidy` as a blind cleanup.

## Required phase completion report

At the end of every phase, the agent must report:

1. Summary of changes.
2. Files added/modified/deleted.
3. Design decisions and why they fit the existing architecture.
4. Tests/checks run and exact results.
5. API/database/config compatibility impact.
6. Security considerations.
7. Known limitations and follow-up work.
8. Suggested commit title.
9. Explicit confirmation that no production deployment or destructive action was performed.

A phase is not complete if tests fail without an explained, approved exception.
