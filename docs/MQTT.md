# MQTT Guide for ZEV Billing

With MQTT the meter publishes its readings to a broker and ZEV Billing listens. This suits
WhatWatt Go, Shelly energy meters and anything that can send a number or JSON.

## The broker

`install.sh` installs the broker **Mosquitto** on the Pi (port **1883**) and asks whether it should
require a user name and password. The credentials are stored on the Pi in
`~/zev-billing/.mqtt_credentials`. Your devices connect to `<PI-IP>:1883`.

An external broker works too: enter its host, port and credentials in the meter form.

> Do not forward port 1883 in your router. MQTT stays inside the house.

## Set up a meter

1. **Zähler › Zähler hinzufügen**, connection type **MQTT**.
2. Choose the **device type** (see below). The form suggests a topic like
   `meters/<building>/<apartment>/<meter>`, you can change it to the topic your device uses.
3. Broker: `localhost` if the broker runs on the Pi, port `1883`, user/password if set.
   QoS 1 is recommended.
4. Save. The meter card shows when the first value arrived.

Wildcards (`+`, `#`) in the topic are allowed if you need them.

## Device types and message formats

| Device type | Topic (example) | What is read |
|---|---|---|
| **WhatWatt Go** | the topic set in the WhatWatt app | `energy` in kWh (import), `power` in W, `timestamp` in ms |
| **Shelly Pro 3EM / 3EM** | `<shelly-id>/status/emdata:0` | `total_act` / `total_act_ret` (Wh → kWh, import / export); the app also subscribes to `…/em:0` for live power |
| **Shelly EM** | `<shelly-id>/status/emdata:0` | import / export energy in Wh → kWh |
| **Shelly 2PM** | `<shelly-id>/status/switch:0` | `aenergy.total` minus `ret_aenergy.total` (Wh → kWh), `apower` live |
| **Generic** | any | see below |

On Shelly devices enable MQTT under **Settings › MQTT** (server `<PI-IP>:1883`, «Generic status
update over MQTT» on) and note the topic prefix (default: the device ID).

**Generic** accepts a plain number or JSON. Values are meter readings in **kWh**.

```json
123.456
{"energy": 123.456}
{"power_kwh": 123.456, "energy_export": 12.3}
{"import": 123.456, "export": 12.3, "timestamp": 1735689600000}
```

Recognised import fields: `energy`, `power_kwh`, `total_kwh`, `consumption`, `import`, `value`,
`reading`. Export: `energy_export`, `power_export`, `total_export`, `export`.
`timestamp` (milliseconds) is optional, otherwise the receive time is used.

## Testing

```bash
# watch everything arriving on the broker
mosquitto_sub -h localhost -p 1883 -u <user> -P <password> -t '#' -v

# send a test value
mosquitto_pub -h localhost -p 1883 -u <user> -P <password> -t 'meters/test/meter1' -m '{"energy": 1234.5}'
```

## Troubleshooting

- Nothing arrives: the topic in the meter must match exactly (upper/lower case counts); check with `mosquitto_sub`.
- «Not authorised»: user/password wrong, or the broker requires a login that the device does not send.
- Values look 1000× too big: the device sends Wh with the «Generic» type; choose the matching Shelly type
  or send kWh.
- Broker status: `sudo systemctl status mosquitto`, log `/var/log/mosquitto/mosquitto.log`.
