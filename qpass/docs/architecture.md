# QPass Queue Management System Architecture

## Overview

QPass is a pure Go modular monolith built on Go's standard library `net/http` and `http.ServeMux` (Go 1.22+ method + path parameter routing), `pgxpool` over PostgreSQL 17, `validator/v10` for explicit struct validation, `coder/websocket` for real-time notifications, and `log/slog` for structured JSON/text logging.

## Module Layout

- `cmd/api`: HTTP API server entry point and graceful shutdown orchestration.
- `cmd/migrate`: Embedded Goose SQL migration runner (`migrations/qms`).
- `cmd/seed`: Initial `SUPER_ADMIN` bootstrap and Argon2id device secret hashing CLI.
- `internal/app`: Application dependency wiring, health probes (`/health/live`, `/health/ready`), and shutdown sequence.
- `internal/modules/auth`: Staff login, device login, JWT verification, logout-all, and password change.
- `internal/modules/branch`: Flat CRUD + safe deactivation for organizational branches.
- `internal/modules/user`: Flat branch-scoped staff management with role/privilege checks and token revocation.
- `internal/modules/service`: Flat branch-scoped service definitions and kiosk active-service queries.
- `internal/modules/counter`: Flat counter management, atomic `counter_services` / operator assignment, and operator counter lifecycle (`open`, `close`, `pause`, `resume`).
- `internal/modules/queue`: Lightweight Clean Architecture (`domain`, `application`, `postgres`, `http`) for concurrency-safe ticket generation, `FOR UPDATE SKIP LOCKED` call-next, state machine transitions, and append-only `queue_events`.
- `internal/modules/report`: Branch-scoped live dashboard and event-interval summary/service/counter/peak-hour reports.
- `internal/platform/*`: Typed env config, database tx/error helpers, HTTP envelope/middleware/rate-limiting, Argon2id/JWT security, `validator/v10`, and `coder/websocket` hub.

## Concurrency & Data Integrity

- **Daily Ticket Numbering**: Atomic `UPDATE services` under `FOR UPDATE` row lock using branch-local `business_date` derived from the branch IANA timezone.
- **Idempotency**: `request_id` uniqueness on `queue_tickets` plus creator/branch/service ownership validation.
- **Call Next**: Locks counter `FOR UPDATE`, verifies no active ticket (`uq_counter_active_ticket`), and claims the next waiting ticket with `FOR UPDATE OF qt SKIP LOCKED`.
- **Append-Only Audit Trail**: Every ticket command records a `queue_events` row inside the same PostgreSQL transaction; triggers prevent updates/deletes on `queue_events`.
- **Post-Commit Notifications**: WebSocket events are published strictly after transaction commit; delivery failures are logged without failing committed operations.
