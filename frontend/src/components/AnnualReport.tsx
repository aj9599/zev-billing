import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import { BarChart3, Download, Loader2, Zap } from 'lucide-react';
import { ComposedChart, BarChart, Bar, Line, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer, ReferenceLine } from 'recharts';
import { api } from '../api/client';
import { useTranslation } from '../i18n';
import type { AnnualReport as Report, AnnualMonth, Building } from '../types';

// Year overview of one building: key figures with the previous year, the
// monthly balance and a month table. The numbers come from
// GET /dashboard/annual-report, which uses the same rules as the dashboard's
// energy flow; the PDF is rendered by the backend from the same data.

// Same colours as everywhere: solar yellow, grid blue, charging green.
const SOLAR = '#f2a600';
const SOLAR_SOFT = '#fbd772';
const GRID = '#257de0';
const EV = '#16a34a';
const BATTERY = '#00b894';
const NEUTRAL = '#64748b';
const UP = '#16a34a';
const DOWN = '#dc2626';
const TICK = '#6b7280';
const PEAK_IMPORT = '#7d8f99';
const PEAK_EXPORT = '#355a96';

function num(v: number, digits = 0) {
  return v.toLocaleString('de-CH', { minimumFractionDigits: digits, maximumFractionDigits: digits });
}
function swissDate(s: string) {
  const [y, m, d] = s.split('-');
  return `${d}.${m}.${y}`;
}
function autarky(m: AnnualMonth, hasGrid: boolean) {
  if (m.consumption_kwh <= 0.001) return null;
  if (!hasGrid) return 100;
  return Math.max(0, Math.min(100, (m.consumption_kwh - m.grid_import_kwh) / m.consumption_kwh * 100));
}

function useIsMobile() {
  const [mobile, setMobile] = useState(window.innerWidth < 768);
  useEffect(() => {
    const on = () => setMobile(window.innerWidth < 768);
    window.addEventListener('resize', on);
    return () => window.removeEventListener('resize', on);
  }, []);
  return mobile;
}

function Kpi({ dot, label, value, note, hero, compact }: { dot?: string; label: string; value: ReactNode; note?: ReactNode; hero?: boolean; compact?: boolean }) {
  return (
    <div className="ui-card" style={{
      padding: compact ? '10px 12px' : '14px 16px',
      ...(hero ? { background: 'var(--brand-soft)', borderColor: 'transparent' } : {}),
    }}>
      <div style={{ fontSize: 13, color: 'var(--ink-2)', display: 'flex', alignItems: 'center', gap: 6 }}>
        {dot && <i style={{ width: 9, height: 9, borderRadius: 3, background: dot, display: 'inline-block', flexShrink: 0 }} />}
        {label}
      </div>
      <div style={{ fontSize: compact ? 18 : 24, fontWeight: 700, margin: '2px 0', whiteSpace: 'nowrap', color: hero ? 'var(--brand)' : 'var(--ink)' }}>{value}</div>
      {note && <div style={{ fontSize: compact ? 11.5 : 12.5, color: 'var(--ink-2)' }}>{note}</div>}
    </div>
  );
}

function ShareBar({ parts }: { parts: { pct: number; color: string }[] }) {
  return (
    <div style={{ height: 14, borderRadius: 7, background: 'var(--gray-100)', overflow: 'hidden', display: 'flex', margin: '8px 0 4px' }}>
      {parts.map((p, i) => <div key={i} style={{ width: `${Math.max(0, Math.min(100, p.pct))}%`, background: p.color }} />)}
    </div>
  );
}

function ShareRow({ color, label, value }: { color?: string; label: string; value: string }) {
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13.5, marginTop: 8, gap: 8 }}>
      <span style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
        {color && <i style={{ width: 9, height: 9, borderRadius: 3, background: color, display: 'inline-block' }} />}
        {label}
      </span>
      <b>{value}</b>
    </div>
  );
}

export default function AnnualReport() {
  const { t, language } = useTranslation();
  const isMobile = useIsMobile();
  const [params, setParams] = useSearchParams();
  const thisYear = new Date().getFullYear();

  const [buildings, setBuildings] = useState<Building[] | null>(null);
  const [report, setReport] = useState<Report | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [pdfBusy, setPdfBusy] = useState(false);

  const buildingId = Number(params.get('building')) || 0;
  const year = Number(params.get('year')) || thisYear;
  const select = (b: number, y: number) => setParams({ building: String(b), year: String(y) }, { replace: true });

  useEffect(() => {
    api.getBuildings()
      .then(list => setBuildings((list || []).filter(b => !b.is_group)))
      .catch(() => setBuildings([]));
  }, []);

  // Default to the first building once the list is there.
  useEffect(() => {
    if (buildings && buildings.length > 0 && !buildings.some(b => b.id === buildingId)) {
      select(buildings[0].id, year);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [buildings, buildingId]);

  useEffect(() => {
    if (!buildingId || !buildings?.some(b => b.id === buildingId)) return;
    let cancelled = false;
    setLoading(true);
    setError('');
    api.getAnnualReport(buildingId, year)
      .then(r => { if (!cancelled) setReport(r); })
      .catch(() => { if (!cancelled) { setReport(null); setError(t('annual.failed')); } })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [buildingId, year, buildings]);

  const months = t('annual.months').split(',');
  const monthsLong = t('annual.monthsLong').split(',');
  const years = Array.from({ length: 6 }, (_, i) => thisYear - i);

  const downloadPdf = async () => {
    if (!report) return;
    setPdfBusy(true);
    try {
      const safe = report.building_name.replace(/\s+/g, '-').replace(/[^A-Za-z0-9._-]/g, '') || `gebaeude-${report.building_id}`;
      await api.downloadAnnualReportPDF(report.building_id, report.year, language, `${t('annual.title').replace(/\s+/g, '-')}-${report.year}-${safe}.pdf`);
    } catch {
      alert(t('annual.pdfFailed'));
    } finally {
      setPdfBusy(false);
    }
  };

  const r = report && report.building_id === buildingId && report.year === year ? report : null;
  const hasAnyData = !!r && r.months.some(m => m.has_data);
  const prev = r?.previous.has_data ? r.previous : null;

  const change = (cur: number, before: number | undefined, goodWhenUp: boolean) => {
    if (!prev || before === undefined || before < 0.5) return undefined;
    const d = (cur - before) / before * 100;
    const color = Math.abs(d) < 1 ? 'var(--ink-2)' : (d > 0) === goodWhenUp ? UP : DOWN;
    return <span style={{ color }}>{t('annual.vsPrev').replace('{sign}', d >= 0 ? '+' : '−').replace('{value}', num(Math.abs(d))).replace('{year}', String(prev.year))}</span>;
  };
  const changePoints = (cur: number, before: number | undefined) => {
    if (!prev || !before) return undefined;
    const d = cur - before;
    const color = Math.abs(d) < 1 ? 'var(--ink-2)' : d > 0 ? UP : DOWN;
    return <span style={{ color }}>{t('annual.vsPrevPoints').replace('{sign}', d >= 0 ? '+' : '−').replace('{value}', num(Math.abs(d))).replace('{year}', String(prev.year))}</span>;
  };

  // Peak power per month: from the first to the last month with a peak.
  const peakData = useMemo(() => {
    const peaks = r?.has_peaks ? r.peaks || [] : [];
    const idx = peaks.map((p, i) => (p.import_kw > 0 || p.export_kw > 0 ? i : -1)).filter(i => i >= 0);
    if (idx.length === 0) return [];
    const fmtAt = (s?: string) => {
      if (!s) return '';
      const d = new Date(s);
      return isNaN(d.getTime()) ? '' : d.toLocaleString('de-CH', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
    };
    return peaks.slice(idx[0], idx[idx.length - 1] + 1).map(p => ({
      name: months[p.month - 1],
      long: monthsLong[p.month - 1],
      imp: p.import_kw || null,
      exp: p.export_kw || null,
      impAt: fmtAt(p.import_at),
      expAt: fmtAt(p.export_at),
    }));
  }, [r]);

  const chartData = useMemo(() => {
    if (!r) return [];
    return r.months.map((m, i) => {
      const self = Math.min(m.self_consumed_kwh, m.consumption_kwh);
      const p = r.previous.months[i];
      return {
        name: months[i],
        long: monthsLong[i],
        self: m.has_data ? self : null,
        grid: m.has_data ? Math.max(0, m.consumption_kwh - self) : null,
        exp: m.has_data && m.grid_export_kwh > 0 ? -m.grid_export_kwh : null,
        prev: r.previous.has_data && p?.has_data ? p.consumption_kwh : null,
      };
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [r, language]);

  const best = useMemo(() => {
    if (!r || !r.has_solar) return null;
    let bi = -1;
    r.months.forEach((m, i) => { if (m.has_data && (bi < 0 || m.solar_kwh > r.months[bi].solar_kwh)) bi = i; });
    if (bi < 0 || r.months[bi].solar_kwh <= 0) return null;
    return { i: bi, m: r.months[bi] };
  }, [r]);

  const tot = r?.totals;
  const pt = prev?.totals;
  // Rounded first, so the two shares of a bar always add up to 100 %.
  const solarShare = Math.round(tot && tot.consumption_kwh > 0 ? (r!.has_grid ? Math.max(0, Math.min(100, tot.autarky_pct)) : 100) : 0);
  const selfShare = Math.round(tot?.self_consumption_pct ?? 0);

  const selectStyle: React.CSSProperties = {
    minHeight: 38, padding: '0 12px', borderRadius: 10, border: '1px solid var(--line)',
    background: 'var(--surface)', color: 'var(--ink)', fontSize: 14, fontWeight: 600,
  };

  return (
    <div style={{ maxWidth: 1200, margin: '0 auto' }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-end', flexWrap: 'wrap', gap: 12, marginBottom: 18 }}>
        <div>
          <h1 className="page-title"><BarChart3 />{t('annual.title')} {year}</h1>
          <p style={{ margin: 0 }}>
            {r
              ? <>{r.building_name} · {swissDate(r.period_start)} {t('annual.periodTo')} {swissDate(r.period_end)}{prev ? ` · ${t('annual.compareWith')} ${prev.year}` : ''}</>
              : t('annual.subtitle')}
          </p>
        </div>
        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', width: isMobile ? '100%' : undefined }}>
          <select aria-label={t('annual.building')} value={buildingId || ''} onChange={e => select(Number(e.target.value), year)} style={{ ...selectStyle, flex: isMobile ? 1 : undefined }}>
            {(buildings || []).map(b => <option key={b.id} value={b.id}>{b.name}</option>)}
          </select>
          <select aria-label={t('annual.year')} value={year} onChange={e => select(buildingId, Number(e.target.value))} style={selectStyle}>
            {years.map(y => <option key={y} value={y}>{y}</option>)}
          </select>
          <button className="ui-btn" onClick={downloadPdf} disabled={!hasAnyData || pdfBusy} style={{ opacity: !hasAnyData ? 0.5 : 1 }}>
            {pdfBusy ? <Loader2 size={16} className="spin" /> : <Download size={16} />}
            {pdfBusy ? t('annual.pdfLoading') : t('annual.pdf')}
          </button>
        </div>
      </div>

      {buildings && buildings.length === 0 && <div className="ui-card" style={{ padding: 24 }}>{t('annual.noBuildings')}</div>}
      {error && <div className="ui-card" style={{ padding: 24, color: DOWN }}>{error}</div>}
      {loading && !r && (
        <div className="ui-card" style={{ padding: 40, textAlign: 'center', color: 'var(--ink-2)' }}>
          <Loader2 size={22} className="spin" style={{ verticalAlign: 'middle', marginRight: 8 }} />{t('annual.loading')}
        </div>
      )}
      {r && !hasAnyData && <div className="ui-card" style={{ padding: 24, color: 'var(--ink-2)' }}>{t('annual.noData')}</div>}

      {r && tot && hasAnyData && (
        <div style={{ opacity: loading ? 0.6 : 1, transition: 'opacity .2s' }}>
          <div style={{ display: 'grid', gridTemplateColumns: isMobile ? 'minmax(0, 1fr) minmax(0, 1fr)' : 'repeat(4, minmax(0, 1fr))', gap: isMobile ? 8 : 12, marginBottom: 16 }}>
            {r.has_solar && <Kpi compact={isMobile} dot={SOLAR} label={t('annual.solar')} value={`${num(tot.solar_kwh)} kWh`} note={change(tot.solar_kwh, pt?.solar_kwh, true)} />}
            <Kpi compact={isMobile} dot={NEUTRAL} label={t('annual.consumption')} value={`${num(tot.consumption_kwh)} kWh`} note={change(tot.consumption_kwh, pt?.consumption_kwh, false)} />
            {r.has_solar && <Kpi compact={isMobile} dot={SOLAR} label={t('annual.selfUse')} value={`${selfShare} %`} note={t('annual.selfUseNote').replace('{kwh}', num(tot.self_consumed_kwh))} />}
            {r.has_solar && (
              <Kpi compact={isMobile} hero label={t('annual.savings')}
                value={r.has_prices && tot.savings != null ? `${r.currency} ${num(tot.savings)}` : '–'}
                note={!r.has_prices ? t('annual.noPrices') : (change(tot.savings ?? 0, pt?.savings ?? undefined, true) ?? t('annual.savingsNote'))} />
            )}
            {r.has_solar && <Kpi compact={isMobile} label={t('annual.autarky')} value={`${num(tot.autarky_pct)} %`} note={changePoints(tot.autarky_pct, pt?.autarky_pct)} />}
            {r.has_grid && <Kpi compact={isMobile} dot={GRID} label={t('annual.gridImport')} value={`${num(tot.grid_import_kwh)} kWh`} note={change(tot.grid_import_kwh, pt?.grid_import_kwh, false)} />}
            {r.has_grid && r.has_solar && <Kpi compact={isMobile} dot={SOLAR_SOFT} label={t('annual.gridExport')} value={`${num(tot.grid_export_kwh)} kWh`} note={change(tot.grid_export_kwh, pt?.grid_export_kwh, true)} />}
            {r.has_charging && <Kpi compact={isMobile} dot={EV} label={t('annual.ev')} value={`${num(tot.ev_charging_kwh)} kWh`} note={change(tot.ev_charging_kwh, pt?.ev_charging_kwh, true)} />}
            {r.has_battery && <Kpi compact={isMobile} dot={BATTERY} label={t('annual.battery')} value={`${num(tot.battery_charged_kwh)} / ${num(tot.battery_discharged_kwh)}`} note="kWh" />}
          </div>

          <div style={{ display: 'grid', gridTemplateColumns: isMobile || !r.has_solar ? '1fr' : 'minmax(0, 2fr) minmax(0, 1fr)', gap: 16, marginBottom: 16 }}>
            <div className="ui-card" style={{ padding: isMobile ? 14 : '18px 20px' }}>
              <h2 style={{ fontSize: 16, margin: '0 0 4px' }}>{t('annual.monthly')}</h2>
              <p style={{ fontSize: 13, color: 'var(--ink-2)', margin: '0 0 10px' }}>
                {t('annual.monthlyNote')}{prev ? ' ' + t('annual.monthlyNotePrev').replace('{year}', String(prev.year)) : ''}
              </p>
              <div style={{ height: isMobile ? 240 : 300 }}>
                <ResponsiveContainer width="100%" height="100%">
                  <ComposedChart data={chartData} stackOffset="sign" margin={{ top: 6, right: 6, left: 0, bottom: 0 }}>
                    <CartesianGrid vertical={false} stroke="#eef0f3" />
                    <XAxis dataKey="name" tick={{ fontSize: 11, fill: TICK }} tickLine={false} axisLine={false} interval={0} />
                    <YAxis tick={{ fontSize: 11, fill: TICK }} tickLine={false} axisLine={false} width={48}
                      tickFormatter={(v: number) => num(Math.abs(v))} />
                    <ReferenceLine y={0} stroke="#9ca3af" />
                    <Tooltip
                      cursor={{ fill: 'rgba(100,116,139,0.08)' }}
                      contentStyle={{ borderRadius: 10, border: '1px solid var(--line)', background: 'var(--surface)', fontSize: 13 }}
                      labelFormatter={(_l, p) => (p && p[0] ? (p[0].payload as { long: string }).long : '')}
                      formatter={(v, name) => [`${num(Math.abs(Number(v)))} kWh`, name]}
                    />
                    {r.has_solar && <Bar dataKey="self" name={t('annual.selfUsed')} stackId="e" fill={SOLAR} maxBarSize={36} />}
                    <Bar dataKey="grid" name={t('annual.gridImport')} stackId="e" fill={GRID} radius={[3, 3, 0, 0]} maxBarSize={36} />
                    {r.has_solar && <Bar dataKey="exp" name={t('annual.gridExport')} stackId="e" fill={SOLAR_SOFT} radius={[0, 0, 3, 3]} maxBarSize={36} />}
                    {prev && <Line dataKey="prev" name={t('annual.prevConsumption').replace('{year}', String(prev.year))} stroke={NEUTRAL}
                      strokeWidth={2} strokeDasharray="5 4" dot={false} connectNulls isAnimationActive={false} />}
                  </ComposedChart>
                </ResponsiveContainer>
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px 14px', fontSize: 13, color: 'var(--ink-2)', marginTop: 6 }}>
                {r.has_solar && <span><i style={{ display: 'inline-block', width: 10, height: 10, borderRadius: 3, background: SOLAR, marginRight: 6 }} />{t('annual.selfUsed')}</span>}
                <span><i style={{ display: 'inline-block', width: 10, height: 10, borderRadius: 3, background: GRID, marginRight: 6 }} />{t('annual.gridImport')}</span>
                {r.has_solar && <span><i style={{ display: 'inline-block', width: 10, height: 10, borderRadius: 3, background: SOLAR_SOFT, marginRight: 6 }} />{t('annual.gridExport')}</span>}
                {prev && <span><i style={{ display: 'inline-block', width: 14, borderTop: `2px dashed ${NEUTRAL}`, marginRight: 6, verticalAlign: 3 }} />{t('annual.prevConsumption').replace('{year}', String(prev.year))}</span>}
              </div>
            </div>

            {r.has_solar && (
              <div className="ui-card" style={{ padding: isMobile ? 14 : '18px 20px' }}>
                <h2 style={{ fontSize: 16, margin: 0 }}>{t('annual.whereFrom')}</h2>
                <p style={{ fontSize: 13, color: 'var(--ink-2)', margin: '0 0 4px' }}>{t('annual.whereFromNote')} {r.year}</p>
                <ShareBar parts={[{ pct: solarShare, color: SOLAR }, { pct: 100 - solarShare, color: GRID }]} />
                <ShareRow color={SOLAR} label={t('annual.ownSolar')} value={`${solarShare} %`} />
                <ShareRow color={GRID} label={t('annual.gridPower')} value={`${100 - solarShare} %`} />

                <h2 style={{ fontSize: 16, margin: '22px 0 0' }}>{t('annual.whereTo')}</h2>
                <ShareBar parts={[{ pct: selfShare, color: SOLAR }, { pct: 100 - selfShare, color: SOLAR_SOFT }]} />
                <ShareRow color={SOLAR} label={t('annual.usedInHouse')} value={`${selfShare} %`} />
                <ShareRow color={SOLAR_SOFT} label={t('annual.fedIn')} value={`${100 - selfShare} %`} />

                {best && (
                  <p style={{ fontSize: 13, color: 'var(--ink-2)', marginTop: 18, marginBottom: 0 }}>
                    {t('annual.bestMonth').replace('{month}', monthsLong[best.i]).replace('{kwh}', num(best.m.solar_kwh)).replace('{pct}', num(autarky(best.m, r.has_grid) ?? 0))}
                  </p>
                )}
              </div>
            )}
          </div>

          {peakData.length > 0 && (
            <div className="ui-card" style={{ padding: isMobile ? 14 : '18px 20px', marginBottom: 16 }}>
              <h2 style={{ fontSize: 16, margin: '0 0 4px', display: 'flex', alignItems: 'center', gap: 8 }}>
                <Zap size={18} style={{ color: PEAK_EXPORT }} /> {t('annual.peaks')}
              </h2>
              <p style={{ fontSize: 13, color: 'var(--ink-2)', margin: '0 0 10px' }}>{t('annual.peaksNote')}</p>
              <div style={{ height: isMobile ? 220 : 280 }}>
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={peakData} margin={{ top: 6, right: 6, left: 0, bottom: 0 }}>
                    <CartesianGrid vertical={false} stroke="#eef0f3" />
                    <XAxis dataKey="name" tick={{ fontSize: 11, fill: TICK }} tickLine={false} axisLine={false} interval={0} />
                    <YAxis tick={{ fontSize: 11, fill: TICK }} tickLine={false} axisLine={false} width={52}
                      tickFormatter={(v: number) => `${num(v)} kW`} />
                    <Tooltip
                      cursor={{ fill: 'rgba(100,116,139,0.08)' }}
                      contentStyle={{ borderRadius: 10, border: '1px solid var(--line)', background: 'var(--surface)', fontSize: 13 }}
                      labelFormatter={(_l, p) => (p && p[0] ? (p[0].payload as { long: string }).long : '')}
                      formatter={(v, name, item) => {
                        const at = (item?.payload as any)?.[item?.dataKey === 'imp' ? 'impAt' : 'expAt'];
                        return [`${num(Number(v), 1)} kW${at ? ` · ${at}` : ''}`, name];
                      }}
                    />
                    <Bar dataKey="imp" name={t('annual.peakImport')} fill={PEAK_IMPORT} radius={[3, 3, 0, 0]} maxBarSize={28} />
                    <Bar dataKey="exp" name={t('annual.peakExport')} fill={PEAK_EXPORT} radius={[3, 3, 0, 0]} maxBarSize={28} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px 14px', fontSize: 13, color: 'var(--ink-2)', marginTop: 6 }}>
                <span><i style={{ display: 'inline-block', width: 10, height: 10, borderRadius: 3, background: PEAK_IMPORT, marginRight: 6 }} />{t('annual.peakImport')}</span>
                <span><i style={{ display: 'inline-block', width: 10, height: 10, borderRadius: 3, background: PEAK_EXPORT, marginRight: 6 }} />{t('annual.peakExport')}</span>
              </div>
            </div>
          )}

          <div className="ui-card" style={{ padding: isMobile ? 14 : '18px 20px', marginBottom: 12 }}>
            <h2 style={{ fontSize: 16, margin: '0 0 8px' }}>{t('annual.details')}</h2>
            <div style={{ overflowX: 'auto' }}>
              <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13.5, fontVariantNumeric: 'tabular-nums', minWidth: 640 }}>
                <thead>
                  <tr style={{ color: 'var(--ink-2)', fontSize: 12.5 }}>
                    <Th left>{t('annual.month')}</Th>
                    {r.has_solar && <Th>{t('annual.solar')} kWh</Th>}
                    <Th>{t('annual.consumption')} kWh</Th>
                    {r.has_grid && <Th>{t('annual.gridImport')} kWh</Th>}
                    {r.has_grid && r.has_solar && <Th>{t('annual.gridExport')} kWh</Th>}
                    {r.has_charging && <Th>{t('annual.ev')} kWh</Th>}
                    {r.has_solar && <Th>{t('annual.autarky')}</Th>}
                    {r.has_solar && r.has_prices && <Th>{t('annual.savings')} {r.currency}</Th>}
                  </tr>
                </thead>
                <tbody>
                  {r.months.map((m, i) => {
                    if (!m.has_data) {
                      const started = new Date(r.year, i, 1) <= new Date();
                      return (
                        <tr key={i} style={{ color: 'var(--ink-3)' }}>
                          <Td left>{months[i]}</Td>
                          <td colSpan={8} style={{ padding: '7px 8px', borderBottom: '1px solid var(--line-soft)' }}>{started ? t('annual.noMonthData') : t('annual.notYet')}</td>
                        </tr>
                      );
                    }
                    const a = autarky(m, r.has_grid);
                    return (
                      <tr key={i}>
                        <Td left>{months[i]}</Td>
                        {r.has_solar && <Td>{num(m.solar_kwh)}</Td>}
                        <Td>{num(m.consumption_kwh)}</Td>
                        {r.has_grid && <Td>{num(m.grid_import_kwh)}</Td>}
                        {r.has_grid && r.has_solar && <Td>{num(m.grid_export_kwh)}</Td>}
                        {r.has_charging && <Td>{num(m.ev_charging_kwh)}</Td>}
                        {r.has_solar && <Td>{a == null ? '–' : `${num(a)} %`}</Td>}
                        {r.has_solar && r.has_prices && <Td>{m.savings == null ? '–' : num(m.savings)}</Td>}
                      </tr>
                    );
                  })}
                </tbody>
                <tfoot>
                  <tr style={{ fontWeight: 700 }}>
                    <Td left foot>{t('annual.total')}</Td>
                    {r.has_solar && <Td foot>{num(tot.solar_kwh)}</Td>}
                    <Td foot>{num(tot.consumption_kwh)}</Td>
                    {r.has_grid && <Td foot>{num(tot.grid_import_kwh)}</Td>}
                    {r.has_grid && r.has_solar && <Td foot>{num(tot.grid_export_kwh)}</Td>}
                    {r.has_charging && <Td foot>{num(tot.ev_charging_kwh)}</Td>}
                    {r.has_solar && <Td foot>{num(tot.autarky_pct)} %</Td>}
                    {r.has_solar && r.has_prices && <Td foot>{tot.savings == null ? '–' : num(tot.savings)}</Td>}
                  </tr>
                </tfoot>
              </table>
            </div>
          </div>
          <p style={{ fontSize: 12.5, color: 'var(--ink-3)', margin: '0 2px 24px' }}>{t('annual.hint')}</p>
        </div>
      )}
    </div>
  );
}

function Th({ children, left }: { children: ReactNode; left?: boolean }) {
  return <th style={{ padding: '7px 8px', textAlign: left ? 'left' : 'right', fontWeight: 600, borderBottom: '1px solid var(--line)' }}>{children}</th>;
}
function Td({ children, left, foot }: { children: ReactNode; left?: boolean; foot?: boolean }) {
  return <td style={{ padding: '7px 8px', textAlign: left ? 'left' : 'right', borderBottom: foot ? 0 : '1px solid var(--line-soft)' }}>{children}</td>;
}
