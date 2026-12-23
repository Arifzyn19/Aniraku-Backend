# Product Requirements Document

> Status: Draft requirements. Phase 00 must reconcile this document with actual routes, data models, and client behavior.

## 1. Problem statement
The backend needs a maintainable foundation for reliable catalog, episode, playback, account, and operational workflows while retaining existing Aniraku functionality.

## 2. Goals
- Make current behavior discoverable through accurate API and architecture documentation.
- Improve provider orchestration and playback resilience.
- Establish a normalized metadata and catalog model.
- Provide secure operational controls and useful observability.
- Support incremental client-facing API evolution.

## 3. Requirements

### 3.1 API and compatibility
- Existing public routes and response shapes must be inventoried before modification.
- Breaking changes require a versioned route or an approved migration plan.
- All endpoints must define authentication, authorization, validation, error format, and rate-limit policy.
- OpenAPI must match implementation and be checked in CI.

### 3.2 Catalog and metadata
- Support normalized title identity with external identifiers and source provenance.
- Preserve original provider payloads only where justified, size-bounded, and privacy-safe.
- Handle missing, conflicting, and stale metadata explicitly.
- Search and browse behavior must be deterministic and paginated.

### 3.3 Episodes and playback
- Episode identity must not depend solely on display title.
- Resolver must support multiple provider candidates and bounded parallelism.
- Every outbound URL must pass destination validation and SSRF controls.
- Cancellation and client disconnects must propagate.
- Return a useful typed failure when no source is available; do not leak internal provider errors.

### 3.4 Providers
- Define a stable provider contract, capabilities, configuration schema, and lifecycle.
- Provider failures must be isolated; one failing provider must not take down the service.
- Provider health must be based on bounded, explainable signals.
- Provider-specific parsing stays inside its adapter.

### 3.5 Accounts
- Preserve the current identity and authorization model until audited.
- Enforce ownership checks for user-owned data.
- Import/export operations must be bounded, validated, and auditable.

### 3.6 Administration
- Administrative routes must be explicitly authenticated and authorized.
- Mutating operations require validation, audit records, and safe defaults.
- Secrets must never be returned in API responses or logs.

### 3.7 Operations
- Structured logs, metrics, health/readiness checks, and trace context.
- Background work must be retry-safe and observable.
- Deployment must support configuration validation and rollback.

## 4. Reliability and performance
- Apply request, provider, and outbound HTTP timeouts.
- Use bounded concurrency, response-size limits, and pagination.
- Avoid unbounded in-memory caches or queues.
- Establish SLOs after baseline measurement.

## 5. Security and privacy
- SSRF defense and outbound host policy are mandatory.
- Never trust forwarded client IP headers unless the immediate proxy is trusted.
- Redact credentials, tokens, signed URLs, and personal data.
- Apply least privilege to database and storage credentials.

## 6. Acceptance criteria
A requirement is complete only when implementation, automated tests, API documentation, operational notes, and rollback considerations are present. Phase 00 must produce a traceability matrix mapping each requirement to current code, gap, and planned phase.
