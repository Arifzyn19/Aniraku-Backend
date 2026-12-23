# Streaming and Playback Resolution

## 1. Scope
The streaming subsystem discovers and normalizes playable candidates from configured providers and returns a safe, client-consumable result. It must not bypass DRM, access controls, or subscription requirements.

## 2. Resolver flow
1. Validate title/episode identifiers and request context.
2. Resolve internal and external episode mappings.
3. Select eligible providers based on capability, configuration, and policy.
4. Query providers with bounded concurrency, per-provider timeout, and cancellation.
5. Normalize candidates into a provider-neutral representation.
6. Validate every candidate URL and associated headers through network policy.
7. Rank candidates using explicit deterministic signals.
8. Return candidates or a safe typed failure.

## 3. Candidate model
Recommended conceptual fields:
- provider ID and display label
- source URL (sensitive; never log raw)
- media type/protocol
- quality/resolution when known
- language/subtitle metadata when known
- headers/cookies only when required and securely scoped
- expiry/refresh information when available
- provider timestamp and diagnostic classification

Do not assume all fields are available from every provider.

## 4. Resilience
- Per-provider timeout and circuit-breaker/backoff policy.
- Bounded fan-out and response-size limits.
- Request cancellation propagation.
- Cache only safe, short-lived metadata; do not cache expiring signed URLs beyond their validity.
- Distinguish no-result, timeout, blocked destination, parse failure, and upstream failure internally.
- Do not expose sensitive diagnostics to clients.

## 5. Server selection and refresh
If the existing API supports server listing and refresh flags, preserve its semantics. Document exact refresh behavior, cache lifetime, and stability window from source. Refresh requests must be rate-limited to prevent provider abuse.

## 6. Media gateway
- Enforce SSRF policy on initial URL, redirects, playlist references, and segments.
- Rewrite HLS references safely and consistently.
- Restrict content types and response sizes.
- Propagate cancellation and apply streaming-safe timeouts.
- Do not expose the service as an unrestricted open proxy.

## 7. Observability
Measure resolver latency, provider outcome, candidate count, and failure class without logging signed URLs, cookies, or tokens.
