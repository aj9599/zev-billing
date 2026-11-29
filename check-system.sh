#!/bin/bash
# Checks that a ZEV Billing installation is complete and up to date.
# It only reads and changes nothing. Run it on the Pi:
#
#   bash check-system.sh          (most checks)
#   sudo bash check-system.sh     (also checks the nginx config)
#
# Or straight from GitHub:
#   curl -fsSL https://raw.githubusercontent.com/aj9599/zev-billing/main/check-system.sh | bash

OK=0; WARN=0; FAIL=0
ok()   { echo "  ✓ $1"; OK=$((OK+1)); }
warn() { echo "  ! $1"; WARN=$((WARN+1)); }
fail() { echo "  ✗ $1"; FAIL=$((FAIL+1)); }
fix()  { echo "      → $1"; }
section() { echo ""; echo "== $1"; }

UNIT=/etc/systemd/system/zev-billing.service

# ------------------------------------------------------------------ install
section "Installation"
if [ -f "$UNIT" ]; then
    BACKEND_DIR=$(sed -n 's/^WorkingDirectory=//p' "$UNIT" | head -1)
    INSTALL_DIR=$(dirname "$BACKEND_DIR")
    SERVICE_USER=$(sed -n 's/^User=//p' "$UNIT" | head -1)
    ok "Dienst eingerichtet: $INSTALL_DIR (Benutzer ${SERVICE_USER:-root})"
else
    INSTALL_DIR="$HOME/zev-billing"; BACKEND_DIR="$INSTALL_DIR/backend"
    fail "Kein Dienst zev-billing gefunden ($UNIT)"
    fix "ZEV Billing ist nicht installiert: sudo ./install.sh"
fi
DB="$BACKEND_DIR/zev-billing.db"

if [ -d "$INSTALL_DIR/.git" ]; then
    GIT="git -C $INSTALL_DIR -c safe.directory=$INSTALL_DIR"
    LOCAL_VERSION=$(cat "$INSTALL_DIR/VERSION" 2>/dev/null || echo "?")
    LOCAL_BUILD=$($GIT rev-list --count HEAD 2>/dev/null)
    ok "Installierte Version $LOCAL_VERSION (Build $LOCAL_BUILD)"
    # ls-remote and curl only read: nothing is written into the git folder,
    # so running this with sudo can't leave root-owned files behind.
    REMOTE_HEAD=$(timeout 20 $GIT ls-remote origin refs/heads/main 2>/dev/null | cut -f1)
    if [ -n "$REMOTE_HEAD" ]; then
        REMOTE_VERSION=$(curl -fsS -m 10 https://raw.githubusercontent.com/aj9599/zev-billing/main/VERSION 2>/dev/null)
        if [ "$REMOTE_HEAD" = "$($GIT rev-parse HEAD 2>/dev/null)" ]; then
            ok "Auf dem neusten Stand (GitHub: ${REMOTE_VERSION:-$LOCAL_VERSION})"
        else
            warn "Auf GitHub gibt es eine neuere Version (${REMOTE_VERSION:-?})"
            fix "In der App: Protokolle › «Nach Updates suchen» und Update starten"
        fi
    else
        warn "GitHub nicht erreichbar, Update-Stand nicht geprüft"
    fi
    if [ -n "$($GIT status --porcelain --untracked-files=no 2>/dev/null)" ]; then
        warn "Dateien im Programmordner wurden von Hand geändert (Update kann daran scheitern)"
        fix "Anzeigen mit: git -C $INSTALL_DIR status"
    fi
    BIN="$BACKEND_DIR/zev-billing"
    if [ -f "$BIN" ]; then
        NEWEST_GO=$(find "$BACKEND_DIR" -name '*.go' ! -name '*_test.go' -newer "$BIN" 2>/dev/null | head -1)
        if [ -n "$NEWEST_GO" ]; then
            fail "Programm ist älter als der Quellcode (Update nicht fertig gebaut)"
            fix "Update in der App nochmals starten"
        else
            ok "Programm ist frisch gebaut"
        fi
    else
        fail "Programmdatei fehlt: $BIN"
    fi
    if [ -f "$INSTALL_DIR/frontend/dist/index.html" ]; then
        if [ -n "$(find "$INSTALL_DIR/frontend/src" -newer "$INSTALL_DIR/frontend/dist/index.html" -type f 2>/dev/null | head -1)" ]; then
            fail "Oberfläche ist älter als der Quellcode (Update nicht fertig gebaut)"
            fix "Update in der App nochmals starten"
        else
            ok "Oberfläche ist frisch gebaut"
        fi
    else
        fail "Oberfläche fehlt (frontend/dist)"
    fi
else
    fail "Kein Programmordner mit git unter $INSTALL_DIR"
fi

# ------------------------------------------------------------------ service
section "Dienst"
if systemctl is-active --quiet zev-billing 2>/dev/null; then
    SINCE=$(systemctl show zev-billing -p ActiveEnterTimestamp --value 2>/dev/null)
    ok "zev-billing läuft (seit $SINCE)"
else
    fail "zev-billing läuft nicht"
    fix "Starten: sudo systemctl restart zev-billing ; Fehler ansehen: journalctl -u zev-billing -n 50"
fi
# App updates end the process on purpose (exit 0) and systemd restarts it, so
# count only real crashes: non-zero exit, signal or core dump.
CRASHES=$(journalctl -u zev-billing --since "-24h" --no-pager 2>/dev/null | grep -c -E "Main process exited, code=(killed|dumped)|Main process exited, code=exited, status=[1-9]")
if [ "${CRASHES:-0}" -gt 0 ]; then
    warn "Dienst ist in den letzten 24 Std. ${CRASHES}-mal abgestürzt"
    fix "journalctl -u zev-billing --since -24h | grep -B20 'Main process exited'"
fi
ERRORS=$(journalctl -u zev-billing --since "-1h" --no-pager 2>/dev/null | grep -c -E "panic|FATAL|Migration .*failed|migration .*failed")
if [ "${ERRORS:-0}" -gt 0 ]; then
    warn "$ERRORS schwere Fehler im Log der letzten Stunde"
    fix "journalctl -u zev-billing --since -1h | grep -E 'panic|FATAL|failed'"
fi

# The port the service really uses comes from its unit (SERVER_PORT),
# .zev-config is only the installer's copy.
PORT=$(systemctl show zev-billing -p Environment --value 2>/dev/null | grep -o -E 'SERVER_PORT=[0-9]+' | cut -d= -f2)
[ -z "$PORT" ] && PORT=$(grep -h -o -E 'BACKEND_PORT=[0-9]+' "$INSTALL_DIR/.zev-config" 2>/dev/null | head -1 | cut -d= -f2)
PORT=${PORT:-8080}
ANSWER=""
for i in 1 2 3; do
    if curl -fsS -m 10 "http://127.0.0.1:$PORT/api/health" >/dev/null 2>&1; then ANSWER=yes; break; fi
    sleep 3
done
if [ -n "$ANSWER" ]; then
    ok "Programm antwortet (Port $PORT)"
else
    fail "Programm antwortet nicht auf Port $PORT"
    LISTEN=$(ss -tlnp 2>/dev/null | grep '"zev-billing"' | awk '{print $4}' | sed 's/.*://' | sort -u | tr '\n' ' ')
    if [ -n "$LISTEN" ]; then
        fix "zev-billing hört auf Port(s): $LISTEN"
    else
        fix "zev-billing hört auf keinem Port, Log ansehen: journalctl -u zev-billing -n 100"
    fi
fi

# ------------------------------------------------------------------ database
section "Datenbank"
if [ ! -f "$DB" ]; then
    fail "Datenbank fehlt: $DB"
else
    SIZE=$(du -h "$DB" | cut -f1)
    ok "Datenbank vorhanden ($SIZE)"
    q() {
        if command -v sqlite3 >/dev/null 2>&1; then
            sqlite3 -readonly "$DB" "$1" 2>/dev/null
        else
            python3 - "$DB" "$1" 2>/dev/null <<'PY'
import sqlite3, sys
con = sqlite3.connect("file:" + sys.argv[1] + "?mode=ro", uri=True)
for row in con.execute(sys.argv[2]):
    print("|".join("" if v is None else str(v) for v in row))
PY
        fi
    }
    if [ -z "$(q 'SELECT 1')" ]; then
        warn "Datenbank kann nicht gelesen werden (sqlite3 und python3 fehlen oder keine Rechte)"
    else
        CHECK=$(q 'PRAGMA quick_check' | head -1)
        if [ "$CHECK" = "ok" ]; then ok "Datenbank ist unbeschädigt"; else fail "Datenbank meldet: $CHECK"; fi

        # Every versioned migration in the installed code must be recorded.
        MIGRATIONS_GO="$BACKEND_DIR/database/migrations.go"
        EXPECTED=$(grep -o -E 'runVersioned\(db, "[0-9]{4}_[a-z0-9_]+"' "$MIGRATIONS_GO" 2>/dev/null | sed -E 's/.*"(.*)"/\1/' | sort -u)
        APPLIED=$(q 'SELECT version FROM schema_migrations' | sort -u)
        MISSING=$(comm -23 <(echo "$EXPECTED") <(echo "$APPLIED") | grep -v '^$')
        TOTAL=$(echo "$EXPECTED" | grep -c .)
        if [ "$TOTAL" -eq 0 ]; then
            warn "Liste der Datenbank-Updates nicht gefunden"
        elif [ -z "$MISSING" ]; then
            LAST=$(echo "$EXPECTED" | tail -1)
            ok "Alle $TOTAL Datenbank-Updates angewendet (zuletzt $LAST)"
        else
            fail "Datenbank-Updates fehlen: $(echo $MISSING)"
            fix "Dienst neu starten (wendet sie an): sudo systemctl restart zev-billing"
            fix "Bleibt es so: journalctl -u zev-billing | grep -i migration"
        fi

        IDX=$(q "SELECT name FROM sqlite_master WHERE type='index' AND name='idx_meter_readings_unique_instant'")
        if [ -n "$IDX" ]; then ok "Doppelte Zählerstände sind ausgeschlossen"; else fail "Schutz gegen doppelte Zählerstände fehlt"; fi

        DUPES=$(q "SELECT COUNT(*) FROM (SELECT 1 FROM meter_readings GROUP BY meter_id, datetime(reading_time) HAVING COUNT(*) > 1)")
        if [ "${DUPES:-0}" = "0" ]; then ok "Keine doppelten Zählerstände"; else fail "$DUPES doppelte Zählerstände"; fi

        LAST_READING=$(q "SELECT MAX(reading_time) FROM meter_readings")
        if [ -n "$LAST_READING" ]; then
            AGE=$(q "SELECT CAST((julianday('now') - julianday(MAX(reading_time))) * 1440 AS INTEGER) FROM meter_readings")
            if [ -n "$AGE" ] && [ "$AGE" -le 60 ] 2>/dev/null; then
                ok "Zähler liefern Daten (letzter Wert vor $AGE Min.)"
            else
                warn "Letzter Zählerstand ist älter als eine Stunde ($LAST_READING)"
            fi
        else
            warn "Noch keine Zählerstände (bei einer neuen Anlage normal)"
        fi
    fi
fi

# ------------------------------------------------------------------ web server
section "Webserver"
if systemctl is-active --quiet nginx 2>/dev/null; then ok "nginx läuft"; else fail "nginx läuft nicht"; fix "sudo systemctl restart nginx"; fi
if [ -f /etc/nginx/conf.d/zev-billing-gzip.conf ]; then
    ok "Komprimierung ist eingerichtet"
else
    fail "Komprimierung fehlt (Seiten laden langsamer)"
    fix "Einmal ausführen: sudo bash $INSTALL_DIR/enable-compression.sh"
fi
if [ "$EUID" -eq 0 ]; then
    if nginx -t >/dev/null 2>&1; then ok "nginx-Konfiguration ist gültig"; else fail "nginx-Konfiguration hat Fehler"; fix "sudo nginx -t"; fi
fi
HOME_PAGE=$(curl -fsS -m 5 http://127.0.0.1/ 2>/dev/null)
if echo "$HOME_PAGE" | grep -q -i "<div id=\"root\""; then
    ok "App ist unter http://$(hostname -I 2>/dev/null | awk '{print $1}') erreichbar"
    ASSET=$(echo "$HOME_PAGE" | grep -o -E '/assets/[^"]+\.js' | head -1)
    if [ -n "$ASSET" ]; then
        ENC=$(curl -fsS -m 5 -o /dev/null -D - -H 'Accept-Encoding: gzip' "http://127.0.0.1$ASSET" 2>/dev/null | grep -i '^content-encoding' | tr -d '\r')
        if echo "$ENC" | grep -q -i gzip; then ok "Skripte werden komprimiert ausgeliefert"; else warn "Skripte werden nicht komprimiert ausgeliefert"; fi
    fi
else
    fail "Unter http://127.0.0.1/ antwortet nicht ZEV Billing"
    fix "Belegt eine andere App Port 80? sudo ss -tlnp | grep ':80 '"
fi

# ------------------------------------------------------------------ remote access
section "Fernzugriff mein-zev.ch (nur wenn gekoppelt)"
if pgrep -f "cloudflared.*tunnel" >/dev/null 2>&1; then
    ok "Tunnel läuft"
    GW=$(systemctl show zev-billing -p Environment --value 2>/dev/null | grep -o -E 'REMOTE_GATEWAY_PORT=[0-9]+' | cut -d= -f2)
    GW=${GW:-8090}
    OWNER=$(ss -tlnp 2>/dev/null | grep -E "[:.]$GW " | grep -o 'users:(("[^"]*' | cut -d'"' -f2 | head -1)
    if ! ss -tln 2>/dev/null | grep -q -E "[:.]$GW "; then
        fail "Auf Port $GW (Fernzugriff) hört nichts"
    elif [ -z "$OWNER" ]; then
        ok "Port $GW ist belegt (mit sudo wird auch geprüft, von wem)"
    elif [ "$OWNER" = "zev-billing" ]; then
        ok "Port $GW gehört ZEV Billing"
    else
        fail "Port $GW ist von «$OWNER» belegt («App öffnen» gibt dann 404)"
    fi
else
    echo "  – nicht gekoppelt oder Tunnel aus (in Ordnung, wenn kein Fernzugriff gewünscht)"
fi

# ------------------------------------------------------------------ system
section "System"
FREE=$(df -Pm "$INSTALL_DIR" 2>/dev/null | awk 'NR==2 {print $4}')
if [ -n "$FREE" ]; then
    if [ "$FREE" -lt 500 ]; then fail "Nur noch ${FREE} MB frei"; elif [ "$FREE" -lt 2000 ]; then warn "Nur noch ${FREE} MB frei"; else ok "$((FREE/1024)) GB Speicher frei"; fi
fi
if command -v timedatectl >/dev/null 2>&1; then
    if timedatectl show -p NTPSynchronized --value 2>/dev/null | grep -q yes; then ok "Uhrzeit ist synchronisiert"; else warn "Uhrzeit ist nicht synchronisiert (wichtig für die Abrechnung)"; fi
fi

echo ""
echo "== Ergebnis: $OK in Ordnung, $WARN Hinweise, $FAIL Fehler"
[ "$FAIL" -eq 0 ]
