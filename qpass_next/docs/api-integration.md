# Go API integration

The native Go project in `../qpass` defines the REST routes in `docs/openapi.yaml` and the WebSocket handshake in `docs/websocket.md`. When the OpenAPI file lists an operation without a payload schema, use the registered handler and its Go DTOs to determine the wire format.

| Feature | Verified Go behavior |
| --- | --- |
| Staff login | Returns `access_token`, `token_type` and a principal. Staff principals use `actor_type: USER` and a role. |
| TV login | Accepts `device_id` and `secret`. Device principals use `actor_type: DEVICE`, a device type and a branch. |
| Branch forms | Accept code, name and timezone. Activation uses a dedicated PATCH endpoint with `is_active`. |
| Ticket fields | Go omits unassigned counter and lifecycle timestamp fields. Current ticket and Call Next instead use `ticket: null` when there is no ticket. |
| Queue filters | Admin ticket listing reads `branch_id`, `service_id`, `status`, `business_date`, `page` and `page_size`. |
| Summary reports | Read `branch_id`, `from` and `to`. |
| WebSocket | The Go backend issues a single-use ticket for its WebSocket endpoint. The UI must fetch an authoritative snapshot on reconnect. |

## Backend dependencies

- Management search and sorting require endpoint support. The branch list handler currently reads pagination only, and the user and counter lists accept branch scope and pagination.
- A branch address field requires a Go DTO and storage change.
- Persistent cashier history requires an operator-authorized history endpoint or another documented backend source.
- Staff reauthentication is required when the Go access token expires. The backend has no refresh session route.
- TV activation must use provisioned device credentials. The backend has no pairing API.
