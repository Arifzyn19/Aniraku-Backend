# Metadata Aggregation

## 1. Goals
Provide consistent title, season, episode, and external identifier data while preserving source provenance and handling conflicts transparently.

## 2. Data model concepts
- Internal title identity.
- Alternate titles (romanized, English, original, localized).
- External IDs namespaced by provider.
- Metadata source and retrieval timestamp.
- Normalized attributes and optional raw-source reference.
- Episode mapping and source confidence.

These are conceptual fields. Reuse existing schema and domain types after Phase 00.

## 3. Aggregation pipeline
1. Accept an internal or external identifier.
2. Resolve source mappings.
3. Fetch only required metadata from configured sources.
4. Normalize names, dates, status, format, genres, images, and identifiers.
5. Match entities using stable IDs first; use fuzzy matching only as a controlled fallback.
6. Resolve conflicts using explicit field-level source precedence.
7. Persist normalized data and provenance.
8. Return consistent domain objects.

## 4. Conflict policy
Do not use one global source ranking for every field. Different sources may be authoritative for titles, artwork, airing dates, or episode numbering. Record provenance and avoid silently overwriting curated values.

## 5. Freshness and caching
Define TTL by field/source volatility. Support conditional requests when upstreams allow. Apply bounded retries and backoff. Do not let stale cache entries overwrite fresher curated data.

## 6. Matching safety
- Prefer exact external IDs.
- Normalize whitespace and Unicode carefully.
- Keep original strings.
- Require confidence thresholds for fuzzy matches.
- Send ambiguous matches for review rather than merging automatically.

## 7. Testing
Use fixtures for missing fields, alternate scripts, duplicate titles, remakes, specials, split cours, and conflicting episode numbering.
