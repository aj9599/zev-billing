import { useEffect, useMemo, useRef, useState } from 'react';
import { Server, Play, Square, Trash2, UserPlus, Pause, Search, Copy } from 'lucide-react';
import { api } from '../../api/client';
import { useTranslation } from '../../i18n';
import { notify } from '../../utils/toast';
import type { MqttBrokerStatus, MqttMonitorMessage, MqttMonitorSnapshot, MqttMonitorTarget, MqttMonitorTopic } from '../../types';

const inputStyle: React.CSSProperties = {
  width: '100%', padding: '8px 11px', borderRadius: 8, border: '1px solid var(--line)',
  background: 'var(--surface)', color: 'var(--ink)', fontSize: 14, boxSizing: 'border-box',
};
const labelStyle: React.CSSProperties = { display: 'block', fontSize: 13, fontWeight: 600, color: 'var(--ink-2)', marginBottom: 4 };
const mono: React.CSSProperties = { fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace', fontSize: 12 };

function errText(e: any): string {
  const raw = e?.message || '';
  try { return JSON.parse(raw).error || raw; } catch { return raw; }
}

function pretty(payload: string): string {
  const s = payload.trim();
  if (!(s.startsWith('{') || s.startsWith('['))) return payload;
  try { return JSON.stringify(JSON.parse(s), null, 2); } catch { return payload; }
}

const fmtTime = (iso: string) => {
  const d = new Date(iso);
  return isNaN(d.getTime()) ? '' : d.toLocaleTimeString('de-CH', { hour12: false });
};

export default function MqttPanel() {
  const { t } = useTranslation();

  // ── Broker ──
  const [broker, setBroker] = useState<MqttBrokerStatus | null>(null);
  const [form, setForm] = useState({ enabled: false, port: 1883, allow_anonymous: false });
  const [newUser, setNewUser] = useState({ username: '', password: '' });
  const [busy, setBusy] = useState(false);

  const loadBroker = async () => {
    try {
      const b = await api.getMqttBroker();
      setBroker(b);
      setForm({ enabled: b.enabled, port: b.port, allow_anonymous: b.allow_anonymous });
    } catch { /* ignore */ }
  };

  const saveBroker = async () => {
    setBusy(true);
    try {
      const b = await api.updateMqttBroker(form);
      setBroker(b);
      if (b.error) notify.error(b.error); else notify.success(t('connections.brokerSaved'));
    } catch (e) {
      notify.error(errText(e));
    } finally { setBusy(false); }
  };

  const addUser = async () => {
    try {
      setBroker(await api.setMqttBrokerUser(newUser.username, newUser.password));
      setNewUser({ username: '', password: '' });
      notify.success(t('connections.brokerUserSaved'));
    } catch (e) { notify.error(errText(e)); }
  };

  const delUser = async (u: string) => {
    if (!window.confirm(t('connections.brokerUserDeleteConfirm').replace('{u}', u))) return;
    try { setBroker(await api.deleteMqttBrokerUser(u)); } catch (e) { notify.error(errText(e)); }
  };

  // ── Live view ──
  const [target, setTarget] = useState<MqttMonitorTarget | null>(null);
  const [targetPw, setTargetPw] = useState('');
  const [snap, setSnap] = useState<MqttMonitorSnapshot | null>(null);
  const [messages, setMessages] = useState<MqttMonitorMessage[]>([]);
  const [topics, setTopics] = useState<MqttMonitorTopic[]>([]);
  const [running, setRunning] = useState(false);
  const [paused, setPaused] = useState(false);
  const [filter, setFilter] = useState('');
  const [selected, setSelected] = useState<string | null>(null);
  const seqRef = useRef(0);
  const pausedRef = useRef(false);
  pausedRef.current = paused;

  useEffect(() => {
    loadBroker();
    api.getMqttMonitorTarget().then(setTarget).catch(() => setTarget({ source: 'builtin', host: 'localhost', port: 1883, username: '', password_set: false }));
    const id = setInterval(loadBroker, 15000);
    return () => clearInterval(id);
  }, []);

  useEffect(() => {
    if (!running) return;
    const tick = async () => {
      if (pausedRef.current || document.hidden) return;
      try {
        const s = await api.getMqttMonitor(seqRef.current);
        setSnap(s);
        setTopics(s.topics);
        if (s.messages.length) {
          seqRef.current = s.messages[s.messages.length - 1].seq;
          setMessages(prev => [...prev, ...s.messages].slice(-300));
        }
        if (!s.running) setRunning(false);
      } catch { /* keep polling */ }
    };
    tick();
    const id = setInterval(tick, 2000);
    return () => clearInterval(id);
  }, [running]);

  // Stop the subscription when leaving the page.
  useEffect(() => () => { api.stopMqttMonitor().catch(() => {}); }, []);

  const start = async () => {
    if (!target) return;
    try {
      await api.setMqttMonitorTarget({ source: target.source, host: target.host, port: target.port, username: target.username, password: targetPw || undefined });
      setTargetPw('');
      seqRef.current = 0;
      setMessages([]); setTopics([]); setSelected(null);
      const s = await api.startMqttMonitor();
      setSnap(s);
      setRunning(true);
      setPaused(false);
    } catch (e) { notify.error(errText(e)); }
  };

  const stop = async () => {
    setRunning(false);
    await api.stopMqttMonitor().catch(() => {});
    setSnap(s => (s ? { ...s, running: false, connected: false } : s));
  };

  const f = filter.trim().toLowerCase();
  const shownTopics = useMemo(() => topics.filter(tp => !f || tp.topic.toLowerCase().includes(f)), [topics, f]);
  const shownMessages = useMemo(() => {
    const list = messages.filter(m => (!selected || m.topic === selected) && (!f || m.topic.toLowerCase().includes(f) || m.payload.toLowerCase().includes(f)));
    return list.slice(-100).reverse();
  }, [messages, selected, f]);
  const selectedTopic = selected ? topics.find(tp => tp.topic === selected) : null;

  const brokerOnSamePort = !!broker && form.enabled && form.port === 1883 && (broker.mosquitto.active || (broker.mosquitto.port_1883_open && !broker.running));

  return (
    <div style={{ display: 'grid', gap: 18 }}>
      {/* Broker card */}
      <div className="ui-card" style={{ padding: 20 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 6 }}>
          <Server size={18} style={{ color: 'var(--brand)' }} />
          <h2 style={{ margin: 0, fontSize: 17, color: 'var(--ink)' }}>{t('connections.brokerTitle')}</h2>
          {broker && (
            <span style={{ marginLeft: 'auto', fontSize: 12, fontWeight: 600, padding: '3px 10px', borderRadius: 999,
              color: broker.running ? 'var(--emerald-600)' : broker.error ? 'var(--red-600)' : 'var(--ink-3)',
              background: broker.running ? 'rgba(16,185,129,0.1)' : broker.error ? 'rgba(239,68,68,0.1)' : 'var(--gray-100)' }}>
              {broker.running ? `${t('connections.brokerRunning')} · ${broker.clients} ${t('connections.brokerClients')}` : broker.error ? t('connections.brokerError') : t('connections.brokerOff')}
            </span>
          )}
        </div>
        <p style={{ fontSize: 13, color: 'var(--ink-2)', margin: '0 0 14px' }}>{t('connections.brokerHelp')}</p>

        {broker && (broker.mosquitto.active || broker.mosquitto.port_1883_open) && (
          <div style={{ fontSize: 13, background: 'var(--blue-50)', border: '1px solid var(--blue-200)', color: 'var(--blue-800)', borderRadius: 10, padding: '10px 12px', marginBottom: 14 }}>
            <strong>{t('connections.mosquittoFound')}</strong> {t('connections.mosquittoHelp')}
            <div style={{ ...mono, marginTop: 6, background: 'var(--surface)', padding: '6px 8px', borderRadius: 6 }}>sudo systemctl disable --now mosquitto</div>
          </div>
        )}
        {broker?.error && <div style={{ fontSize: 13, color: 'var(--red-600)', marginBottom: 12 }}>{broker.error}</div>}

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))', gap: 12, alignItems: 'end' }}>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 14, color: 'var(--ink)', cursor: 'pointer' }}>
            <input type="checkbox" checked={form.enabled} onChange={e => setForm({ ...form, enabled: e.target.checked })} />
            {t('connections.brokerEnable')}
          </label>
          <div>
            <label style={labelStyle}>Port</label>
            <input style={inputStyle} type="number" value={form.port} onChange={e => setForm({ ...form, port: parseInt(e.target.value) || 1883 })} />
          </div>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 14, color: 'var(--ink)', cursor: 'pointer' }}>
            <input type="checkbox" checked={form.allow_anonymous} onChange={e => setForm({ ...form, allow_anonymous: e.target.checked })} />
            {t('connections.brokerAnonymous')}
          </label>
          <button className="ui-btn" disabled={busy} onClick={saveBroker}>{t('common.save')}</button>
        </div>
        {brokerOnSamePort && <p style={{ fontSize: 12, color: 'var(--amber-800)', margin: '8px 0 0' }}>{t('connections.brokerPortConflict')}</p>}
        <p style={{ fontSize: 12, color: 'var(--ink-3)', margin: '8px 0 0' }}>{t('connections.brokerLocalHint')}</p>

        <h3 style={{ fontSize: 14, margin: '18px 0 8px', color: 'var(--ink)' }}>{t('connections.brokerUsers')}</h3>
        {broker && broker.users.length === 0 && <p style={{ fontSize: 13, color: 'var(--ink-3)', margin: '0 0 8px' }}>{t('connections.brokerNoUsers')}</p>}
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 10 }}>
          {broker?.users.map(u => (
            <span key={u} style={{ display: 'inline-flex', alignItems: 'center', gap: 6, padding: '4px 6px 4px 10px', borderRadius: 999, background: 'var(--gray-100)', fontSize: 13, color: 'var(--ink)' }}>
              {u}
              <button aria-label={`${t('common.delete')} ${u}`} onClick={() => delUser(u)} style={{ border: 0, background: 'none', cursor: 'pointer', color: 'var(--ink-3)', display: 'flex' }}><Trash2 size={14} /></button>
            </span>
          ))}
        </div>
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))', gap: 10, alignItems: 'end' }}>
          <div>
            <label style={labelStyle}>{t('connections.username')}</label>
            <input style={inputStyle} value={newUser.username} autoComplete="off" onChange={e => setNewUser({ ...newUser, username: e.target.value })} placeholder="zev-billing" />
          </div>
          <div>
            <label style={labelStyle}>{t('connections.password')}</label>
            <input style={inputStyle} type="password" autoComplete="new-password" value={newUser.password} onChange={e => setNewUser({ ...newUser, password: e.target.value })} />
          </div>
          <button className="ui-btn ui-btn-secondary" disabled={!newUser.username || newUser.password.length < 6} onClick={addUser}>
            <UserPlus size={16} /> {t('connections.brokerUserAdd')}
          </button>
        </div>
        {broker && broker.running && broker.client_list.length > 0 && (
          <details style={{ marginTop: 14 }}>
            <summary style={{ fontSize: 13, cursor: 'pointer', color: 'var(--ink-2)' }}>{t('connections.brokerConnected')} ({broker.client_list.length})</summary>
            <ul style={{ ...mono, margin: '6px 0 0', paddingLeft: 18, color: 'var(--ink-2)' }}>
              {broker.client_list.map(c => <li key={c}>{c}</li>)}
            </ul>
          </details>
        )}
      </div>

      {/* Live view */}
      <div className="ui-card" style={{ padding: 20 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap', marginBottom: 12 }}>
          <h2 style={{ margin: 0, fontSize: 17, color: 'var(--ink)' }}>{t('connections.liveTitle')}</h2>
          {snap && running && (
            <span style={{ fontSize: 12, fontWeight: 600, padding: '3px 10px', borderRadius: 999,
              color: snap.connected ? 'var(--emerald-600)' : 'var(--amber-800)',
              background: snap.connected ? 'rgba(16,185,129,0.1)' : 'rgba(245,158,11,0.12)' }}>
              {snap.connected ? `${t('connections.liveConnected')} ${snap.target}` : t('connections.liveConnecting')}
            </span>
          )}
          <div style={{ marginLeft: 'auto', display: 'flex', gap: 8 }}>
            {running && (
              <button className="ui-btn ui-btn-secondary" onClick={() => setPaused(!paused)}>
                {paused ? <Play size={16} /> : <Pause size={16} />} {paused ? t('connections.liveResume') : t('connections.livePause')}
              </button>
            )}
            {running
              ? <button className="ui-btn ui-btn-secondary" onClick={stop}><Square size={16} /> {t('connections.liveStop')}</button>
              : <button className="ui-btn" onClick={start} disabled={!target}><Play size={16} /> {t('connections.liveStart')}</button>}
          </div>
        </div>

        {target && !running && (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(160px, 1fr))', gap: 10, marginBottom: 12 }}>
            <div>
              <label style={labelStyle}>{t('connections.liveSource')}</label>
              <select style={inputStyle} value={target.source} onChange={e => setTarget({ ...target, source: e.target.value as any })}>
                <option value="builtin">{t('connections.liveSourceBuiltin')}</option>
                <option value="external">{t('connections.liveSourceExternal')}</option>
              </select>
            </div>
            {target.source === 'external' && (
              <>
                <div>
                  <label style={labelStyle}>Host</label>
                  <input style={inputStyle} value={target.host} onChange={e => setTarget({ ...target, host: e.target.value })} placeholder="localhost" />
                </div>
                <div>
                  <label style={labelStyle}>Port</label>
                  <input style={inputStyle} type="number" value={target.port} onChange={e => setTarget({ ...target, port: parseInt(e.target.value) || 1883 })} />
                </div>
                <div>
                  <label style={labelStyle}>{t('connections.username')}</label>
                  <input style={inputStyle} value={target.username} autoComplete="off" onChange={e => setTarget({ ...target, username: e.target.value })} />
                </div>
                <div>
                  <label style={labelStyle}>{t('connections.password')}</label>
                  <input style={inputStyle} type="password" autoComplete="new-password" value={targetPw} placeholder={target.password_set ? t('connections.secretStored') : ''} onChange={e => setTargetPw(e.target.value)} />
                </div>
              </>
            )}
          </div>
        )}

        {snap?.error && <div style={{ fontSize: 13, color: 'var(--red-600)', marginBottom: 10 }}>{snap.error}</div>}

        {(running || topics.length > 0) && (
          <>
            <div style={{ position: 'relative', marginBottom: 10 }}>
              <Search size={15} style={{ position: 'absolute', left: 10, top: 10, color: 'var(--ink-3)' }} />
              <input style={{ ...inputStyle, paddingLeft: 32 }} value={filter} onChange={e => setFilter(e.target.value)} placeholder={t('connections.liveFilter')} />
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: 'minmax(220px, 1fr) 2fr', gap: 12 }} className="mqtt-live-grid">
              <div style={{ border: '1px solid var(--line-soft)', borderRadius: 10, maxHeight: 460, overflowY: 'auto' }}>
                <div style={{ fontSize: 12, fontWeight: 700, color: 'var(--ink-3)', padding: '8px 10px', borderBottom: '1px solid var(--line-soft)' }}>
                  {t('connections.liveTopics')} ({shownTopics.length})
                </div>
                {shownTopics.length === 0 && <div style={{ fontSize: 13, color: 'var(--ink-3)', padding: 12 }}>{t('connections.liveWaiting')}</div>}
                {shownTopics.map(tp => (
                  <button key={tp.topic} onClick={() => setSelected(selected === tp.topic ? null : tp.topic)}
                    style={{ display: 'block', width: '100%', textAlign: 'left', border: 0, borderBottom: '1px solid var(--line-soft)', cursor: 'pointer', padding: '7px 10px',
                      background: selected === tp.topic ? 'var(--brand-soft)' : 'transparent', color: 'var(--ink)' }}>
                    <div style={{ ...mono, fontWeight: 600, wordBreak: 'break-all' }}>{tp.topic}</div>
                    <div style={{ ...mono, color: 'var(--ink-3)', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{tp.payload}</div>
                    <div style={{ fontSize: 11, color: 'var(--ink-3)' }}>{tp.count}× · {fmtTime(tp.last)}</div>
                  </button>
                ))}
              </div>
              <div style={{ border: '1px solid var(--line-soft)', borderRadius: 10, maxHeight: 460, overflowY: 'auto' }}>
                {selectedTopic && (
                  <div style={{ padding: 10, borderBottom: '1px solid var(--line-soft)', background: 'var(--gray-50)' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <strong style={{ ...mono, wordBreak: 'break-all', flex: 1 }}>{selectedTopic.topic}</strong>
                      <button aria-label={t('connections.copyTopic')} title={t('connections.copyTopic')} onClick={() => navigator.clipboard?.writeText(selectedTopic.topic)}
                        style={{ border: 0, background: 'none', cursor: 'pointer', color: 'var(--ink-2)' }}><Copy size={14} /></button>
                    </div>
                    <pre style={{ ...mono, margin: '6px 0 0', whiteSpace: 'pre-wrap', wordBreak: 'break-all', color: 'var(--ink)' }}>{pretty(selectedTopic.payload)}</pre>
                  </div>
                )}
                <div style={{ fontSize: 12, fontWeight: 700, color: 'var(--ink-3)', padding: '8px 10px', borderBottom: '1px solid var(--line-soft)' }}>
                  {t('connections.liveMessages')}{paused ? ` · ${t('connections.livePaused')}` : ''}
                </div>
                {shownMessages.map(m => (
                  <div key={m.seq} style={{ padding: '6px 10px', borderBottom: '1px solid var(--line-soft)' }}>
                    <div style={{ fontSize: 11, color: 'var(--ink-3)' }}>{fmtTime(m.time)}{m.retain ? ' · retained' : ''} · {m.size} B</div>
                    <div style={{ ...mono, fontWeight: 600, color: 'var(--brand)', wordBreak: 'break-all' }}>{m.topic}</div>
                    <div style={{ ...mono, color: 'var(--ink)', wordBreak: 'break-all' }}>{m.payload}</div>
                  </div>
                ))}
              </div>
            </div>
          </>
        )}
        {!running && topics.length === 0 && <p style={{ fontSize: 13, color: 'var(--ink-3)', margin: 0 }}>{t('connections.liveHelp')}</p>}
      </div>
    </div>
  );
}
