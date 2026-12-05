# ZEV Billing

A complete Swiss **ZEV** (*Zusammenschluss zum Eigenverbrauch*) and **vZEV** billing & monitoring platform for multi-tenant buildings with solar power and EV charging.

It collects 15-minute electricity readings from your meters, splits production between grid and self-consumed solar, allocates EV-charging costs, and generates ready-to-pay PDF invoices — automatically, in four languages, with a Swiss QR payment slip.

> Built to run on a Raspberry Pi in the basement next to the meter cabinet, but it runs anywhere Go and Node do.

**License:** [CC BY-NC 4.0](LICENSE) · free for non-commercial use. · **Website:** [mein-zev.ch](https://mein-zev.ch) (guide, troubleshooting, remote portal)

---

## Table of contents

- [What it does](#what-it-does)
- [Features](#features)
- [How billing works](#how-billing-works)
- [Supported integrations](#supported-integrations)
- [Tech stack](#tech-stack)
- [Architecture](#architecture)
- [Quick start (Raspberry Pi)](#quick-start-raspberry-pi)
- [Development setup](#development-setup)
- [Configuration](#configuration)
- [Operating the service](#operating-the-service)
- [Project structure](#project-structure)
- [Troubleshooting](#troubleshooting)
- [Documentation](#documentation)
- [Security](#security)

---

## What it does

A ZEV lets the tenants of one or more buildings share a single grid connection and a common solar installation, then settle consumption internally instead of each having a separate utility contract. This platform is the meter-to-invoice pipeline for that arrangement:

1. **Collect** — poll every meter and EV charger on a fixed 15-minute grid (the Swiss metering standard).
2. **Allocate** — for each interval, split the building's solar production proportionally across everyone who consumed in that interval; the rest is grid energy.
3. **Bill** — apply per-building tariffs (grid / solar / EV) and produce a PDF invoice per tenant, with a Swiss QR-bill payment part.
4. **Automate** — schedule recurring billing runs and e-mail the invoices out.

---

## Features

**Monitoring**
- 📊 Live dashboard with per-building, per-meter and per-charger consumption and production
- ⚡ Swiss ZEV-compliant 15-minute interval collection
- ☀️ Solar self-consumption vs. grid import tracking, per interval
- 🔌 Live charger status (state, mode, current session energy)

**Buildings & tenants**
- 🏢 Multiple buildings, plus **building groups / vZEV** (virtual self-consumption across buildings)
- 👥 Per-apartment tenant management with move-in / move-out dates and automatic proration
- 🔄 Meter replacement workflow (carry over readings without losing history)
- 🏗️ Floor & apartment layout configuration

**Billing & invoicing**
- 💰 Multi-tier tariffs: grid power, solar power, EV charging (normal & priority), vZEV export
- 🚗 **Two EV charging billing models** — classic *charge-mode* billing, or proportional *solar-split* billing for cloud chargers with no mode signal (e.g. Zaptec) — see [below](#how-billing-works)
- 🧾 PDF invoices with the **Swiss QR-bill** payment part, your own logo and contact details
- ➗ Percentage line items (e.g. a share of the energy amount)
- 🪪 EV charging billed by **RFID card**: a single charge point can bill only the sessions of the tenant's own card
- 🌍 Invoices in **German, French, Italian, English**
- 📅 Automated billing schedules with optional invoice e-mailing
- 🧮 Shared/common-area meters with configurable split (equal, by area, by units, custom %)
- ➕ Custom recurring line items (meter rent, maintenance, …) with frequency & proration
- 💸 VAT (MwSt.) handling, multi-currency, time-based price changes within a single bill

**Platform**
- 🔆 Standalone **solar-driven device control** (EVCC-style) for Shelly / Loxone switches
- 📤 CSV / Excel export and charger-session CSV import
- 📱 Modern, responsive React PWA with dark mode, updates itself after a new version
- 🌐 **Remote access via [mein-zev.ch](https://mein-zev.ch/portal)** — one login for all installations, no open router port (see [PORTAL.md](PORTAL.md))
- 🏠 **Tenant portal** — tenants see their consumption and invoices on mein-zev.ch
- ✉️ Send invoices through **info@mein-zev.ch** instead of your own mail server
- 🔑 Free and Pro licence; Pro licence keys are given out free of charge on request (contact form on mein-zev.ch)
- 🔐 JWT auth, bcrypt password hashing, 401 auto-redirect
- 📧 E-mail alerts for collection / device problems

---

## How billing works

### Solar allocation (apartments)

For every 15-minute interval the system knows each apartment's consumption, the building's total consumption, and the solar meter's **export** energy. Each consumer receives solar in proportion to their share of total consumption in that interval:

```
share_i      = consumption_i / total_building_consumption
solar_i      = solar_production × share_i      (capped at consumption_i)
grid_i       = consumption_i − solar_i
```

The solar portion is billed at the **solar price**, the remainder at the **grid price**. If production exceeds consumption in an interval, everyone is fully covered by solar.

### EV charging — two models, per charger

Each charger has a **billing method**:

| Method | When to use | How it's billed |
| --- | --- | --- |
| **`mode_based`** *(default)* | Chargers that report a charge mode (e.g. Weidmüller priority/normal) | Energy is billed by the reported mode: priority sessions at the priority price, everything else at the solar/normal charging price. |
| **`solar_split`** | Cloud chargers with **no charge mode**, e.g. **Zaptec** | The charger is treated like a meter: its consumption **joins the building pool** and gets a proportional share of solar. The solar share is billed at the normal charging price, the grid share at the priority charging price. |

`solar_split` makes solar a true shared pool — chargers and apartments draw from the same sun, so a charger's solar share correctly dilutes what's credited to apartments in that interval. Existing Zaptec chargers are migrated to `solar_split` automatically; new Zaptec chargers default to it. You can change the method per charger in the charger form.

---

## Supported integrations

Setup guides for each one are in [docs/](docs/README.md).

### Meters
- **Loxone Miniserver** — WebSocket API (live) and UDP
- **Smart-me** — cloud API
- **MQTT** — WhatWatt Go, Shelly Pro 3EM / EM / 2PM, any JSON or plain value
- **Modbus TCP** — industrial energy meters, **Kostal** Plenticore / PIKO inverters
- **E3/DC** Hauskraftwerk — grid, PV, battery, house, wallbox (Modbus TCP or RSCP)
- **Virtual meter** — computed from other meters (+ / −)

### EV chargers
- **Weidmüller** (via Loxone) — including priority charging mode
- **Zaptec** — cloud API with OCMF (signed meter values) sessions, RFID assignment, optional release before charging
- **E3/DC** integrated wallbox — RSCP, billed by its own solar / grid split
- **Any charger via HTTP or Modbus TCP** — energy, state, mode and RFID read directly from the device
- **CSV session import**

### Solar-driven device control
- **Shelly** relays, **Loxone** outputs and the **E3/DC** wallbox, driven by live grid-meter surplus (independent of billing)

---

## Tech stack

**Backend** — Go 1.25+, Gorilla Mux, SQLite (WAL mode), JWT, bcrypt. Raw parameterized SQL (no ORM), goroutines for background collection and scheduled billing, graceful shutdown. Invoice PDFs rendered via headless Chromium.

**Frontend** — React 18 + TypeScript, Vite 5, React Router 6, Recharts, Lucide React, PWA (service worker + offline shell).

**Deployment** — Nginx reverse proxy + systemd services, targeting Raspberry Pi (also runs on any Linux/macOS host).

---

## Architecture

```
   Meters & Chargers
   Loxone · Smart-me · Modbus · MQTT · HTTP/UDP · Zaptec · Weidmüller
            │
            ▼
   ┌────────────────────┐     pluggable collectors,
   │   Data Collector   │     fixed 15-minute interval
   └────────────────────┘
            │
            ▼
   ┌────────────────────┐
   │  SQLite (WAL mode)  │     readings · sessions · tariffs · invoices
   └────────────────────┘
            │
   ┌────────────────────┐     billing engine · PDF (Chromium) ·
   │     Go Backend     │     auto-billing scheduler · device control
   │   REST API :8080   │
   └────────────────────┘
            │
            ▼
   ┌────────────────────┐
   │       Nginx        │     reverse proxy + static frontend
   └────────────────────┘
            │
            ▼
   ┌────────────────────┐
   │  React PWA  :80     │
   └────────────────────┘
```

---

## Quick start (Raspberry Pi)

```bash
curl -fsSL https://raw.githubusercontent.com/aj9599/zev-billing/main/install.sh -o install.sh
chmod +x install.sh
sudo ./install.sh
```

The installer provisions Go, Node.js and Nginx, builds the backend and frontend, and registers the systemd service.

Then open `http://YOUR_PI_IP`. On the first visit the app asks you to create the administrator account; there is no default password.

**Even simpler:** every release comes with a ready-made SD card image for the Raspberry Pi. Write it with Raspberry Pi Imager, power up the Pi and open `http://zev-billing.local`. See [image/README.md](image/README.md).

See [INSTALLATION.md](INSTALLATION.md) for the complete, step-by-step guide and [docs/](docs/README.md) for connecting meters, chargers and devices.

---

## Development setup

**Backend**

```bash
cd backend
go mod download && go mod tidy
CGO_ENABLED=1 go build -o zev-billing    # CGO required for the SQLite driver
./zev-billing
```

**Frontend**

```bash
cd frontend
npm install
npm run dev      # dev server on :5173, proxies the API to the backend
npm run build    # production build into dist/
```

---

## Configuration

The backend reads its configuration from environment variables (a `.env` file works too):

| Variable | Default | Description |
| --- | --- | --- |
| `DATABASE_PATH` | `./zev-billing.db` | SQLite database file |
| `SERVER_PORT` | `8080` | Backend HTTP port |
| `JWT_SECRET` | *(auto)* | If unset, a random secret is created once and stored as `.jwt_secret` next to the database |
| `REMOTE_GATEWAY_PORT` | `8090` | Local port of the mein-zev.ch gateway (must match the Cloudflare tunnel) |
| `LICENSE_ACTIVATION_URL` | *(vendor URL)* | Online licence activation endpoint (operated by the maintainer, nothing to set up) |
| `CHROMIUM_PATH` | *(auto)* | Chromium used to render invoice PDFs (install.sh sets it) |
| `ZEV_DEBUG` / `LOG_ALL_REQUESTS` | off | `1` for verbose collector logs / log every API request |
| `VITE_BACKEND_PORT` | `8080` | Backend port the frontend dev proxy targets |

The database schema is created and migrated automatically on startup. CORS is pre-configured for the dev ports (`5173`, `4173`).

Database files (`*.db`, `*.db-wal`, `*.db-shm`), `.env*`, private keys and generated invoice PDFs are gitignored.

---

## Operating the service

**Service control**

```bash
sudo systemctl {start|stop|restart|status} zev-billing.service
```

**Logs**

```bash
journalctl -u zev-billing.service -f        # live
journalctl -u zev-billing.service -n 50     # recent
```

**Backup & restore**

```bash
# Backup
cp ~/zev-billing/backend/zev-billing.db ~/backup-$(date +%Y%m%d).db

# Restore
sudo systemctl stop zev-billing.service
cp ~/backup-YYYYMMDD.db ~/zev-billing/backend/zev-billing.db
sudo systemctl start zev-billing.service
```

**Update**

The easiest way is in the app: *System logs → «Nach Updates suchen»*. On the Pi you can also run:

```bash
cd ~/zev-billing && ./update.sh
```

`update.sh` is created by `install.sh`; it pulls the latest version, rebuilds backend and frontend and restarts the service.

**Check an installation**

```bash
curl -fsSL https://raw.githubusercontent.com/aj9599/zev-billing/main/check-system.sh | sudo bash
```

Only reads: shows version and update state, service, database updates (migrations),
nginx compression, remote-access port and free space, each with the fix if something is off.

**Versions**

The app shows its version as `Version 2.0.0 (Build 1049)` in the sidebar and in
the update check (System logs → «Nach Updates suchen»).

- **Version** comes from the `VERSION` file in the repo root. Bump it with each
  release: patch (`2.0.1`) for fixes, minor (`2.1.0`) for new features, major
  (`3.0.0`) for big or breaking changes.
- **Build** is the number of commits on `main` (`git rev-list --count HEAD`), so it
  rises with every merged change and needs no maintenance.
- When `VERSION` changes on `main`, the *Release tag* GitHub workflow creates the
  tag `v<version>` and a GitHub release listing the changes since the last one.

---

## Project structure

```
backend/
  main.go              # entry point, routing, graceful shutdown
  config/              # env-based configuration
  database/            # SQLite init + migrations
  models/              # Go structs
  handlers/            # HTTP handlers (auth, buildings, meters, chargers,
                       #   billing, auto-billing, devices, export, …)
  middleware/          # JWT auth
  remoteproto/         # protocol shared with the mein-zev.ch portal
  cmd/licensegen/      # tool to create signed licence keys
  services/            # business logic:
                       #   billing · tariff_breakdown · pdf_generator
                       #   collectors (loxone, udp, modbus, mqtt, smartme, zaptec)
                       #   device control · auto-billing scheduler · email alerts

frontend/
  src/
    App.tsx            # routing
    api/               # centralized API client (auth, 401 handling)
    components/        # React components (dashboard, chargers, meters, billing, …)
    types/             # TypeScript types
    i18n/              # DE / FR / IT / EN translations
    utils/             # helpers

docs/                  # guides for meters, chargers and devices

install.sh             # Raspberry Pi installer (also creates update.sh etc.)
check-system.sh        # read-only health check of an installation
change-port.sh         # change the backend port
cleanup.sh             # remove ZEV Billing completely from a Pi
enable-compression.sh  # nginx compression (run by install/update)
enable-portal-access.sh  # fallback: install cloudflared for mein-zev.ch
enable-remote-access.sh  # own DynDNS name with HTTPS (Let's Encrypt)
```

---

## Troubleshooting

**Backend won't start** — `journalctl -u zev-billing.service -n 50`

**Meters show 0 kWh** — HTTP meters need one collection cycle (up to 15 min); for UDP, trigger a value send from the source; confirm the meter is **Active** and the connection settings are correct.

**UDP not receiving data**

```bash
sudo ufw allow 8888/udp
sudo netstat -ulnp | grep 8888
```

**Can't create pricing settings** — verify the building exists, dates are `YYYY-MM-DD`, and check the logs.

Full troubleshooting guide in [INSTALLATION.md](INSTALLATION.md).

---

## Documentation

- **[mein-zev.ch](https://mein-zev.ch)** — user guide (Handbuch), tenant quick guide and troubleshooting, in German
- **[INSTALLATION.md](INSTALLATION.md)** — complete setup and troubleshooting
- **[PORTAL.md](PORTAL.md)** — remote access, tenants and invoice mail via mein-zev.ch
- **[REMOTE_ACCESS.md](REMOTE_ACCESS.md)** — app on the phone, VPN or own DynDNS name
- **[docs/](docs/README.md)** — connecting devices: [Loxone](docs/LOXONE.md), [Zaptec](docs/ZAPTEC.md), [E3/DC](docs/E3DC.md), [MQTT](docs/MQTT.md), [Modbus TCP / Kostal](docs/MODBUS_TCP.md), [Chargers via HTTP / Modbus](docs/CHARGER_HTTP_MODBUS.md), [Smart-me](docs/SMARTME.md), [Shelly & switchable devices](docs/DEVICES.md)

---

## Security

- Change the default `admin` password immediately after installation.
- Never forward ports 8080 (backend) or 1883 (MQTT) in your router. For access from outside use mein-zev.ch, a VPN or `enable-remote-access.sh`.
- Restrict access with firewall rules; keep the system updated.
- Take regular database backups.

---

## License

[CC BY-NC 4.0](LICENSE) — free to use, share and adapt for **non-commercial** purposes with attribution.

Copyright © 2025–2026 Arno Jungen
