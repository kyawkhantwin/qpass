# QPASS

QPASS manages branch queues. A Sunmi kiosk issues a numbered ticket, a cashier calls and serves it, and TV displays show and announce calls. Administrators manage branches, services, devices and operators.

| Directory | Responsibility |
| --- | --- |
| [qpass](qpass/README.md) | Go 1.26 modular API, PostgreSQL repositories, migrations and WebSocket gateway |
| [qpass_next](qpass_next/README.md) | Next.js Admin, Cashier and Display, shared clients and contracts |
| [qpass_koltin](qpass_koltin) | Existing Android kiosk, device login, issue/retry and printing |
| [deploy](deploy/README.md) | Compose, reverse proxies and device configuration |
| [JetStream runbook](deploy/JETSTREAM.md) | Architecture, concurrency, configuration, tests, backup, deployment and rollback |

## Development

Use an isolated PostgreSQL 17 database. The compose file under `qpass/` bootstraps the earlier prototype. The modular application uses the migrations in `qpass/migrations/qms`.

1. From `qpass/`, copy `.env.example` to a new `.env` only if one does not exist. Set `DATABASE_URL`, a Base64 `JWT_SECRET` containing at least 32 random bytes, allowed origins and the device file. Keep secrets outside version control.
2. Run `go run ./cmd/migrate up`, then `go run ./cmd/seed admin` with the bootstrap password on stdin for a fresh database. Start with `go run ./cmd/api`. The default local transport needs no broker.
3. In `qpass_next/` use Node 22 or 24 and pnpm 10.15.0. Configure each application's `.env.local` from its example, including unique session encryption keys. Run `pnpm install --frozen-lockfile` and `pnpm dev`.
4. Create a branch, services, operator and assigned counter. Configure kiosk and TV credentials using the [deployment guide](deploy/README.md). Verify issuance, call, recall and completion using the original clients. Never give clients a broker URL or password.

See the [endpoint audit and local measurements](deploy/API-AUDIT.md) before tuning a deployment.

## Verification

From `qpass/` run `go test ./...` and `go vet ./...`. Integration tests require dedicated disposable services. Set `QPASS_TEST_DATABASE_URL`, `QPASS_TEST_NATS_URL` and `QPASS_TEST_NATS_PASSWORD` as described in the runbook. Use `go test -race ./... -count=1` with CGO and a supported compiler. From `qpass_next/` run `pnpm --filter @qms/display test` and `pnpm --filter @qms/display typecheck`.

The public API remains REST plus [authenticated WebSockets](qpass/docs/websocket.md). PostgreSQL owns numbering, ticket state and audit history. JetStream is optional internal infrastructure. Production cutover requires a separate approval and the checks in the runbook.
