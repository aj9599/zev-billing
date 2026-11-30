# Devices and connections

How to connect meters, chargers and switchable devices to ZEV Billing. The app also has
step-by-step help in each form («Einrichtungsanleitung» on the Zähler, Ladestationen and Geräte pages).

## Meters

| Device / protocol | Connection type in the app | Guide |
|---|---|---|
| Loxone Miniserver (meter blocks, virtual outputs) | Loxone WebSocket API, UDP | [LOXONE.md](LOXONE.md) |
| Smart-me meters | Smart-me API | [SMARTME.md](SMARTME.md) |
| MQTT devices: WhatWatt Go, Shelly Pro 3EM / EM / 2PM, any JSON | MQTT | [MQTT.md](MQTT.md) |
| Industrial energy meters | Modbus TCP | [MODBUS_TCP.md](MODBUS_TCP.md) |
| Kostal Plenticore / PIKO inverter | Kostal (Modbus TCP) | [MODBUS_TCP.md](MODBUS_TCP.md#kostal-inverter) |
| E3/DC Hauskraftwerk (grid, PV, battery, house, wallbox) | E3/DC | [E3DC.md](E3DC.md) |
| Computed meter (sum / difference of other meters) | Virtual meter | [below](#virtual-meter) |

## Chargers

| Charger | Connection | Guide |
|---|---|---|
| Weidmüller AC Smart (via Loxone) | Loxone WebSocket API, UDP | [LOXONE.md](LOXONE.md#chargers) |
| Zaptec Go / Pro | Zaptec Cloud API | [ZAPTEC.md](ZAPTEC.md) |
| E3/DC integrated wallbox | E3/DC RSCP | [E3DC.md](E3DC.md#wallbox-as-a-charger) |
| Any charger that provides energy, state and mode over HTTP | HTTP | [CHARGER_HTTP_MODBUS.md](CHARGER_HTTP_MODBUS.md#http) |
| Any charger with Modbus TCP registers | Modbus TCP | [CHARGER_HTTP_MODBUS.md](CHARGER_HTTP_MODBUS.md#modbus-tcp) |

## Switchable devices (solar surplus control)

| Device | Guide |
|---|---|
| Shelly relays (Gen3/4, Pro) | [DEVICES.md](DEVICES.md#shelly) |
| Loxone outputs | [DEVICES.md](DEVICES.md#loxone) |
| E3/DC wallbox (on/off or following the surplus) | [DEVICES.md](DEVICES.md#e3dc-wallbox) |

## Virtual meter

A virtual meter adds and subtracts other meters (like Smart-me virtual meters), no hardware needed.
Typical use: **total house load** = grid + solar production + battery discharge − battery charge.
In **Zähler › Zähler hinzufügen** choose «Virtual Meter», pick the source meters with + or −, or use the
template «total house load», which fills in the main meter, solar and battery of the building.

## General tips

- Give every device a fixed address in your network (DHCP reservation in the router).
- Only one system should poll a Modbus device at a time; two pollers can disturb each other.
- Readings are stored on the Swiss 15-minute grid. Live values on the dashboard come more often.
- Problems: the card of each meter or charger shows its connection status; the log is
  `journalctl -u zev-billing.service -f`. For more detail start the service with `ZEV_DEBUG=1`.
