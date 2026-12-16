import { useEffect, useMemo, useState } from 'react';
import { Plug, Wifi, Cloud, Rss, Radio, Cable, Sun, Battery, Globe, Car, Calculator, CheckCircle, AlertCircle, MinusCircle, Layers } from 'lucide-react';
import { api } from '../api/client';
import { useTranslation } from '../i18n';
import { pollWhileVisible } from '../utils/polling';
import type { ConnectionsOverview, Meter, Charger } from '../types';
import MqttPanel from './connections/MqttPanel';
import ProfilesPanel from './connections/ProfilesPanel';
import { MEDIA_LABELS } from './connections/media';

type Tab = 'overview' | 'mqtt' | 'profiles';

const MEDIA_ICONS: Record<string, any> = {
  loxone_api: Wifi, smartme: Cloud, mqtt: Rss, udp: Radio, modbus_tcp: Cable,
  kostal: Sun, e3dc: Battery, http: Globe, zaptec: Car, virtual: Calculator,
};

interface DeviceState { name: string; kind: 'meter' | 'charger'; ok: boolean; error?: string }

// Which /debug/status maps hold the meter and charger states of a medium.
const STATUS_KEYS: Record<string, { meters?: string[]; chargers?: string[] }> = {
  loxone_api: { meters: ['loxone_connections'], chargers: ['loxone_charger_connections'] },
  mqtt: { meters: ['mqtt_connections'], chargers: ['mqtt_charger_connections'] },
  smartme: { meters: ['smartme_connections'] },
  udp: { meters: ['udp_connections'], chargers: ['udp_charger_connections'] },
  modbus_tcp: { meters: ['modbus_connections'], chargers: ['polled_charger_connections'] },
  kostal: { meters: ['modbus_connections'] },
  e3dc: { meters: ['e3dc_meter_connections'], chargers: ['e3dc_charger_connections'] },
  http: { chargers: ['polled_charger_connections'] },
  zaptec: { chargers: ['zaptec_charger_connections'] },
};

const chargerConnType = (media: string) => (media === 'zaptec' ? 'zaptec_api' : media === 'e3dc' ? 'e3dc_api' : media);

function deviceStates(media: string, debug: any, meters: Meter[], chargers: Charger[]): DeviceState[] {
  const keys = STATUS_KEYS[media] || {};
  const lookup = (maps: string[] | undefined, id: number) => {
    for (const k of maps || []) {
      const v = debug?.[k]?.[id] ?? debug?.[k]?.[String(id)];
      if (v) return v;
    }
    return null;
  };
  const out: DeviceState[] = [];
  meters.filter(m => m.connection_type === media && m.is_active).forEach(m => {
    if (media === 'virtual') { out.push({ name: m.name, kind: 'meter', ok: true }); return; }
    const st = lookup(keys.meters, m.id);
    out.push({ name: m.name, kind: 'meter', ok: !!(st && (st.is_connected || st.is_online)), error: st?.last_error || (st ? undefined : '—') });
  });
  chargers.filter(c => c.connection_type === chargerConnType(media) && c.is_active).forEach(c => {
    const st = lookup(keys.chargers, c.id);
    out.push({ name: c.name, kind: 'charger', ok: !!(st && (st.is_connected || st.is_online)), error: st?.last_error || (st ? undefined : '—') });
  });
  return out;
}

export default function Connections() {
  const { t } = useTranslation();
  const [tab, setTab] = useState<Tab>(() => (new URLSearchParams(window.location.search).get('tab') as Tab) || 'overview');
  const [overview, setOverview] = useState<ConnectionsOverview | null>(null);
  const [debug, setDebug] = useState<any>(null);
  const [meters, setMeters] = useState<Meter[]>([]);
  const [chargers, setChargers] = useState<Charger[]>([]);
  const [saving, setSaving] = useState<string | null>(null);

  const load = async () => {
    try {
      const [ov, dbg, ms, cs] = await Promise.all([
        api.getConnectionsOverview(),
        api.getDebugStatus().catch(() => null),
        api.getMeters().catch(() => []),
        api.getChargers().catch(() => []),
      ]);
      setOverview(ov); setDebug(dbg); setMeters(ms || []); setChargers(cs || []);
    } catch { /* keep last state */ }
  };

  useEffect(() => {
    load();
    return pollWhileVisible(load, 15000);
  }, []);

  const toggleMedia = async (type: string, enabled: boolean) => {
    if (!overview) return;
    setSaving(type);
    const disabled = new Set(overview.disabled_media);
    if (enabled) disabled.delete(type); else disabled.add(type);
    try {
      await api.setDisabledMedia(Array.from(disabled));
      await load();
    } finally {
      setSaving(null);
    }
  };

  const cards = useMemo(() => (overview?.media || []).map(m => {
    const states = deviceStates(m.type, debug, meters, chargers);
    const online = states.filter(s => s.ok).length;
    return { ...m, states, online, total: states.length };
  }).sort((a, b) => Number(b.meters + b.chargers > 0) - Number(a.meters + a.chargers > 0)), [overview, debug, meters, chargers]);

  return (
    <div style={{ width: '100%' }}>
      <div className="app-fade-in" style={{ marginBottom: '20px' }}>
        <h1 className="page-title"><Plug size={22} /> {t('connections.title')}</h1>
        <p style={{ margin: 0 }}>{t('connections.subtitle')}</p>
      </div>

      <div className="bec-seg" role="tablist" style={{ marginBottom: '20px' }}>
        {(['overview', 'mqtt', 'profiles'] as Tab[]).map(k => (
          <button key={k} role="tab" aria-pressed={tab === k} onClick={() => setTab(k)}>
            {k === 'overview' ? t('connections.tabOverview') : k === 'mqtt' ? 'MQTT' : t('connections.tabProfiles')}
          </button>
        ))}
      </div>

      {tab === 'overview' && (
        <>
          <p style={{ fontSize: '13px', color: 'var(--ink-2)', margin: '0 0 14px' }}>{t('connections.overviewHelp')}</p>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))', gap: '16px' }}>
            {cards.map(c => {
              const Icon = MEDIA_ICONS[c.type] || Layers;
              const used = c.meters + c.chargers > 0;
              let pill: { color: string; bg: string; text: string; Icon: any };
              if (!used) pill = { color: 'var(--ink-3)', bg: 'var(--gray-100)', text: t('connections.notUsed'), Icon: MinusCircle };
              else if (c.total === 0) pill = { color: 'var(--ink-3)', bg: 'var(--gray-100)', text: t('connections.allInactive'), Icon: MinusCircle };
              else if (c.online === c.total) pill = { color: 'var(--emerald-600)', bg: 'rgba(16,185,129,0.1)', text: t('connections.allOnline'), Icon: CheckCircle };
              else pill = { color: 'var(--amber-700, #b45309)', bg: 'rgba(245,158,11,0.12)', text: `${c.online}/${c.total} ${t('connections.online')}`, Icon: AlertCircle };
              const problems = c.states.filter(s => !s.ok).slice(0, 4);
              return (
                <div key={c.type} className="ui-card" style={{ padding: '18px', opacity: c.enabled ? 1 : 0.75, display: 'flex', flexDirection: 'column', gap: '10px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                    <div style={{ width: 36, height: 36, borderRadius: 10, background: 'var(--brand-soft)', color: 'var(--brand)', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                      <Icon size={18} />
                    </div>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div style={{ fontWeight: 700, color: 'var(--ink)' }}>{MEDIA_LABELS[c.type] || c.type}</div>
                      <div style={{ fontSize: '12px', color: 'var(--ink-3)' }}>
                        {c.meters} {t('connections.meters')} · {c.chargers} {t('connections.chargers')}
                      </div>
                    </div>
                  </div>
                  <span style={{ alignSelf: 'flex-start', display: 'inline-flex', alignItems: 'center', gap: 6, padding: '4px 10px', borderRadius: 999, fontSize: '12px', fontWeight: 600, color: pill.color, background: pill.bg }}>
                    <pill.Icon size={14} /> {pill.text}
                  </span>
                  {problems.length > 0 && (
                    <ul style={{ margin: 0, paddingLeft: '18px', fontSize: '12px', color: 'var(--ink-2)' }}>
                      {problems.map((p, i) => (
                        <li key={i}><strong>{p.name}</strong>{p.error && p.error !== '—' ? `: ${p.error}` : ''}</li>
                      ))}
                    </ul>
                  )}
                  <div style={{ marginTop: 'auto', display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, borderTop: '1px solid var(--line-soft)', paddingTop: 10 }}>
                    <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: '13px', color: 'var(--ink-2)', cursor: 'pointer' }}>
                      <input
                        type="checkbox"
                        checked={c.enabled}
                        disabled={saving === c.type}
                        onChange={e => toggleMedia(c.type, e.target.checked)}
                      />
                      {t('connections.showInMenus')}
                    </label>
                    {c.type === 'mqtt' && (
                      <button className="ui-btn ui-btn-secondary" style={{ minHeight: 30, padding: '0 10px', fontSize: '12px' }} onClick={() => setTab('mqtt')}>
                        {t('connections.openMqtt')}
                      </button>
                    )}
                  </div>
                  {!c.enabled && used && (
                    <div style={{ fontSize: '12px', color: 'var(--ink-3)' }}>{t('connections.hiddenButRunning')}</div>
                  )}
                </div>
              );
            })}
          </div>
        </>
      )}

      {tab === 'mqtt' && <MqttPanel />}
      {tab === 'profiles' && overview && <ProfilesPanel specs={overview.profile_specs} onChanged={load} />}
    </div>
  );
}
