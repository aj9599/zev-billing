# E3/DC Guide for ZEV Billing

An E3/DC Hauskraftwerk can deliver several values to ZEV Billing: grid, PV production, battery,
household consumption and the integrated wallbox. Each value is its own meter in the app.
E3/DC reports **power**; the app integrates it into a cumulative energy reading for billing.

## Two ways to connect

| | Modbus TCP | RSCP |
|---|---|---|
| Port | 502 | 5033 |
| Login | none (read-only) | myE3DC user + password + RSCP key |
| Wallbox values | no | **yes** |
| Can control the wallbox | no | yes |

If you use Modbus, first enable Modbus/TCP in the settings of the E3/DC.
For RSCP set the **RSCP key** on the device under **Personalisieren › Benutzerprofil**. This key is not
the portal password.

## Meters

1. **Zähler › Zähler hinzufügen**, connection type **E3/DC Hauskraftwerk**.
2. Protocol (Modbus or RSCP), IP address, port (preset), unit ID for Modbus, or user, password and
   RSCP key for RSCP.
3. Choose what this meter reads:
   - **Grid** (import / export) → use as the building's main meter
   - **PV production** → solar meter
   - **Battery** (charge / discharge)
   - **Household consumption**
   - **Wallbox** (RSCP only)
4. If a second inverter feeds in through the E3/DC's external power meter, tick «Subtract additional feed-in».
5. Save. The card shows the connection, and for the battery also the state of charge.

Create one meter per value, all with the same E3/DC address.

## Wallbox as a charger

The integrated wallbox can also be a **charger** (preset **E3/DC** in **Ladestationen › hinzufügen**,
connection RSCP). Enter IP address, RSCP port (5033), **wallbox index** (0 for the first wallbox),
user, password and RSCP key.

Billing: each 15-minute slot uses the E3/DC's own solar / grid split. Solar-charged energy is billed at
the solar (normal) car price, grid-charged energy at the priority price. Choose «Solar split» instead if
the wallbox should share the building's solar pool like a meter.

To switch the wallbox by solar surplus, see [DEVICES.md](DEVICES.md#e3dc-wallbox).

## Troubleshooting

- RSCP «authentication failed»: check myE3DC user and password, and that the RSCP key matches exactly.
- Modbus does not connect: Modbus TCP not enabled on the device, or the wrong mode.
- Wallbox values stay empty with Modbus: wallbox data needs RSCP.
