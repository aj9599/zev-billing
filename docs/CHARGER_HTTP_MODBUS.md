# Chargers via HTTP or Modbus TCP

For chargers that are not Zaptec, E3/DC or connected through Loxone, ZEV Billing can read
four values directly from the charger (or from a gateway / home automation that provides them):

| Value | Meaning | Example |
|---|---|---|
| **Energy** | Meter reading of the charger in **kWh**, only goes up (like an energy meter) | `1523.4` |
| **State** | Number for the charger state, e.g. idle / cable locked / charging | `67` |
| **Mode** | Charge mode, decides the price (solar mode = normal, priority = priority price) | `2` |
| **User ID** (optional) | RFID / card of the car that is charging, for billing per tenant | `04A1B2C3` |

The app asks the charger every **30 seconds** and saves the values every 15 minutes, exactly like
UDP and MQTT chargers. Billing is the same: the energy difference between two readings is billed,
intervals in the **idle** state are not billed (standby of the charger), the mode picks the price.

## State and mode mappings

Below the connection fields in **Ladestationen › Ladestation bearbeiten** you tell the app which
numbers your charger uses:

- **State**: values for *cable locked*, *waiting for authorisation*, *charging* and *idle*.
- **Mode**: value(s) for *normal* (solar) and *priority*; several values with commas, e.g. `2,3`.

Take them from the charger's manual. If the charger has no mode, map its fixed value to *normal*.

## HTTP

1. **Ladestationen › Ladestation hinzufügen**, connection **HTTP**.
2. One URL each for energy, state and mode; the user ID URL is optional.
3. Each URL must answer a `GET` with **one value**. Accepted answers:
   - a plain number or text: `1523.4`
   - JSON: `1523.4`, `{"value": 1523.4}` or an object with exactly one field
   - a Loxone virtual output: `http://user:password@miniserver/jdev/sps/io/<name>`
     (`{"LL":{"value":"1523.4"}}`, also the XML variant `/dev/sps/io/<name>`)
4. Units after the number (`1523.4 kWh`) and a decimal comma are accepted for energy.

## Modbus TCP

1. **Ladestationen › Ladestation hinzufügen**, connection **Modbus TCP**.
2. IP address, port (usually **502**) and unit ID of the charger.
3. Register addresses for energy, state, mode and (optional) user ID. **Addresses start at 0**:
   manual `40001` → `0` (see [MODBUS_TCP.md](MODBUS_TCP.md)).
4. **Register type**: holding registers (FC 3, most devices) or input registers (FC 4).
5. **Energy data type**: float32 (default), float32 word-swapped, uint32, int32, uint16, int16, float64.
6. **Factor to kWh**: `1` if the register is in kWh, `0.001` if it is in Wh, `0.01` for 10 Wh steps.
7. State, mode and user ID are read as one 16-bit register each. A user ID of `0` counts as «no card».

The app opens a short connection for each poll and closes it again, so chargers that allow only one
Modbus client are not blocked between polls.

## Troubleshooting

- The card stays offline: check URL / IP, port and unit ID. Errors appear in the log
  (`journalctl -u zev-billing`) as «Charger '…' could not be read».
- Energy jumps or is far too high: wrong data type, register off by one, or wrong factor (Wh vs kWh).
- Charging is not billed: the *idle* state value is wrong (every reading counts as idle), or the
  mode value is not in the *normal* / *priority* list (then it is billed at the normal price).
- Values older than 3 minutes are not saved, so a charger that is offline never gets an old
  reading stored as current.
