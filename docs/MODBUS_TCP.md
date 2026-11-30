# Modbus TCP Guide for ZEV Billing

ZEV Billing reads energy meters (and Kostal inverters) directly over Modbus TCP in your network.
You need a few values from the device manual.

## What you need from the manual

| Value | Typical | German manuals often say |
|---|---|---|
| IP address and port | port **502** | IP-Adresse, Port |
| Unit ID (slave ID) | **1** (1–247) | Geräteadresse, Slave-ID |
| Function code | **FC03** Holding Registers, sometimes FC04 Input Registers | Befehl 03 / 04 |
| Data type | **float32** (most meters) | Datentyp (Float, 16-Bit …) |
| Register of the **import energy** (kWh) | | IO-Adresse, Wirkenergie Bezug |
| Register of the **export energy** (optional) | | Wirkenergie Lieferung |

First enable Modbus TCP on the device, if it has a switch for it.

## Set up a meter

1. **Zähler › Zähler hinzufügen**, connection type **Modbus TCP**.
2. IP address, port, unit ID.
3. Function code and data type as in the manual. Supported: float32, float64, int32, int16,
   uint32, uint16. The number of registers follows from the data type.
4. Import register address. **Addresses start at 0**: if the manual says `40001`, enter `0`;
   `40002` → `1`, and so on (subtract 40001).
5. For solar or other two-way meters tick «Export register» and enter its address.
6. Save. The card shows «Modbus Connected» and the first reading.

The register must contain the meter reading in **kWh**.

### Examples

| Meter | Unit ID | Function | Data type | Import | Export |
|---|---|---|---|---|---|
| Plain energy meter | 1 | FC03 | float32 | 0 | off |
| Solar meter | 1 | FC03 | float32 | 0 | 2 |
| Meter with input registers | 1 | **FC04** | float32 | 0 | off |

## Kostal inverter

For Kostal **Plenticore** and **PIKO** inverters there is a ready-made connection type
**Kostal Inverter (Modbus TCP)**. It reads the inverter's total yield and is meant for a **solar meter**
(inverters are not MID-certified, so use it for monitoring; for billing a certified meter is better).

1. On the inverter enable Modbus TCP: **Settings › Modbus / SunSpec**.
2. In the app: connection type **Kostal Inverter**, enter the IP address. Port **1502** and unit ID **71**
   are preset; only change them if you changed them on the inverter.
3. Save. The register (total yield, Wh), the word order and the conversion to kWh are set automatically.

Kostal inverters accept **only one Modbus client at a time**. If a second system (e.g. another
energy manager) polls the inverter, one of them will fail.

## Troubleshooting

- «Modbus Disconnected»: wrong IP or port, Modbus TCP not enabled, or another system holds the only
  connection slot.
- Strange or huge numbers: wrong data type or register off by one (try address −1 / +1), or the
  device stores Wh instead of kWh.
- Value 0: wrong function code (FC03 vs FC04) or wrong unit ID.
