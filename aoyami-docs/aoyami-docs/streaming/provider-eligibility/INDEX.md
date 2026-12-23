# Provider eligibility index

> Snapshot 2026-12-19. Every candidate is **ineligible** today: none has a
> permission record. Technical reachability comes from
> `../PROVIDER_FEASIBILITY_AUDIT.md` (§2, §2b, §2c); the full record format is
> `TEMPLATE.md` and the worked example is `donghive-vip.md`.
>
> `eligible` requires the whole Permission section filled with a "yes", not a
> working API. A provider that answers HTTP but has no permission is recorded
> exactly like one that is offline.

| Candidate | Canonical host | Technical surface | Permission | Verdict | Date |
|---|---|---|---|---|---|
| Donghive | `donghive.vip` | WordPress REST (`/wp-json/wp/v2/search`, `posts`, `types`) | none | ineligible | 2026-12-19 |
| Animexin | `animexin.dev` | WordPress REST, `anime` post type | none | ineligible | 2026-12-19 |
| Anichin | `anichin.moe` | HTML behind Cloudflare; REST 403 | none | ineligible | 2026-12-19 |
| OtakuDesu | `otakudesu.show` | HTML; WordPress REST locked (401) | none | ineligible | 2026-12-19 |
| Oploverz | `oploverz.xin` | SPA; sitemap only | none | ineligible | 2026-12-19 |
| HiAnime | `hianime.ms` | no machine-readable content path found | none | ineligible | 2026-12-19 |
| Gomunime | `gomunime.top` | HTML; `Content-Signal` reserves AI use | none | ineligible | 2026-12-19 |
| Donghub | none (NXDOMAIN; content appears under Donghive) | — | none | ineligible | 2026-12-19 |
| Bilibili | `bilibili.com` | official Open Platform, signed requests, DRM playback | none (needs agreement) | ineligible | 2026-12-19 |
| iQIYI | `iqiyi.com` | partner API only, Widevine DRM | none (needs licence) | ineligible | 2026-12-19 |

## Rules

1. No adapter is written for an ineligible provider.
2. The probe (`go run ./cmd/provider-probe -provider <id>`) is an operator
   tool; a parseable answer does not change a verdict.
3. When a verdict changes, add a dated row here and a new record file; do not
   edit old evidence.
