# mein-zev.ch – Fernzugriff über das Portal

Das Portal ist eine Website mit einem Login für alle ZEV-Anlagen. Wer angemeldet ist und eine
Anlage öffnen darf, kommt mit einem Klick in die App auf dem jeweiligen Pi, von überall und ohne
Port-Weiterleitung im Router.

```
Browser ──► mein-zev.ch/portal (Portal, Firebase-Login)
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

Das Portal selbst ist nicht Teil dieses Repos; es läuft nur beim Installateur. Auf mein-zev.ch liegt
ausserdem die Projekt-Webseite mit Anleitung und Fehlersuche, das Portal selbst ist unter `/portal`.

---

## Jeden Pi koppeln (auch den eigenen)

Voraussetzung: Version mit «Fernzugriff» unter Einstellungen (ab 2.7.0).

1. Im Haus die App öffnen → **Einstellungen › Fernzugriff** → «Mit mein-zev.ch koppeln».
   Die App zeigt einen Code wie `K7Q-4M2` (10 Minuten gültig).
2. Auf [mein-zev.ch/portal](https://mein-zev.ch/portal) → **Gerät koppeln** → Code eingeben → Name und Adresse prüfen →
   als Installateur optional die E-Mail des Besitzers eintragen → «Koppeln».
3. Der Pi holt sich die Zugangsdaten, lädt beim ersten Mal das Tunnel-Programm `cloudflared`
   herunter und ist nach etwa einer Minute unter `https://<adresse>.mein-zev.ch` erreichbar.

Klappt der Download von cloudflared nicht (Hinweis in den Einstellungen): auf dem Pi einmal
`sudo bash enable-portal-access.sh` ausführen.

**Ausschalten:** Schalter «Fernzugriff erlauben» (Kopplung bleibt) oder «Entkoppeln» (Adresse und Tunnel
werden gelöscht). Im Portal kann der Installateur bzw. Besitzer ein Gerät ebenfalls entkoppeln.

## Personen einladen

mein-zev.ch/portal → **Benutzer & Zugriffe** → «Person einladen» → E-Mail, Rolle und Anlagen wählen.
Die Person registriert sich danach selbst auf mein-zev.ch mit genau dieser E-Mail (oder mit Google).
Bei E-Mail/Passwort muss sie die Adresse zuerst über den Link in der Bestätigungsmail bestätigen;
erst dann gilt die Einladung. Eine Einladungs-Mail verschickt das Portal (noch) nicht.

## Mieter über mein-zev.ch

Mieter brauchen keinen Zugangscode mehr, wenn ihre E-Mail in ZEV Billing hinterlegt ist
(Benutzer › E-Mail, Typ «Mieter», aktiv). Sie registrieren sich auf mein-zev.ch mit genau
dieser E-Mail (E-Mail/Passwort, Google oder Apple, dann aber ohne «E-Mail verbergen»)
und sehen dort die Karte «Mein Verbrauch». «Öffnen» bringt sie direkt in ihr Mieterportal.

- Der Pi schickt dem Portal mit jedem Heartbeat eine Liste der aktiven Mieter: interne Nummer,
  ein Hash der E-Mail und die Bezeichnung (Gebäude · Wohnung). Die E-Mail selbst verlässt den Pi nicht.
- Eine Mieter-Sitzung kommt am Pi nur ins Mieterportal (`/portal`, `/api/portal`), nie in die Verwaltung.
- Nach dem Mietende bleibt der Zugang noch 90 Tage (für die Schlussrechnung), danach endet er von selbst.
  «Aktiver Benutzer» aus oder eine geänderte E-Mail beendet ihn sofort.
- Die früheren Zugangscodes («Portalzugang») gibt es seit 2.9.0 nicht mehr; Mieter melden sich nur noch über mein-zev.ch an.

## Rechnungen über info@mein-zev.ch verschicken

Ab 2.10.0 gibt es unter **E-Mail-Einstellungen › Versand über** zwei Möglichkeiten:

- **Eigener Mailserver**: wie bisher, mit eigenem SMTP-Postfach.
- **Über mein-zev.ch**: Der Pi gibt Rechnungen (mit PDF), Fehlermeldungen und Gesundheitsberichte
  an das Portal weiter, das Portal verschickt sie mit dem Absender `info@mein-zev.ch`
  (Anzeigename = Absendername der automatischen Abrechnung). Auf dem Pi ist kein Passwort nötig,
  er meldet sich mit seiner Kopplung an, wie beim Heartbeat. Antworten der Mieter gehen an die
  «Antwortadresse» (leer = Empfänger für Systemmeldungen).

Voraussetzung: Der Pi ist gekoppelt (der Schalter «Fernzugriff» darf aus sein) und auf dem Portal ist
das Postfach eingerichtet (`set-mail.sh` im Portal-Ordner). Die Karte zeigt an, ob alles bereit ist;
«Test-E-Mail senden» schickt eine Probe an den Empfänger für Systemmeldungen.
Pro Pi gehen höchstens 100 Mails pro Stunde und 400 pro Tag über das Portal.

## Push-Nachrichten (ab 2.21.0)

Push wird in der App der Anlage eingeschaltet, nicht auf mein-zev.ch: die Anlage über ihre Adresse
`<name>.mein-zev.ch` öffnen, **Einstellungen › Push-Nachrichten** › «Auf diesem Gerät einschalten»,
dann «Test-Push senden». Jedes Handy und jeder Computer schaltet einzeln ein.
Gemeldet wird, wenn ein Zähler keine Werte mehr sendet und wenn der Pi sich nicht mehr beim Portal meldet
(zum Beispiel ohne Strom oder Internet), auf Wunsch auch die Entwarnung.

- Verschickt werden die Nachrichten vom Portal (Schlüssel des Portals). Nur so kommt auch
  «Anlage nicht erreichbar» an, wenn der Pi selbst aus ist. Die Anlage muss deshalb mit mein-zev.ch verbunden sein.
- Push geht nur über die https-Adresse `<name>.mein-zev.ch`, nicht über die lokale Adresse (http://192.168…),
  weil Browser Push nur auf sicheren Seiten erlauben.
- Der Pi schickt mit jedem Heartbeat die Liste der Zähler ohne Werte. Ab wann ein Zähler als offline gilt,
  ist in der Push-Karte und unter Einstellungen › E-Mail einstellbar (15 Min. bis 24 Std., Standard 1 Std.).
  Derselbe Wert gilt für die Fehler-Mail «Meter Offline» (vorher fest 24 Std.).
- «Nicht erreichbar» erkennt das Portal selbst, Zeit pro Gerät einstellbar (Standard 10 Min.).
- iPhone/iPad: ab iOS 16.4, und die App der Anlage muss über Safari › Teilen › «Zum Home-Bildschirm» installiert sein.

## Was das Portal pro Gerät speichert

Name, Adresse, Besitzer, Version, letzter Kontakt und eine kleine Status-Momentaufnahme
(Solar/Verbrauch/Netz jetzt, Anzahl Zähler, Ladestationen, Mieter, offene Rechnungen und Betrag).
Dazu pro Mieter nur Nummer, E-Mail-Hash und Wohnungsbezeichnung (siehe oben), und Name und Gebäude
der Zähler, die gerade keine Werte senden (für Push-Nachrichten).
Keine Zählerstände, keine Rechnungen, keine Namen oder Adressen von Mietern.

## Hinweise

- Port 8090 ist auf dem Pi für das Gateway reserviert und nur lokal erreichbar
  (ändern mit `REMOTE_GATEWAY_PORT`, dann aber auch im Cloudflare-Tunnel).
