# Deployment and Operations

## 1. Discovery first
Phase 00 must identify the actual hosting platform, process manager, container setup, reverse proxy, domains, environment variables, secrets source, database, and deployment workflow. This document does not assume a specific VPS or cloud provider.

## 2. Runtime configuration
- Validate required configuration at startup.
- Fail fast on malformed URLs, invalid CIDRs, missing secrets, and unsafe values.
- Separate development, staging, and production configuration.
- Never commit production `.env` files.
- Document defaults and whether each setting is secret.

## 3. Build and release
- Reproducible Go build with pinned toolchain/dependencies.
- Run formatting, unit tests, integration tests, static analysis, and OpenAPI validation in CI.
- Build artifacts or container images with traceable version/commit metadata.
- Deploy immutable artifacts where practical.
- Run migrations as a controlled release step.

## 4. Runtime safety
- Run as a non-root user where feasible.
- Use a read-only filesystem where practical.
- Apply CPU, memory, file descriptor, and process limits.
- Configure graceful shutdown and request draining.
- Keep health/readiness probes accurate.

## 5. Rollback
Document application rollback and database compatibility. Prefer backward-compatible migrations. Do not roll back schema blindly if data transformations have occurred.

## 6. Secrets and network
Use least-privilege credentials, private network paths, TLS, firewall rules, and secret rotation. Never expose admin/debug endpoints publicly without authentication.

## 7. Release checklist
- Backup verified.
- Tests and security checks pass.
- Migration plan reviewed.
- Configuration validated.
- Monitoring and alerts ready.
- Rollback owner and procedure identified.
- Production deployment explicitly approved.
