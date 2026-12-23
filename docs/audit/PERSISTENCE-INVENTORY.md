# Persistence inventory (Phase 03)

Audited at commit `14adc9a`, from source only. The database itself is **not** in this repository: `supabase/config.toml` is CLI boilerplate, there is no `migrations/`, no `seed.sql`, no declarative schema. Table definitions, RLS policies and the `is_admin()` function live in the Supabase project and were **not** inspected for this phase. Treat every column and policy below as *what the Go code assumes*, not as verified schema.

## Engine

Supabase → PostgreSQL behind PostgREST. That is the intended database, confirmed by `supabase/config.toml` (`[db]` section, port 54322), the `rest/v1` URLs in code, and the docs. There is no second database, no ORM, no SQL in this repo, and no connection pool to manage: all access is HTTP through PostgREST.

## Two clients, one rule

| Client | Credential | RLS | Used by |
|---|---|---|---|
| `supabaseRequest` (`supabase.go`) | caller's JWT + project anon key | applied, per user | every request-scoped handler |
| `supabaseServiceRequest` (`notify.go`) | service-role key | **bypassed** | background source notifier only |

The service-role client is the only RLS bypass in the service. `internal/api/v1/supabase_rls_test.go` fails the build if any file other than `notify.go` calls it. The notifier reads `bookmarks` and writes `notifications` for *other* users by design, which no user JWT can do.

## Tables touched

| Table | Operations | Key / conflict target | Read by | Written by |
|---|---|---|---|---|
| `anime_progress` | POST upsert | `user_id,anime_id` | — (no backend reader) | `POST /api/v1/anime/{id}/progress` |
| `watch_history` | GET, POST upsert, DELETE trim | `user_id,anime_id,episode_number` | continue-watching, export, sync fold | import, sync update, import trim |
| `bookmarks` | GET, POST upsert | `user_id,anime_id` | export, sync, notifier (service key, all users) | import, sync |
| `favorites` | GET, POST upsert, DELETE | `user_id,media_id,media_type` | list favorites | add/remove favorite |
| `episode_ratings` | GET, POST upsert | `user_id,anime_id,episode_number` | ratings, export | rate episode, import |
| `user_settings` | GET, POST upsert | `user_id,key` | settings, sync token load | settings, sync token store |
| `notifications` | GET, PATCH, POST | — / `id` | notifications list | notifier (service key), mark read |
| `profiles` | GET, PATCH | `id` (own row) | profile by username, own profile | profile update |

RPCs: `is_admin()` (admin gate, called with anon key + caller JWT so `auth.uid()` applies), `admin_stats` (admin group, caller JWT).

## Ownership

- Supabase owns all user data. This service owns no durable store of its own; everything in-process (key cache, browse cache, episode cache, logo/track caches, dynamic-CDN snapshot) is derived or disposable.
- `anime_progress` is written but never read by the backend, while continue-watching reads `watch_history`. Two tables describe progress. Whether the client writes `watch_history` directly through supabase-js, or a trigger mirrors one table into the other, cannot be determined from this repo. **Open question for the schema owner**: pick one writer per fact. Until that is answered, do not add a third write path and do not "fix" the divergence here.
- No dual-write exists: the service never mirrors data into a second database.

## Gaps to confirm with the Supabase project

1. RLS is enabled on all eight tables, with `auth.uid() = user_id` (`profiles.id` for profiles).
2. Unique constraints exist on the conflict targets above (`PostgREST on_conflict` requires them).
3. `notifications` has (or does not have) a uniqueness rule; the notifier dedupes by querying existing `(user_id, type, anime_id, message)` rows before insert, so a unique index would make that race-safe.
4. No trigger mirrors `anime_progress` ⇄ `watch_history`.
5. Whether `user_settings` values (which include OAuth sync tokens) are restricted to the owning user only — they are read with the caller's JWT, so RLS is the only thing protecting them.
