# Provider System

## 1. Purpose
Provider adapters isolate external source-specific protocols, parsing, and quirks from the resolver and API layers.

## 2. Contract
Define a minimal interface based on actual repository behavior. A conceptual contract may expose:
- stable provider ID and display metadata
- supported capabilities
- configuration validation
- health check (bounded and optional)
- episode/source lookup with context and cancellation
- typed errors and diagnostic classification

Do not introduce methods that every provider cannot meaningfully implement.

## 3. Registry and lifecycle
- Register providers explicitly at startup or through a controlled registry.
- Reject duplicate IDs and invalid configuration.
- Define enabled/disabled state and capability declarations.
- Avoid runtime hot-reload until concurrency and lifecycle semantics are proven.
- Provider shutdown must release resources.
- Keep registration deterministic and testable.

## 4. Adapter rules
- Provider-specific parsing stays inside the adapter.
- Validate all upstream data and URLs.
- Use shared hardened HTTP clients and common timeout policy.
- Set response-size and redirect limits.
- Do not let one provider panic or block the entire resolver.
- Do not log credentials, cookies, signed URLs, or full upstream payloads.

## 5. Health and resilience
Track success, timeout, parse failure, rate limiting, and blocked destination separately. Health scores must be bounded, time-decayed, and explainable. Avoid disabling a provider permanently due to a brief outage.

## 6. Extension/SDK direction
A plugin SDK is a later-stage option. Start with in-process Go interfaces. External executable or dynamically loaded plugins add a significant trust boundary and should not be introduced without sandboxing, signing, versioning, resource limits, and a clear operational need.

## 7. Testing
Each adapter requires parser fixtures, malformed-input tests, timeout/cancellation tests, URL-policy tests, and contract tests shared across providers.
