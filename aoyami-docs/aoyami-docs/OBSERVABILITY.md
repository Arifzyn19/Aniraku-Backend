# Observability

## 1. Goals
Make API health, playback resolution, provider behavior, and background processing diagnosable without exposing secrets or personal data.

## 2. Logs
- Structured logs with timestamp, level, service, environment, request ID, route template, and duration.
- Use stable error codes and provider IDs.
- Redact tokens, cookies, authorization headers, signed URLs, DSNs, and personal data.
- Avoid logging full upstream responses.
- Keep log levels configurable and production-safe.

## 3. Metrics
Recommended metrics:
- HTTP request count, duration, and status by route template.
- Resolver duration and outcome class.
- Provider request count, latency, timeout, and error class.
- Candidate count and no-source rate.
- Database pool usage and query latency.
- Queue depth, job duration, retries, and failures.
- Cache hit/miss and memory usage where applicable.

Use bounded labels; never use user IDs, raw URLs, or arbitrary titles as metric labels.

## 4. Tracing
Propagate trace context across internal calls and outbound requests where safe. Avoid recording sensitive headers or query strings.

## 5. Health endpoints
Separate liveness (process is running) from readiness (critical dependencies are usable). Do not make liveness depend on flaky third-party providers.

## 6. Alerts and SLOs
Set thresholds after baseline measurement. Alert on sustained availability degradation, resolver success drop, provider-wide failures, queue backlog, database saturation, and certificate/deployment issues.

## 7. Dashboards and incident response
Provide runbooks for common failure modes. Every alert should have an owner, severity, diagnostic steps, and mitigation/rollback guidance.
