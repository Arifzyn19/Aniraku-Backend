# Aniraku Backend: Configuration

Everything the process reads once at startup. There is no hot reload: change a value and restart. Startup validation (`internal/config/validate.go`) fails the process before it opens a port if the configuration cannot work, and reports every problem in one pass.

## Precedence

Highest wins:

| # | Source | Notes |
|---|---|---|
| 1 | Process environment | `ANIRAKU_*`, `PORT`, `TMDB_READ_ACCESS_TOKEN`, `PROXY_LINK_KEY`, `FLIXCLOUD_LIVE` |
| 2 | `.env` in the working directory | Hand-rolled loader (`config.loadEnv`). Never overrides a variable already present in the process environment. |
| 3 | `--config` file (`config.yaml`) | Read by viper after defaults are registered. |
| 4 | Built-in defaults | `config.Load`; see the tables below. |

The CLI has exactly one flag: `--config <path>`. There is no `--port` style override; use environment variables.

`PORT` (cloud platforms) sets the port and, unless `ANIRAKU_SERVER_HOST` is set, binds `0.0.0.0`. `ANIRAKU_SERVER_PORT` overrides the port and leaves the host alone.

Environment overrides are applied per key, explicitly. Viper's `AutomaticEnv` is deliberately not used: without an env key replacer it cannot resolve dotted keys and `Unmarshal` bypasses it, so it would only imply a precedence rule this loader does not honor.

## Validation rules

`config.Load` runs `Config.Validate` and returns an error that names the key, never the value (secrets end up in logs and crash reports).

- `server.host` non-empty; `server.port` in `0..65535` (`0` = ephemeral, used by tests).
- `logging.level` ∈ trace, debug, info, warn, error, fatal; `logging.format` ∈ json, console.
- `supabase.url` and `supabase.anon_key` are both set or both empty (public-only mode). Set together, the URL must be absolute `http(s)`.
- `supabase.jwks_url`, `supabase.graphql_url`, all `tmdb.*` bases, all `scraping.*` bases and `update.url`: absolute `http(s)` when set; empty is allowed (defaults fill them).
- OAuth sync is all-or-nothing **per provider**: client id and secret must be set together; a wired provider also requires `sync.oauth_redirect_url` and `sync.oauth_state_secret` of at least 16 characters.

Example failure:

```
invalid configuration:
supabase.anon_key: required when supabase.url is set
sync.mal: client id and secret must be set together
```

## Mutability

Immutable after startup: everything in `config.yaml`, `.env` and the environment. The table exists to make the truth explicit — no component claims to reload. Restart to apply.

Read once at first use rather than through `config.Config`, but still fixed for the process lifetime:

- `ANIRAKU_INTERNAL_ENFORCE`, `ANIRAKU_INTERNAL_TOKEN`, `ANIRAKU_TRUSTED_UA_PREFIXES`, `ANIRAKU_TRUSTED_ORIGINS` (edge token gate)
- `ANIRAKU_TRUSTED_PROXY_CIDRS`, `ANIRAKU_ALLOW_PRIVATE_EGRESS`, `ANIRAKU_PRIVATE_BRIDGE_HOSTS` (network safety)
- `ANIRAKU_CORS_ORIGINS`, `ANIRAKU_PROXY_CDN_ALLOWLIST`, `ANIRAKU_DYNAMIC_CDN_FILE`
- `ANIRAKU_SEGMENT_PROXY`, `ANIRAKU_SEGMENT_RELAY_URL`, `ANIRAKU_SEGMENT_RELAY_KEY`, `PROXY_LINK_KEY`
- `ANIRAKU_MIRURO_BASE`, `ANIRAKU_REANIME_BASE`, `ANIRAKU_SUPAPLAY_BASE`, `ANIRAKU_MEGAPLAY_WORKER`
- `ANIRAKU_RATE_LIMIT`, `ANIRAKU_RATE_BURST`, `ANIRAKU_PROXY_MAX_STREAMS`
- `ANIRAKU_ENABLE_PPROF`

Runtime-mutable state (not configuration): the dynamic-CDN allowlist snapshot on disk (`data/dynamic_cdn.json` by default) and all in-memory caches. They are learned during operation and are not operator inputs.

## Reference

### Server and logging

| Key | Env | Default |
|---|---|---|
| `server.host` | `ANIRAKU_SERVER_HOST` | `127.0.0.1` (`0.0.0.0` when `PORT` is set) |
| `server.port` | `ANIRAKU_SERVER_PORT`, `PORT` | `43211` |
| `server.debug` | `ANIRAKU_SERVER_DEBUG` (`true`/`1`) | `false` — forces console logs at debug level |
| `server.enable_pprof` | `ANIRAKU_ENABLE_PPROF` (`true`/`1`) | `false` — mounts `/debug/pprof` behind auth + admin |
| `server.ui_dist` | — | `embedded` (unused; no embedded UI) |
| `logging.level` | — | `info` |
| `logging.format` | — | `json` (`console` for humans) |

### Supabase and auth

| Key | Env | Default |
|---|---|---|
| `supabase.url` | `ANIRAKU_SUPABASE_URL` | empty (public-only mode) |
| `supabase.anon_key` | `ANIRAKU_SUPABASE_ANON_KEY` | empty |
| `supabase.service_key` | `ANIRAKU_SUPABASE_SERVICE_KEY` | empty — enables the source notifier only |
| `supabase.jwt_aud` | — | `authenticated` |
| `supabase.jwks_url` | `ANIRAKU_SUPABASE_JWKS_URL` | derived: `{url}/auth/v1/.well-known/jwks.json` |
| `supabase.graphql_url` | `ANIRAKU_GRAPHQL_URL` | `https://graphql.aniraku.tech` |

There is no service-role request path for user data: account handlers call Supabase with the caller's JWT plus the anon key, so RLS and `auth.uid()` still apply.

### Metadata and scraping bases

| Key | Env | Default |
|---|---|---|
| `tmdb.read_access_token` | `TMDB_READ_ACCESS_TOKEN`, `ANIRAKU_TMDB_READ_ACCESS_TOKEN` | empty — TMDB-backed features degrade |
| `tmdb.api_base` | `ANIRAKU_TMDB_API_BASE` | `https://api.themoviedb.org/3` |
| `tmdb.image_base` | `ANIRAKU_TMDB_IMAGE_BASE` | `https://image.tmdb.org/t/p/w780` |
| `tmdb.anibridge_api` | `ANIRAKU_ANIBRIDGE_API` | `https://mappings.anibridge.eliasbenb.dev/api/v3/mappings` |
| `scraping.animex_base` | `ANIRAKU_ANIMEX_BASE` | `https://animex.one` |
| `scraping.animex_plyr_api` | `ANIRAKU_ANIMEX_PLYR_API` | `https://pp.animex.one` |
| `scraping.flixcloud_base` | `ANIRAKU_FLIXCLOUD_BASE` | `https://flixcloud.cc` |
| `scraping.anizip_base` | `ANIRAKU_ANIZIP_BASE` | `https://api.ani.zip` |

### Sync (OAuth)

| Key | Env | Default |
|---|---|---|
| `sync.mal_client_id` / `mal_client_secret` | `ANIRAKU_MAL_CLIENT_ID` / `_SECRET` | empty |
| `sync.anilist_client_id` / `anilist_client_secret` | `ANIRAKU_ANILIST_CLIENT_ID` / `_SECRET` | empty |
| `sync.oauth_redirect_url` | `ANIRAKU_OAUTH_REDIRECT_URL` | empty — required when a provider is wired |
| `sync.oauth_state_secret` | `ANIRAKU_OAUTH_STATE_SECRET` | empty — ≥16 chars when a provider is wired |

### Rate limits, proxy and edge hardening

| Env | Default | Effect |
|---|---|---|
| `ANIRAKU_RATE_LIMIT` | `30` | Requests/s per derived client IP, every route |
| `ANIRAKU_RATE_BURST` | `60` | Burst bucket size |
| `ANIRAKU_PROXY_MAX_STREAMS` | `512` | Concurrent upstream proxy fills; `0` disables the limiter |
| `ANIRAKU_PROXY_CDN_ALLOWLIST` | empty | Extra CDN suffixes/hosts for the media proxy |
| `ANIRAKU_DYNAMIC_CDN_FILE` | `data/dynamic_cdn.json` | Persisted learned-host snapshot |
| `ANIRAKU_INTERNAL_ENFORCE` + `ANIRAKU_INTERNAL_TOKEN` | off | Edge token gate for the internal deployment |
| `ANIRAKU_TRUSTED_PROXY_CIDRS` | empty | Peers whose `X-Forwarded-For` may be honored |
| `ANIRAKU_CORS_ORIGINS` | empty | Additional allowed origins (comma-separated) |
| `ANIRAKU_ALLOW_PRIVATE_EGRESS` | unset | Test-only escape hatch for loopback fixtures; never set in production |
| `ANIRAKU_PRIVATE_BRIDGE_HOSTS` | empty | Named `ip:port` bridges exempt from the private-IP refusal |
| `PROXY_LINK_KEY` | empty | 32-byte hex; enables opaque `/proxy?k=` tokens |

## Changing a default

Defaults preserve current behavior; a new default is a behavior change. When you change one, change it in `config.Load`, update the table above and `.env.example`, and note the migration in the phase report.


## Subtitle providers

Optional. Each empty key disables that adapter; with both empty the subtitle
routes answer 503.

| Variable | Purpose |
|:--|:--|
| `ANIRAKU_OPENSUBTITLES_API_KEY` | OpenSubtitles.com REST key. Required for the adapter. |
| `ANIRAKU_OPENSUBTITLES_USER_AGENT` | Must name the application; defaults to `Aoyami/<version>`. |
| `ANIRAKU_OPENSUBTITLES_USERNAME` / `ANIRAKU_OPENSUBTITLES_PASSWORD` | Account used for downloads (quota is per account). Search works anonymously. |
| `ANIRAKU_SUBDL_API_KEY` | SubDL key. Free tier is 2,000 requests/day. |
| `ANIRAKU_SUBTITLE_DOWNLOAD_LIMIT` | Per-account subtitle downloads per hour. Default 30, because the provider quota is per provider account, not per user. |

Credentials are never logged and never returned by an endpoint. Provider
errors carry a reason code only.

### Live probe

Before enabling the routes in production, check that the providers actually have
Indonesian subtitles for the catalogue you serve:

```bash
ANIRAKU_OPENSUBTITLES_API_KEY=... ANIRAKU_SUBDL_API_KEY=... \
  go run ./cmd/subtitle-probe -tmdb 95479 -season 1 -episode 1
```

Exit codes: `0` candidates found, `2` no key or bad flags, `3` searched but
nothing found. Keys are read from the environment and never printed.
