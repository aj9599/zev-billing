#!/bin/bash
# Installs or updates the mein-zev.ch portal on THIS Pi (only on the one Pi
# that hosts the portal, not on every ZEV Pi). See PORTAL.md.
#
#   sudo bash install-portal.sh                 install / rebuild + restart
#   sudo bash install-portal.sh <TUNNEL-TOKEN>  also connect the portal tunnel
#
# Safe to run again after every update.

set -e
if [ "$EUID" -ne 0 ]; then
    echo "Please run with sudo: sudo bash $0"
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ACTUAL_USER="${SUDO_USER:-$USER}"
DATA_DIR="/var/lib/mein-zev-portal"
ENV_FILE="/etc/mein-zev-portal.env"
BIN="$SCRIPT_DIR/backend/mein-zev-portal"
GO_ENV="env PATH=/usr/local/go/bin:/usr/bin:/bin GOTOOLCHAIN=local"

echo "==> Building the portal"
cd "$SCRIPT_DIR/backend"
sudo -u "$ACTUAL_USER" $GO_ENV CGO_ENABLED=1 go build -o mein-zev-portal ./cmd/portal

mkdir -p "$DATA_DIR"
chown "$ACTUAL_USER": "$DATA_DIR"
chmod 700 "$DATA_DIR"

if [ ! -f "$ENV_FILE" ]; then
    echo "==> Writing $ENV_FILE (please fill in)"
    cat > "$ENV_FILE" << 'ENVEOF'
# mein-zev.ch portal settings. After a change: sudo systemctl restart mein-zev-portal
PORTAL_ADDR=127.0.0.1:8095
PORTAL_DB=/var/lib/mein-zev-portal/portal.db
PORTAL_PUBLIC_URL=https://mein-zev.ch
PORTAL_BASE_DOMAIN=mein-zev.ch
# Your own e-mail (Google or e-mail login): always installer
PORTAL_INSTALLER_EMAILS=

# Firebase console > Project settings > General > "Your apps" (Web app)
FIREBASE_PROJECT_ID=
FIREBASE_API_KEY=
#FIREBASE_AUTH_DOMAIN=<project>.firebaseapp.com

# Cloudflare: API token with "Account > Cloudflare Tunnel > Edit" and
# "Zone > DNS > Edit" (zone mein-zev.ch). IDs are on the zone overview page.
CF_API_TOKEN=
CF_ACCOUNT_ID=
CF_ZONE_ID=
ENVEOF
    chmod 600 "$ENV_FILE"
    chown "$ACTUAL_USER": "$ENV_FILE"
fi

echo "==> systemd service"
cat > /etc/systemd/system/mein-zev-portal.service << SVCEOF
[Unit]
Description=mein-zev.ch portal
After=network-online.target
Wants=network-online.target

[Service]
User=$ACTUAL_USER
EnvironmentFile=$ENV_FILE
ExecStart=$BIN
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=full
ReadWritePaths=$DATA_DIR

[Install]
WantedBy=multi-user.target
SVCEOF
systemctl daemon-reload
systemctl enable mein-zev-portal >/dev/null
systemctl restart mein-zev-portal

# cloudflared for the portal's own tunnel (mein-zev.ch -> 127.0.0.1:8095)
if ! command -v cloudflared >/dev/null 2>&1; then
    bash "$SCRIPT_DIR/enable-portal-access.sh"
fi
if [ -n "$1" ]; then
    echo "==> Connecting the portal tunnel"
    cloudflared service uninstall >/dev/null 2>&1 || true
    cloudflared service install "$1"
fi

sleep 2
if systemctl is-active --quiet mein-zev-portal; then
    echo "Portal runs. Check: curl -s http://127.0.0.1:8095/healthz"
else
    echo "Portal did not start. Look at: journalctl -u mein-zev-portal -n 50"
    echo "(Most likely FIREBASE_PROJECT_ID / FIREBASE_API_KEY in $ENV_FILE are still empty.)"
fi
