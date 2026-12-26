#!/bin/sh
set -eu
umask 077

cd "${1:-$HOME/deploy}"
for file in compose.yaml .env devices.json Caddyfile nginx; do
    test -e "$file"
done

backup_root="$HOME/qpass-backups"
mkdir -p -m 700 "$backup_root"
chmod 700 "$backup_root"
backup=$(mktemp -d "$backup_root/$(date -u +%Y%m%dT%H%M%SZ).XXXXXX")
printf 'Backup directory: %s\n' "$backup"
trap 'printf "Backup incomplete. Inspect %s\n" "$backup" >&2' EXIT

tar -cf "$backup/deploy.tar" compose.yaml .env devices.json Caddyfile nginx README.md
tar -tf "$backup/deploy.tar" > "$backup/deploy.contents"
for service in postgres backend admin cashier display; do
    container=$(docker compose ps -q "$service")
    test -n "$container"
    image=$(docker inspect --format '{{.Image}}' "$container")
    printf '%s %s\n' "$service" "$image"
    docker image inspect --format '{{json .RepoDigests}}' "$image"
done > "$backup/images.txt"

docker compose exec -T postgres pg_dump -w -U qpass -d qpass -Fc > "$backup/qpass.dump"
test -s "$backup/qpass.dump"
docker compose exec -T postgres pg_restore -l < "$backup/qpass.dump" > "$backup/qpass.contents"
docker compose exec -T postgres pg_restore -f /dev/null < "$backup/qpass.dump"
(
    cd "$backup"
    sha256sum deploy.tar qpass.dump images.txt > SHA256SUMS
    sha256sum -c SHA256SUMS
)
trap - EXIT
printf 'Backup checks passed: %s\n' "$backup"
