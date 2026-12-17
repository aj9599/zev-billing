import { useEffect, useState } from 'react';
import { Globe, AlertTriangle, CheckCircle, Link2, RefreshCw } from 'lucide-react';
import { api, RemoteAccessStatus } from '../api/client';

type T = (key: string) => string;

const fmtWhen = (s?: string) => {
  if (!s) return '—';
  const d = new Date(s);
  if (isNaN(d.getTime())) return '—';
  return d.toLocaleString(undefined, { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit', hour12: false });
};

const pillStyle = (bg: string, fg: string): React.CSSProperties => ({
  fontSize: 12, fontWeight: 700, padding: '3px 10px', borderRadius: 99, background: bg, color: fg, whiteSpace: 'nowrap',
});

const row: React.CSSProperties = {
  display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12,
  padding: '11px 0', borderBottom: '1px solid var(--gray-100)', fontSize: 14, color: 'var(--gray-700)',
};

const btn = (primary: boolean, danger = false): React.CSSProperties => ({
  display: 'inline-flex', alignItems: 'center', justifyContent: 'center', gap: 6, padding: '9px 16px', borderRadius: 9,
  border: primary ? 'none' : `1.5px solid ${danger ? 'var(--red-200)' : 'var(--gray-200)'}`,
  background: primary ? 'var(--brand)' : 'var(--surface)', color: primary ? 'white' : danger ? 'var(--red-600)' : 'var(--brand)',
  fontSize: 13.5, fontWeight: 700, cursor: 'pointer',
});

export default function RemoteAccessCard({ t }: { t: T }) {
  const [st, setSt] = useState<RemoteAccessStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [now, setNow] = useState(Date.now());

  const load = async () => {
    try {
      setSt(await api.getRemoteAccess());
    } catch (e: any) {
      setError(e?.message || String(e));
    }
  };

  useEffect(() => { load(); }, []);

  // While a code is shown: tick the countdown and watch for the pairing.
  useEffect(() => {
    if (!st?.pairing_code && st?.tunnel_state !== 'starting') return;
    const tick = setInterval(() => setNow(Date.now()), 1000);
    const poll = setInterval(load, 3000);
    return () => { clearInterval(tick); clearInterval(poll); };
  }, [st?.pairing_code, st?.tunnel_state]);

  const run = async (fn: () => Promise<RemoteAccessStatus>) => {
    setBusy(true);
    setError(null);
    try {
      setSt(await fn());
    } catch (e: any) {
      setError(e?.message || String(e));
    } finally {
      setBusy(false);
    }
  };

  const unpair = () => {
    if (window.confirm(t('remote.unpairConfirm'))) run(() => api.unpairRemoteAccess());
  };

  const left = st?.pairing_expires ? Math.max(0, Math.floor((new Date(st.pairing_expires).getTime() - now) / 1000)) : 0;
  const remote = api.isRemoteSession();

  let status: React.ReactNode = null;
  if (st) {
    if (!st.paired) status = <span style={pillStyle('var(--neutral-100, #eef2f3)', 'var(--gray-500)')}>{st.pairing_code ? t('remote.waiting') : t('remote.notPaired')}</span>;
    else if (!st.enabled) status = <span style={pillStyle('var(--neutral-100, #eef2f3)', 'var(--gray-500)')}>{t('remote.off')}</span>;
    else if (st.last_heartbeat && (st.tunnel_state === 'running' || !st.has_tunnel)) status = <span style={pillStyle('rgba(16,185,129,0.12)', 'var(--emerald-700, #0b7a51)')}>{t('remote.active')}</span>;
    else if (st.tunnel_state === 'error' || st.tunnel_state === 'missing' || st.last_error) status = <span style={pillStyle('rgba(239,68,68,0.1)', 'var(--red-700)')}>{t('remote.problem')}</span>;
    else status = <span style={pillStyle('rgba(245,158,11,0.14)', 'var(--amber-700)')}>{t('remote.connecting')}</span>;
  }

  return (
    <div className="settings-card" style={{
      backgroundColor: 'var(--surface)', borderRadius: '14px', border: '1px solid var(--gray-200)',
      boxShadow: '0 1px 3px rgba(0,0,0,0.06)', overflow: 'hidden', animation: 'st-fadeSlideIn 0.4s ease-out both'
    }}>
      <div style={{ padding: '20px 24px', borderBottom: '1px solid var(--gray-100)', display: 'flex', alignItems: 'center', gap: '12px' }}>
        <div style={{
          width: '40px', height: '40px', borderRadius: '10px', background: 'var(--brand)',
          display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0
        }}>
          <Globe size={20} color="white" />
        </div>
        <div style={{ flex: 1 }}>
          <h2 style={{ fontSize: '18px', fontWeight: '700', margin: 0, marginBottom: '2px', color: 'var(--gray-800)' }}>
            {t('remote.title')}
          </h2>
          <p style={{ fontSize: '13px', color: 'var(--gray-400)', margin: 0 }}>{t('remote.desc')}</p>
        </div>
        {status}
      </div>

      <div style={{ padding: '18px 24px 22px' }}>
        {error && (
          <div style={{
            display: 'flex', gap: 8, padding: '10px 12px', marginBottom: 14, borderRadius: 9,
            backgroundColor: 'var(--red-50)', border: '1px solid var(--red-200)', color: 'var(--red-700)', fontSize: 12.5
          }}>
            <AlertTriangle size={15} style={{ flexShrink: 0 }} /> {error}
          </div>
        )}

        {st && !st.paired && !st.pairing_code && (
          <>
            <p style={{ fontSize: 14, color: 'var(--gray-600)', margin: '0 0 14px', lineHeight: 1.55 }}>{t('remote.intro')}</p>
            <button style={btn(true)} disabled={busy} onClick={() => run(() => api.startRemotePairing())}>
              <Link2 size={15} /> {busy ? t('remote.gettingCode') : t('remote.pair')}
            </button>
          </>
        )}

        {st && !st.paired && st.pairing_code && (
          <>
            <p style={{ fontSize: 14, color: 'var(--gray-600)', margin: 0 }}>
              {t('remote.enterCode').replace('{portal}', st.portal_url.replace(/^https?:\/\//, ''))}
            </p>
            <div style={{
              font: '800 38px ui-monospace, SFMono-Regular, Menlo, monospace', letterSpacing: '0.12em', color: 'var(--brand)',
              textAlign: 'center', padding: 16, background: 'var(--neutral-50)', borderRadius: 12, border: '1px dashed var(--gray-300)', margin: '14px 0 8px'
            }}>
              {st.pairing_code}
            </div>
            <div style={{ fontSize: 13, color: 'var(--gray-500)', textAlign: 'center', marginBottom: 14 }}>
              {t('remote.expiresIn')} {Math.floor(left / 60)}:{String(left % 60).padStart(2, '0')} ·{' '}
              <button onClick={() => run(() => api.startRemotePairing())} disabled={busy}
                style={{ background: 'none', border: 0, padding: 0, color: 'var(--brand)', fontWeight: 700, cursor: 'pointer', fontSize: 13 }}>
                {t('remote.newCode')}
              </button>{' · '}
              <button onClick={() => run(() => api.cancelRemotePairing())} disabled={busy}
                style={{ background: 'none', border: 0, padding: 0, color: 'var(--gray-500)', cursor: 'pointer', fontSize: 13 }}>
                {t('common.cancel')}
              </button>
            </div>
          </>
        )}

        {st && st.paired && (
          <>
            <div style={row}><span>{t('remote.name')}</span><strong>{st.device_name || '—'}</strong></div>
            <div style={row}>
              <span>{t('remote.address')}</span>
              {st.hostname && st.has_tunnel ? <span style={{ fontWeight: 600 }}>{st.hostname}</span> : <span style={{ color: 'var(--gray-400)' }}>—</span>}
            </div>
            <div style={row}><span>{t('remote.lastContact')}</span><span>{fmtWhen(st.last_heartbeat)}</span></div>
            <div style={row}>
              <span>{t('remote.allow')}</span>
              <label style={{ position: 'relative', width: 44, height: 24, flexShrink: 0, cursor: 'pointer' }}>
                <input type="checkbox" checked={st.enabled} disabled={busy || remote}
                  onChange={(e) => run(() => api.updateRemoteAccess({ enabled: e.target.checked }))}
                  style={{ opacity: 0, width: 0, height: 0, position: 'absolute' }} aria-label={t('remote.allow')} />
                <span style={{ position: 'absolute', inset: 0, borderRadius: 99, background: st.enabled ? 'var(--brand)' : 'var(--gray-300)', transition: 'background .15s' }} />
                <span style={{ position: 'absolute', top: 3, left: st.enabled ? 23 : 3, width: 18, height: 18, borderRadius: '50%', background: 'white', transition: 'left .15s' }} />
              </label>
            </div>
            <div style={{ ...row, borderBottom: 0 }}>
              <span>{t('remote.localLogin')}</span>
              <span style={pillStyle('rgba(16,185,129,0.12)', 'var(--emerald-700, #0b7a51)')}><CheckCircle size={12} style={{ verticalAlign: -1 }} /> {t('remote.alwaysOn')}</span>
            </div>

            {st.enabled && !st.has_tunnel && st.last_heartbeat && (
              <div style={{ fontSize: 12.5, color: 'var(--gray-500)', margin: '6px 0 10px' }}>{t('remote.noTunnel')}</div>
            )}

            {st.enabled && (st.tunnel_error || st.last_error) && (
              <div style={{
                display: 'flex', gap: 8, padding: '10px 12px', margin: '6px 0 12px', borderRadius: 9,
                backgroundColor: 'var(--amber-50, #fff7e6)', border: '1px solid var(--amber-200, #f6dfa5)', color: 'var(--amber-800, #7a4e00)', fontSize: 12.5
              }}>
                <AlertTriangle size={15} style={{ flexShrink: 0 }} />
                <span>{st.tunnel_state === 'missing' ? t('remote.cloudflaredMissing') : (st.tunnel_error || st.last_error)}</span>
              </div>
            )}

            <div style={{ fontSize: 12.5, color: 'var(--gray-500)', margin: '6px 0 4px' }}>{t('remote.pushHint')}</div>

            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginTop: 10 }}>
              <a href={st.portal_url} target="_blank" rel="noreferrer" style={{ ...btn(true), textDecoration: 'none' }}>
                {t('remote.openPortal')}
              </a>
              <button style={btn(false)} onClick={load} disabled={busy}><RefreshCw size={14} /> {t('remote.refresh')}</button>
              {!remote && <button style={btn(false, true)} onClick={unpair} disabled={busy}>{t('remote.unpair')}</button>}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
