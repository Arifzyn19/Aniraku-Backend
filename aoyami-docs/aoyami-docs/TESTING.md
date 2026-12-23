# Testing Strategy

## 1. Testing principles
Tests must protect existing behavior as well as new functionality. Establish a baseline before refactoring. Prefer deterministic tests with fixtures and controlled network dependencies.

## 2. Test layers
- Unit: domain logic, normalization, ranking, validation, configuration.
- Contract: provider interface and adapter behavior.
- HTTP: routes, middleware, auth, response schemas, rate limits.
- Integration: actual database/cache/queue adapters where used.
- Security: SSRF, redirects, DNS resolution, auth/ownership, secret redaction.
- End-to-end: critical client journeys such as catalog lookup, episode discovery, and playback resolution.
- Load/soak: bounded concurrency, provider fan-out, memory, and queue behavior.

## 3. Provider fixtures
Maintain sanitized fixtures for valid, malformed, empty, throttled, slow, and changed upstream responses. Avoid live provider calls in ordinary CI.

## 4. Regression baseline
Before changes, record:
- Existing route and response snapshots.
- Current provider list and capabilities.
- Current OpenAPI validation status.
- Build/test commands and results.
- Known failing tests and technical debt.

## 5. CI quality gates
At minimum: gofmt check, `go test ./...`, `go vet ./...`, dependency/security scanning where available, OpenAPI validation, and frontend checks for dashboard changes.

## 6. Reliability tests
Verify timeout, cancellation, retry bounds, circuit-breaker recovery, cache expiry, graceful shutdown, and partial provider failure.

## 7. Test data and privacy
Use synthetic or sanitized data. Never commit production database dumps, tokens, user records, or signed URLs.

## 8. Completion criteria
A phase is not complete when code merely compiles. It must meet acceptance criteria, include regression coverage, document operational effects, and report remaining risks.
