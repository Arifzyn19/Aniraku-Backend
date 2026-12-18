# Route inventory — source of truth

Built from `internal/api/router.go` at `14adc9a`. Handler packages: `internal/api/v1`, auth/admin middleware in `internal/auth`.

## Middleware order

Global, in registration order (`router.go:38-47`):

1. `middleware.RealIP` — rightmost untrusted `X-Forwarded-For` only when the socket peer is in `ANIRAKU_TRUSTED_PROXY_CIDRS`; otherwise XFF ignored.
2. `chimw.CleanPath`
3. `middleware.RequestID`
4. `middleware.Recover`
5. `middleware.Logging`
6. `middleware.SecurityHeaders`
7. `middleware.CORS` — fixed allowlist plus `ANIRAKU_CORS_ORIGINS`; no wildcard reflection.
8. `middleware.InternalToken` — off unless `ANIRAKU_INTERNAL_ENFORCE=1` and a token is set.

Per group:

- Public: `RateLimiter` (default 30/s, burst 60; `ANIRAKU_RATE_LIMIT`/`ANIRAKU_RATE_BURST`) → `Compress(5)` on JSON groups. Proxy/stream are in this same group, so they **are** rate limited.
- Authenticated: rate limiter → compress → `auth.Middleware` (Supabase JWKS).
- Admin: rate limiter → compress → auth → `auth.RequireAdmin` (server-side `is_admin()` RPC).

Unknown paths return JSON `{"error":"not found"}` with 404; there is no embedded UI.

## Public routes (16)

| Method | Path | Handler |
|---|---|---|
| GET | `/health` | `RootHealth` |
| GET | `/api/v1/health` | `Health` |
| GET | `/api/v1/version` | `Version` |
| GET | `/api/v1/anime/{id}` | `GetAnime` (5 min cache header) |
| GET | `/api/v1/anime/{id}/episodes` | `GetEpisodes` |
| GET | `/api/v1/anime/{id}/track` | `GetAnimeTrack` |
| GET | `/api/v1/anime/{id}/logo` | `GetAnimeLogo` |
| GET | `/api/v1/anime/{id}/similar` | `GetSimilar` |
| GET | `/api/v1/anime/{id}/relations` | `GetRelations` |
| POST | `/api/v1/stream` | `Stream` |
| GET | `/api/v1/servers` | `GetServers` |
| GET, HEAD | `/api/v1/proxy` | `Proxy` |
| GET | `/api/v1/download` | `Download` |
| GET | `/ani/v1/epsrc` | `LegacyEpsrc` (compatibility route) |
| POST | `/api/v1/anilist` | `AniListProxy` |

## Authenticated routes (25)

| Method | Path | Handler |
|---|---|---|
| POST | `/api/v1/anime/{id}/progress` | `SaveAnimeProgress` |
| POST | `/api/v1/anime/{animeId}/episode/{episode}/rating` | `SaveEpisodeRating` |
| GET | `/api/v1/anime/{animeId}/ratings` | `GetEpisodeRatings` |
| GET | `/api/v1/continue-watching` | `GetContinueWatching` |
| POST | `/api/v1/import/mal` | `ImportMAL` |
| POST | `/api/v1/import/anilist` | `ImportAniList` |
| GET | `/api/v1/import/{jobId}` | `ImportStatus` |
| POST | `/api/v1/export/mal` | `ExportMAL` |
| POST | `/api/v1/export/anilist` | `ExportAniList` |
| GET | `/api/v1/profile/{username}` | `GetProfile` |
| PUT | `/api/v1/profile` | `UpdateProfile` |
| POST, GET | `/api/v1/favorites` | `AddFavorite`, `ListFavorites` |
| DELETE | `/api/v1/favorites/{mediaId}` | `RemoveFavorite` |
| POST | `/api/v1/logs` | `ClientLog` |
| GET, PUT | `/api/v1/settings/{key}` | `GetSetting`, `UpdateSetting` |
| GET | `/api/v1/notifications` | `GetNotifications` |
| PUT | `/api/v1/notifications/{id}/read` | `MarkNotificationRead` |
| PUT | `/api/v1/notifications/read-all` | `MarkAllNotificationsRead` |
| GET | `/api/v1/sync` | `SyncStatus` |
| GET | `/api/v1/sync/{provider}/authorize` | `SyncAuthorize` |
| POST | `/api/v1/sync/callback` | `SyncCallbackGeneric` |
| POST | `/api/v1/sync/{provider}/callback` | `SyncCallback` |
| DELETE | `/api/v1/sync/{provider}` | `SyncDisconnect` |
| POST | `/api/v1/sync/update` | `SyncUpdate` |
| PUT | `/api/v1/sync/score` | `SyncScore` |

## Admin routes (2 + optional)

| Method | Path | Handler |
|---|---|---|
| GET | `/api/v1/admin/stats` | `AdminStats` |
| GET | `/api/v1/metrics` | `Metrics` |
| GET | `/debug/pprof/*` | stdlib pprof, mounted only when `ANIRAKU_ENABLE_PPROF=true` and still behind auth + admin |

## Contract coverage

- 42 unique registered paths (45 path+method entries; proxy has GET+HEAD, favorites/settings have two methods).
- `docs/openapi.yaml` documents 39. Missing: `/health`, `/api/v1/anime/{id}/track`, `/api/v1/anime/{id}/logo`.
- README advertises `search`, `trending`, `seasonal`, `browse`, `genres`, `schedule`; none are registered in the router. Catalog reads go through `/api/v1/anilist` and the anime-by-id routes.
- Every authenticated handler must derive ownership from `auth.GetUserID(ctx)`; no route accepts a user ID from the body as authority.
