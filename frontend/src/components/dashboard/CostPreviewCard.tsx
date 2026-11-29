import { useEffect, useState } from 'react';
import { Receipt, Sun, Info } from 'lucide-react';
import { api } from '../../api/client';
import type { BuildingCostPreview, UserCostPreview } from '../../types';
import { useTranslation } from '../../i18n';
import { pollWhileVisible } from '../../utils/polling';
import InfoTip from '../ui/InfoTip';

// Running "who would pay what" estimate per tenant, in the spirit of Solar
// Manager's cost view. Uses the billing engine's own solar allocation (see
// backend services/cost_preview.go); shared meters, extra items and VAT are left
// out, so it is labelled as an estimate.

// Same colours as on the invoice: solar yellow, grid blue, charging green.
const SOLAR = '#f5a623';
const GRID = '#3b82f6';
const BATTERY = '#8b5cf6';
const CHARGE = '#10b981';

function money(v: number, currency: string): string {
  return `${v.toLocaleString('de-CH', { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ${currency}`;
}

function kwh(v: number): string {
  return v >= 100 ? `${v.toFixed(0)} kWh` : `${v.toFixed(1)} kWh`;
}

export default function CostPreviewCard({ buildingId }: { buildingId: number }) {
  const { t } = useTranslation();
  const [period, setPeriod] = useState<'month' | 'today'>('month');
  const [data, setData] = useState<BuildingCostPreview[] | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      try {
        const res = await api.getCostPreview(buildingId, period);
        if (!cancelled) {
          setData(Array.isArray(res) ? res : []);
          setFailed(false);
        }
      } catch {
        if (!cancelled) setFailed(true);
      }
    };
    setData(null);
    load();
    // The backend caches for 5 minutes; meter data changes every 15 minutes.
    const stop = pollWhileVisible(load, 5 * 60 * 1000);
    return () => { cancelled = true; stop(); };
  }, [buildingId, period]);

  const buildings = (data || []).filter(b => !b.error && b.users.length > 0);
  const noPricing = (data || []).some(b => b.error === 'no_pricing');

  return (
    <div className="fade-in" style={{
      backgroundColor: 'var(--surface)',
      borderRadius: '12px',
      boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
      padding: '24px',
      marginBottom: '24px',
      animationDelay: '0.25s'
    }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '12px', marginBottom: '6px' }}>
        <h2 style={{ fontSize: '16px', fontWeight: 700, margin: 0, color: 'var(--gray-700)', display: 'flex', alignItems: 'center', gap: '8px' }}>
          <Receipt size={18} color="var(--brand)" />
          {t('costPreview.title')}
        </h2>
        <div style={{ display: 'flex', gap: '2px', backgroundColor: 'var(--gray-100)', borderRadius: '8px', padding: '3px' }}>
          {(['today', 'month'] as const).map(p => (
            <button key={p} onClick={() => setPeriod(p)} style={{
              padding: '6px 14px', border: 'none', borderRadius: '6px', cursor: 'pointer', fontSize: '13px',
              fontWeight: period === p ? 700 : 500,
              backgroundColor: period === p ? 'var(--surface)' : 'transparent',
              color: period === p ? 'var(--brand)' : 'var(--gray-500)',
              boxShadow: period === p ? '0 1px 3px rgba(0,0,0,0.1)' : 'none'
            }}>
              {t(p === 'today' ? 'costPreview.today' : 'costPreview.month')}
            </button>
          ))}
        </div>
      </div>
      <p style={{ margin: '0 0 18px', fontSize: '13px', color: 'var(--gray-500)', display: 'flex', gap: '6px', alignItems: 'flex-start' }}>
        <Info size={14} style={{ flexShrink: 0, marginTop: '2px' }} />
        <span>{t('costPreview.hint')} <InfoTip term="solarSplit" size={13} /></span>
      </p>

      {data === null && !failed ? (
        <div className="shimmer" style={{ height: '120px', borderRadius: '10px', background: 'var(--neutral-150)' }} />
      ) : failed ? (
        <p style={{ margin: 0, fontSize: '14px', color: 'var(--gray-500)' }}>{t('costPreview.failed')}</p>
      ) : buildings.length === 0 ? (
        <p style={{ margin: 0, fontSize: '14px', color: 'var(--gray-500)' }}>
          {noPricing ? t('costPreview.noPricing') : t('costPreview.empty')}
        </p>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '22px' }}>
          {buildings.map(b => <BuildingBlock key={b.building_id} b={b} showName={buildings.length > 1} />)}
        </div>
      )}
    </div>
  );
}

function BuildingBlock({ b, showName }: { b: BuildingCostPreview; showName: boolean }) {
  const { t } = useTranslation();
  const max = Math.max(...b.users.map(u => u.total_cost), 0.01);
  return (
    <div>
      {showName && (
        <div style={{ fontSize: '14px', fontWeight: 700, color: 'var(--gray-700)', marginBottom: '8px' }}>{b.building_name}</div>
      )}
      <div style={{ display: 'flex', flexDirection: 'column' }}>
        {b.users.map(u => <UserRow key={u.user_id} u={u} currency={b.currency} max={max} />)}
      </div>
      <div style={{
        display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: '8px 16px',
        marginTop: '10px', padding: '12px 14px', backgroundColor: 'var(--gray-50)', borderRadius: '10px'
      }}>
        <span style={{ fontSize: '14px', color: 'var(--gray-600)' }}>
          {t('costPreview.total')} <strong style={{ color: 'var(--gray-900)', whiteSpace: 'nowrap' }}>{money(b.total_cost, b.currency)}</strong>
        </span>
        {b.solar_savings > 0.005 && (
          <span style={{ fontSize: '14px', color: 'var(--gray-600)', display: 'flex', alignItems: 'center', gap: '6px' }}>
            <Sun size={15} color={SOLAR} />
            {t('costPreview.savings')} <strong style={{ color: 'var(--gray-900)', whiteSpace: 'nowrap' }}>{money(b.solar_savings, b.currency)}</strong>
          </span>
        )}
      </div>
    </div>
  );
}

function UserRow({ u, currency, max }: { u: UserCostPreview; currency: string; max: number }) {
  const { t } = useTranslation();
  const parts = [
    { v: u.solar_kwh, c: SOLAR, l: t('costPreview.solar') },
    { v: u.battery_kwh, c: BATTERY, l: t('costPreview.battery') },
    { v: u.grid_kwh, c: GRID, l: t('costPreview.grid') },
    { v: u.charging_kwh, c: CHARGE, l: t('costPreview.charging') },
  ].filter(p => p.v > 0.005);
  const totalKwh = parts.reduce((s, p) => s + p.v, 0);
  const title = u.apartment || u.name;
  const sub = u.apartment ? u.name : '';

  return (
    <div style={{ padding: '12px 0', borderTop: '1px solid var(--gray-100)' }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', gap: '12px' }}>
        <div style={{ minWidth: 0 }}>
          <span style={{ fontSize: '15px', fontWeight: 600, color: 'var(--gray-800)' }}>{title}</span>
          {sub && <span style={{ fontSize: '13px', color: 'var(--gray-500)', marginLeft: '8px' }}>{sub}</span>}
        </div>
        <span style={{ fontSize: '16px', fontWeight: 700, color: 'var(--gray-900)', whiteSpace: 'nowrap' }}>{money(u.total_cost, currency)}</span>
      </div>
      {/* Bar length = share of the highest bill; segments = where the energy came from */}
      <div style={{ height: '8px', marginTop: '8px', width: `${Math.max(4, (u.total_cost / max) * 100)}%`, display: 'flex', borderRadius: '4px', overflow: 'hidden', backgroundColor: 'var(--gray-100)' }}>
        {totalKwh > 0 && parts.map((p, i) => (
          <span key={i} style={{ width: `${(p.v / totalKwh) * 100}%`, backgroundColor: p.c }} />
        ))}
      </div>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 14px', marginTop: '6px', fontSize: '12px', color: 'var(--gray-500)' }}>
        {parts.length === 0 ? <span>{t('costPreview.noConsumption')}</span> : parts.map((p, i) => (
          <span key={i} style={{ display: 'inline-flex', alignItems: 'center', gap: '5px', whiteSpace: 'nowrap' }}>
            <span style={{ width: '8px', height: '8px', borderRadius: '2px', backgroundColor: p.c }} />
            {kwh(p.v)} {p.l}
          </span>
        ))}
      </div>
    </div>
  );
}
