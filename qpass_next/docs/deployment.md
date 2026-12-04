# Deployment

Each app can be built and deployed independently from the shared pnpm monorepo. The Dockerfile uses Turbo prune to retain only the selected app and its workspace dependency graph, builds a Next standalone artifact, and runs that artifact as an unprivileged Node user.

```powershell
pnpm install --frozen-lockfile
pnpm dev:admin
pnpm dev:cashier
pnpm dev:display
```

For a selected standalone image:

```powershell
docker build -f deploy/Dockerfile --build-arg APP_NAME=admin --build-arg NEXT_PUBLIC_WS_URL=wss://api.example.com/api/v1/ws -t qms-admin .
```

Use `APP_NAME=cashier` or `APP_NAME=display` for the other apps. `NEXT_PUBLIC_WS_URL` is compiled into the app bundle and must be set when building. `APP_ORIGIN`, `INTERNAL_API_URL` and `SESSION_ENCRYPTION_KEY` are runtime secrets/settings; supply them through the deployment secret manager or the app-specific env file. Never put secrets in `NEXT_PUBLIC_*` variables or Docker build arguments.

The Compose file binds each app to loopback ports 3000, 3001 and 3002 and expects an existing external `qms` network. Put a reverse proxy or ingress in front, enable HTTPS, apply the app-specific Nginx configuration and configure Go's WebSocket origin allowlist. Do not expose the internal Next API or Go service directly to the public network without the intended edge controls.

The production runner is stateless. Use the same session key only among instances of the same app, and keep distinct production origins for admin, cashier and display. Deployments with multiple replicas must use shared external rate limiting at the edge for login and device activation endpoints.

Set one env file from `apps/<app>/.env.example` for local development. Generate a session key with:

```sh
node -e "console.log(require('node:crypto').randomBytes(32).toString('base64url'))"
```

See [integration testing](integration-testing.md) before enabling live queue tests. Use separate runtime secrets for each environment.
