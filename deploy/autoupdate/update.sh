#!/usr/bin/env bash
# Automatic update of the VPS from GitHub (run by the systemd timer
# arzthelfer-update.timer every 5 minutes, see install.sh).
#
# The server only pulls: it fetches main from GitHub, and if there is a new
# commit, rebuilds the images one by one (the VPS is small) and restarts the
# services. Nobody needs SSH access for updates. .env is not in git and is
# never touched. Log: journalctl -u arzthelfer-update -n 100
set -euo pipefail

# git reset below may replace this very file; bash reads scripts while
# running, so run from a private copy.
if [ -z "${ARZ_UPDATE_COPY:-}" ]; then
  REPO="$(cd "$(dirname "$0")/../.." && pwd)"
  copy="$(mktemp)"
  cp "$0" "$copy"
  ARZ_UPDATE_COPY="$copy" ARZ_REPO="$REPO" exec bash "$copy"
fi
trap 'rm -f "$ARZ_UPDATE_COPY"' EXIT
REPO="$ARZ_REPO"
STATE=/var/lib/arzthelfer-update
cd "$REPO"
mkdir -p "$STATE"

# Never run twice at the same time.
exec 9>"$STATE/lock"
flock -n 9 || { echo "update already running"; exit 0; }

git fetch -q origin main
local_rev="$(git rev-parse HEAD)"
remote_rev="$(git rev-parse origin/main)"
force=0
[ -f "$STATE/force" ] && force=1
if [ "$local_rev" = "$remote_rev" ] && [ "$force" = 0 ]; then
  exit 0
fi

echo "updating ${local_rev:0:7} -> ${remote_rev:0:7}"
# The server keeps no code changes of its own: take main exactly as on GitHub.
git reset -q --hard origin/main

D=(docker compose -f deploy/docker-compose.nginx.yml --env-file .env --profile tools)
for s in migrate api worker scheduler web site booking admin; do
  echo "build $s"
  nice -n 10 "${D[@]}" build -q "$s"
done
# migrate runs first (depends_on); api waits for running calls to finish.
"${D[@]}" up -d --remove-orphans api worker scheduler web site booking

# Keep the disk from filling up with old images and build cache.
docker image prune -f >/dev/null
docker builder prune -f --filter until=72h >/dev/null

sleep 10
if curl -fsS -m 5 http://127.0.0.1:8090/healthz >/dev/null; then
  echo "update ok: $(git log -1 --format='%h %s')"
else
  echo "WARNING: api health check failed after update" >&2
fi
rm -f "$STATE/force"
