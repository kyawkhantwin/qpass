# QPASS endpoint audit

The inventory covers the modular Go API registrations in this checkout. Each row is a source review. A potential cost is a hypothesis unless the measurements section reports a sample. The earlier prototype and client-side Next.js proxy routes are outside this inventory. No production probe or penetration test was performed.

| Endpoint | Current performance evidence | Priority | Cost or hazard | Handling or proposed next step | Expected benefit | Change risk |
| --- | --- | --- | --- | --- | --- | --- |
| [`GET /api/v1/admin/branches`](../qpass/internal/modules/branch/http.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort | Predictable response size | Medium |
| [`POST /api/v1/admin/branches`](../qpass/internal/modules/branch/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`GET /api/v1/admin/branches/{id}`](../qpass/internal/modules/branch/http.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`PATCH /api/v1/admin/branches/{id}`](../qpass/internal/modules/branch/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`PATCH /api/v1/admin/branches/{id}/status`](../qpass/internal/modules/branch/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`GET /api/v1/admin/counters`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort, retain batched service hydration | Predictable response size | Medium |
| [`POST /api/v1/admin/counters`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`GET /api/v1/admin/counters/{id}`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`PATCH /api/v1/admin/counters/{id}`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`PUT /api/v1/admin/counters/{id}/operator`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`PUT /api/v1/admin/counters/{id}/services`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`GET /api/v1/admin/dashboard`](../qpass/internal/modules/report/http.go) | Not timed separately | P1 | Event window scans and aggregates | Keep range and rate limits, profile on real history before caching | Avoid cross-branch report reuse | Medium |
| [`POST /api/v1/admin/displays/pairing`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`GET /api/v1/admin/reports/summary`](../qpass/internal/modules/report/http.go) | Not timed separately | P1 | Event window scans and aggregates | Keep range and rate limits, profile on real history before caching | Avoid cross-branch report reuse | Medium |
| [`GET /api/v1/admin/services`](../qpass/internal/modules/service/http.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort | Predictable response size | Medium |
| [`POST /api/v1/admin/services`](../qpass/internal/modules/service/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`GET /api/v1/admin/services/{id}`](../qpass/internal/modules/service/http.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`PATCH /api/v1/admin/services/{id}`](../qpass/internal/modules/service/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`POST /api/v1/admin/services/{id}/reset-sequence`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent issue during reset | Keep conditional service update and batch uniqueness | Atomic reset | High |
| [`GET /api/v1/admin/tickets`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort | Predictable response size | Medium |
| [`POST /api/v1/admin/tickets/{id}/cancel`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`GET /api/v1/admin/tickets/{id}/events`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort | Predictable response size | Medium |
| [`GET /api/v1/admin/users`](../qpass/internal/modules/user/http.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort | Predictable response size | Medium |
| [`POST /api/v1/admin/users`](../qpass/internal/modules/user/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`GET /api/v1/admin/users/{id}`](../qpass/internal/modules/user/http.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`PATCH /api/v1/admin/users/{id}`](../qpass/internal/modules/user/http.go) | Not timed separately | P2 | Concurrent administration writes | Retain scoped validation and uniqueness checks | Preserve resource isolation | Medium |
| [`POST /api/v1/auth/change-password`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Argon2 CPU and memory | Retain bounded hashing and request limits | Bound CPU bursts | High |
| [`POST /api/v1/auth/device/login`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Argon2 CPU and memory | Retain bounded hashing and request limits | Bound CPU bursts | High |
| [`POST /api/v1/auth/device/refresh`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`POST /api/v1/auth/display/pair`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`POST /api/v1/auth/login`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Argon2 CPU and memory | Retain bounded hashing and request limits | Bound CPU bursts | High |
| [`POST /api/v1/auth/logout-all`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`GET /api/v1/auth/me`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`POST /api/v1/auth/refresh`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`POST /api/v1/auth/revoke-refresh`](../qpass/internal/modules/auth/http.go) | Not timed separately | P0 | Credential revocation and replay | Retain principal verification, expiry and rotation where applicable | Avoid stale authorization | High |
| [`POST /api/v1/counter/call-next`](../qpass/internal/modules/queue/http/handler.go) | Service load test | P0 | Counter contention and ambiguous retry | SKIP LOCKED, counter lock and scoped response receipt | One claim per successful command key | High |
| [`POST /api/v1/counter/close`](../qpass/internal/modules/counter/http.go) | Not timed separately | P0 | Competing counter transitions | Keep counter row lock and reject invalid states | Independent counters progress | High |
| [`GET /api/v1/counter/current-ticket`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`GET /api/v1/counter/me`](../qpass/internal/modules/counter/http.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`POST /api/v1/counter/open`](../qpass/internal/modules/counter/http.go) | Not timed separately | P0 | Competing counter transitions | Keep counter row lock and reject invalid states | Independent counters progress | High |
| [`POST /api/v1/counter/pause`](../qpass/internal/modules/counter/http.go) | Not timed separately | P0 | Competing counter transitions | Keep counter row lock and reject invalid states | Independent counters progress | High |
| [`GET /api/v1/counter/queue`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P1 | Status and text filters with exact count | Keep SQL branch, assignment and day filters, profile skipped search separately | Bound page results | Medium |
| [`POST /api/v1/counter/resume`](../qpass/internal/modules/counter/http.go) | Not timed separately | P0 | Competing counter transitions | Keep counter row lock and reject invalid states | Independent counters progress | High |
| [`POST /api/v1/counter/tickets/{id}/complete`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`POST /api/v1/counter/tickets/{id}/recall`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`POST /api/v1/counter/tickets/{id}/requeue`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`POST /api/v1/counter/tickets/{id}/skip`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`POST /api/v1/counter/tickets/{id}/start`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`POST /api/v1/counter/tickets/{id}/transfer`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P0 | Concurrent state changes and request retries | Lock ticket, validate transition, commit response receipt and delivery record | No duplicate committed change per key | High |
| [`GET /api/v1/display/state`](../qpass/internal/modules/queue/http/handler.go) | HTTP benchmark | P1 | Five sequential reads and recent-call sort | Batch inside repeatable read and index recent calls | Measured below | Medium |
| [`GET /api/v1/kiosk/services`](../qpass/internal/modules/service/http.go) | Not timed separately | P2 | Exact count and deep OFFSET cost | Keep bounded page contract and deterministic sort | Predictable response size | Medium |
| [`POST /api/v1/kiosk/tickets`](../qpass/internal/modules/queue/http/handler.go) | Concurrent HTTP batch | P0 | Per-service sequence contention, redundant branch lookup | Reuse locked timezone, preserve double idempotency check | One fewer SELECT on new issue | High |
| [`GET /api/v1/kiosk/tickets/{id}`](../qpass/internal/modules/queue/http/handler.go) | Not timed separately | P2 | Stale current data if cached | Keep identity and branch checks on direct reads | Avoid invalid cached state | Low |
| [`POST /api/v1/realtime/ticket`](../qpass/internal/platform/realtime/handler.go) | Not timed separately | P0 | Single-process credentials | Hashed shared store with atomic consumption | Cross-replica handshake | Medium |
| [`GET /api/v1/ws`](../qpass/internal/platform/realtime/handler.go) | Not timed separately | P0 | Slow clients and per-instance registry | Bound buffers, reconnect and snapshot | Isolate slow consumers | High |
| [`GET /health/live`](../qpass/internal/app/health.go) | Not timed separately | P2 | Probe traffic | Keep checks separate and bounded | Avoid restarting healthy APIs | Low |
| [`GET /health/messaging`](../qpass/internal/app/app.go) | Not timed separately | P2 | Probe traffic | Keep checks separate and bounded | Avoid restarting healthy APIs | Low |
| [`GET /health/ready`](../qpass/internal/app/health.go) | Not timed separately | P2 | Probe traffic | Keep checks separate and bounded | Avoid restarting healthy APIs | Low |
| [`GET /metrics`](../qpass/internal/app/app.go) | Not timed separately | P2 | Backlog cardinality | Guard scrape and aggregate by mux pattern | Bounded label cardinality | Low |

## Request path and data access

The modular API uses a concurrent HTTP server, a per-request identifier, no-store and security headers, a bounded request body, centralized validation and permission checks. Successful health and metrics polls skip access logs. The metrics registry uses ServeMux route patterns including method, never concrete IDs. Unknown routes share one series. Request logs include status, outcome, error code, size, principal and branch where available. Keep proxy access logs from including the WebSocket query string. The service has no public profiling route. Preserve private logs under the existing bounded Compose logging options.

| Control | Finding and action |
| --- | --- |
| Authentication | Device and staff sessions remain verified on request. Configured TV devices require a branch-active lookup. Paired TV access checks pairing state, branch, revision and activity. Bearer values stay out of metrics. No permission cache was added. |
| Validation | JSON limits and validated route UUIDs remain. Actor limits protect authentication and commands. SQL filters use bound values and fixed ordering. Keep default pagination of 20, maximum 100, and maximum page 1,000,000 for compatible paginated routes. Deep pages still incur OFFSET work. |
| Joins | Ticket lists use joins. The counter repository hydrates assignments in batches. Snapshot reads use five SQL statements in one batch independent of ticket count. Exact totals remain part of paginated contracts. |
| Reports | Report summaries use window functions and aggregates. Preserve the 90-day bound and per-actor throttle. Measure 90-day reporting alongside active peak traffic before changing indexes or adding asynchronous export. |
| Payloads | The TV receives existing ticket DTOs for active and recent calls. The active set is bounded by one active ticket per counter. Truncating this list or paginating without assembling all pages could hide tickets. Preserve the full contract. The audit recommends a separately versioned smaller DTO only after client review. No new compression is enabled on credential-bearing responses. |
| Cache | Keep mutable reads authoritative. Branch and permission changes have no shared invalidation mechanism across replicas. A stale response could omit a called ticket. The TV coalesces overlapping refresh requests per branch and applies revision checks. No shared response cache, TTL or Redis dependency was introduced. Cache-hit statistics therefore do not apply. |
| HTTP limits | Header timeout 5s, read 15s, write 30s, idle 60s, shutdown 15s, 32 KiB headers and 1 MiB default request body. The auth request deadline is 5s by default. Nginx uses a 1 MiB request limit, 5s connect, 30s API read and 3600s upgraded socket timeouts. WebSocket ping/write limits are separate. |
| Pool | pgx defaults to 20 maximum per API, 2 minimum, 30-minute lifetime, 5-minute idle and 5s connect. Workers share this budget and release claims before broker calls. For R replicas, keep R times the configured maximum plus migration, reporting and operator reserves below the actual PostgreSQL usable connection ceiling. Review qpass_pool_in_use, capacity, acquisition duration, waits and cancellations before changing it. The disposable integration pool caps at 30. |
| Errors | Existing validation, 401/403, 404, conflict, 429, sanitized 500 and 503 deadline contracts remain. Queue retries require confirmed abort. Connection starvation can surface as request deadlines. Never retry an uncertain write without its original key. Messaging errors remain separate from successful transaction results. |
| Security scope | These findings cover code and integration behavior. No adversarial tests were run against deployed hosts. Keep TLS, least privilege and redaction in the deployment review. |

## Concurrent operators

Each simulated operator has an assigned counter. Five branches have separate source and transfer services. A simultaneous wave issues tickets, calls, then mixes recall/start/complete, skip, transfer and start/complete. Each station also pauses, resumes, closes and opens. These are service-level tests on disposable PostgreSQL, with outbox writes in shadow mode and no live network publisher. They exercise shared-pool pressure. Avoid interpreting a single wave as a capacity guarantee.

| Operators | Previous Call Next p50 / p95 | Updated Call Next p50 / p95 | Updated wave | Pool acquisition waits |
| --- | --- | --- | --- | --- |
| 10 | 230 / 303 ms | 215 / 226 ms | 1.17 s | 10 |
| 50 | 706 / 1128 ms | 571 / 820 ms | 4.72 s | 406 |
| 100 | 701 / 1057 ms | 2133 / 2861 ms | 12.69 s | 864 |

Both builds ran on the same workstation at different times. The previous source (816c379) used a temporary copy of the mixed test without new receipt or outbox assertions. Host pressure and cold connections vary. The 100-operator result is a regression risk. The test showed pool saturation, additional command persistence work and a serialized revision update per branch. It does not isolate how much latency each cause adds. Profile with production-like network distance, data and pool budgets before rollout. Do not increase limits solely to match a benchmark.

The original HTTP fixture took 8.78 s for 100 kiosk creations, 2.09 s for 20 replays and 5.83 s for its counter scenario. An early isolated shadow run took 8.82 s, 2.10 s and 5.41 s. These include retry delays after 429 and are batch durations, not endpoint percentiles. Concurrent builds caused some 503 deadline failures on both versions. The timeout was preserved. A later previous-version run passed with migrations 8–10 applied. A five-kiosk service burst produced 100 creations at 9.1/s, p50 397 ms and p95 1.37 s, with both JetStream hubs caught up at 11.04 s. These figures exclude physical rendering.

## Display snapshot measurement

The 10,000-ticket fixture includes 50 called, 50 serving and 1,000 waiting. Every measured snapshot must also include the first 200 waiting and 10 recent. A 20-read service sample went from 41.97 / 47.43 ms p50/p95 to 15.88 / 23.80 ms. The database work remains a branch lookup and five snapshot SELECTs. Batching cuts the five sequential query exchanges to one and keeps the same transaction isolation. A configured TV adds a verification read. Transaction control, protocol preparation and authentication are separate from those six service reads.

### Authenticated HTTP comparison

Sequential httptest requests through the Go handler with real PostgreSQL, five rotating TV identities, one warm-up, 100 samples per build on the same Windows i5-6300U host. The baseline ran first. Host load varies and the sample excludes external networking, rendering and audio. No new request limits were added. The existing display route still requires display.read.

| GET /api/v1/display/state | Previous | Updated |
|---|---:|---:|
| P50 ms | 70.57 | 17.29 |
| P95 ms | 184.90 | 50.43 |
| P99 ms | 232.90 | 73.92 |
| Requests/s | 11.20 | 44.60 |
| Service reads plus device check | 6 + 1 | 6 + 1 |
| Response bytes sampled | 121401 | 121375 |
| Allocated bytes/op | 757190 | 726120 |
| Allocations/op | 4324 | 4359 |
| HTTP failures | 0 | 0 |

The recent-ID plan in this run scanned 9,000 matching rows in 16.605 ms before the change. The ordered index-only scan returned ten rows in 0.179 ms. These are individual EXPLAIN ANALYZE samples. Fixture timestamps and generated values vary. No response fields were removed. Allocation count rose slightly. Service P95 in this second run was 258.93 vs 21.49 ms, illustrating substantial host variance. Repeat on staging before setting any target.

## Verification and limits

Go vet and native Go tests passed. Linux Go 1.26 race detection passed across all packages with the isolated PostgreSQL and JetStream services, including the cutover and recovery tests (integration package 49.931 s). Seven display tests and TypeScript checks passed. The Chrome scenario passed in 27.1 seconds including stale snapshot handling, Calling, Serving across reload, completion and audit history. One snapshot failure was logged during the run. Recovery worked in this scenario. No test guarantees that a disconnected display sees every transient state.

Production benchmarks, per-route percentiles beyond display, full CPU and lock profiles, sustained soak, real Sunmi printing, physical TV audio, multi-host failover and rollback using the actual previous image remain unverified. Use the [operations runbook](JETSTREAM.md) before a pilot.

## Changed files

Includes edits layered onto the existing display work. Excludes untouched local changes and generated browser artifacts.

- `README.md`
- `deploy/API-AUDIT.md`
- `deploy/JETSTREAM.md`
- `deploy/compose.yaml`
- `deploy/nats.conf`
- `qpass/.github/workflows/ci.yml`
- `qpass/Dockerfile`
- `qpass/README.md`
- `qpass/go.mod`
- `qpass/go.sum`
- `qpass/internal/app/app.go`
- `qpass/internal/modules/counter/postgres.go`
- `qpass/internal/modules/counter/repository.go`
- `qpass/internal/modules/counter/service.go`
- `qpass/internal/modules/counter/service_test.go`
- `qpass/internal/modules/queue/application/command.go`
- `qpass/internal/modules/queue/application/publisher.go`
- `qpass/internal/modules/queue/application/repository.go`
- `qpass/internal/modules/queue/application/service.go`
- `qpass/internal/modules/queue/application/service_test.go`
- `qpass/internal/modules/queue/postgres/command.go`
- `qpass/internal/modules/queue/postgres/queries.go`
- `qpass/internal/modules/queue/postgres/repository.go`
- `qpass/internal/platform/config/config.go`
- `qpass/internal/platform/config/config_test.go`
- `qpass/internal/platform/config/messaging.go`
- `qpass/internal/platform/database/transaction.go`
- `qpass/internal/platform/httpapi/http.go`
- `qpass/internal/platform/httpapi/metrics.go`
- `qpass/internal/platform/messaging/consumer.go`
- `qpass/internal/platform/messaging/metrics.go`
- `qpass/internal/platform/messaging/service.go`
- `qpass/internal/platform/messaging/worker.go`
- `qpass/internal/platform/outbox/event.go`
- `qpass/internal/platform/realtime/handler.go`
- `qpass/internal/platform/realtime/hub.go`
- `qpass/internal/platform/realtime/postgres.go`
- `qpass/internal/platform/realtime/ticket_store.go`
- `qpass/migrations/qms/00008_realtime.sql`
- `qpass/migrations/qms/00009_queue_commands.sql`
- `qpass/migrations/qms/00010_recent_calls.sql`
- `qpass/tests/integration/cutover_test.go`
- `qpass/tests/integration/display_benchmark_test.go`
- `qpass/tests/integration/messaging_test.go`
- `qpass/tests/integration/operators_test.go`
- `qpass/tests/integration/qms_integration_test.go`
- `qpass/tests/integration/recovery_test.go`
- `qpass_next/apps/display/src/features/display/announcement-queue.ts`
- `qpass_next/apps/display/src/features/display/carousel-page.ts`
- `qpass_next/apps/display/src/features/display/display-screen.tsx`
- `qpass_next/apps/display/src/features/display/display-settings.tsx`
- `qpass_next/apps/display/src/features/display/queue-carousel.tsx`
- `qpass_next/apps/display/test/announcement-queue.test.mjs`
- `qpass_next/apps/display/test/live-tickets.test.mjs`
- `qpass_next/tests/e2e/live-queue.spec.ts`
