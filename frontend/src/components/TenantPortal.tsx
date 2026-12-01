import { useEffect, useState, useCallback, useMemo, useRef } from 'react';
import { api } from '../api/client';
import { useTranslation } from '../i18n';
import ThemeToggle from './ThemeToggle';
import {
  FileText, Zap, Sun, LogOut, Download, AlertTriangle, LogIn,
  Battery, Clock, LayoutDashboard, CalendarRange, Building2, Plug, Wallet,
} from 'lucide-react';

interface Me { name: string; email: string; apartment: string; building: string; rent_start: string; rent_end: string; language: string; }
interface Invoice {
  id: number; invoice_number: string; period_start: string; period_end: string;
  total_amount: number; currency: string; status: string; payment_status: string; has_pdf: boolean;
}
interface ChargingSession {
  start_time: string; end_time: string; charger_name?: string; total_kwh: number; solar_kwh: number; grid_kwh: number;
  // Chargers billed by charge mode (Zaptec, Loxone, HTTP, Modbus …): energy per mode.
  normal_kwh?: number; priority_kwh?: number;
}
type Summary = Awaited<ReturnType<typeof api.portalSummary>>;
type YearInvoice = Awaited<ReturnType<typeof api.portalYears>>[number];

type Tab = 'overview' | 'years' | 'charging' | 'invoices';
type Period = 'month' | 'last_month';

// Same colours as the invoice view's energy mix.
const C = { solar: '#f5a623', battery: '#8b5cf6', grid: '#3b82f6', charging: '#16a34a' };

const fmtDate = (s: string) => {
  const d = new Date(s);
  return isNaN(d.getTime()) ? '—' : d.toLocaleDateString('de-CH', { day: '2-digit', month: 'short', year: 'numeric' });
};
const fmtDateTime = (s: string) => {
  const d = new Date(s);
  if (isNaN(d.getTime()) || d.getFullYear() < 1972) return '—';
  return d.toLocaleString('de-CH', { day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false });
};
// End of a charging session: only the time when it ends on the start day.
const fmtEnd = (start: string, end: string) => {
  const s = new Date(start), e = new Date(end);
  if (isNaN(e.getTime()) || e.getFullYear() < 1972 || e <= s) return '';
  return s.toDateString() === e.toDateString()
    ? e.toLocaleTimeString('de-CH', { hour: '2-digit', minute: '2-digit', hour12: false })
    : fmtDateTime(end);
};
const kwh = (v: number) => `${v.toLocaleString('de-CH', { maximumFractionDigits: v < 10 ? 1 : 0 })} kWh`;
const money = (v: number, cur: string) => `${cur} ${v.toLocaleString('de-CH', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
const monthLabel = (s: string) => {
  const d = new Date(s);
  return isNaN(d.getTime()) ? s : d.toLocaleDateString('de-CH', { month: 'short' });
};

export default function TenantPortal() {
  const { t, language, setLanguage } = useTranslation();
  const [token, setToken] = useState<string | null>(localStorage.getItem('portal_token'));
  const [me, setMe] = useState<Me | null>(null);
  const [tab, setTab] = useState<Tab>('overview');

  // The remote gateway just signed this tenant in (fresh token in storage):
  // switch to their own language once.
  const justLoggedIn = useRef(sessionStorage.getItem('portal_seen') !== localStorage.getItem('portal_token'));

  // Tenants are mostly German speaking: without a saved choice, start in German.
  useEffect(() => {
    if (!localStorage.getItem('language') && language !== 'de') setLanguage('de');
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const [error, setError] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  const [invoices, setInvoices] = useState<Invoice[]>([]);
  const [charging, setCharging] = useState<ChargingSession[]>([]);
  const [years, setYears] = useState<YearInvoice[]>([]);
  const [period, setPeriod] = useState<Period>('month');
  const [summary, setSummary] = useState<Summary | null>(null);
  const [summaryLoading, setSummaryLoading] = useState(false);

  const logout = useCallback(() => {
    localStorage.removeItem('portal_token');
    setToken(null);
    setMe(null);
    setInvoices([]);
    setCharging([]);
    setYears([]);
    setSummary(null);
  }, []);

  // Load profile + lists once authenticated.
  useEffect(() => {
    if (!token) return;
    (async () => {
      try {
        const [profile, inv, chg, yrs] = await Promise.all([
          api.portalMe(), api.portalInvoices(), api.portalCharging(), api.portalYears(),
        ]);
        setMe(profile);
        sessionStorage.setItem('portal_seen', token);
        // Right after signing in, switch to the tenant's own language
        // (users.language). Afterwards the DE/EN switch decides.
        if (justLoggedIn.current) {
          justLoggedIn.current = false;
          const lang = profile.language === 'en' ? 'en' : 'de';
          if (lang !== language) setLanguage(lang);
        }
        setInvoices(inv ?? []);
        setCharging(chg ?? []);
        setYears(yrs ?? []);
      } catch {
        logout(); // token invalid, expired or access revoked
        setFailed(true);
      }
    })();
  }, [token, logout]); // eslint-disable-line react-hooks/exhaustive-deps

  // Month summary (billing engine estimate + daily meter values).
  useEffect(() => {
    if (!token || !me) return;
    let cancelled = false;
    setSummaryLoading(true);
    api.portalSummary(period)
      .then((s) => { if (!cancelled) setSummary(s); })
      .catch((e) => { if (!cancelled && e?.message === 'unauthorized') logout(); })
      .finally(() => { if (!cancelled) setSummaryLoading(false); });
    return () => { cancelled = true; };
  }, [token, me, period, logout]);

  // --- Signed in, profile still loading ---
  if (token && !me) {
    return <div style={{ minHeight: '100vh', background: 'var(--gray-100)', textAlign: 'center', padding: '80px 16px', color: 'var(--gray-400)', fontSize: 14 }}>{t('portal.loading')}</div>;
  }

  // --- Not signed in: tenants sign in on mein-zev.ch ---
  if (!token || !me) {
    const remote = api.isRemoteSession();
    return (
      <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', background: 'var(--gray-100)', padding: 16, position: 'relative' }}>
        <div style={{ position: 'absolute', top: 16, right: 16, display: 'flex', gap: 8 }}><LangSwitch language={language} setLanguage={setLanguage} /><ThemeToggle size={32} /></div>
        <div style={{ background: 'var(--surface)', borderRadius: 18, padding: 32, width: '100%', maxWidth: 400, boxShadow: '0 10px 40px rgba(0,0,0,0.12)', textAlign: 'center' }}>
          <img src="/favicon.svg" alt="" width={56} height={56} style={{ marginBottom: 10 }} />
          <h1 style={{ fontSize: 20, fontWeight: 800, margin: 0, color: 'var(--gray-800)' }}>{t('portal.title')}</h1>
          <p style={{ fontSize: 13.5, color: 'var(--gray-500)', margin: '8px 0 20px', lineHeight: 1.5 }}>
            {failed ? t('portal.sessionEnded') : t('portal.signInHint')}
          </p>
          <a
            href={remote ? '/__mein-zev/login' : 'https://mein-zev.ch'}
            style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 8, padding: '12px', borderRadius: 10, background: 'linear-gradient(135deg, var(--brand), var(--brand-strong))', color: 'white', fontSize: 14, fontWeight: 700, textDecoration: 'none' }}
          >
            <LogIn size={16} /> {t('login.viaPortal')}
          </a>
          <p style={{ fontSize: 12, color: 'var(--gray-400)', margin: '16px 0 0', lineHeight: 1.5 }}>{t('portal.signInEmailHint')}</p>
        </div>
      </div>
    );
  }

  const tabs: { key: Tab; label: string; Icon: typeof FileText }[] = [
    { key: 'overview', label: t('portal.tabOverview'), Icon: LayoutDashboard },
    { key: 'years', label: t('portal.tabYears'), Icon: CalendarRange },
    { key: 'charging', label: t('portal.tabCharging'), Icon: Zap },
    { key: 'invoices', label: t('portal.tabInvoices'), Icon: FileText },
  ];

  return (
    <div style={{ minHeight: '100vh', background: 'var(--gray-100)' }}>
      {/* Header */}
      <div style={{ background: 'var(--surface)', borderBottom: '1px solid var(--gray-200)', padding: '16px 20px' }}>
        <div style={{ maxWidth: 860, margin: '0 auto', display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <div style={{ minWidth: 0 }}>
            <h1 style={{ fontSize: 18, fontWeight: 800, margin: 0, color: 'var(--gray-800)' }}>{me.name}</h1>
            <p style={{ fontSize: 12.5, color: 'var(--gray-500)', margin: '2px 0 0', display: 'flex', alignItems: 'center', gap: 6 }}>
              <Building2 size={13} /> {[me.building, me.apartment].filter(Boolean).join(' · ') || t('portal.title')}
            </p>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <LangSwitch language={language} setLanguage={setLanguage} />
            <ThemeToggle size={32} />
            <button onClick={() => { const remote = api.isRemoteSession(); logout(); if (remote) window.location.href = '/__mein-zev/logout'; }} aria-label={t('portal.logout')} title={t('portal.logout')} style={{ display: 'flex', alignItems: 'center', gap: 6, padding: '8px 14px', borderRadius: 9, border: '1px solid var(--gray-200)', background: 'var(--surface)', color: 'var(--gray-500)', fontSize: 13, fontWeight: 600, cursor: 'pointer' }}>
              <LogOut size={15} /> <span className="portal-logout-label">{t('portal.logout')}</span>
            </button>
          </div>
        </div>
      </div>

      {/* Tabs */}
      <div style={{ maxWidth: 860, margin: '0 auto', display: 'flex', gap: 4, padding: '12px 20px 0', overflowX: 'auto' }}>
        {tabs.map(({ key, label, Icon }) => (
          <button
            key={key}
            onClick={() => setTab(key)}
            style={{
              display: 'flex', alignItems: 'center', gap: 7, padding: '9px 15px', borderRadius: 10, border: 'none',
              background: tab === key ? 'var(--surface)' : 'transparent', color: tab === key ? 'var(--brand)' : 'var(--gray-500)',
              fontSize: 13.5, fontWeight: 600, cursor: 'pointer', whiteSpace: 'nowrap',
              boxShadow: tab === key ? '0 1px 4px rgba(0,0,0,0.06)' : 'none',
            }}
          >
            <Icon size={15} /> {label}
          </button>
        ))}
      </div>

      {/* Content */}
      <div style={{ padding: 20, maxWidth: 860, margin: '0 auto' }}>
        {error && (
          <div style={{ display: 'flex', alignItems: 'center', gap: 7, marginBottom: 12, color: 'var(--red-700)', fontSize: 13 }}>
            <AlertTriangle size={15} /> {error}
          </div>
        )}

        {tab === 'overview' && (
          <Overview t={t} period={period} setPeriod={setPeriod} summary={summary} loading={summaryLoading} rentStart={me.rent_start} />
        )}

        {tab === 'years' && <Years t={t} invoices={years} />}

        {tab === 'charging' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {charging.length === 0 && <Empty icon={<Plug size={22} />} title={t('portal.noCharging')} text={t('portal.noChargingHint')} />}
            {charging.map((s, i) => (
              <div key={i} style={{ ...cardStyle, alignItems: 'flex-start', flexWrap: 'wrap' }}>
                <Zap size={18} color={C.charging} style={{ flexShrink: 0, marginTop: 2 }} />
                <div style={{ flex: 1, minWidth: 140 }}>
                  <div style={{ fontSize: 13, fontWeight: 700, color: 'var(--gray-800)', display: 'flex', alignItems: 'center', gap: 6 }}>
                    <Clock size={12} color="#9ca3af" /> {fmtDateTime(s.start_time)}
                    {fmtEnd(s.start_time, s.end_time) && <> – {fmtEnd(s.start_time, s.end_time)}</>}
                  </div>
                  {s.charger_name && (
                    <div style={{ fontSize: 12, color: 'var(--gray-400)', marginTop: 2 }}>{s.charger_name}</div>
                  )}
                </div>
                <div style={{ display: 'flex', gap: 7, flexWrap: 'wrap' }}>
                  <Chip icon={<Battery size={12} />} color={C.grid} text={kwh(s.total_kwh)} title={t('portal.total')} />
                  {s.solar_kwh > 0 && <Chip icon={<Sun size={12} />} color={C.solar} text={kwh(s.solar_kwh)} title={t('portal.solar')} />}
                  {s.grid_kwh > 0 && <Chip icon={<Plug size={12} />} color="#64748b" text={kwh(s.grid_kwh)} title={t('portal.grid')} />}
                  {(s.normal_kwh ?? 0) > 0 && <Chip icon={<Sun size={12} />} color={C.solar} text={`${t('portal.solarMode')} ${kwh(s.normal_kwh!)}`} title={t('portal.solarMode')} />}
                  {(s.priority_kwh ?? 0) > 0 && <Chip icon={<Zap size={12} />} color="#64748b" text={`${t('portal.priorityMode')} ${kwh(s.priority_kwh!)}`} title={t('portal.priorityMode')} />}
                </div>
              </div>
            ))}
          </div>
        )}

        {tab === 'invoices' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {invoices.length === 0 && <Empty icon={<FileText size={22} />} title={t('portal.noInvoices')} text={t('portal.noInvoicesHint')} />}
            {invoices.map((inv) => (
              <div key={inv.id} style={{ ...cardStyle, flexWrap: 'wrap' }}>
                <FileText size={18} color="var(--brand)" style={{ flexShrink: 0 }} />
                <div style={{ flex: 1, minWidth: 140 }}>
                  <div style={{ fontSize: 14, fontWeight: 700, color: 'var(--gray-800)' }}>{fmtDate(inv.period_start)} – {fmtDate(inv.period_end)}</div>
                  <div style={{ fontSize: 12, color: 'var(--gray-400)' }}>{inv.invoice_number}</div>
                </div>
                <span style={{
                  padding: '3px 9px', borderRadius: 999, fontSize: 11.5, fontWeight: 700,
                  background: inv.payment_status === 'paid' ? 'rgba(22,163,74,0.12)' : 'rgba(245,158,11,0.14)',
                  color: inv.payment_status === 'paid' ? '#15803d' : '#b45309',
                }}>
                  {inv.payment_status === 'paid' ? t('portal.paid') : t('portal.open')}
                </span>
                <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--gray-800)', whiteSpace: 'nowrap' }}>
                  {money(inv.total_amount, inv.currency)}
                </div>
                {inv.has_pdf && (
                  <button
                    onClick={() => api.portalDownloadInvoice(inv.id, inv.invoice_number).catch(() => setError(t('portal.downloadFailed')))}
                    title={t('portal.downloadPdf')}
                    aria-label={t('portal.downloadPdf')}
                    style={iconBtnStyle}
                  >
                    <Download size={15} />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

// --- Overview: this / last month ---

function Overview({ t, period, setPeriod, summary, loading, rentStart }: {
  t: (k: string) => string; period: Period; setPeriod: (p: Period) => void; summary: Summary | null; loading: boolean; rentStart: string;
}) {
  // Moved in this month: there is no "last month" to show.
  const now = new Date();
  const thisMonth = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-01`;
  const newTenant = !!rentStart && rentStart >= thisMonth;
  const periods: Period[] = newTenant ? ['month'] : ['month', 'last_month'];
  const est = summary?.estimate ?? null;
  const cur = summary?.currency || 'CHF';
  const total = est ? est.solar_kwh + est.grid_kwh + est.battery_kwh : 0;
  const maxDay = Math.max(0.001, ...(summary?.days ?? []).map((d) => d.kwh));

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
        <div style={{ display: 'inline-flex', background: 'var(--surface)', border: '1px solid var(--gray-200)', borderRadius: 10, padding: 3 }}>
          {periods.map((p) => (
            <button key={p} onClick={() => setPeriod(p)} style={{
              padding: '6px 13px', borderRadius: 8, border: 'none', cursor: 'pointer', fontSize: 13, fontWeight: 600,
              background: period === p ? 'var(--brand)' : 'transparent', color: period === p ? 'white' : 'var(--gray-500)',
            }}>
              {p === 'month' ? t('portal.thisMonth') : t('portal.lastMonth')}
            </button>
          ))}
        </div>
        {summary && (
          <span style={{ fontSize: 12.5, color: 'var(--gray-500)' }}>{fmtDate(summary.period_start)} – {fmtDate(summary.period_end)}</span>
        )}
      </div>

      {loading && !summary && <Empty title={t('portal.loading')} />}

      {summary && !est && (summary.error === 'not_in_period'
        ? <Empty icon={<CalendarRange size={22} />} title={t('portal.notInPeriod')}
            text={rentStart ? `${t('portal.rentSince')} ${fmtDate(rentStart)}` : undefined}
            action={period === 'last_month' ? { label: t('portal.thisMonth'), onClick: () => setPeriod('month') } : undefined} />
        : <Empty icon={<Zap size={22} />} title={t('portal.noData')} text={t('portal.noDataHint')} />
      )}

      {est && (
        <>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))', gap: 12, opacity: loading ? 0.6 : 1 }}>
            <Stat label={t('portal.consumption')} value={kwh(total)} icon={<Zap size={18} />} color={C.grid} />
            <Stat label={t('portal.solarShare')} value={`${Math.round(est.solar_share_pct)} %`} note={kwh(est.solar_kwh)} icon={<Sun size={18} />} color={C.solar} />
            {est.charging_kwh > 0 && (
              <Stat label={t('portal.charging')} value={kwh(est.charging_kwh)} icon={<Plug size={18} />} color={C.charging} />
            )}
            <Stat label={t('portal.costEstimate')} value={money(est.total_cost, cur)}
              note={est.solar_savings > 0 ? `${t('portal.saved')} ${money(est.solar_savings, cur)}` : undefined}
              icon={<Wallet size={18} />} color="#1a8aa1" />
          </div>

          {total > 0 && (
            <div style={{ ...cardStyle, flexDirection: 'column', alignItems: 'stretch', gap: 10 }}>
              <div style={{ fontSize: 13.5, fontWeight: 700, color: 'var(--gray-800)' }}>{t('portal.whereFrom')}</div>
              <MixBar parts={[
                { v: est.solar_kwh, color: C.solar, label: t('portal.solar') },
                { v: est.battery_kwh, color: C.battery, label: t('portal.battery') },
                { v: est.grid_kwh, color: C.grid, label: t('portal.grid') },
              ]} />
            </div>
          )}

          {(summary?.days?.length ?? 0) > 0 && (
            <div style={{ ...cardStyle, flexDirection: 'column', alignItems: 'stretch', gap: 10 }}>
              <div style={{ fontSize: 13.5, fontWeight: 700, color: 'var(--gray-800)' }}>{t('portal.perDay')}</div>
              <div style={{ display: 'flex', alignItems: 'flex-end', gap: 2, height: 120 }}>
                {summary!.days.map((d) => (
                  <div key={d.date} title={`${fmtDate(d.date)}: ${kwh(d.kwh)}`}
                    style={{ flex: 1, minWidth: 2, height: `${Math.max(d.kwh > 0 ? 2 : 0, (d.kwh / maxDay) * 100)}%`, background: C.grid, opacity: 0.85, borderRadius: '3px 3px 0 0' }} />
                ))}
              </div>
              <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, color: 'var(--gray-400)' }}>
                <span>{fmtDate(summary!.days[0].date)}</span>
                <span>{t('portal.max')} {kwh(maxDay)}</span>
                <span>{fmtDate(summary!.days[summary!.days.length - 1].date)}</span>
              </div>
            </div>
          )}

          <p style={{ fontSize: 12, color: 'var(--gray-400)', margin: 0, lineHeight: 1.5 }}>{t('portal.estimateHint')}</p>
        </>
      )}
    </div>
  );
}

// --- Year overview from issued invoices ---

function Years({ t, invoices }: { t: (k: string) => string; invoices: YearInvoice[] }) {
  const groups = useMemo(() => {
    const m = new Map<string, YearInvoice[]>();
    for (const inv of invoices) {
      const y = (inv.period_start || '').slice(0, 4) || '—';
      if (!m.has(y)) m.set(y, []);
      m.get(y)!.push(inv);
    }
    return [...m.entries()].sort((a, b) => b[0].localeCompare(a[0]));
  }, [invoices]);

  if (invoices.length === 0) return <Empty icon={<CalendarRange size={22} />} title={t('portal.noYearsTitle')} text={t('portal.noYears')} />;

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {groups.map(([year, list]) => {
        const sum = (k: 'solar_kwh' | 'grid_kwh' | 'battery_kwh' | 'charging_kwh' | 'total_amount') => list.reduce((s, i) => s + (i[k] || 0), 0);
        const solar = sum('solar_kwh'), grid = sum('grid_kwh'), battery = sum('battery_kwh'), charging = sum('charging_kwh');
        const energy = solar + grid + battery;
        const cur = list[0]?.currency || 'CHF';
        const maxBar = Math.max(0.001, ...list.map((i) => i.solar_kwh + i.grid_kwh + i.battery_kwh));
        return (
          <div key={year} style={{ ...cardStyle, flexDirection: 'column', alignItems: 'stretch', gap: 14 }}>
            <div style={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', gap: 10, flexWrap: 'wrap' }}>
              <div style={{ fontSize: 18, fontWeight: 800, color: 'var(--gray-800)' }}>{year}</div>
              <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--gray-800)' }}>{money(sum('total_amount'), cur)}</div>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(130px, 1fr))', gap: 10 }}>
              <Mini label={t('portal.consumption')} value={kwh(energy)} color={C.grid} />
              <Mini label={t('portal.solarShare')} value={energy > 0 ? `${Math.round((solar / energy) * 100)} %` : '—'} color={C.solar} />
              {charging > 0 && <Mini label={t('portal.charging')} value={kwh(charging)} color={C.charging} />}
              <Mini label={t('portal.invoices')} value={String(list.length)} color="#64748b" />
            </div>
            {energy > 0 && (
              <MixBar parts={[
                { v: solar, color: C.solar, label: t('portal.solar') },
                { v: battery, color: C.battery, label: t('portal.battery') },
                { v: grid, color: C.grid, label: t('portal.grid') },
              ]} />
            )}
            {list.length > 1 && (
              <div style={{ display: 'flex', alignItems: 'flex-end', gap: 6, height: 110, paddingTop: 4 }}>
                {list.map((i) => {
                  const tot = i.solar_kwh + i.grid_kwh + i.battery_kwh;
                  const h = (tot / maxBar) * 100;
                  return (
                    <div key={i.id} style={{ flex: 1, display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 4, height: '100%', justifyContent: 'flex-end' }}
                      title={`${fmtDate(i.period_start)} – ${fmtDate(i.period_end)}: ${kwh(tot)}, ${t('portal.solar')} ${kwh(i.solar_kwh)}`}>
                      <div style={{ width: '100%', maxWidth: 34, height: `${h}%`, display: 'flex', flexDirection: 'column-reverse', borderRadius: '4px 4px 0 0', overflow: 'hidden' }}>
                        <div style={{ height: tot > 0 ? `${(i.solar_kwh / tot) * 100}%` : 0, background: C.solar }} />
                        <div style={{ height: tot > 0 ? `${(i.battery_kwh / tot) * 100}%` : 0, background: C.battery }} />
                        <div style={{ height: tot > 0 ? `${(i.grid_kwh / tot) * 100}%` : 0, background: C.grid }} />
                      </div>
                      <span style={{ fontSize: 10.5, color: 'var(--gray-400)' }}>{monthLabel(i.period_start)}</span>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        );
      })}
      <p style={{ fontSize: 12, color: 'var(--gray-400)', margin: 0 }}>{t('portal.yearsHint')}</p>
    </div>
  );
}

// --- Small building blocks ---

const cardStyle: React.CSSProperties = {
  display: 'flex', alignItems: 'center', gap: 12, padding: 16,
  background: 'var(--surface)', borderRadius: 12, border: '1px solid var(--gray-200)',
};
const iconBtnStyle: React.CSSProperties = {
  width: 32, height: 32, borderRadius: 8, border: '1px solid var(--gray-200)', background: 'var(--surface)',
  display: 'flex', alignItems: 'center', justifyContent: 'center', cursor: 'pointer', color: 'var(--brand)', flexShrink: 0,
};

function Stat({ label, value, note, icon, color }: { label: string; value: string; note?: string; icon: React.ReactNode; color: string }) {
  return (
    <div className="ui-card ui-stat">
      <div style={{ minWidth: 0 }}>
        <div className="ui-stat-label">{label}</div>
        <div className="ui-stat-value" style={{ fontSize: 22 }}>{value}</div>
        {note && <div className="ui-stat-note">{note}</div>}
      </div>
      <div className="ui-stat-icon" style={{ background: `${color}1a`, color }}>{icon}</div>
    </div>
  );
}

function Mini({ label, value, color }: { label: string; value: string; color: string }) {
  return (
    <div style={{ borderLeft: `3px solid ${color}`, paddingLeft: 10 }}>
      <div style={{ fontSize: 12, color: 'var(--gray-500)' }}>{label}</div>
      <div style={{ fontSize: 16, fontWeight: 700, color: 'var(--gray-800)' }}>{value}</div>
    </div>
  );
}

function MixBar({ parts }: { parts: { v: number; color: string; label: string }[] }) {
  const total = parts.reduce((s, p) => s + p.v, 0);
  if (total <= 0) return null;
  const shown = parts.filter((p) => p.v > 0);
  return (
    <div>
      <div style={{ display: 'flex', height: 12, borderRadius: 6, overflow: 'hidden', background: 'var(--gray-100)' }}>
        {shown.map((p) => <div key={p.label} style={{ width: `${(p.v / total) * 100}%`, background: p.color }} />)}
      </div>
      <div style={{ display: 'flex', gap: 14, flexWrap: 'wrap', marginTop: 8 }}>
        {shown.map((p) => (
          <span key={p.label} style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12.5, color: 'var(--gray-600)' }}>
            <span style={{ width: 9, height: 9, borderRadius: 3, background: p.color }} />
            {p.label} <b style={{ color: 'var(--gray-800)' }}>{Math.round((p.v / total) * 100)} %</b>
            <span style={{ color: 'var(--gray-400)' }}>({kwh(p.v)})</span>
          </span>
        ))}
      </div>
    </div>
  );
}

function LangSwitch({ language, setLanguage }: { language: string; setLanguage: (l: 'de' | 'en') => void }) {
  return (
    <div style={{ display: 'inline-flex', border: '1px solid var(--gray-200)', borderRadius: 9, overflow: 'hidden', height: 32 }}>
      {(['de', 'en'] as const).map((l) => (
        <button key={l} type="button" aria-pressed={language === l} onClick={() => setLanguage(l)} style={{
          border: 'none', padding: '0 9px', fontSize: 12, fontWeight: 700, cursor: 'pointer',
          background: language === l ? 'var(--brand-soft)' : 'var(--surface)', color: language === l ? 'var(--brand)' : 'var(--gray-500)',
        }}>{l.toUpperCase()}</button>
      ))}
    </div>
  );
}

function Empty({ icon, title, text, action }: {
  icon?: React.ReactNode; title?: string; text?: string; action?: { label: string; onClick: () => void };
}) {
  return (
    <div style={{ ...cardStyle, flexDirection: 'column', gap: 8, padding: '36px 20px', textAlign: 'center' }}>
      {icon && (
        <div style={{ width: 48, height: 48, borderRadius: 14, background: 'var(--brand-soft)', color: 'var(--brand)', display: 'flex', alignItems: 'center', justifyContent: 'center', marginBottom: 4 }}>
          {icon}
        </div>
      )}
      {title && <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--gray-800)' }}>{title}</div>}
      {text && <div style={{ fontSize: 13.5, color: 'var(--gray-500)', maxWidth: 420, lineHeight: 1.5 }}>{text}</div>}
      {action && (
        <button onClick={action.onClick} style={{ marginTop: 8, padding: '8px 16px', borderRadius: 9, border: '1px solid var(--gray-200)', background: 'var(--surface)', color: 'var(--brand)', fontSize: 13, fontWeight: 600, cursor: 'pointer' }}>
          {action.label}
        </button>
      )}
    </div>
  );
}

function Chip({ icon, color, text, title }: { icon: React.ReactNode; color: string; text: string; title?: string }) {
  return (
    <span title={title} style={{ display: 'flex', alignItems: 'center', gap: 4, padding: '4px 9px', borderRadius: 7, background: `${color}1f`, color, fontSize: 12, fontWeight: 700 }}>
      {icon} {text}
    </span>
  );
}
