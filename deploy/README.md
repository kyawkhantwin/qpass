# QPass production deployment (`utsmyanmar.com`)

## Domains & routing

All web portals proxy server-side API calls to `backend:8080` over the internal Docker network, while `api-qpass.utsmyanmar.com` is exposed publicly for browser WebSockets (`wss://api-qpass.utsmyanmar.com/api/v1/ws`) and the Android kiosk app (`https://api-qpass.utsmyanmar.com`).

| Public hostname | Loopback port | Service | Purpose |
| --- | --- | --- | --- |
| `admin-qpass.utsmyanmar.com` | `127.0.0.1:3000` | `admin` | Admin Portal |
| `cashier-qpass.utsmyanmar.com` | `127.0.0.1:3001` | `cashier` | Cashier Counter Workspace |
| `display-qpass.utsmyanmar.com` | `127.0.0.1:3002` | `display` | TV Queue Display |
| `api-qpass.utsmyanmar.com` | `127.0.0.1:8080` | `backend` | Go API (Android Kiosk) & WebSocket (`/api/v1/ws`) |

Point DNS `A`/`AAAA` records for all four hostnames to the server before issuing TLS certificates.

## Container images (`register.utsmyanmar.com`)

`.env` is configured to pull:

- `register.utsmyanmar.com/qpass-backend:1.6.0`
- `register.utsmyanmar.com/qpass-admin:1.6.0`
- `register.utsmyanmar.com/qpass-cashier:1.6.0`
- `register.utsmyanmar.com/qpass-display:1.6.3`

Build and publish the release from the repository root:

```sh
docker build --platform linux/amd64 -t register.utsmyanmar.com/qpass-backend:1.6.0 ./qpass
docker push register.utsmyanmar.com/qpass-backend:1.6.0

for app in admin cashier; do
  docker build --platform linux/amd64 -f qpass_next/deploy/Dockerfile \
    --build-arg APP_NAME="$app" \
    -t "register.utsmyanmar.com/qpass-$app:1.6.0" ./qpass_next
  docker push "register.utsmyanmar.com/qpass-$app:1.6.0"
done

docker build --platform linux/amd64 -f qpass_next/deploy/Dockerfile \
  --build-arg APP_NAME=display \
  -t register.utsmyanmar.com/qpass-display:1.6.3 ./qpass_next
docker push register.utsmyanmar.com/qpass-display:1.6.3
```

## Server setup

1. Copy `compose.yaml`, `.env`, and `devices.json` to the deployment directory on the server (e.g., `/opt/qpass`). Keep `.env` and `devices.json` private:

   ```sh
   chmod 600 .env
   chmod 644 devices.json   # or chown 100:101 devices.json && chmod 400 devices.json
   ```

2. Configure your HTTPS reverse proxy on the host using either:
   - **Caddy (automatic Let's Encrypt HTTPS)**: copy `Caddyfile` to `/etc/caddy/Caddyfile` and reload Caddy (`sudo systemctl reload caddy`).
   - **Nginx**: copy `nginx/qpass.conf` to `/etc/nginx/sites-available/qpass.conf`, enable it, issue certificates with Certbot for the four hostnames, and reload Nginx (`sudo nginx -t && sudo systemctl reload nginx`).

3. Sign in to the private registry and start the stack:

   ```sh
   docker login register.utsmyanmar.com
   docker compose pull
   docker compose up -d
   docker compose ps -a
   ```

   Compose starts PostgreSQL, runs `qms-migrate up` (`migrate` should exit `0`), then starts `backend`, `admin`, `cashier`, and `display`.

## Initial bootstrap

1. Create the initial `SUPER_ADMIN` user (password must be 12–128 characters, supplied on stdin):

   ```sh
   printf '%s\n' 'YOUR_STRONG_ADMIN_PASSWORD' | docker compose exec -T backend /app/qms-seed admin
   ```

2. Sign in at `https://admin-qpass.utsmyanmar.com` to create a branch, services, counters, and users.
3. Pair TV displays at `https://display-qpass.utsmyanmar.com` using pairing codes generated in Admin.
4. For Android Kiosk devices (`KIOSK`), generate an Argon2id secret hash (12–128 characters) and add the device entry to `devices.json`, then restart `backend`:

   ```sh
   printf '%s\n' 'YOUR_KIOSK_SECRET' | docker compose exec -T backend /app/qms-seed hash-device
   ```

   Example `devices.json`:

   ```json
   {
     "devices": [
       {
         "id": "kiosk-main-01",
         "type": "KIOSK",
         "branch_id": "<branch-uuid>",
         "secret_hash": "<argon2id-hash>",
         "is_active": true
       }
     ]
   }
   ```

   ```sh
   docker compose restart backend
   ```
