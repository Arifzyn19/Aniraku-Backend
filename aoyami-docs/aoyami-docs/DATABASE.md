# Database and Persistence

> Important: no database vendor or schema is mandated here. Phase 00 must inspect migrations, models, SQL queries, ORM/driver, and production configuration before any schema work.

## 1. Goals
- Persist catalog identity, external mappings, episodes, user data, provider/runtime configuration, and operational records as required by verified product scope.
- Enforce referential integrity and ownership.
- Support safe migrations, backups, and recovery.
- Keep database access bounded and observable.

## 2. Discovery checklist
- Identify the actual database engine and version.
- Locate schema migrations and migration runner.
- Inventory tables, indexes, constraints, triggers, and views.
- Identify query layer (SQL, query builder, ORM) and transaction boundaries.
- Locate connection pool settings and production DSN handling.
- Identify any existing Supabase/Postgres or other vendor-specific dependencies; do not infer from JWT usage.
- Record backup, restore, and migration deployment procedures.

## 3. Candidate logical entities
These are conceptual entities, not a proposed migration:
- Catalog title and localized/alternate title.
- External metadata identifier and source provenance.
- Season/episode and external episode mapping.
- Provider configuration and provider health snapshots.
- User profile, favorites, watch progress, settings, and ratings.
- Audit event and background job state.

Reuse existing tables when they already represent these concepts. Avoid duplicate identity tables.

## 4. Data rules
- Use stable internal IDs; external IDs must be namespaced by source.
- Add unique constraints for true identity invariants.
- Store timestamps consistently (UTC).
- Use transactions for multi-record state changes.
- Paginate large collections.
- Avoid storing signed playback URLs or secrets longer than necessary.
- Define retention and deletion behavior for user data and logs.

## 5. Migration policy
- Every migration has an explicit up/down or documented forward-recovery strategy.
- Test against a production-like copy with sensitive data removed.
- Back up before production schema changes.
- Prefer expand-and-contract migrations for compatibility.
- Never run destructive migrations or production changes without explicit approval.

## 6. Performance
Use query plans and real workload measurements before adding indexes. Track slow queries, pool saturation, lock waits, and migration duration.
