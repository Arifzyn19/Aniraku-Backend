# Admin Dashboard

## 1. Purpose
Provide a protected operator interface for service health, provider operations, catalog maintenance, and background-job visibility. The dashboard is a client of the Admin API; it must not access the database directly.

## 2. Core areas
- Overview: API health, resolver outcomes, provider status, queue health.
- Providers: enabled state, capabilities, recent health, safe diagnostics.
- Catalog: search, inspect mappings, review metadata conflicts.
- Episodes: inspect episode mappings and source availability.
- Jobs: queue state, retry, cancel where safe, inspect sanitized failures.
- Audit: who changed what and when.
- Settings: validated non-secret operational settings.

Only implement areas backed by real backend capabilities. Do not create fake metrics or controls.

## 3. Access control
- Admin-only authentication and server-side authorization.
- Short-lived sessions/tokens and secure cookie settings where applicable.
- Re-authentication for high-risk actions.
- CSRF protection for cookie-based mutation flows.
- Audit every sensitive mutation.

## 4. UX requirements
Use a clean, responsive, accessible interface with clear loading, empty, error, and confirmation states. Display timestamps and time zones clearly. Never display raw secrets or full signed media URLs.

## 5. API boundary
All dashboard operations go through documented Admin API endpoints. The dashboard must not embed privileged service credentials.

## 6. Operational safety
Destructive actions require explicit confirmation, clear impact summary, and audit event. Prefer reversible enable/disable or quarantine operations over deletion.
