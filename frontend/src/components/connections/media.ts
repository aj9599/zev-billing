// Display names of the connection media (Settings › Verbindungen).
export const MEDIA_LABELS: Record<string, string> = {
  loxone_api: 'Loxone Miniserver',
  smartme: 'Smart-me (Cloud)',
  mqtt: 'MQTT',
  udp: 'UDP (Legacy)',
  modbus_tcp: 'Modbus TCP',
  kostal: 'Kostal Wechselrichter',
  e3dc: 'E3/DC',
  http: 'HTTP (Ladestationen)',
  zaptec: 'Zaptec (Cloud)',
  virtual: 'Virtueller Zähler',
};

export const PROFILE_TYPE_LABELS: Record<string, string> = {
  loxone: 'Loxone Miniserver',
  mqtt: 'MQTT-Broker',
  modbus_tcp: 'Modbus TCP',
  smartme: 'Smart-me',
  e3dc: 'E3/DC',
  zaptec: 'Zaptec',
};

// Field labels for the preset form.
export const PROFILE_FIELD_LABELS: Record<string, string> = {
  loxone_host: 'Host / IP',
  loxone_mac_address: 'MAC-Adresse (Remote)',
  loxone_connection_mode: 'Verbindung',
  loxone_username: 'Benutzer',
  loxone_password: 'Passwort',
  mqtt_broker: 'Broker (Host / IP)',
  mqtt_port: 'Port',
  mqtt_username: 'Benutzer',
  mqtt_password: 'Passwort',
  ip_address: 'IP-Adresse',
  port: 'Port',
  auth_type: 'Anmeldung',
  username: 'Benutzer',
  password: 'Passwort',
  api_key: 'API-Key',
  client_id: 'Client-ID',
  client_secret: 'Client-Secret',
  e3dc_host: 'Host / IP',
  e3dc_user: 'Portal-Benutzer (RSCP)',
  e3dc_password: 'Portal-Passwort (RSCP)',
  e3dc_rscp_key: 'RSCP-Schlüssel',
  zaptec_username: 'Benutzer',
  zaptec_password: 'Passwort',
};

export const NUMBER_FIELDS = new Set(['mqtt_port', 'port']);

/** Profile type that matches a meter / charger connection type. */
export function profileTypeFor(connectionType: string): string | null {
  switch (connectionType) {
    case 'loxone_api': return 'loxone';
    case 'mqtt': return 'mqtt';
    case 'modbus_tcp':
    case 'kostal': return 'modbus_tcp';
    case 'smartme': return 'smartme';
    case 'e3dc':
    case 'e3dc_api': return 'e3dc';
    case 'zaptec_api': return 'zaptec';
    default: return null;
  }
}

/** Secret fields per preset type (never sent to the browser). */
export const PROFILE_SECRETS: Record<string, string[]> = {
  loxone: ['loxone_password'],
  mqtt: ['mqtt_password'],
  smartme: ['password', 'api_key', 'client_secret'],
  e3dc: ['e3dc_password', 'e3dc_rscp_key'],
  zaptec: ['zaptec_password'],
};

/** Placeholder put into secret fields while a preset is linked; the server
 *  replaces it with the preset's stored secret when the device is saved. */
export const PRESET_SECRET = '__preset__';
