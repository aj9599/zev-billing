# Loxone Integration Guide for ZEV Billing

ZEV Billing reads meters and chargers straight from a Loxone Miniserver. The app also has
step-by-step instructions with examples: **Zähler › «Einrichtungsanleitung»** and **Ladestationen › «Einrichtungsanleitung»**.

There are two ways to connect:

| Method | Status | Loxone Config changes |
|---|---|---|
| **Loxone WebSocket API** | recommended | none, the app reads the values directly |
| **UDP** | legacy, still supported | a virtual output command per meter |

Other meters and chargers: see the [overview](README.md).

---

## 1. Loxone WebSocket API (recommended)

The app keeps a live, authenticated connection to the Miniserver, reconnects by itself and stores
a reading every 15 minutes.

### Find the UUID

1. Open `http://<MINISERVER-IP>/data/LoxAPP3.json` in a browser and sign in with your Loxone user.
2. Search (Ctrl+F) for your meter and copy its UUID (format `xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`).
   In Loxone Config you can also right-click a block or output and choose «Copy UUID».

### Meters

1. **Meters › Add meter**, connection type **Loxone WebSocket API**.
2. Enter the Miniserver address, the UUID and a Loxone user name and password.
   A separate Loxone user with read rights only is a good idea.
3. Save. The connection status appears on the meter card after a few seconds.

Two modes:

- **Meter block** (recommended for the main grid meter): one UUID; import is read from output 1
  (Mrc), export from output 8 (Mrd).
- **Virtual output**: one UUID for import and, if needed, a second one for export.

Only total (grid) meters and solar meters record export; all other meter types record import only.

### Chargers

Each charger needs four UUIDs from Loxone: **power**, **state** (cable locked, charging, idle …),
**user ID** (authenticated user / RFID) and **mode** (normal or priority). Add them under
**Chargers › Add charger**, connection type **Loxone WebSocket API**.

With the user ID the app can bill charging per tenant, also by RFID card
(see the billing method of the charger).

---

## 2. UDP (legacy)

For older setups where Loxone pushes values to the Pi.

1. Add a meter with connection type **UDP**. The app shows a generated data key like
   `a1b2c3d4-…_power_kwh` and the port (default **8888**, one port per building).
2. In Loxone Config create a **virtual output** with address `/dev/udp/<PI-IP>/8888` and a
   command that sends:

   ```json
   {"a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d_power_kwh": <v>}
   ```

   Use the exact key from the meter, `<v>` is the meter reading in kWh.

Test from another computer:

```bash
echo '{"<key>_power_kwh": 1234.56}' | nc -u -w1 <PI-IP> 8888
```

---

## Troubleshooting

```bash
journalctl -u zev-billing.service -f      # live log of the app
```

**WebSocket**
- Status «not connected»: check the Miniserver address, user name and password; the Loxone user
  needs access to the blocks you read.
- Values stay at 0: wrong UUID, or the meter block mode does not fit (meter block vs. virtual output).

**UDP**
- Nothing arrives: allow the port (`sudo ufw allow 8888/udp`) and check it is open
  (`sudo ss -ulnp | grep 8888`).
- The data key must match exactly, including `_power_kwh`.

**General**
- The Pi needs a fixed address in your network (DHCP reservation in the router).
- More help: the troubleshooting pages on [mein-zev.ch](https://mein-zev.ch) and `check-system.sh`.
- Other devices: see [README.md](README.md) in this folder.
