# Aniraku Backend — Product Definition

> Status: Proposed product baseline. Validate every implementation detail against the repository during Phase 00 before changing code.

## 1. Product vision
Aniraku Backend is the backend platform supporting Aniraku clients across catalog discovery, episode discovery, playback-source resolution, account synchronization, and operational management. The product should evolve from the existing Go service without discarding working routes, providers, authentication, or network protections.

## 2. Product principles
- **Client-focused:** provide stable, documented APIs for Android and web clients.
- **Playback reliability:** resolve sources through multiple providers with bounded timeouts, cancellation, health signals, and graceful fallback.
- **Provider-neutral:** isolate provider-specific behavior behind explicit contracts.
- **Metadata-aware:** normalize external metadata into a consistent internal representation while retaining source attribution.
- **Secure by default:** SSRF protection, strict outbound destination policy, rate limits, authentication, and secret hygiene.
- **Incremental evolution:** preserve compatibility unless a versioned migration is explicitly approved.

## 3. Users and actors
- Anonymous client: public catalog and permitted discovery endpoints.
- Authenticated viewer: personal profile, favorites, progress, ratings, and sync features.
- Client application: consumes catalog, episode, stream, and account APIs.
- Provider adapter: retrieves episode/source information from an external source.
- Administrator/operator: manages configuration, providers, jobs, and operational visibility through protected interfaces.

Roles and permissions must be confirmed from the current implementation; the list above is a product model, not a claim that every role already exists.

## 4. Core capabilities
1. Catalog discovery: search, trending, seasonal/browse views, genres, schedules where supported.
2. Episode discovery: episode lists, source metadata, and mapping between catalog identifiers.
3. Playback resolution: provider fan-out, candidate normalization, health-aware selection, and refresh.
4. Media gateway: controlled proxying and HLS rewriting where supported.
5. Account features: profile, favorites, settings, progress, ratings, notifications, and import/export sync where currently supported.
6. Provider operations: registration, lifecycle, health, diagnostics, and safe configuration.
7. Metadata aggregation: provider mapping, normalization, conflict resolution, and provenance.
8. Administration and operations: protected diagnostics, audit trail, jobs, and runtime status.

## 5. Non-goals
- Replacing the Android or web client.
- Rewriting the backend into microservices without measured need.
- Bypassing provider access controls, DRM, or paywalls.
- Turning the service into a general-purpose public proxy.
- Changing identity/database vendors before an explicit architecture decision.

## 6. Product quality targets
Define measurable SLOs only after collecting a baseline. Track API availability, p95 latency by route class, playback-resolution success rate, provider timeout/error rate, and metadata freshness. Do not invent targets before Phase 00 captures real traffic and current behavior.

## 7. Release strategy
Ship in small, reversible increments. Each phase must include compatibility notes, migrations (if any), tests, rollback instructions, and an explicit stop for review where acceptance criteria are not met.
