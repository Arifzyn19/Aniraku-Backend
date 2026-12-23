# Storage

## 1. Storage categories
Separate relational application data, cache/ephemeral data, and binary media assets. The actual vendors and current usage must be inventoried during Phase 00.

## 2. Object storage
If S3-compatible storage or Cloudflare R2 is used:
- Use private buckets by default.
- Keep credentials server-side.
- Scope credentials to required buckets and operations.
- Use deterministic object keys that do not expose personal data.
- Set content type, cache-control, and size limits.
- Validate upload type from content, not filename alone.
- Use signed URLs with short expiry when private access is required.
- Define lifecycle and orphan cleanup policies.

## 3. Media assets
Distinguish externally sourced artwork from user uploads and generated assets. Store source attribution and rights/usage notes where relevant. Use image transformations/CDN only through controlled paths.

## 4. Cache
Use cache only for reconstructible data. Define key format, TTL, invalidation, and maximum memory. Never treat cache as the sole source of truth for user data or provider configuration.

## 5. Backup and recovery
Document database backup, object-storage recovery, configuration/secret recovery, and restore drills. Verify backups by restoring them periodically.

## 6. Security
No public bucket by accident. Prevent path traversal, content-type spoofing, oversized uploads, and unauthorized object access. Do not log signed URLs or credentials.

## 7. Cost and lifecycle
Track storage growth, egress, request counts, and retention. Delete orphaned objects safely with a dry-run and approval process.
