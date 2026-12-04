# WebSocket behavior

All clients use the browser's native WebSocket API through `@qms/realtime`. The app first requests a one-use ticket from its same-origin BFF route. It then connects to the configured Go WebSocket URL with that ticket. The access token is never placed in the WebSocket URL.

The shared connection validates the endpoint scheme and rejects credentials, query strings and fragments in configuration. Events are size-limited, parsed with the shared Zod envelope, checked against the active branch, and deduplicated by event ID. Reconnect uses bounded exponential backoff and listens for browser online/offline changes.

Events only invalidate affected TanStack Query data. On connect and reconnect, the app fetches the authoritative Go snapshot. If ticket issuance returns `401` or `403`, the client stops and allows the app's session-expiry flow to take over. The display uses the display-room ticket and keeps audio preference local to that device.

See the Go project's WebSocket contract for event types, ticket TTL and allowed origins. Configure `WS_ALLOWED_ORIGINS` on the Go service for each deployed app origin as required by its actor policy.
