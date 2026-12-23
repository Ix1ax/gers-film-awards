#!/usr/bin/env bash
set -euo pipefail

binary=${1:-/opt/gers-awards/current/gers-awards}
runner=${2:-/opt/gers-awards/current/gers-loadtest}
if runuser -u postgres -- psql -Atqc "SELECT 1 FROM pg_database WHERE datname='gers_awards_loadtest'" | grep -q '^1$'; then
    echo 'Load-test database already exists. Inspect it before starting a new test.' >&2
    exit 1
fi
runuser -u postgres -- createdb -O gers_awards gers_awards_loadtest
db='host=/var/run/postgresql user=gers_awards dbname=gers_awards_loadtest sslmode=disable'
test_password=$(openssl rand -hex 20)
runuser -u gers_awards -- env "DATABASE_URL=$db" APP_ORIGIN=http://127.0.0.1:8080 LISTEN_ADDR=127.0.0.1:18080 ADMIN_LOGIN=load-owner "ADMIN_PASSWORD=$test_password" "$binary" >/tmp/gers-awards-loadtest.log 2>&1 &
server_pid=$!
trap 'kill "$server_pid" 2>/dev/null || true; wait "$server_pid" 2>/dev/null || true; runuser -u postgres -- dropdb --if-exists gers_awards_loadtest' EXIT
for _ in {1..20}; do
    if curl --silent --fail http://127.0.0.1:18080/api/healthz >/dev/null; then break; fi
    sleep 1
done
curl --silent --show-error --fail http://127.0.0.1:18080/api/healthz >/dev/null
runuser -u gers_awards -- env "DATABASE_URL=$db" "$runner"
