# Fertiges SD-Karten-Image für den Raspberry Pi

Statt `install.sh` von Hand laufen zu lassen, kann man ZEV Billing als fertiges
Image auf eine SD-Karte schreiben. Nach dem ersten Start läuft die App sofort.

## Was man braucht

- Raspberry Pi 3, 4, 5 oder Zero 2 W (64-Bit). Empfohlen: Pi 4 oder 5.
- SD-Karte mit mindestens 16 GB
- [Raspberry Pi Imager](https://www.raspberrypi.com/software/) (empfohlen) oder balenaEtcher

## Installation

1. Bei der neusten [Version auf GitHub](https://github.com/aj9599/zev-billing/releases/latest)
   die Datei `zev-billing-<version>-pi-arm64.img.xz` herunterladen.
2. Raspberry Pi Imager öffnen, Modell wählen, bei «Betriebssystem» ganz unten
   **«Eigenes Image»** wählen und die heruntergeladene Datei angeben.
3. Bei den Einstellungen des Imagers (Zahnrad oder «Anpassen»):
   - **WLAN**: Name und Passwort Ihres WLANs. Ohne WLAN-Angabe braucht der Pi
     beim Start ein Netzwerkkabel.
   - **Hostname**: `zev-billing` lassen (oder einen eigenen Namen wählen).
   - **Benutzer und SSH**: nur nötig, wenn Sie sich später per SSH anmelden möchten.
4. Karte schreiben, in den Pi stecken, Strom anschliessen. Der erste Start
   dauert 2 bis 3 Minuten.
5. Im Browser **http://zev-billing.local** öffnen (oder die IP-Adresse des Pi,
   siehe Router). Beim ersten Öffnen legen Sie das Administratorkonto an.
   Es gibt kein Standardpasswort.

Mit balenaEtcher geht es gleich, nur ohne die Einstellungen aus Schritt 3:
dann den Pi für den ersten Start per Netzwerkkabel anschliessen.

## Updates

Das Image enthält eine normale Installation. Updates laufen wie bei jeder
anderen Installation in der App unter **Einstellungen › Protokolle › Nach Updates suchen**.

## Wie das Image gebaut wird

Der GitHub-Workflow [`pi-image.yml`](../.github/workflows/pi-image.yml) baut bei
jeder neuen Version automatisch ein Image und hängt es an die Version an:

1. Das offizielle Raspberry Pi OS Lite (64-Bit) wird heruntergeladen.
2. [`build-image.sh`](build-image.sh) öffnet das Image und führt darin (chroot,
   nativ auf einem ARM-Runner von GitHub) [`chroot-setup.sh`](chroot-setup.sh) aus.
3. Dieses legt den Dienstbenutzer `zev` an (ohne Passwort) und ruft das normale
   `install.sh` ohne Rückfragen auf (`ZEV_NONINTERACTIVE=1`).
4. Datenbank, Login-Geheimnis, SSH-Schlüssel und machine-id werden nicht ins
   Image übernommen. Sie entstehen auf jedem Pi beim ersten Start neu.

Selber bauen (64-Bit-ARM-Linux, z. B. ein Pi 5 mit genug Platz):

```bash
curl -L -o base.img.xz https://downloads.raspberrypi.com/raspios_lite_arm64_latest
sudo apt-get install -y parted e2fsprogs zerofree xz-utils
sudo image/build-image.sh base.img.xz zev-billing.img
```
