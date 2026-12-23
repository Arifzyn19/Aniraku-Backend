# Provider eligibility record: `donghive`

> Worked example, filled 2026-12-19. Verdict: **ineligible**. Kept as the
> reference for what a complete record looks like; do not upgrade it without
> the written permission it lacks.

## Identity

- Provider id: `donghive`
- Display name: Donghive
- Canonical hosts (all of them, with the date each was confirmed):
  `donghive.vip` (2026-12-19; Cloudflare 104.21.16.16)
- Successor / predecessor domains seen: `donghub.id` was NXDOMAIN on
  2026-12-19; Donghive's own page title claims to aggregate Anichin, Auratail,
  Donghub, Donghive, Anixverse, Animexin and Kazefuri content, so it is not
  clear which brand owns what.

## Permission (the only section that can unblock)

- Automated access permitted by the operator or published terms?
  `unclear` — `robots.txt` says `User-agent: * / Allow: /` with
  `Content-Signal: search=yes,ai-train=no,use=reference`. That covers indexing
  and reference use, not redistributing playback. No written statement exists.
- Content licensing position for the jurisdictions the service is offered in:
  unknown; the site serves copies of third-party anime/donghua.
- Takedown contact: not published in a form we could verify.
- Reviewed by / date: audit, 2026-12-19.

## Technical

- Machine-readable surface (REST path, JSON shape, or HTML page shape):
  WordPress REST is open: `/wp-json/wp/v2/search?search=<q>` returns
  `[{id,title,url,type:"post",subtype:"anime"}]`, `/wp-json/wp/v2/posts`
  returns episode posts, `/wp-json/wp/v2/types` describes the post types.
- robots.txt / ToS snapshot (date, summary): 2026-12-19; `Allow: /` for all
  agents, AI-training and generative-AI agents disallowed, `use=reference`.
- Requires DRM, paywall, CAPTCHA, login, or anti-bot bypass? `no` observed for
  the REST endpoints (Cloudflare served them without a challenge from this
  egress).
- Fixed host list for the allowlist: `donghive.vip` plus whatever embed hosts
  the episode pages use (not mapped; would be required before any adapter).

## Probe

```bash
go run ./cmd/provider-probe -provider donghive -query "immortality"
```

- Last result (date, status, verdict): 2026-12-19, HTTP 200, 1.6–2.4 s,
  `parseable json (1 items)`.
- Evidence file or log path: this record; raw payload not stored.

## Verdict

- `ineligible` (no permission, unclear content ownership), 2026-12-19.
- What would change the verdict: a written statement from the operator that
  automated access for playback is allowed, a licensing position for the
  jurisdictions served, and a takedown contact.
