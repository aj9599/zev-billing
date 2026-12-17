import { useMemo, useState } from 'react';
import { ComposedChart, Area, Bar, Line, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer, ReferenceLine } from 'recharts';
import { useTranslation } from '../../i18n';
import InfoTip, { type GlossaryTerm } from '../ui/InfoTip';
import { useTheme } from '../../theme/theme';
import {
  BALANCE_COLORS, buildBuildingEnergy, toDaily, totals,
  type BuildingSeries, type Consumer, type Point,
} from './buildingEnergy';

// Dashed line on top of the consumer stack: the whole house load from the balance.
const TOTAL_COLOR = 'var(--gray-700)';

// On the dark background the light-theme colours turn muddy: the same hues,
// lifted in brightness so lines and fills stay apart from each other.
const DARK_TINT: Record<string, string> = {
  '#257de0': '#5ea8ff', // blue
  '#f47230': '#ff9a5c', // orange
  '#00b894': '#2fe0b4', // green
  '#ec4647': '#ff6f70', // red
  '#6a4ce2': '#a48dff', // violet
  '#ee7fac': '#ffa3cb', // pink
  '#9ca3af': '#c3cdd2', // weitere
  '#d1d5db': '#aab6bc', // nicht zugeordnet
  '#f2a600': '#ffc233', // solar
};

type View = 'balance' | 'consumers';

interface Props {
  building: BuildingSeries;
  period: string; // '1h' | '24h' | '7d' | '30d'
}

interface SeriesDef {
  key: string;
  name: string;
  color: string;
  hatch?: boolean;
}

// SVG attributes cannot hold var(); the dark theme overrides them in CSS.
const INK = 'var(--ink)';
const INK2 = 'var(--ink-2)';
const TICK = '#6b7280';
const EPS = 1e-6;
const GRID = '#eef0f3';
const AXIS = '#d1d5db';

const pad2 = (n: number) => String(n).padStart(2, '0');
const hhmm = (t: number) => { const d = new Date(t); return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`; };
const WD_DE = ['So', 'Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa'];
const WD_EN = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

/** Adds empty days so every chart shows all days of the period. */
function fillDays(days: Point[], keys: string[], start: number, end: number): Point[] {
  const byDay = new Map(days.map(d => [d.t, d]));
  const out: Point[] = [];
  const d = new Date(start);
  d.setHours(0, 0, 0, 0);
  for (; d.getTime() <= end; d.setDate(d.getDate() + 1)) {
    const t = d.getTime();
    let day = byDay.get(t);
    if (!day) {
      day = { t, load: 0, pv: 0, direct: 0, dis: 0, grid: 0, chg: 0, exp: 0, slots: 0 };
      for (const k of keys) day[k] = 0;
    }
    out.push(day);
  }
  // Days outside the window (time zone edge cases) are kept as they were.
  for (const day of days) if (!out.includes(day)) out.push(day);
  return out.sort((a, b) => a.t - b.t);
}

function fmtNum(v: number, digits: number) {
  return v.toLocaleString('de-CH', { minimumFractionDigits: digits, maximumFractionDigits: digits });
}
export function fmtKwhValue(v: number) {
  if (v >= 1000) return `${fmtNum(v / 1000, 2)} MWh`;
  return `${fmtNum(v, v < 10 ? 1 : 0)} kWh`;
}
function fmtKwValue(v: number) {
  return `${fmtNum(v, v < 1 ? 2 : 1)} kW`;
}

export default function BuildingEnergyChart({ building, period }: Props) {
  const { t, language } = useTranslation();
  const dark = useTheme() === 'dark';
  const col = (c: string) => (dark ? DARK_TINT[c] ?? c : c);
  const energy = useMemo(
    () => buildBuildingEnergy(building, t('dashboard.chart.unmetered'), t('dashboard.chart.others'), t('dashboard.chart.houseOther')),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [building, language]
  );
  const canBalance = energy.hasGridMeter || energy.hasSolar;
  const [view, setView] = useState<View>(canBalance ? 'balance' : 'consumers');
  const [hidden, setHidden] = useState<Set<string>>(new Set());

  const daily = period === '7d' || period === '30d';
  const wd = language === 'de' ? WD_DE : WD_EN;
  const dayLabel = (tm: number) => { const d = new Date(tm); return `${wd[d.getDay()]} ${d.getDate()}.${d.getMonth() + 1}.`; };

  const consumers = energy.consumers;
  const visibleConsumers = consumers.filter(c => !hidden.has(c.key));
  // Overlay view: the "rest" is just total minus the metered ones, which the
  // total area already shows, so only real meters get their own area.
  const overlayConsumers = useMemo(() => {
    const energyOf = (k: string) => energy.points.reduce((s, p) => s + ((p[k] as number) || 0), 0);
    return visibleConsumers.filter(c => !c.rest).sort((a, b) => energyOf(b.key) - energyOf(a.key));
  }, [visibleConsumers, energy]);

  const balancePos: SeriesDef[] = [
    ...(energy.hasSolar ? [{ key: 'direct', name: t('dashboard.chart.solarDirect'), color: col(BALANCE_COLORS.solar) }] : []),
    ...(energy.hasBattery ? [{ key: 'dis', name: t('dashboard.chart.fromBattery'), color: col(BALANCE_COLORS.battery) }] : []),
    { key: 'grid', name: t('dashboard.chart.fromGrid'), color: col(BALANCE_COLORS.grid) },
  ];
  const balanceNeg: SeriesDef[] = [
    ...(energy.hasBattery ? [{ key: 'chg', name: t('dashboard.chart.toBattery'), color: col(BALANCE_COLORS.battery), hatch: true }] : []),
    ...(energy.hasSolar ? [{ key: 'exp', name: t('dashboard.chart.toGrid'), color: col(BALANCE_COLORS.solar), hatch: true }] : []),
  ];

  // Every building chart shows the whole selected period (e.g. the last 24 h
  // up to now), not just the part with data. Otherwise a building whose
  // meters only report since midnight got a shorter time axis than the others.
  const win = useMemo(() => {
    const end = Date.now();
    const span = { '1h': 1, '24h': 24, '7d': 7 * 24, '30d': 30 * 24 }[period] ?? 24;
    return { start: end - span * 3600000, end };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [building, period]);

  const data = useMemo(() => {
    const base: Point[] = daily ? fillDays(toDaily(energy.points, consumers.map(c => c.key)), consumers.map(c => c.key), win.start, win.end) : energy.points;
    // Plot copies ("~key"); the surplus goes below the zero line. A value of
    // exactly 0 would make the sign stack drop that series to the baseline,
    // which draws a spike through the areas, so it becomes a hair above 0.
    const keys = ['direct', 'dis', 'grid', ...consumers.map(c => c.key)];
    return base.map((p): Point => {
      const q: Point = { ...p, '~chg': -(p.chg || EPS), '~exp': -(p.exp || EPS) };
      for (const k of keys) q['~' + k] = (p[k] as number | undefined) || EPS;
      return q;
    });
  }, [energy, daily, consumers, win]);

  const sum = useMemo(() => totals(energy.points), [energy]);

  // X ticks on whole hours (or quarter hours for the 1h view).
  const ticks = useMemo(() => {
    if (daily) return undefined;
    const first = win.start, last = win.end;
    const step = period === '1h' ? 15 * 60000 : 3 * 3600000;
    const out: number[] = [];
    const d = new Date(first);
    if (period === '1h') d.setMinutes(Math.ceil(d.getMinutes() / 15) * 15, 0, 0);
    else { d.setMinutes(0, 0, 0); d.setHours(Math.ceil((d.getHours() + (first > d.getTime() ? 1 : 0)) / 3) * 3); }
    for (let x = d.getTime(); x <= last; x += step) if (x >= first) out.push(x);
    return out;
  }, [win, daily, period]);

  // Y axis on round steps (1, 2, 2.5, 5 × 10^n), shared by both signs.
  const yAxis = useMemo(() => {
    let max = 0, min = 0;
    for (const p of data) {
      if (view === 'balance') {
        max = Math.max(max, p.direct + p.dis + p.grid);
        min = Math.min(min, -(p.chg + p.exp));
      } else {
        const stacked = daily ? visibleConsumers.reduce((s, c) => s + ((p[c.key] as number) || 0), 0) : 0;
        const single = daily ? 0 : Math.max(p.load || 0, ...visibleConsumers.map(c => (p[c.key] as number) || 0));
        max = Math.max(max, stacked, single, energy.hasSolar ? p.pv : 0);
      }
    }
    const span = Math.max(max, -min, 0.1);
    const raw = span / 4, pow = 10 ** Math.floor(Math.log10(raw)), m = raw / pow;
    const step = (m <= 1 ? 1 : m <= 2 ? 2 : m <= 2.5 ? 2.5 : m <= 5 ? 5 : 10) * pow;
    const lo = Math.floor(min / step) * step, hi = Math.max(step, Math.ceil(max / step) * step);
    const ticks: number[] = [];
    for (let v = lo; v <= hi + step / 1000; v += step) ticks.push(Math.round(v * 1000) / 1000);
    return { domain: [lo, hi] as [number, number], ticks };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data, view, daily, hidden, energy]);

  if (energy.points.length === 0) {
    return (
      <div style={{ textAlign: 'center', padding: '48px 20px', color: 'var(--gray-400)' }}>
        {t('dashboard.noConsumptionData')}<br />
        <small>{t('dashboard.metersConfigured')}</small>
      </div>
    );
  }

  const unit = daily ? 'kWh' : 'kW';
  const fmtVal = daily ? fmtKwhValue : fmtKwValue;
  // Keys of chargers hold the user name (spaces, umlauts); an id like that
  // breaks url(#...) and the browser paints the area black.
  const hatchId = (k: string) => `hatch-${building.building_id}-${k.replace(/[^A-Za-z0-9_-]/g, c => '_' + c.charCodeAt(0).toString(16))}`;

  const KPI: Array<[string, string, GlossaryTerm?]> = [
    [fmtKwhValue(sum.load), t('dashboard.chart.consumption')],
    ...(energy.hasSolar ? [
      [fmtKwhValue(sum.pv), t('dashboard.chart.solarProduction')] as [string, string],
      [sum.selfPct === null ? '–' : `${Math.round(sum.selfPct)} %`, t('dashboard.chart.selfConsumption'), 'selfConsumption'] as [string, string, GlossaryTerm],
      [sum.autarkyPct === null ? '–' : `${Math.round(sum.autarkyPct)} %`, t('dashboard.chart.autarky'), 'autarky'] as [string, string, GlossaryTerm],
    ] : []),
    ...(canBalance ? [[fmtKwhValue(sum.grid), t('dashboard.chart.gridImport'), 'gridImport'] as [string, string, GlossaryTerm]] : []),
    [fmtKwValue(sum.peak), t('dashboard.chart.peakLoad'), 'peakLoad'],
  ];

  const renderTooltip = ({ active, payload, label }: any) => {
    if (!active || !payload || !payload.length) return null;
    const p = payload[0].payload as Point;
    const title = daily
      ? dayLabel(label) + ((p.slots ?? 96) < 90 ? ` (${t('dashboard.chart.partialDay')})` : '')
      : `${hhmm(label - 15 * 60000)} – ${hhmm(label)}`;
    const row = (name: string, value: number, color?: string, hatch?: boolean) => (
      <div key={name} style={tipRow}>
        <span style={{ display: 'flex', alignItems: 'center', gap: 6, color: INK2 }}>
          {color && <i style={{ ...swatch, ...(hatch ? hatchSwatch(color) : { background: color }) }} />}
          {name}
        </span>
        <b style={{ fontVariantNumeric: 'tabular-nums', color: INK }}>{fmtVal(value)}</b>
      </div>
    );
    return (
      <div style={tipBox}>
        <div style={{ fontWeight: 600, marginBottom: 6, color: INK }}>{title}</div>
        {view === 'balance' ? (
          <>
            {row(t('dashboard.chart.consumption'), p.load)}
            {balancePos.map(s => row(s.name, p[s.key] as number, s.color))}
            {(energy.hasSolar || energy.hasBattery) && <hr style={tipHr} />}
            {energy.hasSolar && row(t('dashboard.chart.solarProduction'), p.pv)}
            {balanceNeg.map(s => row(s.name, p[s.key] as number, s.color, true))}
          </>
        ) : (
          <>
            {row(t('dashboard.chart.houseTotal'), p.load, TOTAL_COLOR)}
            <hr style={tipHr} />
            {[...visibleConsumers].sort((a, b) => (p[b.key] as number) - (p[a.key] as number))
              .map(c => row(c.name, p[c.key] as number, col(c.color)))}
            {visibleConsumers.length < consumers.length &&
              row(t('dashboard.chart.totalVisible'), visibleConsumers.reduce((s, c) => s + ((p[c.key] as number) || 0), 0))}
            <hr style={tipHr} />
            {energy.hasSolar && row(t('dashboard.chart.solarProduction'), p.pv, col(BALANCE_COLORS.solar))}
          </>
        )}
      </div>
    );
  };

  const stackShape = (s: SeriesDef | Consumer, stackId: string, dataKey: string, negative = false) => {
    const color = col(s.color);
    const fill = (s as SeriesDef).hatch ? `url(#${hatchId(s.key)})` : color;
    if (daily) {
      return (
        <Bar key={dataKey} dataKey={dataKey} stackId={stackId} name={s.name} fill={fill}
          stroke={dark ? 'var(--surface)' : '#fff'} strokeWidth={1} radius={negative ? [0, 0, 3, 3] : [3, 3, 0, 0]}
          isAnimationActive={false} maxBarSize={36} />
      );
    }
    // Consumers: light see-through fill with a solid line along the top of
    // each layer, so the individual consumers stay readable in the stack.
    const outlined = stackId === 'con';
    return (
      <Area key={dataKey} type="linear" dataKey={dataKey} stackId={stackId} name={s.name}
        stroke={outlined ? color : 'none'} strokeWidth={outlined ? 2 : 0}
        fill={fill} fillOpacity={(s as SeriesDef).hatch ? 1 : outlined ? 0.28 : 0.9}
        dot={false} activeDot={false} isAnimationActive={false} />
    );
  };

  const legendItems: Array<{ key: string; name: string; color: string; hatch?: boolean; line?: boolean; toggle?: boolean }> =
    view === 'balance'
      ? [...balancePos, ...balanceNeg]
      : [
          { key: 'load', name: t('dashboard.chart.houseTotal'), color: TOTAL_COLOR, line: daily },
          ...consumers.filter(c => daily || !c.rest).map(c => ({ key: c.key, name: c.name, color: col(c.color), toggle: true })),
          ...(energy.hasSolar ? [{ key: 'pv', name: t('dashboard.chart.solarProduction'), color: col(BALANCE_COLORS.solar), line: true }] : []),
        ];

  const toggle = (key: string) => setHidden(prev => {
    const next = new Set(prev);
    next.has(key) ? next.delete(key) : next.add(key);
    return next;
  });

  return (
    <div>
      {/* View switch */}
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12, flexWrap: 'wrap', marginBottom: 14 }}>
        <div className="bec-seg" role="group">
          {(['balance', 'consumers'] as View[]).map(v => (
            <button key={v} type="button" aria-pressed={view === v} onClick={() => setView(v)}>
              {t(v === 'balance' ? 'dashboard.chart.viewBalance' : 'dashboard.chart.viewConsumers')}
            </button>
          ))}
        </div>
      </div>

      {/* Key figures for the selected period */}
      <div className="bec-kpis">
        {KPI.map(([v, l, term]) => (
          <div key={l} className="bec-kpi"><b>{v}</b><span>{l}{term && <> <InfoTip term={term} size={12} /></>}</span></div>
        ))}
      </div>

      {view === 'balance' && !canBalance ? (
        <div style={{ padding: '32px 16px', textAlign: 'center', color: INK2, fontSize: 14 }}>{t('dashboard.chart.noBalance')}</div>
      ) : (
        <div className={'bec-chart' + (view === 'balance' ? ' bec-bal' : '')} style={{ position: 'relative', width: '100%', height: 340 }}>
          <span style={{ position: 'absolute', top: 0, left: 4, fontSize: 11, color: INK2, zIndex: 1 }}>{unit} <InfoTip term="kw" size={11} /></span>
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={data} stackOffset="sign" margin={{ top: 18, right: 8, bottom: 0, left: -8 }} barCategoryGap="18%">
              <defs>
                {balanceNeg.map(s => (
                  <pattern key={s.key} id={hatchId(s.key)} width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(135)">
                    <rect width="6" height="6" fill={s.color} fillOpacity={0.18} />
                    <line x1="0" y1="0" x2="0" y2="6" stroke={s.color} strokeWidth={2.5} />
                  </pattern>
                ))}
                {/* Overlay areas fade towards zero, so a small consumer stays
                    visible through a big one drawn behind it. */}
                {overlayConsumers.map(c => (
                  <linearGradient key={c.key} id={hatchId('grad-' + c.key)} x1="0" y1="0" x2="0" y2="1">
                    <stop offset="0%" stopColor={col(c.color)} stopOpacity={dark ? 0.5 : 0.38} />
                    <stop offset="100%" stopColor={col(c.color)} stopOpacity={dark ? 0.1 : 0.08} />
                  </linearGradient>
                ))}
              </defs>
              <CartesianGrid vertical={false} stroke={GRID} />
              {daily ? (
                <XAxis dataKey="t" type="category" tickFormatter={dayLabel} tick={{ fontSize: 12, fill: TICK }}
                  axisLine={{ stroke: AXIS }} tickLine={false} minTickGap={12} />
              ) : (
                <XAxis dataKey="t" type="number" scale="time" domain={[win.start, win.end]} allowDataOverflow ticks={ticks}
                  tickFormatter={hhmm} tick={{ fontSize: 12, fill: TICK }} axisLine={{ stroke: AXIS }} tickLine={false} />
              )}
              <YAxis domain={yAxis.domain} ticks={yAxis.ticks} allowDataOverflow tick={{ fontSize: 12, fill: TICK }} axisLine={false} tickLine={false} width={48}
                tickFormatter={(v: number) => (v < 0 ? '−' : '') + fmtNum(Math.abs(v), Math.abs(v) < 10 && v % 1 !== 0 ? 1 : 0)} />
              <ReferenceLine y={0} stroke={AXIS} />
              <Tooltip content={renderTooltip} cursor={daily ? { fill: 'rgba(17,24,39,0.04)' } : { stroke: '#9ca3af', strokeWidth: 1 }} />

              {view === 'balance' && balancePos.map(s => stackShape(s, 'bal', '~' + s.key))}
              {view === 'balance' && balanceNeg.map(s => stackShape(s, 'bal', '~' + s.key, true))}

              {/* Days (bars): consumers stacked under the total line. */}
              {view === 'consumers' && daily && visibleConsumers.map(c => stackShape(c, 'con', '~' + c.key))}
              {view === 'consumers' && daily && (
                <Line type="linear" dataKey="load" name={t('dashboard.chart.houseTotal')} stroke={TOTAL_COLOR}
                  strokeWidth={1.5} strokeDasharray="5 4" dot={false} activeDot={false} isAnimationActive={false} />
              )}
              {/* 15-minute view: the total house load as a light area from zero,
                  and every metered consumer as its own see-through area from
                  zero on top of it (not stacked), so they can be read through
                  each other. The biggest ones are drawn first. */}
              {view === 'consumers' && !daily && (
                <Area type="linear" dataKey="load" name={t('dashboard.chart.houseTotal')}
                  stroke={TOTAL_COLOR} strokeWidth={1.5} strokeDasharray="5 3" strokeOpacity={dark ? 0.85 : 1}
                  fill={TOTAL_COLOR} fillOpacity={dark ? 0.07 : 0.1}
                  dot={false} activeDot={false} isAnimationActive={false} />
              )}
              {view === 'consumers' && !daily && overlayConsumers.map(c => (
                <Area key={c.key} type="linear" dataKey={c.key} name={c.name}
                  stroke={col(c.color)} strokeWidth={2} strokeLinejoin="round" fill={`url(#${hatchId('grad-' + c.key)})`}
                  dot={false} activeDot={false} isAnimationActive={false} />
              ))}
              {view === 'consumers' && energy.hasSolar && !daily && (
                <Line type="linear" dataKey="pv" name={t('dashboard.chart.solarProduction')} stroke={col(BALANCE_COLORS.solar)}
                  strokeWidth={2.5} dot={false} activeDot={{ r: 4 }} isAnimationActive={false} />
              )}
              {view === 'consumers' && energy.hasSolar && daily && (
                <Line type="monotone" dataKey="pv" name={t('dashboard.chart.solarProduction')} stroke={col(BALANCE_COLORS.solar)}
                  strokeWidth={2.5} dot={{ r: 3, fill: col(BALANCE_COLORS.solar) }} isAnimationActive={false} />
              )}
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      )}

      {/* Legend: also the show/hide control in the consumers view */}
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px 8px', marginTop: 10 }}>
        {legendItems.map(it => {
          const off = it.toggle && hidden.has(it.key);
          const sw = it.line
            ? { width: 12, height: 3, borderRadius: 2, background: it.color }
            : it.hatch ? hatchSwatch(it.color) : { background: it.color };
          const content = (
            <>
              <i style={{ ...swatch, ...sw, opacity: off ? 0.25 : 1 }} />
              {it.name}
            </>
          );
          return it.toggle ? (
            <button key={it.key} type="button" className="bec-chip" aria-pressed={!off} onClick={() => toggle(it.key)}
              style={{ color: off ? 'var(--gray-400)' : INK, textDecoration: off ? 'line-through' : 'none' }}>
              {content}
            </button>
          ) : (
            <span key={it.key} className="bec-chip bec-chip-static">{content}</span>
          );
        })}
      </div>

      <style>{`
        .bec-kpis { display: grid; grid-template-columns: repeat(auto-fit, minmax(120px, 1fr)); gap: 1px;
          background: var(--line-soft); border: 1px solid var(--line-soft); border-radius: 10px; overflow: hidden; margin-bottom: 16px; }
        .bec-kpi { background: var(--surface); padding: 10px 14px; }
        .bec-kpi b { display: block; font-size: 20px; line-height: 1.25; color: ${INK}; white-space: nowrap; }
        .bec-kpi span { font-size: 12px; color: ${INK2}; }
        .bec-chip { display: inline-flex; align-items: center; gap: 7px; border: 1px solid var(--gray-200); background: var(--surface);
          border-radius: 999px; padding: 0 12px; min-height: 30px; font-size: 12px; font-weight: 500; font-family: inherit; cursor: pointer; }
        .bec-chip-static { cursor: default; color: ${INK}; }
        :root[data-theme="dark"] .bec-chart.bec-bal .recharts-area-curve { stroke: var(--surface); }
        :root[data-theme="dark"] .bec-chart .recharts-reference-line line { stroke: var(--gray-300); }
        @media (max-width: 640px) {
          .bec-chart { height: 280px !important; }
          .bec-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)) !important; }
        }
      `}</style>
    </div>
  );
}

const swatch: React.CSSProperties = { width: 10, height: 10, borderRadius: 3, display: 'inline-block', flexShrink: 0 };
const hatchSwatch = (c: string): React.CSSProperties => ({
  background: `repeating-linear-gradient(135deg, ${c} 0 2px, transparent 2px 4px)`,
  border: `1px solid ${c}`,
});
const tipBox: React.CSSProperties = {
  background: 'var(--surface)', border: '1px solid var(--gray-200)', borderRadius: 10,
  padding: '10px 12px', fontSize: 12, boxShadow: '0 6px 20px rgba(0,0,0,0.12)', minWidth: 200,
};
const tipRow: React.CSSProperties = { display: 'flex', justifyContent: 'space-between', gap: 14, alignItems: 'center', margin: '2px 0', whiteSpace: 'nowrap' };
const tipHr: React.CSSProperties = { border: 0, borderTop: '1px solid var(--line-soft)', margin: '6px 0' };
