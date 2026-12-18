# Aniraku Backend: Persistence

Contract for durable data. Supabase/PostgREST is the only durable store; this service keeps no database of its own. What the code assumes about the schema is inventoried in `docs/audit/PERSISTENCE-INVENTORY.md` and was not verified against the live project.

## Engine and access path

- PostgreSQL through Supabase PostgREST over HTTPS, one HTTP call per operation. No SQL, no ORM, no connection pool, no migrations in this repository.
- Request-scoped access always sends the caller's JWT plus the project anon key (`supabaseRequest`). RLS is the authorization boundary; the handler's `user_id=eq.` filter is defense in depth, not the control.
- Exactly one privileged path exists: `supabaseServiceRequest` in `internal/api/v1/notify.go`, used by the background source notifier to read `bookmarks` and write `notifications` across users. `internal/api/v1/supabase_rls_test.go` fails if any other file reaches for it.
- Tests never touch a real project. Handlers are exercised against `httptest` fakes wired in `router_test.go`; provider fixtures use local servers. There is no test database and none is needed for the current surface.

## Ownership and synchronization

| Data | Owner | Rule |
|---|---|---|
| `profiles`, `favorites`, `bookmarks`, `watch_history`, `episode_ratings`, `user_settings`, `notifications` | Supabase | single writer per table as listed in the inventory; the service never caches these across requests |
| `anime_progress` | Supabase | written by `POST /anime/{id}/progress`; no backend reader |
| Derived caches (keys, browse, episodes, logos, track counts) | this service | in-memory, disposable, rebuilt on demand |
| Dynamic CDN snapshot (`data/dynamic_cdn.json`) | this service | learned hosts, 7-day read TTL, safe to delete at any time |

Open question, recorded rather than resolved: `anime_progress` and `watch_history` both describe progress. The backend reads only `watch_history` for continue-watching. Whether the client writes `watch_history` directly or a trigger mirrors the tables cannot be determined from this repository. Until the schema owner answers, do not add another write path.

No dual-write, no shadow copy, no planned database replacement.

## Data classification

| Class | Fields | Handling |
|---|---|---|
| Secret | OAuth access/refresh tokens for MAL/AniList sync, stored in `user_settings` under key `sync_tokens`; Supabase keys; `PROXY_LINK_KEY` | never logged; never returned by list endpoints; only the owning user's JWT can read them (RLS) |
| Personal | `profiles` (username, display name, avatar, bio, location, socials), `notifications` message text, progress/ratings | returned only to the owner, except `profiles`, which is public by design for the `/profile/{username}` route |
| Pseudonymous | `user_id` UUIDs, `anime_id` / `media_id` integers | not linked to identity by this service |
| Public | catalog metadata, episode lists, provider streams | no per-user content |

Logging rule: Supabase errors are logged as status + PostgREST `message`/`code` only (`supabaseErrorBody`); request headers, JWTs and signed media URLs are never logged.

## Retention and deletion

- The service sets no TTL or purge on user rows. Retention is whatever the Supabase project enforces.
- Per-row deletion that exists today: remove favorite, mark notification read, and the import trim of synthetic watch rows (`progress = duration = fullEpisodeSeconds` above the provider's episode count). Those are the only `DELETE` calls.
- Account deletion is **not** implemented in this service; there is no route and no handler. It therefore happens (or does not) Supabase-side, and whether child rows cascade from `auth.users` is a schema fact this repository cannot verify. Do not claim account data is deletable until that is checked.
- Cache retention: episode cache 90s, browse cache 5 min, key cache 10 min sweep, track counts 30 min (misses 2 min), logos 24h (misses 2h), AniList query cache bounded by size/age eviction, dynamic CDN hosts 7 days. All are process-local and vanish on restart.

## Schema changes

The schema is external. Any change follows expand/contract and must be applied by whoever owns the Supabase project, not by this service at boot.

Forward:

1. Write the migration against a disposable project (`supabase start` locally, or a throwaway cloud project).
2. Expand: add the column/table/constraint with a default that satisfies old code; deploy code that tolerates both shapes.
3. Backfill in batches, then deploy code that writes the new shape.
4. Contract: drop the old shape only after every writer has moved and a backup exists.
5. Update `docs/audit/PERSISTENCE-INVENTORY.md` in the same change that starts using the new shape.

Rollback: keep the previous migration reversible (`drop` for additive changes), and prefer a forward fix over a rollback once writes have landed. Never run a destructive migration (`drop table`, `drop column`, type narrowing) without a verified backup and explicit approval.

Backup prerequisites: confirm point-in-time recovery or a recent logical dump exists for the target project before any contract step; verify restore into a scratch project at least once. This service has no backup responsibility and no credentials to perform one.

## Why there is no repository layer

Task 3 of the phase allows interfaces where a demonstrated need exists. There is none today:

- One persistence implementation, reached over HTTP; no alternate backend is approved.
- Tests already isolate the boundary with `httptest` fakes, so an interface would not buy testability.
- Wrapping ~40 PostgREST call sites in an interface would add indirection without removing coupling, while hiding the PostgREST semantics (`on_conflict`, `Prefer`, RLS) that the handlers depend on.

Add a repository interface when (a) a second store is approved, or (b) the notifier needs unit-testing without a fake HTTP server. Note the decision here first.
