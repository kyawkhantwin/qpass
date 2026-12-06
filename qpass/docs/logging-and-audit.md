# QPass logging and audit

QPass writes operational diagnostics as structured JSON to stdout. PostgreSQL `queue_events` is the business audit trail for ticket changes. Use the existing Admin ticket timeline to inspect those records. Docker rotation applies to operational logs only.

## Coverage

| Area | Operational evidence | Durable business audit |
| --- | --- | --- |
| Kiosk issuance and cashier actions | Request outcome, verified identity, branch, queue commit, notification failure | Queue event written in the same transaction as the ticket change |
| Admin cancellation | Request outcome and queue commit | Queue event with actor, reason, and status change |
| Branches, services, users, counters | Request outcomes and existing operation logs | No separate durable configuration audit |
| Authentication and authorization | Access outcome, verified actor when known, and API error code | No separate durable security event store |
| PostgreSQL | Begin, commit and audit-insert stages, safe SQLSTATE, rollback outcome | Audit writes share the ticket transaction |
| TV and realtime | Backend notification failure and existing WebSocket lifecycle logs | No separate display or printer audit |

Earlier logs included raw errors or panic values, treated access outcomes uniformly, and lacked a confirmed transaction state. New diagnostics use stable event names and avoid serializing raw errors. A request ID identifies one API request. The `audit_event_id` on a queue commit links to the persisted event, whose request identifier may be a kiosk idempotency key.

## Example investigation

A cashier attempts to transfer a ticket, but PostgreSQL rejects the audit insert:

```json
{
  "event": "http.request.failed",
  "level": "ERROR",
  "request_id": "example-request",
  "actor_id": "example-operator",
  "branch_id": "example-branch",
  "route": "POST /api/v1/counter/tickets/{id}/transfer",
  "outcome": "FAILURE",
  "error_code": "AUDIT_PERSISTENCE_FAILED",
  "error_category": "DATABASE",
  "failed_stage": "AUDIT_PERSISTENCE",
  "sqlstate": "23502",
  "transaction_state": "ROLLED_BACK"
}
```

This example shows selected fields. Find the access record using the response's `X-Request-ID`. If the operation committed, use `audit_event_id` on `queue.change.committed` to find its timeline record. If `queue.notification.failed` follows, the ticket change committed and the realtime delivery failed. Refresh or reconcile the display from persisted state. If the failed commit has `transaction_state=UNKNOWN`, inspect the ticket and its history before retrying. For an interrupted issuance request, reuse the same kiosk request ID.

## Operations and limitations

- `http.request.completed` classifies HTTP results as success, failure, denial, conflict, invalid input, or rejection. Successful health probes are suppressed. Successful requests taking at least one second are warnings, except WebSocket upgrades.
- Error classification includes deadline and cancellation, PostgreSQL deadlock, serialization failure, constraints and query cancellation, network failure, and unclassified failures. SQLSTATE and syntactically safe constraint names are separate fields.
- `slog` discards common credential, payload, raw error and SQL fields, including inside groups. Arbitrary objects are discarded. Callers must put only reviewed, non-secret scalar values into structured fields. This is not a general-purpose free-text sanitizer.
- Set `LOG_LEVEL` in the deployment environment and recreate the backend if it changes. Compose uses the Docker local driver with five 20 MB files per service. This is bounded local storage, not time-based retention. Use `docker compose logs backend` for investigations.
- A collector, alerts, durable configuration and security audit, distributed traces, query timings, and a system log viewer are not included. This change adds no automatic retry or log-based incident notification.
- Deploy the new API image and updated Compose file together. To roll back, restore the previous API image and Compose configuration. No migration is required, and earlier versions can still read queue event metadata.
