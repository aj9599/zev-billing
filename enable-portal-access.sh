#!/bin/bash
# Installs cloudflared (Cloudflare's tunnel program) system-wide.
#
# Normally not needed: the ZEV app downloads cloudflared by itself the first
# time it is paired with mein-zev.ch. Use this if that download fails
# (Settings > Fernzugriff then shows "cloudflared fehlt").
#
#   sudo bash enable-portal-access.sh

set -e
if [ "$EUID" -ne 0 ]; then
    echo "Please run with sudo: sudo bash $0"
    exit 1
fi

if command -v cloudflared >/dev/null 2>&1; then
    echo "cloudflared is already installed: $(cloudflared --version 2>/dev/null | head -1)"
    exit 0
fi

case "$(dpkg --print-architecture)" in
    arm64) ARCH=arm64 ;;
    armhf) ARCH=armhf ;;
    amd64) ARCH=amd64 ;;
    *) echo "Unsupported architecture: $(dpkg --print-architecture)"; exit 1 ;;
esac

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
echo "==> Downloading cloudflared ($ARCH)"
curl -fsSL -o "$TMP/cloudflared.deb" "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-$ARCH.deb"
dpkg -i "$TMP/cloudflared.deb"
echo "Done: $(cloudflared --version | head -1)"
echo "Restart the app so it picks it up: sudo systemctl restart zev-billing"
