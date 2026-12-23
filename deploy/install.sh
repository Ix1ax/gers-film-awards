#!/usr/bin/env bash
set -euo pipefail

stage=${1:?Usage: install.sh ROOT_ONLY_STAGING [--allow-incomplete]}
mode=${2:-}
id -u gers_awards >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin gers_awards
install -d -m 755 /opt/gers-awards/releases
install -d -m 700 /etc/gers-awards
install -d -m 700 /var/backups/gers-awards

systemctl enable --now postgresql
if [[ $(runuser -u postgres -- psql -Atqc "SELECT 1 FROM pg_roles WHERE rolname='gers_awards'") != 1 ]]; then
    runuser -u postgres -- createuser --no-createdb --no-createrole --no-superuser gers_awards
fi
if [[ $(runuser -u postgres -- psql -Atqc "SELECT 1 FROM pg_database WHERE datname='gers_awards'") != 1 ]]; then
    runuser -u postgres -- createdb -O gers_awards gers_awards
fi

release="/opt/gers-awards/releases/$(date -u +%Y%m%dT%H%M%SZ)-$$"
install -d -m 755 "$release/web"
tar -xzf "$stage/gers-awards-release.tar.gz" -C "$release"
chmod 755 "$release/gers-awards"
if [[ ! -e /etc/gers-awards/.env ]]; then
    install -m 600 "$stage/production.env" /etc/gers-awards/.env
fi

if [[ -f "$stage/seating.xlsx" ]]; then
    roster=$(mktemp /tmp/gers-roster.XXXXXX.xlsx)
    trap 'rm -f -- "$roster"' EXIT
    install -o gers_awards -g gers_awards -m 600 "$stage/seating.xlsx" "$roster"
    args=(import-roster "$roster")
    if [[ "$mode" == --allow-incomplete ]]; then args+=("$mode"); fi
    runuser -u gers_awards -- env "DATABASE_URL=host=/var/run/postgresql user=gers_awards dbname=gers_awards sslmode=disable" "$release/gers-awards" "${args[@]}"
fi

caddy validate --config "$release/Caddyfile" --adapter caddyfile
install -m 644 "$release/gers-awards.service" /etc/systemd/system/gers-awards.service
install -m 644 "$release/Caddyfile" /etc/caddy/Caddyfile
ln -sfn "$release" /opt/gers-awards/current

systemctl daemon-reload
systemctl enable gers-awards caddy
systemctl restart gers-awards
for _ in {1..20}; do
    if curl --silent --fail http://127.0.0.1:8080/api/healthz >/dev/null; then break; fi
    sleep 1
done
curl --silent --show-error --fail http://127.0.0.1:8080/api/healthz
systemctl reload-or-restart caddy
printf '\nRelease: %s\n' "$release"
