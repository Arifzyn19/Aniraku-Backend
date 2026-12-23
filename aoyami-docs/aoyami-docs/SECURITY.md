# Security Requirements

## 1. Security baseline
Security controls already documented by the project—including SSRF/network guard behavior, trusted proxy handling, JWT/JWKS validation, and rate limiting—must be audited and preserved. Do not weaken or remove a control to make an integration work.

## 2. Authentication and authorization
- Validate JWT signature, issuer, audience, expiry, and key rotation according to the actual identity provider contract.
- Fail closed when verification cannot be completed.
- Enforce authorization at the service boundary, not only in UI/client code.
- Verify ownership for every user-scoped read and write.
- Protect admin routes with explicit role/permission checks.

## 3. Network and SSRF
- Centralize outbound URL validation.
- Allow only supported schemes and ports.
- Resolve and reject loopback, private, link-local, multicast, and reserved destinations as appropriate.
- Revalidate redirects and DNS resolution to reduce rebinding risk.
- Apply host allowlists where feasible.
- Limit redirects, response bytes, connection time, and total request duration.
- Do not trust arbitrary user-supplied proxy destinations.
- Keep HLS child-playlist and segment rewriting within the same policy.

## 4. Proxy trust
Ignore `X-Forwarded-For` and related headers unless the direct peer belongs to an explicitly configured trusted proxy CIDR. Validate CIDR configuration at startup.

## 5. Secrets and data
- Load secrets from environment or a secret manager.
- Never commit `.env`, tokens, signing keys, or production DSNs.
- Redact authorization headers, cookies, API keys, signed URLs, and personal data from logs.
- Rotate credentials after suspected exposure.
- Use least-privilege database and object-storage credentials.

## 6. Abuse controls
Apply per-route rate limits, bounded concurrency, request body limits, provider quotas, and anti-enumeration protections. Avoid revealing whether a private account or resource exists.

## 7. Admin and audit
Require authentication, authorization, CSRF protection where cookie-based sessions are used, and audit records for sensitive mutations. Destructive actions require confirmation and must be reversible where possible.

## 8. Security testing
Include SSRF test cases (IPv4/IPv6, redirects, DNS changes, encoded hosts), auth bypass tests, ownership tests, rate-limit tests, and secret-redaction tests. Run dependency and static analysis checks in CI.
