# ZEV Billing auf dem Handy und von unterwegs

## 1. Als App auf den Home-Bildschirm

Die Web-App lässt sich wie eine App installieren: eigenes Symbol, Vollbild ohne Adressleiste.

**iPhone (Safari):** App öffnen → Teilen-Knopf (Quadrat mit Pfeil) → «Zum Home-Bildschirm».

**Android (Chrome):** App öffnen → Menü ⋮ → «Zum Startbildschirm hinzufügen» bzw. «App installieren».

Das klappt auch zuhause unter `http://<Pi-Adresse>`. Mit HTTPS (siehe unten) kommt
noch dazu, dass die App nach Updates sauber neu lädt und Android sie als «richtige» App installiert.

## 2. Von unterwegs zugreifen

**Am einfachsten geht es über mein-zev.ch** (ab 2.7.0): Pi in den Einstellungen unter
«Fernzugriff» koppeln, fertig. Kein offener Port im Router, kein eigenes Zertifikat,
und Mieter sehen ihren Verbrauch ebenfalls dort. Anleitung: [PORTAL.md](PORTAL.md).

Wer mein-zev.ch nicht nutzen will, hat zwei weitere Wege:

| | VPN (z. B. Tailscale, WireGuard) | DynDNS + HTTPS |
|---|---|---|
| Wer kommt ran? | Nur deine eigenen Geräte | Jeder, der die Adresse kennt (Login schützt) |
| Router-Einstellung | Keine (Tailscale) | Port 80 und 443 weiterleiten |
| Mieter können das Portal nutzen | Nein (dafür mein-zev.ch nehmen) | Ja |
| Gleiche Adresse zuhause und unterwegs | Ja (Tailscale-Name) | Ja (DynDNS-Name) |
| Sicherheit | Sehr hoch | Gut, wenn Passwörter stark sind |

**Empfehlung:**
- Nur du brauchst Zugriff → **Tailscale**. Am einfachsten und am sichersten.
- Mieter sollen ihr Portal von zuhause aus öffnen → **mein-zev.ch** oder **DynDNS + HTTPS** mit dem Skript unten.

### Variante A: Tailscale (nur für dich)

1. Auf dem Pi: `curl -fsSL https://tailscale.com/install.sh | sh` und dann `sudo tailscale up`
   (Link im Terminal öffnen und anmelden).
2. Tailscale-App aufs Handy, gleiches Konto.
3. Im Tailscale-Admin unter «DNS» MagicDNS einschalten. Der Pi ist dann überall unter
   `http://<pi-name>` erreichbar, zuhause und unterwegs gleich.

Optional HTTPS dazu: `sudo tailscale serve --bg 80` → dann `https://<pi-name>.<tailnet>.ts.net`.

### Variante B: DynDNS + HTTPS (auch für Mieter)

**Was du brauchst**
1. **DynDNS-Name**, z. B. bei deinem Router (FRITZ!Box: MyFRITZ!, viele andere: No-IP, DuckDNS, dynv6).
   Der Router meldet dem Dienst automatisch, wenn sich deine IP ändert.
2. **Port-Weiterleitung** im Router: TCP **80** und **443** auf die Adresse des Pi.
   Sonst nichts weiterleiten (vor allem nicht 8080 oder MQTT 1883).
3. Eine **öffentliche IPv4-Adresse**. Bei manchen Anbietern (oft Glasfaser/Kabel mit «DS-Lite»)
   gibt es nur eine geteilte Adresse, dann geht Port-Weiterleitung nicht. Beim Anbieter
   nachfragen oder Tailscale nehmen.

**Einrichten auf dem Pi**

```bash
cd ~/zev-billing        # Ordner, in dem ZEV Billing liegt
sudo bash enable-remote-access.sh meinhaus.ddns.net du@example.ch
```

Das Skript holt ein kostenloses Zertifikat (Let's Encrypt, erneuert sich selbst),
stellt die App unter `https://meinhaus.ddns.net` bereit und bremst Login-Versuche.
`http://<Pi-Adresse>` bleibt wie bisher, Loxone und andere Geräte im Haus laufen weiter.

Ausschalten: `sudo bash enable-remote-access.sh --remove` und die Weiterleitung im Router löschen.

**Gleiche Adresse zuhause (automatische Umschaltung)**

Du brauchst nichts umzuschalten: Das Handy nutzt immer `https://meinhaus.ddns.net`.
- Unterwegs führt der Name über das Internet zu deinem Router und weiter zum Pi.
- Zuhause muss der Router den Namen auf den Pi «zurückschleifen». Die meisten Router
  (z. B. FRITZ!Box) machen das von selbst (NAT-Loopback / Hairpin-NAT).
- Klappt das zuhause nicht: im Router bzw. Pi-hole einen lokalen DNS-Eintrag
  `meinhaus.ddns.net → <Pi-Adresse>` anlegen. Dann bleibt der Verkehr ganz im Haus.

**Sicherheit**, weil Abrechnungen und Mieterdaten dann im Internet erreichbar sind:
- Für jeden Admin-Benutzer ein langes, eigenes Passwort (kein `admin`/Standardpasswort).
- Nach zu vielen Fehlversuchen sperrt die App die Adresse vorübergehend,
  nginx lässt zusätzlich nur 10 Login-Versuche pro Minute zu.
- Updates für den Pi regelmässig einspielen: `sudo apt update && sudo apt upgrade`.
