import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Check, ChevronRight, X, Rocket } from 'lucide-react';
import { api } from '../../api/client';
import { useTranslation } from '../../i18n';

// "Erste Schritte": walks a new installation through the setup in the order
// billing needs it. Each step is checked against real data, links to the page
// where it is done, and the card disappears once every required step is done
// (or the user hides it).

const HIDE_KEY = 'zev-setup-hidden';

interface Step {
  key: string;
  path: string;
  done: boolean;
  optional?: boolean;
  detail?: string;
}

export default function SetupChecklist() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [steps, setSteps] = useState<Step[] | null>(null);
  const [hidden, setHidden] = useState(() => {
    try { return localStorage.getItem(HIDE_KEY) === '1'; } catch { return false; }
  });

  useEffect(() => {
    if (hidden) return;
    let cancelled = false;
    (async () => {
      const safe = async <T,>(p: Promise<T>, fallback: T): Promise<T> => { try { return await p; } catch { return fallback; } };
      const [buildings, meters, users, pricing, chargers, invoices] = await Promise.all([
        safe(api.getBuildings(), []),
        safe(api.getMeters(), []),
        safe(api.getUsers(), []),
        safe(api.getBillingSettings(), []),
        safe(api.getChargers(), []),
        safe(api.getInvoices(), []),
      ]);
      if (cancelled) return;
      const b = Array.isArray(buildings) ? buildings : [];
      const m = Array.isArray(meters) ? meters : [];
      const u = (Array.isArray(users) ? users : []).filter(x => x.user_type !== 'administration');
      const p = Array.isArray(pricing) ? pricing : pricing ? [pricing] : [];
      const c = Array.isArray(chargers) ? chargers : [];
      const inv = Array.isArray(invoices) ? invoices : [];

      const metersWithData = m.filter(x => !!x.last_reading_time).length;
      const aptMeters = m.filter(x => x.meter_type === 'apartment_meter');
      const aptWithoutTenant = aptMeters.filter(x => !x.user_id).length;
      const buildingsWithoutPrice = b.filter(x => !x.is_group && !p.some(s => s.building_id === x.id)).length;

      setSteps([
        { key: 'buildings', path: '/buildings', done: b.length > 0,
          detail: b.length > 0 ? t('setup.buildingsDone').replace('{n}', String(b.length)) : undefined },
        { key: 'meters', path: '/meters', done: m.length > 0 && metersWithData > 0,
          detail: m.length === 0 ? undefined
            : metersWithData === 0 ? t('setup.metersNoData')
            : t('setup.metersDone').replace('{n}', String(metersWithData)).replace('{total}', String(m.length)) },
        { key: 'users', path: '/users', done: u.length > 0 && aptWithoutTenant === 0,
          detail: u.length === 0 ? undefined
            : aptWithoutTenant > 0 ? t('setup.usersMissing').replace('{n}', String(aptWithoutTenant))
            : t('setup.usersDone').replace('{n}', String(u.length)) },
        { key: 'pricing', path: '/pricing', done: p.length > 0 && buildingsWithoutPrice === 0,
          detail: p.length > 0 && buildingsWithoutPrice > 0 ? t('setup.pricingMissing').replace('{n}', String(buildingsWithoutPrice)) : undefined },
        { key: 'chargers', path: '/chargers', done: c.length > 0, optional: true },
        { key: 'billing', path: '/billing', done: inv.length > 0 },
      ]);
    })();
    return () => { cancelled = true; };
  }, [hidden]);

  if (hidden || !steps) return null;
  const required = steps.filter(s => !s.optional);
  const doneCount = required.filter(s => s.done).length;
  if (doneCount === required.length) return null;
  const next = steps.find(s => !s.done && !s.optional) || steps.find(s => !s.done);

  const hide = () => {
    try { localStorage.setItem(HIDE_KEY, '1'); } catch { /* ignore */ }
    setHidden(true);
  };

  return (
    <div className="fade-in" style={{
      backgroundColor: 'var(--surface)',
      borderRadius: '12px',
      boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
      padding: '22px 24px',
      marginBottom: '24px',
      border: '1px solid var(--gray-100)'
    }}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '12px' }}>
        <div>
          <h2 style={{ fontSize: '17px', fontWeight: 700, margin: 0, color: 'var(--gray-800)', display: 'flex', alignItems: 'center', gap: '8px' }}>
            <Rocket size={18} color="var(--brand)" />
            {t('setup.title')}
            <span style={{ fontSize: '12px', fontWeight: 600, padding: '2px 8px', borderRadius: '20px', backgroundColor: 'var(--gray-100)', color: 'var(--gray-600)' }}>
              {t('setup.progress').replace('{done}', String(doneCount)).replace('{total}', String(required.length))}
            </span>
          </h2>
          <p style={{ margin: '4px 0 0', fontSize: '13px', color: 'var(--gray-500)' }}>{t('setup.subtitle')}</p>
        </div>
        <button onClick={hide} title={t('setup.hide')} aria-label={t('setup.hide')} style={{
          border: 'none', background: 'transparent', color: 'var(--gray-400)', cursor: 'pointer',
          width: '36px', height: '36px', borderRadius: '8px', display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0
        }}>
          <X size={18} />
        </button>
      </div>

      <div style={{ height: '6px', backgroundColor: 'var(--gray-100)', borderRadius: '3px', overflow: 'hidden', margin: '14px 0 6px' }}>
        <div style={{ height: '100%', width: `${(doneCount / required.length) * 100}%`, backgroundColor: 'var(--emerald-500, #10b981)', transition: 'width .4s' }} />
      </div>

      <ol style={{ listStyle: 'none', margin: 0, padding: 0 }}>
        {steps.map((s, i) => {
          const isNext = next?.key === s.key;
          return (
            <li key={s.key} style={{
              display: 'flex', alignItems: 'center', gap: '12px', padding: '11px 0',
              borderTop: i === 0 ? 'none' : '1px solid var(--gray-100)'
            }}>
              <span style={{
                width: '26px', height: '26px', borderRadius: '50%', flexShrink: 0,
                display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: '12px', fontWeight: 700,
                backgroundColor: s.done ? '#10b981' : isNext ? 'var(--brand)' : 'transparent',
                color: s.done || isNext ? '#fff' : 'var(--gray-400)',
                border: s.done || isNext ? 'none' : '2px solid var(--gray-200)'
              }}>
                {s.done ? <Check size={15} strokeWidth={3} /> : i + 1}
              </span>
              <div style={{ flex: 1, minWidth: 0 }}>
                <div style={{ fontSize: '15px', fontWeight: isNext ? 700 : 600, color: s.done ? 'var(--gray-500)' : 'var(--gray-800)' }}>
                  {t(`setup.${s.key}`)}
                  {s.optional && <span style={{ fontSize: '12px', fontWeight: 500, color: 'var(--gray-400)', marginLeft: '6px' }}>{t('setup.optional')}</span>}
                </div>
                <div style={{ fontSize: '13px', color: 'var(--gray-500)' }}>
                  {s.detail || t(`setup.${s.key}Hint`)}
                </div>
              </div>
              {!s.done && (
                <button onClick={() => navigate(s.path)} style={{
                  display: 'flex', alignItems: 'center', gap: '4px', flexShrink: 0,
                  padding: isNext ? '9px 14px' : '8px 10px', minHeight: '38px', borderRadius: '8px', cursor: 'pointer',
                  fontSize: '13px', fontWeight: 600, whiteSpace: 'nowrap',
                  border: isNext ? 'none' : '1px solid var(--gray-200)',
                  backgroundColor: isNext ? 'var(--brand)' : 'transparent',
                  color: isNext ? '#fff' : 'var(--gray-700)'
                }}>
                  {isNext ? t('setup.doNow') : t('setup.open')}
                  <ChevronRight size={15} />
                </button>
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}
