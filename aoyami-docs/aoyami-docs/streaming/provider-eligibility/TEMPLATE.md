# Provider eligibility record: `<id>`

> Copy to `<id>.md` and fill every field. A record with a missing field, or any
> "no" under Permission, means the provider is **ineligible**: no adapter, no
> probe wiring into CI, no roadmap phase. Reaching a host is not permission.
> Keep the historical record when a provider dies or changes domain; add a new
> row instead of rewriting evidence.

## Identity

- Provider id: `<id>` (matches `providerPolicy` ID once registered)
- Display name:
- Canonical hosts (all of them, with the date each was confirmed):
- Successor / predecessor domains seen:

## Permission (the only section that can unblock)

- Automated access permitted by the operator or published terms?
  `yes / no / unclear` — quote, URL, and archive date:
- Content licensing position for the jurisdictions the service is offered in:
  (a site being public is not a licence)
- Takedown contact:
- Reviewed by / date:

## Technical

- Machine-readable surface (REST path, JSON shape, or HTML page shape):
- robots.txt / ToS snapshot (date, summary):
- Requires DRM, paywall, CAPTCHA, login, or anti-bot bypass? Must be `no`:
- Fixed host list for the allowlist:

## Probe

```bash
go run ./cmd/provider-probe -provider <id> -query "<title>"
```

- Last result (date, status, verdict):
- Evidence file or log path:

## Verdict

- `eligible` / `ineligible` (reason), date:
- What would change the verdict:
