# Zaptec Guide for ZEV Billing

Zaptec Go and Pro chargers are read through the **Zaptec cloud** (the Pi needs internet). The app
shows the live state, takes the energy of each charging session from Zaptec's signed meter values
(OCMF) and assigns the session to a tenant by RFID card.

## What you need

- A Zaptec account (portal.zaptec.com) with access to the installation. A separate user with
  read access just for ZEV Billing is a good idea.
- The **charger ID** (GUID) from the Zaptec portal (charger details). The installation ID is optional.

## Set up

1. **Ladestationen › hinzufügen**, preset **Zaptec**.
2. Zaptec user (e-mail), password, charger ID, optionally the installation ID.
3. Billing method: **Solar split** is the default and usually right for Zaptec (Zaptec has no
   «priority» mode). The charger then shares the building's solar production with the apartments, its solar
   share is billed at the solar car price, the rest at the grid car price.
4. Save. The card shows «Zaptec Connected» and the live state.

## Who charged?

Each session is billed to the tenant whose **RFID card** (Benutzer › RFID-Karte) matches the token
Zaptec reports. Enter the card ID exactly as it appears in the Zaptec portal. A session with an unknown card
cannot be assigned to a tenant.

## How readings are collected

- The live state is polled every 10 seconds (for the dashboard).
- After a session ends, the app fetches the session history with the signed meter values (OCMF) and
  writes 15-minute readings. Sessions missed during a restart are picked up later.
- Times are converted from UTC to Swiss time.
- Old sessions can also be imported from a CSV export.

## Release before charging (optional)

With **«Freigabe erforderlich»** the charger waits after plug-in until it is released for a user,
for example by a Loxone button or by the energy manager (PVision / Solhus):

```
GET http://<PI-IP>/api/webhook/charger-release?charger_id=<ID>&key=<KEY>          status
GET http://<PI-IP>/api/webhook/charger-release?charger_id=<ID>&key=<KEY>&user=1   release for user 1
GET http://<PI-IP>/api/webhook/charger-release?charger_id=<ID>&key=<KEY>&user=2   release for user 2
GET http://<PI-IP>/api/webhook/charger-release?charger_id=<ID>&key=<KEY>&user=9   acknowledge reminder
```

The answer is flat JSON (`{"waiting":1,"remind":0,"released":0,…}`), easy to read in a Loxone virtual
HTTP input (`\i"waiting":\i\v`). The key is set in the charger form, the exact URL is shown there.

- Reminder: the status raises `remind` every few minutes while the car waits.
- «Sperre durch ZEV-Billing (0 A)»: only turn on if no energy manager controls the charger; then the
  app holds the car at 0 A until release and restores the set current afterwards.
- With **PVision**, the energy manager can also report its charge mode (`&mode=full|solar|soft`). With the
  billing method «By PVision charge mode» that mode sets the price per 15 minutes
  (charge now = priority price, solar only = solar price, solar + battery = battery price).

## Troubleshooting

- «Zaptec Disconnected»: user or password wrong, or the user has no access to the installation.
- Session not billed: RFID card not entered for the tenant, or a different spelling of the card ID.
- Energy appears only after the session: that is normal, the signed values come from Zaptec at the end
  of a session (and about hourly while charging).
