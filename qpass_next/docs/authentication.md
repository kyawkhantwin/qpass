# Authentication and backend forwarding

Staff sign in through the Go API via the same-origin Next.js BFF. The BFF seals the Go access token, principal and a random CSRF token into an authenticated, encrypted `HttpOnly` cookie. The cookie is `Secure`, `SameSite=Lax`, host-only and uses the `__Host-` prefix in production. Its expiry is capped at the Go access-token expiry. Tokens are never returned to browser JavaScript or stored in web storage.

Mutating requests require the app's exact configured `APP_ORIGIN` and the session's CSRF header. Each app forwards only explicitly allowlisted methods and paths, validates query/body data and validates Go responses against shared schemas. The BFF checks branch scope before forwarding. The Go API remains responsible for final authentication and authorization.

The display activation form accepts the provisioned installer setup code and exchanges it through the backend. The frontend does not create device credentials or implement pairing. On logout, password change or upstream `401`, clear the session and remove client query data.

## Required server settings

- `APP_ORIGIN`: the exact public origin for that app, with no path or trailing slash.
- `INTERNAL_API_URL`: the Go API origin reachable from the Next.js server, with no path.
- `SESSION_ENCRYPTION_KEY`: a fresh 32-byte base64url secret (43 unpadded characters). Keep it private and rotate through a planned sign-out event.

`NEXT_PUBLIC_WS_URL` is public configuration and is used only for the WebSocket destination. It must contain no credentials, query, fragment or untrusted host input. The backend still validates the single-use ticket and WebSocket origin.
