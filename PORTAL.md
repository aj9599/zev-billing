# mein-zev.ch – Fernzugriff über das Portal

Das Portal ist eine Website mit einem Login für alle ZEV-Anlagen. Wer angemeldet ist und eine
Anlage öffnen darf, kommt mit einem Klick in die App auf dem jeweiligen Pi, von überall und ohne
Port-Weiterleitung im Router.

```
Browser ──► mein-zev.ch (Portal, Firebase-Login)
   │            │  stellt ein Ticket aus (60 s, nur einmal gültig)
   ▼            ▼
bachmatt.mein-zev.ch ──Cloudflare-Tunnel──► Pi (Gateway 127.0.0.1:8090) ──► App wie im Haus
```

- **Daten bleiben auf dem Pi.** Das Portal kennt nur Konten, Geräte, Rechte und den letzten Status.
- **Kein offener Port im Haus.** Jeder Pi baut seinen Tunnel selbst nach aussen auf.
- **Von aussen nur mit Portal-Login.** Ohne gültiges Ticket bzw. Sitzungs-Cookie leitet der Pi zurück
  zum Portal. Wer im Portal den Zugang verliert, ist spätestens nach einer Minute auch auf dem Pi draussen.
- **Im Haus bleibt alles gleich.** `http://<Pi-Adresse>` und das normale Login funktionieren immer,
  auch ohne Internet und auch wenn das Portal ausfällt.

Rollen im Portal: **Installateur** sieht und verwaltet alle Anlagen und Personen.
**Besitzer** sieht die eigenen Anlagen und die, für die er freigeschaltet wurde. Wer eine Anlage
öffnet, ist dort als Administrator angemeldet (Benutzer `portal:<e-mail>`, im Admin-Log sichtbar).

---

## Einmalig: Portal einrichten (nur auf dem Pi, der das Portal hostet)

### 1. Domain und Cloudflare

1. Domain `mein-zev.ch` kaufen (z. B. Infomaniak, ohne Zusatzoptionen).
2. Bei [Cloudflare](https://dash.cloudflare.com) gratis registrieren, «Add a domain» → `mein-zev.ch`, Plan **Free**.
3. Cloudflare zeigt zwei Nameserver an. Bei Infomaniak unter Domain → DNS → Nameserver diese zwei eintragen.
   Das dauert ein paar Minuten bis Stunden; Cloudflare meldet sich per Mail, wenn die Domain aktiv ist.
4. **API-Token** für das Portal: Cloudflare → My Profile → API Tokens → Create Token → «Custom token»:
   - Account → **Cloudflare Tunnel** → Edit
   - Zone → **DNS** → Edit, Zone Resources: Include → Specific zone → `mein-zev.ch`
5. **Account-ID** und **Zone-ID** stehen auf der Übersichtsseite der Domain unten rechts.

### 2. Firebase (Login)

Es kann das bestehende Firebase-Projekt (Lizenz-Aktivierung) verwendet werden.

1. [Firebase Console](https://console.firebase.google.com) → Projekt → **Authentication** → Get started.
2. Sign-in method: **Google** und **E-Mail/Passwort** einschalten.
3. Authentication → Settings → **Authorized domains** → `mein-zev.ch` hinzufügen.
4. Projekteinstellungen → Allgemein → «Meine Apps» → Web-App hinzufügen (Name z. B. «mein-zev»).
   Aus der angezeigten Konfiguration braucht es `apiKey` und `projectId`.
   (Der apiKey ist öffentlich und darf im Browser stehen.)
5. Optional: Authentication → Templates → Sprache Deutsch für die Bestätigungs- und Passwort-Mails.

### 3. Portal installieren

```bash
cd ~/zev-billing
sudo bash install-portal.sh
sudo nano /etc/mein-zev-portal.env   # Werte aus Schritt 1 und 2 eintragen, eigene E-Mail bei PORTAL_INSTALLER_EMAILS
sudo systemctl restart mein-zev-portal
curl -s http://127.0.0.1:8095/healthz   # → ok
```

### 4. Tunnel für mein-zev.ch selbst

1. Cloudflare → Zero Trust → Networks → **Tunnels** → Create a tunnel → Cloudflared → Name `mein-zev-portal`.
2. Den angezeigten Token kopieren (der lange Text nach `cloudflared service install`) und auf dem Pi:
   ```bash
   sudo bash install-portal.sh <TOKEN>
   ```
3. Im Tunnel unter **Public Hostname**: Subdomain leer, Domain `mein-zev.ch`, Service `HTTP` → `localhost:8095`.
   Optional zweiter Eintrag `www` → gleicher Service.
4. `https://mein-zev.ch` öffnen und mit der eingetragenen Installateur-E-Mail anmelden.

Nach einem App-Update das Portal mit `sudo bash install-portal.sh` neu bauen.

---

## Jeden Pi koppeln (auch den eigenen)

Voraussetzung: Version mit «Fernzugriff» unter Einstellungen (ab 2.7.0).

1. Im Haus die App öffnen → **Einstellungen › Fernzugriff** → «Mit mein-zev.ch koppeln».
   Die App zeigt einen Code wie `K7Q-4M2` (10 Minuten gültig).
2. Auf mein-zev.ch → **Gerät koppeln** → Code eingeben → Name und Adresse prüfen →
   als Installateur optional die E-Mail des Besitzers eintragen → «Koppeln».
3. Der Pi holt sich die Zugangsdaten, lädt beim ersten Mal das Tunnel-Programm `cloudflared`
   herunter und ist nach etwa einer Minute unter `https://<adresse>.mein-zev.ch` erreichbar.

Klappt der Download von cloudflared nicht (Hinweis in den Einstellungen): auf dem Pi einmal
`sudo bash enable-portal-access.sh` ausführen.

**Ausschalten:** Schalter «Fernzugriff erlauben» (Kopplung bleibt) oder «Entkoppeln» (Adresse und Tunnel
werden gelöscht). Im Portal kann der Installateur bzw. Besitzer ein Gerät ebenfalls entkoppeln.

## Personen einladen

Portal → **Benutzer & Zugriffe** → «Person einladen» → E-Mail, Rolle und Anlagen wählen.
Die Person registriert sich danach selbst auf mein-zev.ch mit genau dieser E-Mail (oder mit Google).
Bei E-Mail/Passwort muss sie die Adresse zuerst über den Link in der Bestätigungsmail bestätigen;
erst dann gilt die Einladung. Eine Einladungs-Mail verschickt das Portal (noch) nicht.

## Was das Portal pro Gerät speichert

Name, Adresse, Besitzer, Version, letzter Kontakt und eine kleine Status-Momentaufnahme
(Solar/Verbrauch/Netz jetzt, Anzahl Zähler, Ladestationen, Mieter, offene Rechnungen und Betrag).
Keine Zählerstände, keine Rechnungen, keine Mieterdaten.

## Hinweise

- Das Mieterportal `/portal` ist über die mein-zev.ch-Adresse vorerst nicht erreichbar
  (dort braucht es ein Portal-Login). Für Mieter weiterhin DynDNS oder das Heimnetz nutzen (REMOTE_ACCESS.md).
- Port 8090 ist auf dem Pi für das Gateway reserviert und nur lokal erreichbar
  (ändern mit `REMOTE_GATEWAY_PORT`, dann aber auch im Cloudflare-Tunnel).
- Testbetrieb ohne Firebase: `PORTAL_DEV_LOGIN=1 PORTAL_PUBLIC_URL=http://localhost:8095 ./mein-zev-portal`
  (Anmeldung nur mit E-Mail, wird mit einer https-Adresse verweigert).
