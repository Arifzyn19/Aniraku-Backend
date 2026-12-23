# Architecture

> Target direction: modular monolith. This is a target architecture, not a statement that the repository already has these exact packages.

## 1. Existing baseline to verify
The inspected project description and documentation identify a Go backend using Chi, structured logging, JWT/JWKS-related authentication, external metadata integrations, and provider-based playback resolution. Phase 00 must verify the current Go version, module dependencies, package boundaries, route registration, persistence, deployment model, and all security middleware directly from source.

## 2. Target structure
Prefer clear internal modules while preserving the current repository layout where practical:

```text
cmd/
  aniraku-server/
internal/
  api/                 # transport, routing, middleware, handlers
  auth/                # identity verification and authorization
  catalog/             # catalog use cases and domain
  episodes/            # episode use cases and mapping
  metadata/            # external metadata adapters and normalization
  providers/           # provider contract, registry, adapters
  streaming/           # resolver and candidate selection
  mediagateway/        # safe proxy and playlist rewriting
  accounts/            # user-owned features
  storage/             # persistence and object storage abstractions
  jobs/                # background tasks
  config/              # typed configuration and validation
  observability/       # logs, metrics, traces
```

Do not perform a large package move merely to match this diagram. Extract modules only when it reduces coupling and can be done incrementally.

## 3. Dependency direction
- HTTP handlers depend on application services, not provider implementations.
- Domain types do not import transport or vendor SDK packages.
- Provider adapters implement an internal interface.
- Streaming orchestration depends on provider interfaces and policy, not concrete adapters.
- Persistence adapters implement repository interfaces where abstraction is useful.
- Configuration is parsed and validated at process startup.

## 4. Request flow
1. Router applies request ID, trusted-proxy handling, security headers, rate limits, and authentication as required.
2. Handler validates input and calls an application service.
3. Service coordinates domain logic and repository/provider interfaces.
4. Outbound network operations use shared hardened clients and destination validation.
5. Response is normalized, logged with redaction, and returned using a consistent error contract.

## 5. Runtime model
Start as one deployable service unless load, isolation, or operational evidence justifies separation. Background workers may run as a separate process from the same codebase if needed, with explicit queue semantics.

## 6. Architecture decisions
Record significant decisions as ADRs: context, options, decision, consequences, migration, and rollback. No database, cache, queue, or auth vendor is mandated by this document; confirm the existing production dependencies first.
