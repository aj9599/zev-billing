# Switchable Devices (solar surplus control)

Under **Geräte** ZEV Billing switches relays, heaters, boilers or a wallbox by the current solar
surplus, measured at the building's grid meter. This is independent of billing.

## How control works

- **On threshold**: surplus needed to switch on. **Off threshold**: below this it switches off again (hysteresis).
- **Priority**: the device with the smaller number gets the surplus first.
- **Minimum on/off times** prevent rapid switching.
- **On / Off / Auto**: manual override. Schedule and runtime guarantee only work in Auto.
- **Schedule**: time windows in which the device is on regardless of the sun (e.g. boiler 18:00–23:00).
- **Runtime guarantee**: at least X hours (or minutes) until a time of day; if the sun was not enough,
  the device runs from the grid late enough to reach it (e.g. boiler ≥ 3 h until 18:00).

## Shelly

Supported: Shelly 1, 1 Mini, 1PM, 1PM Mini, 2PM (Gen3/4) and Shelly Pro 1, 1PM, 2, 2PM, 3, 4PM.

1. **Geräte › hinzufügen**, driver **Shelly**, choose the exact model.
2. IP address of the Shelly, user and password if you set one on the device.
3. PM models also show live power and energy on the card.
4. Multi-channel models (Pro 2/3/4PM) run as a single relay or in **stage mode**: each stage switches on
   more relays the bigger the surplus (e.g. a heater with 2 / 4 / 6 kW).

## Loxone

1. Driver **Loxone**, Miniserver address, user and password.
2. «Vom Miniserver laden» lists the outputs by name, so you don't need to type a UUID.
3. The card shows the real switching state from Loxone.

## E3/DC wallbox

The integrated E3/DC wallbox can be controlled over RSCP (see [E3DC.md](E3DC.md) for the connection).
«On» starts charging, «Off» stops it. With **dynamic control** the charging current follows the solar
surplus between the minimum and maximum current; no thresholds needed.

In the E3/DC portal switch off the **sun mode** and **automatic phase switching**, otherwise the E3/DC
and the app work against each other.

## Troubleshooting

- Device does not switch: check that it is in **Auto**, the thresholds fit the surplus, and the IP address.
- Shelly with password: user is usually `admin`.
- No grid meter in the building: control needs a main meter with live values.
