# Shwe Bank QPASS deployment

The server uses `/root/deploy`, Compose project `qpass`, and PostgreSQL 17. The supplied deployment runs backend 1.6.0, admin and cashier 1.5.0, and display 1.6.3 from `register.utsmyanmar.com`. Record the actual running digests before choosing rollback references.

## Back up the existing deployment

The project contains a [copy of the supplied production Compose file](baseline-shwe-bank/compose.yaml) and a [redacted baseline environment](baseline-shwe-bank/.env.example). These files document the previous deployment. Keep using the server's private `.env` and actual device and proxy files when taking the complete backup. Relative bind mounts in the baseline Compose file are intended to resolve from `/root/deploy` when used for rollback.

Transfer `backup-shwe-bank.sh` to the server and run `sh /root/deploy/backup-shwe-bank.sh`. The script saves Compose, the private environment, device credentials, both proxy configurations, running image digests and a PostgreSQL custom archive under `/root/qpass-backups`. It checks the archive listing, reads the dump through pg_restore and verifies checksums. Rehearse restoration on an isolated PostgreSQL 17 instance before changing production. See [pg_restore](https://www.postgresql.org/docs/17/app-pgrestore.html).

Treat the pasted PostgreSQL password, JWT secret and three session keys as exposed. Coordinate their rotation separately. Update PostgreSQL and its client credentials together. JWT and session key changes can require users and devices to authenticate again. Keep backups restricted and retain a protected off-host copy.

## Stage the new configuration

Stage the repository's [compose.yaml](compose.yaml) and [nats.conf](nats.conf) together in a private directory on the server. Preserve the active environment values, device file path, proxy config and localhost port bindings. Keep project name `qpass` and volume key `postgres-data` when applying from `/root/deploy`.

Set `REALTIME_TRANSPORT=local` in the staged environment. Keep the admin and cashier image references. Set the backend and display references to confirmed registry digests built from the updated source. The existing tags are baseline images. Check the candidate configuration with `docker compose --env-file .env -f compose.yaml config -q` from the staging directory.

After approval, place the candidate files in `/root/deploy` and follow the migration and verification sequence in the [JetStream runbook](JETSTREAM.md). Start in local mode. For a later shadow trial, create a fresh private `NATS_PASSWORD` and start the `messaging` profile. The existing Caddy or nginx routes continue to serve the same API and WebSocket addresses.

## Roll back

Follow the [JetStream runbook](JETSTREAM.md) for transport rollback or application rollback. Use the recorded image digests and the backed-up configuration, accounting for any credential rotation since backup. Keep the current PostgreSQL volume and additive migrations. Reserve restoring the database archive for separately authorized data recovery.
