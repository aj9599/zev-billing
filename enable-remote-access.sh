#!/bin/bash
# Makes ZEV Billing reachable from outside under your own DynDNS name with
# HTTPS (free Let's Encrypt certificate), e.g. https://meinhaus.ddns.net
#
# Before you run it (see REMOTE_ACCESS.md):
#   1. A DynDNS name that points to your home (set up in the router).
#   2. Port forwarding in the router: TCP 80 and 443 -> this Raspberry Pi.
#
# Run:     sudo bash enable-remote-access.sh meinhaus.ddns.net du@example.ch
# Undo:    sudo bash enable-remote-access.sh --remove
#
# What it does:
#   - gets a certificate from Let's Encrypt (renews itself every ~60 days)
#   - serves the app on https://<name> with the same pages and API
#   - limits login attempts in nginx (on top of the app's own lockout)
#   - leaves http://<local IP> unchanged, so devices at home (Loxone,
#     webhooks, bookmarks) keep working
# Safe to run again.

set -e

SITE=/etc/nginx/sites-available/zev-billing-remote
LIMITS=/etc/nginx/conf.d/zev-billing-limits.conf
WEBROOT=/var/www/letsencrypt

if [ "$EUID" -ne 0 ]; then
    echo "Bitte mit sudo starten: sudo bash $0 $*"
    exit 1
fi

if [ "$1" = "--remove" ]; then
    rm -f /etc/nginx/sites-enabled/zev-billing-remote "$SITE" "$LIMITS"
    nginx -t && systemctl reload nginx
    echo "✓ Zugriff von aussen ausgeschaltet. Bitte auch die Port-Weiterleitung im Router löschen."
    exit 0
fi

DOMAIN="$1"
EMAIL="$2"
if [ -z "$DOMAIN" ] || [ -z "$EMAIL" ]; then
    echo "Aufruf: sudo bash $0 <dyndns-name> <e-mail>"
    echo "Beispiel: sudo bash $0 meinhaus.ddns.net du@example.ch"
    exit 1
fi
if ! [[ "$DOMAIN" =~ ^[A-Za-z0-9.-]+\.[A-Za-z]{2,}$ ]]; then
    echo "«$DOMAIN» sieht nicht wie ein Domain-Name aus."
    exit 1
fi

MAIN=/etc/nginx/sites-available/zev-billing
if [ ! -f "$MAIN" ]; then
    echo "nginx-Konfiguration $MAIN nicht gefunden. Ist ZEV Billing installiert?"
    exit 1
fi

# Take app folder and backend port from the existing local config.
DIST=$(grep -m1 -oP '^\s*root\s+\K[^;]+(?=;)' "$MAIN")
BACKEND=$(grep -m1 -oP 'proxy_pass\s+\Khttp://[^;/]+' "$MAIN")
if [ -z "$DIST" ] || [ -z "$BACKEND" ]; then
    echo "Konnte App-Ordner oder Backend-Port nicht aus $MAIN lesen."
    exit 1
fi
echo "App-Ordner: $DIST"
echo "Backend:    $BACKEND"

# Check that the name points to this home (warning only: some routers
# resolve differently from inside).
PUBLIC_IP=$(curl -s -4 --max-time 10 https://api.ipify.org || true)
DNS_IP=$(getent ahostsv4 "$DOMAIN" | awk 'NR==1{print $1}')
if [ -z "$DNS_IP" ]; then
    echo "⚠️  $DOMAIN ist im DNS (noch) nicht bekannt. DynDNS im Router eingerichtet?"
    exit 1
fi
if [ -n "$PUBLIC_IP" ] && [ "$DNS_IP" != "$PUBLIC_IP" ]; then
    echo "⚠️  $DOMAIN zeigt auf $DNS_IP, deine öffentliche IP ist $PUBLIC_IP."
    echo "    Falls das nicht stimmt, schlägt das Zertifikat fehl. Weiter in 5 s ..."
    sleep 5
fi

echo "Installiere certbot ..."
apt-get update -qq
apt-get install -y -qq certbot >/dev/null

mkdir -p "$WEBROOT"

# Login throttle per IP (http context). The app also locks an IP out after
# repeated wrong passwords; this stops floods before they reach it.
cat > "$LIMITS" << 'EOF'
# Written by ZEV Billing (enable-remote-access.sh). Safe to delete.
limit_req_zone $binary_remote_addr zone=zev_login:10m rate=10r/m;
limit_req_status 429;
EOF

# Step 1: plain HTTP for the name, only so Let's Encrypt can check it.
cat > "$SITE" << EOF
# Written by ZEV Billing (enable-remote-access.sh).
server {
    listen 80;
    server_name $DOMAIN;
    location /.well-known/acme-challenge/ { root $WEBROOT; }
    location / { return 301 https://\$host\$request_uri; }
}
EOF
ln -sf "$SITE" /etc/nginx/sites-enabled/zev-billing-remote
nginx -t
systemctl reload nginx

echo "Hole Zertifikat für $DOMAIN ..."
if ! certbot certonly --webroot -w "$WEBROOT" -d "$DOMAIN" \
        --email "$EMAIL" --agree-tos --non-interactive --keep-until-expiring \
        --deploy-hook "systemctl reload nginx"; then
    echo
    echo "⚠️  Zertifikat fehlgeschlagen. Häufige Gründe:"
    echo "    - Port 80 ist im Router nicht auf diesen Pi weitergeleitet"
    echo "    - der DynDNS-Name zeigt (noch) nicht auf deine Adresse"
    echo "    Danach einfach nochmals starten."
    exit 1
fi

CERT=/etc/letsencrypt/live/$DOMAIN

# Step 2: the app itself over HTTPS.
cat > "$SITE" << EOF
# Written by ZEV Billing (enable-remote-access.sh). Remove with:
#   sudo bash enable-remote-access.sh --remove
server {
    listen 80;
    server_name $DOMAIN;
    location /.well-known/acme-challenge/ { root $WEBROOT; }
    location / { return 301 https://\$host\$request_uri; }
}

server {
    listen 443 ssl;
    http2 on;
    server_name $DOMAIN;

    ssl_certificate     $CERT/fullchain.pem;
    ssl_certificate_key $CERT/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_session_cache shared:zev_ssl:5m;

    add_header Strict-Transport-Security "max-age=31536000" always;
    add_header X-Content-Type-Options nosniff always;
    add_header X-Frame-Options SAMEORIGIN always;
    add_header Referrer-Policy same-origin always;

    client_max_body_size 20m;

    location / {
        root $DIST;
        try_files \$uri \$uri/ /index.html;

        location ~* \.(js|css|png|jpg|jpeg|gif|ico|svg|woff|woff2|ttf|eot)$ {
            expires 1y;
            add_header Cache-Control "public, immutable";
            add_header Strict-Transport-Security "max-age=31536000" always;
        }
    }

    # Offline helper and app description must never be cached long,
    # otherwise phones keep an old version after an update.
    location = /sw.js                { root $DIST; add_header Cache-Control "no-cache"; }
    location = /registerSW.js        { root $DIST; add_header Cache-Control "no-cache"; }
    location = /manifest.webmanifest { root $DIST; add_header Cache-Control "no-cache"; default_type application/manifest+json; }
    location = /index.html           { root $DIST; add_header Cache-Control "no-cache"; }
    location = /version.json         { root $DIST; add_header Cache-Control "no-store"; }

    # Logins: at most 10 tries per minute per address.
    location = /api/auth/login {
        limit_req zone=zev_login burst=5 nodelay;
        proxy_pass $BACKEND;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto https;
    }
    location = /api/portal/login {
        limit_req zone=zev_login burst=5 nodelay;
        proxy_pass $BACKEND;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto https;
    }

    location /api/ {
        proxy_pass $BACKEND;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection 'upgrade';
        proxy_set_header Host \$host;
        proxy_cache_bypass \$http_upgrade;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto https;
        proxy_connect_timeout 300s;
        proxy_send_timeout 300s;
        proxy_read_timeout 300s;
    }

    location /ws {
        proxy_pass $BACKEND;
        proxy_http_version 1.1;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
    }
}
EOF

# Older nginx (before 1.25.1) doesn't know "http2 on;": use the old form.
if ! nginx -t 2>/dev/null; then
    sed -i -e '/^\s*http2 on;$/d' -e 's/listen 443 ssl;/listen 443 ssl http2;/' "$SITE"
fi
nginx -t
systemctl reload nginx

echo
echo "✓ Fertig: https://$DOMAIN"
echo "  Das Zertifikat erneuert sich automatisch."
echo "  Zuhause weiter auch unter http://$(hostname -I | awk '{print $1}') erreichbar."
echo "  Wichtig: starke Passwörter für alle Admin-Benutzer verwenden."
