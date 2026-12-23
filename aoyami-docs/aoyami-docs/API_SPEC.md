# API Specification

> The repository includes an OpenAPI document according to its project documentation. Phase 00 must compare it with actual route registration and handler behavior.

## 1. API principles
- Keep existing `/api/v1` behavior compatible unless a versioned change is approved.
- Use consistent JSON envelopes and error codes where compatible with clients.
- Validate all path, query, and body inputs.
- Set request size limits, timeouts, pagination bounds, and rate limits.
- Never expose stack traces, internal provider payloads, secrets, or raw upstream errors.

## 2. Route inventory to verify
Project documentation describes route families including:
- Catalog discovery: search, trending, seasonal, browse, genres, schedule.
- Episodes and source discovery.
- Playback resolution and provider server listing.
- Media proxy and download-related routes.
- Account/profile, favorites, settings, notifications, logs, progress, ratings, and continue-watching.
- External list import/export or synchronization.
- Health and operational endpoints.

These are route families from the documented project surface; Phase 00 must capture exact methods, paths, middleware, request/response schemas, and client dependencies.

## 3. Contract requirements
For every endpoint document:
- Method and path.
- Purpose and stability/version status.
- Authentication and authorization.
- Query/path/body schema and limits.
- Success response schema.
- Error codes and status codes.
- Rate-limit class and timeout.
- Cache policy and data freshness.
- Side effects and audit requirements.

## 4. Error model
Prefer stable machine-readable codes, safe user-facing messages, and request IDs. Preserve legacy response formats where clients depend on them; introduce a new envelope only through a compatibility plan.

## 5. OpenAPI quality gates
- Spec validates in CI.
- Operation IDs are unique.
- Auth schemes reflect actual middleware.
- Examples contain no real credentials, signed URLs, or personal data.
- Generated/client types are checked for drift where practical.

## 6. API change process
Document impact, update spec and tests, add compatibility handling, notify client owners, and define deprecation windows before removing a route.
