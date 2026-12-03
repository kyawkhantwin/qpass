# Security Controls

- **Authentication**:
  - Staff accounts use Argon2id (`m=19456,t=2,p=1`, bounded concurrency semaphore, constant-time comparison) and HS256 JWTs with `sub`, `iss`, `aud`, `exp`, `iat`, `nbf`, `jti`, `actor_type`, `role`, `branch_id`, and `token_version`.
  - Every authenticated HTTP request and periodic WebSocket revalidation checks current user `is_active`, `token_version`, `role`, and `branch_id` (plus branch `is_active`) against PostgreSQL.
  - Kiosk and TV devices authenticate via `DEVICE_CREDENTIALS_FILE` Argon2id hashes and device revision HMAC checks.
- **Authorization & Branch Isolation**:
  - Static capability checks (`identity.Principal.Allows`) guard every route.
  - `ADMIN` cannot create/manage `ADMIN` or `SUPER_ADMIN` accounts or cross branch boundaries.
  - All branch-scoped queries filter by `branch_id` and composite foreign keys enforce branch consistency at the PostgreSQL layer.
  - Kiosk ticket lookup (`GET /api/v1/kiosk/tickets/{id}`) enforces creator device ownership.
- **Transport & Abuse Protections**:
  - Strict JSON decoding (`application/json`, `DisallowUnknownFields`, single object, bounded body size `HTTP_MAX_BODY_BYTES` -> `413 PAYLOAD_TOO_LARGE`).
  - Security headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`).
  - Exact `CORS_ALLOWED_ORIGINS` and `WS_ALLOWED_ORIGINS` allowlists (wildcards rejected at startup).
  - Bounded `golang.org/x/time/rate` rate limiters on login, device login, ticket generation, counter operations, reports, and WebSocket handshakes.
  - Sensitive credentials, tokens, and WebSocket ticket query strings are never logged.
