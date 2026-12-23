#!/usr/bin/env bash
set -euo pipefail
umask 077
install -d -m 700 /var/backups/gers-awards
dump="/var/backups/gers-awards/gers-awards-$(date -u +%Y%m%dT%H%M%SZ).dump"
runuser -u postgres -- pg_dump -Fc gers_awards >"$dump"
pg_restore --list "$dump" >/dev/null
printf '%s\n' "$dump"
