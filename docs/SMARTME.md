# Smart-me Guide for ZEV Billing

Smart-me meters send their data to the Smart-me cloud. ZEV Billing reads it from there, so the
meter does not need to be in the same network as the Pi, but the Pi needs internet.

## What you need

- A Smart-me account with the meter registered and online.
- An **API key** (recommended), or your Smart-me user name and password, or OAuth client
  credentials (from Smart-me support, only for special cases).
- The **device ID** of the meter (UUID, in the Smart-me web portal under device details or in the app).

## Create an API key

1. Sign in at [smart-me.com](https://smart-me.com) → **Settings › API Access**.
2. «Generate New API Key», name it e.g. «ZEV Billing».
3. Copy the key right away, it is shown only once.

## Set up in ZEV Billing

1. **Zähler › Zähler hinzufügen**, connection type **Smart-me API**.
2. Choose the authentication (API key, Basic or OAuth) and enter the credentials.
3. Enter the device ID and save. The first values appear within about 5 minutes.

## What is read

- `CounterReading` (import) and `CounterReadingExport` (export), converted from Wh to kWh.
- `ActivePower` for the live display.
- The time stamp from Smart-me (`ValueDate`), so readings line up with the 15-minute grid.
- Polled every 5 minutes.

## Troubleshooting

- «Unauthorized»: key or password wrong, or the key was deleted in Smart-me.
- No values: the meter is offline in the Smart-me portal, or the device ID is wrong.
- Create only **one** meter per Smart-me device, the API has rate limits.
