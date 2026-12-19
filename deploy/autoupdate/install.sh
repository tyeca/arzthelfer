#!/usr/bin/env bash
# One-time setup of automatic updates (run as root on the VPS):
#   cd /opt/arzthelfer && git pull && sudo bash deploy/autoupdate/install.sh
# Afterwards every merge into main reaches the server within ~5 minutes plus
# build time. Status: systemctl list-timers arzthelfer-update.timer
# Log: journalctl -u arzthelfer-update -n 100     Turn off: systemctl disable --now arzthelfer-update.timer
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "please run with sudo"; exit 1; }

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
chmod +x "$REPO/deploy/autoupdate/update.sh"

cat > /etc/systemd/system/arzthelfer-update.service <<UNIT
[Unit]
Description=Arzthelfer AI: update from GitHub
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=$REPO/deploy/autoupdate/update.sh
TimeoutStartSec=45min
Nice=10
UNIT

cat > /etc/systemd/system/arzthelfer-update.timer <<UNIT
[Unit]
Description=Arzthelfer AI: check GitHub for updates every 5 minutes

[Timer]
OnBootSec=5min
OnUnitActiveSec=5min
Persistent=true

[Install]
WantedBy=timers.target
UNIT

mkdir -p /var/lib/arzthelfer-update
touch /var/lib/arzthelfer-update/force   # first run rebuilds everything once
systemctl daemon-reload
systemctl enable --now arzthelfer-update.timer
systemctl start --no-block arzthelfer-update.service
echo "Automatic updates are on. The first update is running in the background (10-15 minutes)."
echo "Follow it:  journalctl -u arzthelfer-update -f   (Ctrl+C only stops watching)"
