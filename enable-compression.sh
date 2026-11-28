#!/bin/bash
# Turns on nginx compression for the app's JavaScript, CSS and API answers.
# Debian's nginx.conf has "gzip on;" but only compresses HTML, so the
# browser downloaded the scripts uncompressed (about three times more data).
#
# Run once with: sudo bash enable-compression.sh
# The installer and update.sh call it too. Safe to run again.

if [ "$EUID" -ne 0 ]; then
    echo "Please run with sudo: sudo bash $0"
    exit 1
fi

CONF=/etc/nginx/conf.d/zev-billing-gzip.conf

if [ ! -d /etc/nginx/conf.d ]; then
    echo "nginx not found, nothing to do"
    exit 0
fi

# Only directives that are commented out in the default nginx.conf, so they
# don't clash with it.
cat > "$CONF" << 'GZIP_EOF'
# Written by ZEV Billing (enable-compression.sh). Safe to delete.
gzip_vary on;
gzip_proxied any;
gzip_comp_level 5;
gzip_min_length 1024;
gzip_types text/plain text/css text/javascript application/javascript application/json application/manifest+json image/svg+xml;
GZIP_EOF

if nginx -t 2>/dev/null; then
    systemctl reload nginx 2>/dev/null || systemctl restart nginx
    echo "✓ nginx compression enabled"
else
    rm -f "$CONF"
    echo "⚠️  nginx rejected the compression settings (already set elsewhere?), left unchanged"
    nginx -t
fi
