import { useEffect, useState } from 'react';
import { Bell, AlertTriangle, CheckCircle, Send, Trash2 } from 'lucide-react';
import { api, PushPrefs, PushStatus } from '../api/client';

type T = (key: string) => string;

// Push notifications: this browser subscribes with the key of mein-zev.ch, the
// Pi passes the subscription on and mein-zev.ch sends the messages (also when
// this Pi is off). On iPhone only in the app on the home screen (iOS 16.4+).

const isIOS = () => /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
const isStandalone = () => window.matchMedia('(display-mode: standalone)').matches || (navigator as any).standalone === true;
const pushSupported = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
const secure = () => window.isSecureContext;

function browserLabel(): string {
  const ua = navigator.userAgent;
  const dev = /iPhone/.test(ua) ? 'iPhone' : /iPad/.test(ua) || (isIOS() && !/iPhone/.test(ua)) ? 'iPad' : /Android/.test(ua) ? 'Android'
    : /Mac OS X/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : 'Browser';
  const br = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /SamsungBrowser/.test(ua) ? 'Samsung Internet' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : '';
  if (isStandalone()) return `${dev} · App`;
  return br ? `${dev} · ${br}` : dev;
}

function keyBytes(b64: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (b64.length % 4)) % 4);
  const raw = atob((b64 + pad).replace(/-/g, '+').replace(/_/g, '/'));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

const reason = (e: unknown) => {
  const raw = e instanceof Error ? e.message : String(e);
  try { return JSON.parse(raw).message || raw; } catch { return raw; }
};

const btn = (primary: boolean): React.CSSProperties => ({
  display: 'inline-flex', alignItems: 'center', justifyContent: 'center', gap: 6, padding: '9px 16px', borderRadius: 9,
  border: primary ? 'none' : '1.5px solid var(--gray-200)',
  background: primary ? 'var(--brand)' : 'var(--surface)', color: primary ? 'white' : 'var(--brand)',
  fontSize: 13.5, fontWeight: 700, cursor: 'pointer',
});

const box = (kind: 'info' | 'ok' | 'warn' | 'error'): React.CSSProperties => ({
  display: 'flex', gap: 8, padding: '10px 12px', margin: '0 0 14px', borderRadius: 9, fontSize: 13, lineHeight: 1.5,
  ...(kind === 'ok' ? { backgroundColor: 'rgba(16,185,129,0.08)', border: '1px solid rgba(16,185,129,0.3)', color: 'var(--emerald-700, #0b7a51)' }
    : kind === 'error' ? { backgroundColor: 'var(--red-50)', border: '1px solid var(--red-200)', color: 'var(--red-700)' }
      : kind === 'warn' ? { backgroundColor: 'var(--amber-50, #fff7e6)', border: '1px solid var(--amber-200, #f6dfa5)', color: 'var(--amber-800, #7a4e00)' }
        : { backgroundColor: 'var(--neutral-50, #f4f6f7)', border: '1px solid var(--gray-200)', color: 'var(--gray-600)' }),
});

const check: React.CSSProperties = { display: 'flex', gap: 10, alignItems: 'flex-start', padding: '10px 0', borderBottom: '1px solid var(--gray-100)', cursor: 'pointer' };
const sel: React.CSSProperties = { padding: '5px 8px', border: '1px solid var(--gray-200)', borderRadius: 7, fontSize: 14, background: 'var(--surface)', color: 'inherit' };

const minLabel = (m: number, t: T) => (m < 60 ? `${m} ${t('settings.minutesShort')}` : `${m / 60} ${t('settings.hoursShort')}`);

function withTimeout<T>(p: Promise<T>, ms: number, text: () => string): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(text())), ms);
    p.then((v) => { clearTimeout(timer); resolve(v); }, (e) => { clearTimeout(timer); reject(e); });
  });
}

export default function PushCard({ t }: { t: T }) {
  const [st, setSt] = useState<PushStatus | null>(null);
  const [sub, setSub] = useState<PushSubscription | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'ok' | 'error'; text: string } | null>(null);
  const [prefs, setPrefs] = useState<PushPrefs>({ meters: true, device: true, recovery: true, device_after_min: 10 });

  const load = async () => {
    try {
      const s = await api.getPush();
      setSt(s);
      let current: PushSubscription | null = null;
      if (pushSupported() && secure()) {
        const reg = await navigator.serviceWorker.getRegistration();
        current = reg ? await reg.pushManager.getSubscription() : null;
      }
      setSub(current);
      const mine = current && s.subscriptions.find((x) => x.endpoint === current!.endpoint);
      if (mine) setPrefs(mine.prefs);
    } catch (e) {
      setMsg({ kind: 'error', text: reason(e) });
    }
  };
  useEffect(() => { load(); }, []);

  const here = st && sub ? st.subscriptions.find((x) => x.endpoint === sub.endpoint) : undefined;

  // Waits for the app's service worker, registering it if the browser has none
  // (e.g. after clearing website data). Never waits forever.
  const workerReady = async (timeoutText: string): Promise<ServiceWorkerRegistration> => {
    let reg = await navigator.serviceWorker.getRegistration();
    if (!reg) reg = await navigator.serviceWorker.register('/sw.js', { scope: '/' });
    if (reg.active) return reg;
    return withTimeout(navigator.serviceWorker.ready, 20000, () => {
      const r = reg!;
      const state = r.installing ? 'installing' : r.waiting ? 'waiting' : 'none';
      return `${timeoutText} (${state})`;
    });
  };

  const enable = async () => {
    if (!st?.public_key) return;
    setBusy(true); setMsg(null);
    try {
      const perm = await Notification.requestPermission();
      if (perm !== 'granted') { setMsg({ kind: 'error', text: t('push.denied') }); return; }
      const reg = await workerReady(t('push.workerTimeout'));
      let s = await reg.pushManager.getSubscription();
      const key = keyBytes(st.public_key);
      const old = s?.options?.applicationServerKey ? new Uint8Array(s.options.applicationServerKey) : null;
      if (s && old && (old.length !== key.length || old.some((v, i) => v !== key[i]))) { await s.unsubscribe(); s = null; }
      if (!s) {
        s = await withTimeout(reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key }), 20000, () => t('push.serviceTimeout'));
      }
      const j = s.toJSON();
      await withTimeout(api.pushSubscribe({ endpoint: j.endpoint!, keys: { p256dh: j.keys!.p256dh, auth: j.keys!.auth }, label: browserLabel(), prefs }), 30000, () => t('push.portalTimeout'));
      setSub(s);
      const r = await withTimeout(api.pushTest(j.endpoint), 30000, () => '').catch(() => null);
      await load();
      setMsg({ kind: 'ok', text: r && r.sent ? t('push.enabledTest') : t('push.enabled') });
    } catch (e) {
      setMsg({ kind: 'error', text: `${t('push.enableFailed')} ${reason(e)}` });
    } finally {
      setBusy(false);
    }
  };

  const disable = async () => {
    if (!sub) return;
    setBusy(true); setMsg(null);
    try {
      await api.pushUnsubscribe(sub.endpoint).catch(() => null);
      await sub.unsubscribe();
      setSub(null);
      await load();
      setMsg({ kind: 'ok', text: t('push.disabled') });
    } catch (e) {
      setMsg({ kind: 'error', text: reason(e) });
    } finally {
      setBusy(false);
    }
  };

  const test = async () => {
    setBusy(true); setMsg(null);
    try {
      const r = await api.pushTest(here ? sub!.endpoint : '');
      setMsg(r.sent ? { kind: 'ok', text: t('push.testSent').replace('{n}', String(r.sent)) + (r.failed ? ` ${t('push.testFailed')} ${(r.errors || []).join('; ')}` : '') }
        : { kind: 'error', text: `${t('push.testNone')} ${(r.errors || []).join('; ')}` });
      await load();
    } catch (e) {
      setMsg({ kind: 'error', text: reason(e) });
    } finally {
      setBusy(false);
    }
  };

  const savePrefs = async (p: PushPrefs) => {
    setPrefs(p);
    if (!here || !sub) return;
    const j = sub.toJSON();
    try {
      await api.pushSubscribe({ endpoint: j.endpoint!, keys: { p256dh: j.keys!.p256dh, auth: j.keys!.auth }, label: here.label, prefs: p });
    } catch (e) {
      setMsg({ kind: 'error', text: reason(e) });
    }
  };

  const setThreshold = async (m: number) => {
    try {
      const r = await api.setMeterOfflineMinutes(m);
      setSt((s) => (s ? { ...s, meter_offline_minutes: r.meter_offline_minutes } : s));
    } catch (e) {
      setMsg({ kind: 'error', text: reason(e) });
    }
  };

  const remove = async (endpoint: string) => {
    if (!window.confirm(t('push.removeConfirm'))) return;
    try {
      await api.pushUnsubscribe(endpoint);
      if (sub && sub.endpoint === endpoint) { await sub.unsubscribe().catch(() => false); setSub(null); }
      await load();
    } catch (e) {
      setMsg({ kind: 'error', text: reason(e) });
    }
  };

  // What this browser can do.
  let state: React.ReactNode = null;
  if (st && !st.paired) state = <div style={box('info')}>{t('push.notPaired')}</div>;
  else if (st && st.error) state = <div style={box('error')}><AlertTriangle size={15} style={{ flexShrink: 0 }} /> {t('push.portalError')} {st.error}</div>;
  else if (!secure()) state = <div style={box('info')}>{t('push.needsHttps')}</div>;
  else if (isIOS() && !isStandalone()) {
    state = (
      <div style={box('warn')}>
        <div>
          <b>{t('push.iosTitle')}</b>
          <ol style={{ margin: '6px 0 0', paddingLeft: 18 }}>
            <li>{t('push.iosStep1')}</li>
            <li>{t('push.iosStep2')}</li>
            <li>{t('push.iosStep3')}</li>
          </ol>
        </div>
      </div>
    );
  } else if (!pushSupported()) state = <div style={box('info')}>{t('push.unsupported')}</div>;
  else if (Notification.permission === 'denied') state = <div style={box('warn')}>{isIOS() ? t('push.blockedIOS') : t('push.blocked')}</div>;

  const canEnable = !!st?.public_key && !state;

  return (
    <div className="settings-card" style={{
      backgroundColor: 'var(--surface)', borderRadius: '14px', border: '1px solid var(--gray-200)',
      boxShadow: '0 1px 3px rgba(0,0,0,0.06)', overflow: 'hidden', animation: 'st-fadeSlideIn 0.4s ease-out both'
    }}>
      <div style={{ padding: '20px 24px', borderBottom: '1px solid var(--gray-100)', display: 'flex', alignItems: 'center', gap: '12px' }}>
        <div style={{ width: 40, height: 40, borderRadius: 10, background: 'var(--brand)', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }}>
          <Bell size={20} color="white" />
        </div>
        <div style={{ flex: 1 }}>
          <h2 style={{ fontSize: 18, fontWeight: 700, margin: 0, marginBottom: 2, color: 'var(--gray-800)' }}>{t('push.title')}</h2>
          <p style={{ fontSize: 13, color: 'var(--gray-400)', margin: 0 }}>{t('push.desc')}</p>
        </div>
        {here && <span style={{ fontSize: 12, fontWeight: 700, padding: '3px 10px', borderRadius: 99, background: 'rgba(16,185,129,0.12)', color: 'var(--emerald-700, #0b7a51)', whiteSpace: 'nowrap' }}>{t('push.on')}</span>}
      </div>

      <div style={{ padding: '18px 24px 22px' }}>
        {msg && (
          <div style={box(msg.kind)}>
            {msg.kind === 'ok' ? <CheckCircle size={15} style={{ flexShrink: 0 }} /> : <AlertTriangle size={15} style={{ flexShrink: 0 }} />} {msg.text}
          </div>
        )}
        {!st ? <div style={{ fontSize: 13, color: 'var(--gray-400)' }}>…</div> : (
          <>
            {state}
            {!state && !here && <p style={{ fontSize: 14, color: 'var(--gray-600)', margin: '0 0 14px', lineHeight: 1.55 }}>{t('push.intro')}</p>}
            {!state && here && <p style={{ fontSize: 14, color: 'var(--gray-600)', margin: '0 0 14px', lineHeight: 1.55 }}>{t('push.thisOn').replace('{label}', here.label)}</p>}

            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginBottom: 18 }}>
              {canEnable && !here && <button style={btn(true)} disabled={busy} onClick={enable}><Bell size={15} /> {busy ? t('push.enabling') : t('push.enable')}</button>}
              {st.subscriptions.length > 0 && <button style={btn(!!here)} disabled={busy} onClick={test}><Send size={14} /> {t('push.test')}</button>}
              {here && <button style={btn(false)} disabled={busy} onClick={disable}>{t('push.disable')}</button>}
            </div>

            {st.paired && (
              <>
                <div style={{ fontSize: 13, fontWeight: 700, color: 'var(--gray-700)', margin: '0 0 4px' }}>{t('push.whatTitle')}</div>
                <div style={{ fontSize: 12, color: 'var(--gray-500)', marginBottom: 6 }}>{here ? t('push.whatThis') : t('push.whatBefore')}</div>
                <label style={check}>
                  <input type="checkbox" checked={prefs.meters} onChange={(e) => savePrefs({ ...prefs, meters: e.target.checked })} style={{ width: 18, height: 18, accentColor: 'var(--brand)', marginTop: 1 }} />
                  <div style={{ flex: 1 }}>
                    <div style={{ fontSize: 14, fontWeight: 600, color: 'var(--gray-800)' }}>{t('push.meters')}</div>
                    <div style={{ fontSize: 12, color: 'var(--gray-500)', display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap', marginTop: 4 }}>
                      {t('settings.meterOfflineAfter')}
                      <select value={st.meter_offline_minutes} onChange={(e) => setThreshold(Number(e.target.value))} onClick={(e) => e.stopPropagation()} style={sel} aria-label={t('settings.meterOfflineAfter')}>
                        {[15, 30, 60, 120, 360, 720, 1440].map((m) => <option key={m} value={m}>{minLabel(m, t)}</option>)}
                      </select>
                      <span>{t('push.metersHint')}</span>
                    </div>
                  </div>
                </label>
                <label style={check}>
                  <input type="checkbox" checked={prefs.device} onChange={(e) => savePrefs({ ...prefs, device: e.target.checked })} style={{ width: 18, height: 18, accentColor: 'var(--brand)', marginTop: 1 }} />
                  <div style={{ flex: 1 }}>
                    <div style={{ fontSize: 14, fontWeight: 600, color: 'var(--gray-800)' }}>{t('push.device')}</div>
                    <div style={{ fontSize: 12, color: 'var(--gray-500)', display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap', marginTop: 4 }}>
                      {t('push.deviceHint')}
                      <select value={prefs.device_after_min} onChange={(e) => savePrefs({ ...prefs, device_after_min: Number(e.target.value) })} onClick={(e) => e.stopPropagation()} style={sel} aria-label={t('push.device')}>
                        {st.device_choices.map((m) => <option key={m} value={m}>{t('push.after')} {minLabel(m, t)}</option>)}
                      </select>
                    </div>
                  </div>
                </label>
                <label style={{ ...check, borderBottom: 0 }}>
                  <input type="checkbox" checked={prefs.recovery} onChange={(e) => savePrefs({ ...prefs, recovery: e.target.checked })} style={{ width: 18, height: 18, accentColor: 'var(--brand)', marginTop: 1 }} />
                  <div>
                    <div style={{ fontSize: 14, fontWeight: 600, color: 'var(--gray-800)' }}>{t('push.recovery')}</div>
                    <div style={{ fontSize: 12, color: 'var(--gray-500)' }}>{t('push.recoveryHint')}</div>
                  </div>
                </label>
              </>
            )}

            {st.subscriptions.length > 0 && (
              <>
                <div style={{ fontSize: 13, fontWeight: 700, color: 'var(--gray-700)', margin: '14px 0 4px' }}>{t('push.devices')}</div>
                {st.subscriptions.map((s) => (
                  <div key={s.endpoint} style={{ display: 'flex', alignItems: 'center', gap: 10, padding: '8px 0', borderTop: '1px solid var(--gray-100)', fontSize: 13 }}>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div style={{ fontWeight: 600, color: 'var(--gray-800)' }}>{s.label}{sub && s.endpoint === sub.endpoint ? ` · ${t('push.thisDevice')}` : ''}</div>
                      <div style={{ fontSize: 12, color: s.last_error ? 'var(--red-600)' : 'var(--gray-500)' }}>
                        {s.user ? `${s.user} · ` : ''}{s.last_error ? s.last_error : s.last_ok ? `${t('push.lastDelivered')} ${new Date(s.last_ok).toLocaleString(undefined, { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false })}` : t('push.noneYet')}
                      </div>
                    </div>
                    <button onClick={() => remove(s.endpoint)} aria-label={t('push.remove')} title={t('push.remove')}
                      style={{ background: 'none', border: 0, color: 'var(--gray-400)', cursor: 'pointer', padding: 6 }}><Trash2 size={16} /></button>
                  </div>
                ))}
              </>
            )}
          </>
        )}
      </div>
    </div>
  );
}
