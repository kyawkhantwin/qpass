# QPass queue API

## Modular backend

The entry point is `go run ./cmd/api`. It uses the standard-library HTTP router and pgx. Copy `.env.example` to `.env` for local configuration, set `DATABASE_URL`, and set `JWT_SECRET` to standard Base64 encoding of at least 32 random bytes.

- `GET /health/live` returns 200 when the process is running.
- `GET /health/ready` returns 200 when PostgreSQL responds within the configured query timeout, or 503 while unavailable or draining.

See the [JetStream operations guide](../deploy/JETSTREAM.md) for local, shadow and JetStream delivery, migration 8, tests and rollback. The modular API uses Go 1.26.

The [Goose migrations](migrations/qms) target a fresh database and run separately from API startup. With Goose installed, set `GOOSE_DRIVER=postgres` and set `GOOSE_DBSTRING` to the migration connection string. Run `goose -dir migrations/qms up`. The setup below runs the earlier prototype and uses its separate development schema.

### Authentication and branch administration

Run `go run ./cmd/seed <username>` with a password supplied on stdin to provision the initial super administrator. The command rejects a second bootstrap once a super administrator exists. For deployed environments, supply the password through protected process input. Device login uses a protected JSON file configured in `DEVICE_CREDENTIALS_FILE`. Generate a hash with `go run ./cmd/seed hash-device` and supply the device secret on stdin. The file contains a `devices` array with `id`, `type` (`KIOSK` or `TV`), `branch_id`, `secret_hash` and `is_active`. Restart the process after device configuration changes.

| Method and path | Contract |
| --- | --- |
| `POST /api/v1/auth/login` | Takes `username` and `password`; returns a bearer access token and principal |
| `POST /api/v1/auth/device/login` | Takes `device_id` and `secret`; returns a branch-scoped bearer token and principal. TV devices also receive `refresh_token` and `refresh_expires_in` |
| `POST /api/v1/auth/device/refresh` | Takes `refresh_token`; returns a renewed TV access token and slides the refresh lifetime |
| `POST /api/v1/auth/display/pair` | Redeems a one-time pairing code; returns a TV bearer token, `refresh_token` and `refresh_expires_in` |
| `GET /api/v1/auth/me` | Returns the currently authorized principal |
| `POST /api/v1/auth/logout-all` | Revokes the authenticated staff account's tokens |
| `POST /api/v1/auth/change-password` | Takes `current_password` and `new_password`; changes the password and revokes existing tokens |
| `GET /api/v1/admin/branches` | Lists branches, with optional `page` and `page_size` |
| `POST /api/v1/admin/branches` | Creates a branch from `code`, `name` and `timezone` |
| `GET /api/v1/admin/branches/{id}` | Retrieves a branch |
| `PATCH /api/v1/admin/branches/{id}` | Updates supplied `code`, `name` or `timezone` fields |
| `PATCH /api/v1/admin/branches/{id}/status` | Takes `is_active`; deactivation is blocked while tickets or counters need resolution |

Branch administration requires a super administrator. The API validates current account or device state on every authenticated request. Browser clients can use exact origins listed in `CORS_ALLOWED_ORIGINS`. Login budgets use the direct peer IP and the account or device identifier. Client-supplied forwarded IP headers are ignored.

To include the real PostgreSQL authentication and branch integration test in `go test ./...`, set `QPASS_TEST_DATABASE_URL` to a disposable PostgreSQL database where the test user can create schemas. The test creates and drops its own isolated schema.

## Implementation plan and progress

The target is a single Go process using `net/http`, pgx and PostgreSQL. The modular API starts from `cmd/api`. The original prototype has its own entry point and schema.

| Phase | Progress | Work and acceptance criteria |
| --- | --- | --- |
| 1. Foundation | Verified | `cmd/api`, `internal/app` and `internal/platform/config` provide typed configuration, a UTC PostgreSQL pool, structured logging, health endpoints and bounded HTTP shutdown. Both health endpoints passed a live PostgreSQL 17 smoke test. |
| 2. Database | SQL verified | Both migrations in `migrations/qms` were applied and reversed directly in PostgreSQL 17. Cross-branch assignments, duplicate active tickets and event deletion were rejected. Run the migrations through Goose in CI and add concurrent database tests. |
| 3. Authentication and authorization | Implemented and tested for current routes | `internal/modules/auth`, `internal/platform/security`, `internal/platform/httpapi`, `internal/shared/identity` and `cmd/seed` provide staff and device sign-in, bounded Argon2id hashing, short-lived JWTs, state and token-version checks, logout-all, password changes, branch scope, strict JSON, CORS and rate limits. PostgreSQL tests covered revocation and disabled-branch access. The seed command created one super administrator and rejected a second bootstrap. Add command-specific limits and coverage as new routes are introduced. |
| 4. Administration | Branch module verified | `internal/modules/branch` implements branch listing, creation, retrieval, updates and activation. Integration tests covered operator denial, duplicate code rejection, invalid timezone and deactivation with an unresolved ticket. Next, implement user, service and counter management, including privilege changes, role and branch restrictions, atomic service assignments and counter lifecycle rules. Finish when an administrator can configure a working branch entirely through the API. |
| 5. Queue engine | Pending for modular API | Add the versioned kiosk, admin and operator APIs. Implement server-assigned branch-local numbering, creator-bound idempotency, counter ownership, priority/FIFO selection with `FOR UPDATE SKIP LOCKED`, and transactional ticket history. Verify duplicate requests, parallel call-next, lifecycle transitions, end-of-day behavior and rollback on PostgreSQL. |
| 6. Real-time and TV | Pending | Add expiring single-use upgrade tickets, branch-scoped WebSocket notifications published after commit, public display state and reconnect synchronization. Verify cross-branch denial, expired and reused tickets, slow-client isolation and shutdown. |
| 7. Reporting | Pending | Add branch-scoped dashboard and summary, service and counter reports. Use event intervals for waiting and service times after requeue or transfer. Verify date filtering, branch-local peak hours and unresolved tickets from previous days. |
| 8. Release readiness | Pending | Publish OpenAPI and operational documentation. Add non-root Docker packaging, separate migration credentials, Nginx HTTPS/WSS, CI and a backup-and-restore drill. Verify all four client integrations and run the critical tests, race detector, lint and vulnerability scan before release. |

The latest build, `go vet ./...` and `go test ./...` with PostgreSQL integration coverage passed. The race detector requires CGO and a C compiler. Goose and `govulncheck` downloads were blocked in the current environment.

## Earlier prototype

Go 1.25 and PostgreSQL 17. The HTTP API binds to `127.0.0.1:8080` by default. It accepts caller-supplied actor IDs, so deploy it behind a trusted access layer if exposing it beyond local development.

## Run locally

From PowerShell with Docker running:

```powershell
docker compose up -d --wait
$env:DATABASE_URL = 'postgres://qpass:qpass@127.0.0.1:5432/qpass?sslmode=disable'
go run .
```

Once the server is listening, run `Invoke-RestMethod http://127.0.0.1:8080/healthz` in a second terminal. The Compose database initializes the queue schema and seeds one branch, service, counter and user on first startup. Set `HTTP_ADDR` to override the listen address.

For an existing database, apply [the up migration](migrations/001_queue.up.sql) after creating `branches`, `services`, `counters` and `users` with UUID primary keys. The [down migration](migrations/001_queue.down.sql) drops the queue tables and their data.

## HTTP API

| Method and path | Behavior |
| --- | --- |
| `GET /healthz` | Checks database connectivity |
| `POST /tickets` | Creates a waiting ticket and records a `CREATED` event |
| `GET /tickets?branch_id=…&service_id=…&business_date=…` | Lists tickets by descending priority, then ascending queue time. Accepts an optional `status` filter |
| `GET /tickets/{id}` | Returns a ticket |
| `GET /tickets/{id}/events` | Returns the ticket's event history in chronological order |
| `POST /tickets/{id}/events` | Applies an event and returns the updated ticket |

Both list endpoints accept `limit` (default 50, maximum 100) and `offset` (default 0). The caller supplies the ticket number and business date. Ticket numbers are unique within a branch and business date across all services. Creation returns 201. Repeating the same payload with the same request ID returns the current ticket with 200. Reusing the request ID with different input returns 409.

```powershell
$ticket = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/tickets -ContentType application/json -Body (@{
    branch_id = '00000000-0000-4000-8000-000000000001'
    service_id = '00000000-0000-4000-8000-000000000002'
    request_id = [guid]::NewGuid().ToString()
    ticket_number = 'A001'
    business_date = Get-Date -Format yyyy-MM-dd
    priority = 0
} | ConvertTo-Json)

Invoke-RestMethod -Method Post -Uri "http://127.0.0.1:8080/tickets/$($ticket.id)/events" -ContentType application/json -Body (@{
    event_type = 'CALLED'
    counter_id = '00000000-0000-4000-8000-000000000003'
    user_id = '00000000-0000-4000-8000-000000000004'
} | ConvertTo-Json)
```

| Event | Allowed initial status | Result |
| --- | --- | --- |
| `CALLED` | WAITING | CALLED |
| `RECALLED` | CALLED | CALLED |
| `STARTED` | CALLED | SERVING |
| `COMPLETED` | SERVING | COMPLETED |
| `SKIPPED` | CALLED | SKIPPED |
| `REQUEUED` | CALLED, SKIPPED | WAITING |
| `TRANSFERRED` | WAITING, CALLED, SERVING | WAITING under another service in the same branch |
| `CANCELLED` | WAITING, CALLED, SERVING, SKIPPED | CANCELLED |

Actions accept optional `counter_id`, `user_id` and an optional JSON object in `metadata`. Starting service records the supplied user as `served_by`. Transfers require the destination `service_id` and log both service IDs. Requeue and transfer clear the assignment and reset the queue time. Invalid transitions return 409. Each ticket change and its event commit in one database transaction.
