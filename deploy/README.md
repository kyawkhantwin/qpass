# QPass server deployment

Copy `compose.yaml` and `.env.example` to the server. Save the filled configuration as `.env` in the same directory. Place your existing backend device credential file at `DEVICE_CREDENTIALS_PATH` and ensure the backend container user can read it. Keep both files private.

Set the four image variables to images published by your build machine or CI. The backend image must include the API and migration executable from `qpass/Dockerfile`. Build each web image with its matching `APP_NAME` using `qpass_next/deploy/Dockerfile`. Set the build argument `NEXT_PUBLIC_WS_URL` to the public backend WebSocket URL, for example `wss://api.example.com/api/v1/ws`. Next.js embeds this value into browser code during the build.

Configure your HTTPS reverse proxy to route the public API and web origins to the loopback ports below. Enable WebSocket upgrades on the API route.

| Service | Loopback port |
| --- | --- |
| Go API | 8080 |
| Admin | 3000 |
| Cashier | 3001 |
| Display | 3002 |

Sign in to your image registry first if the images are private. Then run from the deployment directory:

```sh
docker compose pull
docker compose up -d
docker compose ps -a
```

Compose starts PostgreSQL, applies embedded migrations, then starts the API and web apps. The migration container should exit successfully. PostgreSQL persists in the `postgres-data` volume. For a fresh database, provision the initial administrator and branch using the existing backend seed command before signing in. Pair the TV display using its setup code from Admin.
