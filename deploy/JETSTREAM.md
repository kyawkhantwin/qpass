# QPASS JetStream and concurrent operations

**Release status** — Local testing only. Production remains unchanged. Use local delivery until a coordinated pilot passes.

## Architecture and ownership

```mermaid
flowchart TD
  K[Sunmi kiosk] -->|REST| API[Go modular API]
  C[Cashier and Admin] -->|REST| API
  TV[TV] -->|Authenticated snapshot| API
  API -->|Transaction| PG[(PostgreSQL)]
  PG --> T[Ticket or counter state]
  PG --> A[Audit history and command receipts]
  PG --> O[Delivery outbox in shadow or jetstream]
  O --> W[Bounded workers]
  W -->|Publish with stable ID| JS[(QPASS_EVENTS)]
  JS -->|Independent pull consumer per API| G[Gateway subscriber]
  G -->|jetstream only| H[Existing branch WebSocket rooms]
  G -->|shadow only| V[Compare against committed payload]
  API -->|After commit in local or shadow| L[Bounded local dispatcher]
  L --> H
  H --> C
  H --> TV
  TV --> Q[Local speech queue]
```

The previous direct publisher could lose a notification between commit and broadcast. Its hub and connection credentials were process-local. Each API still owns its sockets, but the single-use handshake now works across replicas. The broker carries committed changes. Reporting remains on PostgreSQL. No speculative analytics or notification workers were added.

### Business rules and concurrency

* The Go HTTP server runs independent requests concurrently. Branch access, JWT/device revalidation, actor limits, permission checks and the original HTTP routes remain in force. Android still posts to `/api/v1/kiosk/tickets`. New issues return 201. Replays return 200. A different valid priority on an otherwise matching retry still returns the first ticket. Changing priority on retry is unreliable by design and requires a separate contract decision.
* Ticket creation checks the request before and after locking the service. Branch reads use shared locks. The same service row protects date, numbering and the authorized same-day reset at 3000. Printed numbers may repeat across batches. UUIDs remain unique. Existing PostgreSQL batch constraints remain in force.
* Call Next locks the operator's counter, checks active work, then selects an eligible ticket for that branch, assigned service and business date by priority descending, queued time ascending, then UUID. `FOR UPDATE OF qt SKIP LOCKED` allows other counters to make progress. All candidates locked can temporarily yield the same `QUEUE_EMPTY` result as an empty queue. A later explicit attempt can succeed. Waiting for locks instead changes fairness and latency. The partial unique index and `COUNTER_BUSY` protect a busy counter.
* Operator mutations lock the counter then the ticket and validate the locked state. Cancellation locks the ticket. Transfer takes a shared lock on the target service after the ticket, allowing parallel transfers while preventing target deactivation. Kiosk issuance still needs the exclusive sequence lock. Skip retains the existing requeue workflow. Requeue restores eligibility with the original waiting time. Recall on a called ticket produces a distinct event.
* PostgreSQL READ COMMITTED is used for writes with explicit locks. Only confirmed rollbacks with SQLSTATE 40P01 or 40001 receive up to two jittered retries in the queue repository. Unknown commit outcomes are never blindly retried. HTTP deadlines remain in force. The existing per-branch revision upsert serializes the final audit writes within that branch. The outbox and command receipt extend that critical section. No global operator mutex was added.
* The cashier already supplies optional UUID request IDs. Migration 9 stores the original successful result including empty selections by branch, staff UUID and request UUID. A digest covers action, role, ticket, target and reason as applicable. Conflicting reuse returns `IDEMPOTENCY_CONFLICT`. New intentional commands need new UUIDs. Concurrent retries wait only on the same receipt key. Never replace a missing response by automatically issuing a new UUID. Clients without keys keep legacy behavior. Counter open and close retain existing no-op semantics. Pause and resume still validate the current state. No new counter request fields.
* Command receipts contain original response data and currently follow audit retention. Limit database access accordingly. Monitor growth before adopting a deletion policy. After an application rollback the previous executable cannot honor these additional receipts.

### Client behavior and limits

The public [WebSocket contract](../qpass/docs/websocket.md) stays at version 1. `POST /api/v1/realtime/ticket` binds the actor, verification metadata, branch and expiry. PostgreSQL stores SHA-256 digests. A transaction-scoped advisory lock serializes issuance for the 10,000-ticket capacity check. A single expiring DELETE RETURNING consumes each credential. Actor and origin checks still apply. Default handshake TTL is 30 seconds. Branch socket capacity (100 by default) and 64-message send buffers apply per instance. Slow sockets are evicted.

`GET /api/v1/display/state` uses one read-only repeatable-read snapshot for revision, active tickets, waiting preview, recent calls and counts. The five reads use one pgx batch. Active CALLED and SERVING rows have no limit for the current branch business date. Only waiting preview (200) and recent calls (10) are capped. The new partial index accelerates recent calls. New issues reuse branch timezone already read inside the transaction.

The TV merges ordered revisions over its snapshot, reconciles on events and reconnect, and periodically refreshes (45 seconds connected, 10 seconds disconnected). The cashier also polls. Revision gaps warrant a refresh, including benign gaps caused by filtering. The existing client deduplicates event IDs. Out-of-date snapshots cannot undo later projected revisions.

**Separate display fixes.** Remounting the carousel on every call or service start reset the timer. A rotation now remembers unshown active IDs. With multiple slots the latest ticket keeps one slot. A one-slot display cycles through the remaining tickets. The speech queue is sequential per screen. It skips queued calls after 30 seconds, when superseded or invalidated by the snapshot, and clears on disconnect. Branch/view settings now read through the browser storage subscription. Visual updates do not wait for speech. A broker acknowledgement proves storage only. An offline TV can miss an entire short-lived transition. The next snapshot restores still-active tickets. Past calls are deliberately not reannounced. Rendering, volume, speech hardware and customer attendance require separate physical verification.

## Delivery contract

* The internal JSON envelope includes `schema_version=1`, `route.mode`, `route.epoch`, `event_id`, `event_type`, `request_id`, `occurred_at` in UTC, `branch_id`, `branch_revision`, `display_public` and `data`. Ticket ID, business date, codes, status and service fields reuse the existing notification. The branch revision is the ordering version. The public adapter exposes the existing ticket fields only.
* Subjects use `qpass.branch.<uuid>.queue.ticket.<action>`. Actions are created, called, recalled, started, completed, skipped, requeued, transferred and cancelled. Counter actions use `qpass.branch.<uuid>.counter.<action>` with opened, paused, resumed and closed. Counter changes use independent UUIDs, `counter_status`, the event ID as correlation ID and no ticket revision. They remain internal because the current browser schema accepts ticket events only. No ordering guarantee is made for independent counter messages.
* Local and shadow use a 1,024-entry in-process queue. Overflow logs a failure and requests snapshot recovery by reconnecting sockets. Local delivery is best effort. Shadow additionally persists and publishes. The passive consumer compares subject, ID and the full JSON payload including revision against the committed outbox. Compare matched shadow ticket counts to direct broadcasts over a drained window. Retries and process restarts can affect totals.
* JetStream disables direct broadcasting. Each API owns an independent filtered DeliverNew pull consumer. Explicit acknowledgement follows validation and hub enqueue or an intentional skip. The gateway uses five delivery attempts, 128 outstanding acknowledgements and a one-minute inactivity expiry. Validation failures from database outages retry after one second. Malformed or mismatched events are terminated and counted. This ephemeral gateway uses a new snapshot on restart. It does not guarantee durable browser replay.
* Stream retention is file-backed LimitsPolicy with 64 KiB maximum messages. Workers take one lease at a time with SKIP LOCKED. Earlier unfinished revisions block later ones on the same branch until confirmed or failed. A SQL claim commits before broker I/O. Lease expiry is publish timeout plus 15 seconds. Finalization checks the lease UUID. Successful PubAck is required for PUBLISHED. Unconfirmed attempts retry with exponential jitter from 1–2 seconds up to 256–512 seconds. Failed rows remain inspectable. Cleanup removes up to 1,000 confirmed rows per session maintenance pass every ten seconds. Monitor retention at sustained high throughput.
* Crash after storage retries the same `Nats-Msg-Id`. Delivery is at least once. Each gateway ignores previously applied revisions. Events from other epochs, shadow, before subscription recovery or older than ten seconds cannot trigger live announcements. Calls and recalls also check that the ticket remains called at the same counter. Reconnection recreates the subscription with backoff and reconnects sockets for fresh snapshots. No process switches transport automatically.

## Configuration

Use the private runtime environment in `deploy/`. Keep secrets out of Git and logs. The API and optional profile are configured in [compose.yaml](compose.yaml) and [nats.conf](nats.conf).

| Variable | Default | Meaning |
| --- | --- | --- |
| REALTIME_TRANSPORT | local | local, shadow or jetstream. Outbox writes follow mode. |
| REALTIME_EPOCH | empty | Required in jetstream. Set a fresh identical cutover ID on every replica. |
| NATS_URL | nats://nats:4222 | Comma-separated private URLs. Use tls:// for remote cluster nodes. |
| NATS_PASSWORD | unset | User qpass. Use a random 32-byte or longer secret. |
| NATS_STREAM | QPASS_EVENTS | One stream for qpass.branch.> in an isolated account |
| NATS_REPLICAS | 1 | 3 for three independent production nodes |
| NATS_MAX_AGE / NATS_MAX_BYTES | 72h / 1073741824 | Stream retention limits |
| NATS_DUPLICATES | 2m | Broker ID deduplication window |
| NATS_CONNECT_TIMEOUT / NATS_PUBLISH_TIMEOUT | 5s / 5s | Connection/setup and publication deadlines |
| NATS_ACK_WAIT | 15s | Consumer acknowledgement deadline |
| OUTBOX_WORKERS / OUTBOX_BATCH_SIZE | 2 / 32 | Workers per process and maximum claims per polling cycle per worker |
| OUTBOX_POLL_INTERVAL | 250ms | Poll interval |
| OUTBOX_MAX_ATTEMPTS / OUTBOX_RETENTION | 20 / 168h | Failure threshold and confirmed-row lifetime |

The supplied single-node service has an internal Docker network, no host ports, a persistent volume, authentication and restricted publish/subscribe permissions. Monitoring listens on container loopback. Use a dedicated account per deployment. The service account can provision streams/consumers in its own account. The API never needs a browser-accessible broker. Use a separate TLS-enabled, authenticated NATS cluster for cross-host use with trusted CA certificates and verified names, independent disks, private routes, storage monitoring and a tested quorum. Set identical stream limits on all instances. Mismatched existing stream settings require explicit operator review. Do not overwrite an existing stream during automatic startup.

References include the [official Go client](https://github.com/nats-io/nats.go/releases/tag/v1.56.0), [NATS server](https://github.com/nats-io/nats-server/releases/tag/v2.14.11) and [consumer documentation](https://docs.nats.io/learn/jetstream/pull-consumers).

## Deployment and rollback runbook

These examples use a POSIX shell in `deploy/` on a controlled host. Use the existing protected Compose environment. Do not run on production without approval. Record each replica, image tag and digest, configuration owner, business dates and baseline request/error/latency metrics before the change.

### 1. Save and verify

Use an encrypted backup directory outside the repository and a separately provisioned, empty restore database. Protect device configuration, TLS material and the Compose environment. Never publish a rendered Compose config.

```sh
set -eu
umask 077
: "${BACKUP_DIR:?protected directory required}"
mkdir -p "$BACKUP_DIR"
cp compose.yaml .env "$BACKUP_DIR/"
docker compose ps -a > "$BACKUP_DIR/services.txt"
docker compose images > "$BACKUP_DIR/images.txt"
container=$(docker compose ps -q backend)
docker inspect --format '{{.Config.Image}} {{.Image}}' "$container" > "$BACKUP_DIR/backend.txt"
docker image inspect "$(docker inspect --format '{{.Image}}' "$container")" --format '{{json .RepoDigests}}' >> "$BACKUP_DIR/backend.txt"
docker compose run --rm --no-deps migrate version > "$BACKUP_DIR/migration.txt"
docker compose exec -T postgres pg_dump -U qpass -d qpass -Fc > "$BACKUP_DIR/qpass.dump"
pg_restore --list "$BACKUP_DIR/qpass.dump" > "$BACKUP_DIR/contents.txt"
sha256sum "$BACKUP_DIR/qpass.dump" > "$BACKUP_DIR/checksum.txt"
pg_restore --exit-on-error --no-owner --no-acl -d "${ISOLATED_RESTORE_DSN:?empty isolated test database}" "$BACKUP_DIR/qpass.dump"
```

Compare ticket counts by branch/date/status, sequence batch and last number, event counts and maximum revisions against a consistent baseline. Exercise logins, ticket generation and reports on the restored copy. Preserve WAL/PITR coverage under the site's recovery policy. Back up the NATS volume or take a supported stream snapshot before topology changes. A backup of the database alone cannot prove a TV played audio.

### 2. Migrate with local delivery

Build the backend from `qpass/`, sign and record its immutable image digest, and set `QPASS_BACKEND_IMAGE` in the protected environment. Stage the display image separately using the existing [deployment workflow](README.md). Keep the old image available. Rehearse with a representative restore before the pilot.

```sh
docker compose pull backend migrate
docker compose run --rm --no-deps migrate status
docker compose run --rm --no-deps migrate up
docker compose run --rm --no-deps migrate version
REALTIME_TRANSPORT=local docker compose up -d --no-deps --force-recreate backend
curl -fsS http://127.0.0.1:8080/health/ready
```

Migration 8 creates realtime_outbox, counter_status_events and websocket_tickets with supporting indexes. Migration 9 adds queue_commands. Neither rewrites existing ticket or audit rows. Migration 10 builds idx_queue_recent_calls concurrently outside a transaction. Monitor pg_stat_progress_create_index, long transactions, replica lag and disk headroom. If interrupted, inspect pg_index.indisvalid before a DBA retries the index build. Goose down for migrations 8 and 9 is guarded against nonempty tables and is for empty rehearsals only. Keep all migrations applied during normal rollback.

### 3. Shadow

Set NATS_PASSWORD in protected runtime configuration. Set REALTIME_TRANSPORT=shadow persistently in the same environment as the backend. Run one local gateway while local events are authoritative.

```sh
docker compose --profile messaging up -d --wait nats
docker compose up -d --no-deps --force-recreate backend
docker compose --profile messaging ps
curl -fsS http://127.0.0.1:8080/health/messaging
```

Compare local_broadcast_total with shadow_matched_total for the same drained ticket window. Inspect revision gaps, validation failures, counts, latency and backlog. Isolate test accounts and environments. Test a broker stop and restart in staging. No shadow subscription may announce. Test the original APK and printer, cashier actions, admin reports, two TV rooms, fast calls, voice settings, muted mode, disconnects, reloads, midnight and the rollback steps.

### 4. Coordinated promotion

Pause write ingress at the load balancer and allow in-flight commands to settle. Record a per-branch revision boundary and drain shadow work. Stop all old gateway processes. Persist REALTIME_TRANSPORT=jetstream and the same new REALTIME_EPOCH on all instances. Never reuse an earlier live epoch. A single Compose host can use the following commands. Coordinate all hosts behind the load balancer for multiple replicas.

```sh
docker compose stop backend
docker compose up -d --no-deps --force-recreate backend
curl -fsS http://127.0.0.1:8080/health/ready
curl -fsS http://127.0.0.1:8080/health/messaging
docker compose logs --since 5m backend
```

Verify independent subscriptions and force clients to reconnect and load snapshots. Compare Calling and Serving to PostgreSQL, then resume traffic gradually. Keep the previous deployment files and NATS data. A cutover after local or old-image operation requires a new database snapshot. Audit events lack the entire historical display payload. Any analytics backfill must use a separate, reviewed process that cannot reach live rooms.

### 5. Health and failure triage

Liveness and PostgreSQL readiness stay separate from `GET /health/messaging`. The latter reports 503 on missing messaging connectivity, setup failure, excessive lag, failed rows or unpublished age over ten seconds in active messaging modes. Keep Compose restart/readiness probes on core health. Restrict access at the proxy. `GET /metrics` uses the existing branch.manage permission. Use an authorized internal scraper. Logs carry request IDs, audit IDs and durations. Inspect qpass_ metrics for API errors and duration, pool wait and capacity, transaction time and deadlocks, outbox age, confirmed publications, failures, lag, duplicates, redeliveries, rejected and fenced messages, socket count and slow disconnects. Delay is a last-sample age, not a percentile. The display-state HTTP counter measures backend reads, while device-side reconciliation errors are also written to the browser console.

Run through an authorized psql session against the intended database.

```sql
SELECT branch_id,revision FROM queue_branch_revisions ORDER BY branch_id;
SELECT status,count(*),min(created_at),max(attempts) FROM realtime_outbox GROUP BY status;
SELECT event_id,subject,revision,attempts,last_error,available_at FROM realtime_outbox
 WHERE status='FAILED' ORDER BY created_at LIMIT 50;
SELECT pid,wait_event,clock_timestamp()-query_start AS elapsed,pg_blocking_pids(pid)
 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock';
SELECT deadlocks FROM pg_stat_database WHERE datname=current_database();
```

Fix the cause before replay. For one approved failed UUID bind the psql variable event_id. Never edit message identity, revision, route or payload.

```sql
UPDATE realtime_outbox SET status='PENDING',attempts=0,available_at=clock_timestamp(),
 lease=NULL,last_error=NULL WHERE status='FAILED' AND event_id=:'event_id'::uuid
 RETURNING event_id,status;
```

Confirm publication, inspect subsequent lag and reconcile displays. On a degraded broker leave ticket writes enabled if PostgreSQL is healthy. Do not automatically promote local delivery on one replica. Storage or authorization failure may prevent setup indefinitely. Alert on that condition even if the outbox is empty.

### 6. Rollback

Immediately stop promotion for any confirmed duplicate ticket, unauthorized branch delivery, lost transaction, broken kiosk print flow or incorrect active assignment. Roll back a pilot for reproducible duplicate/missed live announcements or incorrect stages after one successful fresh snapshot. Before approval record baseline and pilot p95 durations, DB load and HTTP failure rates. As provisional gates, investigate sustained p95 above twice the accepted matched-load baseline for five minutes, failure rates above baseline by one percentage point for five minutes, backlog growing for five consecutive one-minute samples, any failed publication, or two backend restarts in five minutes. Roll back if unresolved, if sockets cannot reconnect within the tested recovery window or if operational continuity is affected. Replace provisional gates with signed-off site measurements.

**Level 1, transport.** Pause new writes, drain in-flight requests and stop every active gateway. Persist REALTIME_TRANSPORT=local on the selected single gateway. Remove other API replicas from routing. Start the selected instance, reconnect all clients, verify snapshots and resume. Leave the broker volume and pending records intact.

```sh
docker compose stop backend
REALTIME_TRANSPORT=local docker compose up -d --no-deps --force-recreate backend
curl -fsS http://127.0.0.1:8080/health/ready
```

**Level 2, executable.** Stop the new backend. Use the saved, compatible runtime configuration and previous repository@sha256 digest. Do not rerun an older migrator. Keep the PostgreSQL and broker services and volumes. Redeploy the previous display image separately if needed.

```sh
docker compose stop backend
QPASS_BACKEND_IMAGE="${PREVIOUS_BACKEND_DIGEST:?required}" REALTIME_TRANSPORT=local docker compose up -d --no-deps --force-recreate backend
curl -fsS http://127.0.0.1:8080/health/ready
```

Invalidate old handshake tickets by waiting for their short expiry and requesting new ones. Check paid/served and outstanding tickets, audit totals, kiosk receipts, cashier current ticket, admin history, TV state and a fresh intentional recall. Preserve all committed transactions. Never restore a pre-deployment dump as an application rollback. For actual database loss, restore to an isolated target, replay WAL to the selected point, reconcile later transactions and validate before an approved database switch.

## Reproduce verification

From the backend directory, use a dedicated disposable PostgreSQL 17 database with permission to create schemas, and an isolated authenticated NATS 2.14.11 server with JetStream enabled. Never point these variables at a shared or production broker. The integration suite provisions QPASS_TEST on the same subject scope as the live service. Use a dedicated test instance with the qpass user and a random test password.

```sh
export QPASS_TEST_DATABASE_URL="$ISOLATED_TEST_DSN"
export QPASS_TEST_NATS_URL="$ISOLATED_TEST_NATS_URL"
export QPASS_TEST_NATS_PASSWORD="$TEST_BROKER_PASSWORD"
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
QPASS_LOAD=1 go test ./tests/integration -run 'TestConcurrentOperators|TestJetStreamBroadcast|TestDisplaySnapshotLoad' -v -count=1
go test -run '^$' -bench=. -benchtime=100x -benchmem ./...
cd ../qpass_next
pnpm --filter @qms/display test
pnpm --filter @qms/display typecheck
pnpm --filter @qms/display lint
```

The browser scenario in tests/e2e/live-queue.spec.ts requires the existing dedicated QMS_E2E variables, app origins and display pairing fixture. It verifies the original API client flow including an intentionally held older snapshot, Calling, Serving, a TV reload, completion and admin audit history. The script must be isolated from other development servers. Keep test credentials and browser artifacts private.

See [endpoint audit and results](API-AUDIT.md) for numbers, limitations and file inventory. Production approval requires a representative staging database, multi-host test, real APK and receipt print check, TV hardware, backup rehearsal, actual old image and observed site-specific load targets.
