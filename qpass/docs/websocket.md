# WebSocket Real-Time Contract

## Connection Flow

1. Authenticate via `POST /api/v1/auth/login` or `POST /api/v1/auth/device/login` (`TV` device).
2. Request a single-use connection ticket:
   - `POST /api/v1/realtime/ticket` (Bearer token required; `SUPER_ADMIN` passes `branch_id` in query or JSON body).
   - Response: `{ "success": true, "data": { "ticket": "<opaque-token>", "expires_in": 30 } }`.
3. Open WebSocket connection:
   - `wss://api.qms.example.com/api/v1/ws?ticket=<opaque-token>`
   - Ticket is atomically consumed on handshake, TTL-checked, actor/branch re-verified, and `Origin` validated against `WS_ALLOWED_ORIGINS`.

## Branch-Isolated Rooms

- `branch:{branch_id}:operations` — receives all queue ticket events (`SUPER_ADMIN`, `ADMIN`, `OPERATOR`).
- `branch:{branch_id}:display` — receives public display events (`TV`).

## Message Envelope

```json
{
  "version": 1,
  "event_id": "uuid",
  "type": "queue.ticket.called",
  "branch_id": "uuid",
  "occurred_at": "2026-12-03T10:00:00Z",
  "data": {
    "ticket_id": "uuid",
    "ticket_number": "A001",
    "status": "CALLED",
    "service_id": "uuid",
    "service_name": "Registration",
    "counter_id": "uuid",
    "counter_code": "C01",
    "counter_name": "Counter 1"
  }
}
```

Event types: `queue.ticket.created`, `queue.ticket.called`, `queue.ticket.recalled`, `queue.ticket.started`, `queue.ticket.completed`, `queue.ticket.skipped`, `queue.ticket.requeued`, `queue.ticket.transferred`, `queue.ticket.cancelled`.

## Reconnection & Synchronization

WebSocket is a notification channel, not the source of truth. On reconnect, clients fetch `GET /api/v1/display/state` (for TV/display) or `GET /api/v1/counter/current-ticket` + `GET /api/v1/counter/queue` (for counter portals) and deduplicate announcements by `event_id`.
