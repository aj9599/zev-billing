import { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { ExternalLink, X, AlertTriangle, ChevronDown, Info, Check } from 'lucide-react';
import type { Invoice, InvoiceItem } from '../../../../types';
import { useTranslation } from '../../../../i18n';
import { api } from '../../../../api/client';
import { notify } from '../../../../utils/toast';
import { formatDate } from '../../utils/billingUtils';

// Invoice view: total and payment status first, then where the energy came
// from, then the line items grouped into sections. It only re-arranges the
// stored invoice items; amounts come unchanged from the invoice.

interface InvoiceDetailModalProps {
  invoice: Invoice;
  onClose: () => void;
  onOpenPDF: (invoice: Invoice) => void;
  onPaymentChanged?: () => void;
}

// Same colours as on the invoice PDF.
const C = {
  solar: '#f5a623',
  battery: '#8b5cf6',
  grid: '#3b82f6',
  charging: '#10b981',
  neutral: '#9ca3af',
};

type SectionKey = 'energy' | 'charging' | 'shared' | 'extra';

interface Row {
  label: string;
  sub?: string;
  qty?: string;
  amount?: number;
  color?: string;
}

interface Section {
  key: SectionKey;
  meta: string[];
  rows: Row[];
  warnings: string[];
}

const num = (v: number, digits = 2) =>
  v.toLocaleString('de-CH', { minimumFractionDigits: digits, maximumFractionDigits: digits });

const kwh = (v: number) => `${num(v, 1)} kWh`;

// "Solarstrom (01.12-31.12): 12.000 kWh × 0.180 CHF/kWh" → "Solarstrom (01.12-31.12)"
const labelOf = (d: string) => d.replace(/^[\s├└─│]+/, '').split(': ')[0].trim();

const ENERGY_COLOR: Record<string, string> = {
  solar_power: C.solar,
  vzev_self_solar: C.solar,
  vzev_virtual_pv: C.solar,
  battery_power: C.battery,
  normal_power: C.grid,
  car_charging_normal: C.solar,
  car_charging_priority: C.grid,
  car_charging_battery: C.battery,
};

function buildSections(items: InvoiceItem[], t: (k: string) => string): { sections: Section[]; notices: string[] } {
  const map = new Map<SectionKey, Section>();
  const get = (key: SectionKey) => {
    if (!map.has(key)) map.set(key, { key, meta: [], rows: [], warnings: [] });
    return map.get(key)!;
  };
  const notices: string[] = [];
  let current: SectionKey = 'energy';
  let meterName = '';
  let pendingShared: Row | null = null;

  const flushShared = () => {
    if (pendingShared) {
      get('shared').rows.push(pendingShared);
      pendingShared = null;
    }
  };

  for (const it of items) {
    const type = it.item_type;
    const desc = (it.description || '').trim();
    if (type !== 'shared_meter_detail' && type !== 'shared_meter_charge') flushShared();

    switch (type) {
      case 'separator':
      case 'vzev_breakdown_header':
        break;
      case 'vzev_notice':
      case 'proration_notice':
        notices.push(desc.replace(/^[⚠️⚡\s]+/u, ''));
        break;
      case 'meter_info':
        current = 'energy';
        meterName = desc.split(': ').slice(1).join(': ') || desc;
        break;
      case 'meter_reading_compact': {
        // "Zeitraum: 01.10-31.10 | Alt: 15345.612 kWh | Neu: 15633.904 kWh | Verbrauch: 288.292 kWh"
        const nums = [...desc.matchAll(/(-?\d+(?:\.\d+)?)\s*kWh/g)].map(m => parseFloat(m[1]));
        if (nums.length >= 3) {
          get('energy').meta.push(
            `${meterName ? meterName + ': ' : ''}${num(nums[0], 1)} → ${num(nums[1], 1)} kWh, ${t('invoiceView.consumption')} ${kwh(nums[2])}`
          );
        } else {
          get('energy').meta.push(desc);
        }
        break;
      }
      case 'meter_reading_from':
      case 'meter_reading_to':
      case 'total_consumption':
        get('energy').meta.push(desc);
        break;
      case 'solar_power':
      case 'battery_power':
      case 'normal_power':
      case 'vzev_self_solar':
      case 'vzev_virtual_pv':
        get('energy').rows.push({
          label: labelOf(desc),
          qty: it.quantity > 0 ? `${kwh(it.quantity)} × ${num(it.unit_price)}` : undefined,
          amount: it.total_price,
          color: ENERGY_COLOR[type],
        });
        break;
      case 'charging_header':
        current = 'charging';
        get('charging');
        break;
      case 'charging_session_compact': {
        // "Zeitraum: 03.10 18:15 - 29.10 07:40 | Gesamt: 96.420 kWh"
        const m = desc.match(/:\s*(.+?)\s*\|\s*[^:]+:\s*(-?\d+(?:\.\d+)?)\s*kWh/);
        get('charging').meta.push(m ? `${t('invoiceView.chargingSessions')} ${m[1]}, ${t('invoiceView.total')} ${kwh(parseFloat(m[2]))}` : desc);
        break;
      }
      case 'charging_session_from':
      case 'charging_session_to':
      case 'total_charged':
        get('charging').meta.push(desc);
        break;
      case 'car_charging_normal':
      case 'car_charging_priority':
      case 'car_charging_battery':
        get('charging').rows.push({
          label: labelOf(desc),
          qty: it.quantity > 0 ? `${kwh(it.quantity)} × ${num(it.unit_price)}` : undefined,
          amount: it.total_price,
          color: ENERGY_COLOR[type],
        });
        break;
      case 'charging_warning':
        get(current === 'charging' ? 'charging' : 'energy').warnings.push(desc);
        break;
      case 'shared_meter_info':
        current = 'shared';
        pendingShared = { label: desc.split(': ').slice(1).join(': ') || desc };
        break;
      case 'shared_meter_detail':
        if (pendingShared) pendingShared.sub = [pendingShared.sub, desc].filter(Boolean).join(' · ');
        else get('shared').meta.push(desc);
        break;
      case 'shared_meter_charge':
        if (!pendingShared) pendingShared = { label: t('invoiceView.shared') };
        pendingShared.amount = it.total_price;
        pendingShared.sub = [pendingShared.sub, desc].filter(Boolean).join(' · ');
        flushShared();
        break;
      case 'custom_item_header':
        current = 'extra';
        get('extra');
        break;
      default:
        // custom_item and anything unknown: priced lines become rows, the rest notes.
        if (it.total_price !== 0 || type === 'custom_item') {
          const key: SectionKey = type === 'custom_item' ? 'extra' : current;
          get(key).rows.push({
            label: desc,
            qty: it.quantity > 0 && it.unit_price !== 0 ? `${num(it.quantity, it.quantity % 1 ? 2 : 0)} × ${num(it.unit_price)}` : undefined,
            amount: it.total_price,
          });
        } else if (desc) {
          get(current).meta.push(desc);
        }
    }
  }
  flushShared();

  const order: SectionKey[] = ['energy', 'charging', 'shared', 'extra'];
  const sections = order
    .map(k => map.get(k))
    .filter((s): s is Section => !!s && (s.rows.length > 0 || s.warnings.length > 0));
  return { sections, notices };
}

export default function InvoiceDetailModal({ invoice, onClose, onOpenPDF, onPaymentChanged }: InvoiceDetailModalProps) {
  const { t, language } = useTranslation();
  const modalRef = useRef<HTMLDivElement>(null);
  const [closed, setClosed] = useState<Set<SectionKey>>(new Set());
  const [payStatus, setPayStatus] = useState(invoice.payment_status || 'unpaid');
  const [paidAt, setPaidAt] = useState<string | null | undefined>(invoice.paid_at);
  const [saving, setSaving] = useState(false);
  const [isNarrow, setIsNarrow] = useState(() => window.innerWidth < 640);

  useEffect(() => {
    const onResize = () => setIsNarrow(window.innerWidth < 640);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
      if (e.key !== 'Tab' || !modalRef.current) return;
      const els = modalRef.current.querySelectorAll<HTMLElement>('button, [href], [tabindex]:not([tabindex="-1"])');
      if (!els.length) return;
      const first = els[0], last = els[els.length - 1];
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
    };
    window.addEventListener('keydown', onKey);
    modalRef.current?.focus();
    const prevOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => { window.removeEventListener('keydown', onKey); document.body.style.overflow = prevOverflow; };
  }, [onClose]);

  const { sections, notices } = useMemo(() => buildSections(invoice.items || [], t), [invoice.items, t]);

  const cur = invoice.currency || 'CHF';
  const money = (v: number) => `${num(v)} ${cur}`;
  const locale = language === 'de' ? 'de-CH' : 'en-GB';

  // Title: "Stromrechnung Oktober 2026" for a whole calendar month, otherwise the dates.
  const title = useMemo(() => {
    const s = new Date(invoice.period_start), e = new Date(invoice.period_end);
    const wholeMonth = s.getDate() === 1 && s.getMonth() === e.getMonth() && s.getFullYear() === e.getFullYear() &&
      new Date(e.getFullYear(), e.getMonth(), e.getDate() + 1).getDate() === 1;
    if (!isNaN(s.getTime()) && wholeMonth) {
      return `${t('invoiceView.titleMonth')} ${s.toLocaleDateString(locale, { month: 'long', year: 'numeric' })}`;
    }
    return `${t('billing.invoice')} ${formatDate(invoice.period_start)} – ${formatDate(invoice.period_end)}`;
  }, [invoice.period_start, invoice.period_end, locale, t]);

  // Where the apartment's energy came from (kWh), and what solar saved vs. grid.
  const mix = useMemo(() => {
    let solar = 0, battery = 0, grid = 0, gridPrice = 0, solarCost = 0;
    for (const it of invoice.items || []) {
      if (it.item_type === 'solar_power' || it.item_type === 'vzev_self_solar' || it.item_type === 'vzev_virtual_pv') {
        solar += it.quantity; solarCost += it.total_price;
      } else if (it.item_type === 'battery_power') battery += it.quantity;
      else if (it.item_type === 'normal_power') { grid += it.quantity; if (!gridPrice) gridPrice = it.unit_price; }
    }
    const total = solar + battery + grid;
    const savings = gridPrice > 0 ? solar * gridPrice - solarCost : 0;
    return { solar, battery, grid, total, savings };
  }, [invoice.items]);

  const vatRate = invoice.vat_rate || 0;
  const hasVat = vatRate > 0 && (invoice.vat_amount || 0) > 0;
  const net = invoice.net_amount ?? invoice.total_amount;
  const vat = invoice.vat_amount ?? 0;

  const overdue = (() => {
    const due = new Date(invoice.period_end);
    return payStatus !== 'paid' && !isNaN(due.getTime()) && Date.now() - due.getTime() > 30 * 24 * 3600 * 1000;
  })();
  const chip = payStatus === 'paid'
    ? { text: paidAt ? `${t('invoiceView.paidOn')} ${formatDate(paidAt)}` : t('invoiceView.paid'), fg: 'var(--emerald-700, #047857)', bg: 'var(--emerald-50, #ecfdf5)' }
    : payStatus === 'partial'
      ? { text: `${t('invoiceView.partial')} (${money(invoice.paid_amount || 0)})`, fg: 'var(--amber-800, #92400e)', bg: 'var(--amber-50, #fffbeb)' }
      : overdue
        ? { text: t('invoiceView.overdue'), fg: 'var(--red-700, #b91c1c)', bg: 'var(--red-50, #fef2f2)' }
        : { text: t('invoiceView.open'), fg: 'var(--amber-800, #92400e)', bg: 'var(--amber-50, #fffbeb)' };

  const togglePaid = async () => {
    const next = payStatus === 'paid' ? 'unpaid' : 'paid';
    const prev = payStatus, prevAt = paidAt;
    setPayStatus(next);
    setPaidAt(next === 'paid' ? new Date().toISOString() : null);
    setSaving(true);
    try {
      const updated = await api.updateInvoicePayment(invoice.id, next);
      if (updated?.paid_at !== undefined) setPaidAt(updated.paid_at);
      notify.success(next === 'paid' ? t('billing.markedPaid') : t('billing.markedUnpaid'));
      onPaymentChanged?.();
    } catch {
      setPayStatus(prev); setPaidAt(prevAt);
      notify.error(t('billing.paymentUpdateFailed'));
    } finally {
      setSaving(false);
    }
  };

  const toggleSection = (k: SectionKey) => setClosed(prev => {
    const n = new Set(prev);
    if (n.has(k)) n.delete(k); else n.add(k);
    return n;
  });

  const sectionTitle: Record<SectionKey, string> = {
    energy: t('invoiceView.energy'),
    charging: t('invoiceView.charging'),
    shared: t('invoiceView.shared'),
    extra: t('invoiceView.extra'),
  };
  const sectionColor: Record<SectionKey, string> = { energy: C.grid, charging: C.charging, shared: C.neutral, extra: C.neutral };

  const pad = isNarrow ? '16px' : '24px';
  const user = invoice.user;
  const archived = invoice.status === 'archived' || (user && !user.is_active);

  const content = (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="invoice-modal-title"
      onClick={onClose}
      style={{
        position: 'fixed', inset: 0, zIndex: 1100,
        backgroundColor: 'rgba(0,0,0,0.35)',
        display: 'flex', alignItems: isNarrow ? 'stretch' : 'center', justifyContent: 'center',
        padding: isNarrow ? 0 : '16px'
      }}
    >
      <div
        ref={modalRef}
        tabIndex={-1}
        onClick={e => e.stopPropagation()}
        style={{
          backgroundColor: 'var(--surface)',
          borderRadius: isNarrow ? 0 : '20px',
          width: '100%', maxWidth: isNarrow ? '100%' : '760px',
          maxHeight: isNarrow ? '100%' : 'calc(100vh - 32px)',
          height: isNarrow ? '100%' : undefined,
          outline: 'none', display: 'flex', flexDirection: 'column',
          boxShadow: '0 20px 60px rgba(0,0,0,0.2)',
          animation: 'iv-up 0.25s ease-out'
        }}
      >
        {/* Header */}
        <div style={{ display: 'flex', justifyContent: 'space-between', gap: '12px', padding: `${isNarrow ? '16px' : '22px'} ${pad} 12px`, borderBottom: '1px solid var(--gray-100)', flexShrink: 0 }}>
          <div style={{ minWidth: 0 }}>
            <h2 id="invoice-modal-title" style={{ fontSize: isNarrow ? '19px' : '22px', fontWeight: 700, margin: 0, color: 'var(--gray-900)', lineHeight: 1.25 }}>
              {title}
            </h2>
            {user && (
              <div style={{ fontSize: '15px', color: 'var(--gray-600)', marginTop: '2px' }}>
                {user.first_name} {user.last_name}{user.apartment_unit ? ` · ${user.apartment_unit}` : ''}
                {archived && <span style={{ fontSize: '12px', color: 'var(--gray-400)', marginLeft: '8px' }}>({t('billing.archived')})</span>}
              </div>
            )}
            <div style={{ fontSize: '12px', color: 'var(--gray-400)', marginTop: '3px', overflowWrap: 'anywhere' }}>
              {t('invoiceView.number')} {invoice.invoice_number}
              {invoice.generated_at ? ` · ${t('invoiceView.created')} ${formatDate(invoice.generated_at)}` : ''}
            </div>
          </div>
          <button onClick={onClose} aria-label={t('common.close')} style={{
            width: '40px', height: '40px', borderRadius: '10px', border: 'none', flexShrink: 0,
            backgroundColor: 'var(--gray-100)', color: 'var(--gray-500)', cursor: 'pointer',
            display: 'flex', alignItems: 'center', justifyContent: 'center'
          }}>
            <X size={18} />
          </button>
        </div>

        {/* Body */}
        <div style={{ overflowY: 'auto', flex: 1, minHeight: 0, padding: `16px ${pad} 4px` }}>
          {/* Total + payment */}
          <div style={{
            padding: isNarrow ? '16px' : '18px 20px', borderRadius: '16px',
            backgroundColor: 'var(--tint-e6f1f3, rgba(13,96,115,0.08))',
            display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '14px', flexWrap: 'wrap'
          }}>
            <div>
              <div style={{ fontSize: isNarrow ? '30px' : '38px', fontWeight: 800, lineHeight: 1.05, color: 'var(--gray-900)', whiteSpace: 'nowrap' }}>
                {money(invoice.total_amount)}
              </div>
              <div style={{ fontSize: '13px', color: 'var(--gray-600)', marginTop: '6px' }}>
                {/* total_amount is always the gross amount (VAT already added if it was excluded from the prices) */}
                {hasVat && `${t('invoiceView.inclVat')} ${num(vatRate, 1)} % (${money(vat)}) · `}
                {t('invoiceView.period')} {formatDate(invoice.period_start)} – {formatDate(invoice.period_end)}
              </div>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', alignItems: isNarrow ? 'flex-start' : 'flex-end', gap: '8px' }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '13px', fontWeight: 700, padding: '5px 12px', borderRadius: '20px', color: chip.fg, backgroundColor: chip.bg }}>
                <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: 'currentColor' }} />
                {chip.text}
              </span>
              <button onClick={togglePaid} disabled={saving} style={{
                minHeight: '40px', padding: '8px 14px', borderRadius: '10px', cursor: saving ? 'wait' : 'pointer',
                border: '1px solid var(--gray-200)', backgroundColor: 'var(--surface)', color: 'var(--gray-800)',
                fontSize: '14px', fontWeight: 600, display: 'inline-flex', alignItems: 'center', gap: '6px', whiteSpace: 'nowrap'
              }}>
                {payStatus === 'paid' ? t('invoiceView.markOpen') : <><Check size={15} />{t('billing.markPaid')}</>}
              </button>
            </div>
          </div>

          {/* Notices (partial period, vZEV) */}
          {notices.map((n, i) => (
            <div key={i} style={{ display: 'flex', gap: '8px', alignItems: 'flex-start', marginTop: '12px', fontSize: '13px', color: 'var(--gray-600)' }}>
              <Info size={15} style={{ flexShrink: 0, marginTop: '2px' }} />
              {n}
            </div>
          ))}

          {/* Energy mix */}
          {mix.total > 0.001 && (
            <div style={{ marginTop: '16px' }}>
              <div style={{ display: 'flex', height: '12px', borderRadius: '6px', overflow: 'hidden', backgroundColor: 'var(--gray-100)' }}>
                {[[mix.solar, C.solar], [mix.battery, C.battery], [mix.grid, C.grid]].map(([v, c], i) =>
                  (v as number) > 0 ? <span key={i} style={{ width: `${((v as number) / mix.total) * 100}%`, backgroundColor: c as string }} /> : null
                )}
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 16px', fontSize: '13px', color: 'var(--gray-600)', marginTop: '8px' }}>
                {([[mix.solar, C.solar, t('invoiceView.solar')], [mix.battery, C.battery, t('invoiceView.battery')], [mix.grid, C.grid, t('invoiceView.grid')]] as [number, string, string][])
                  .filter(([v]) => v > 0)
                  .map(([v, c, l], i) => (
                    <span key={i} style={{ whiteSpace: 'nowrap' }}>
                      <span style={{ display: 'inline-block', width: '10px', height: '10px', borderRadius: '3px', backgroundColor: c, marginRight: '6px', verticalAlign: '-1px' }} />
                      {Math.round((v / mix.total) * 100)} % {l}
                    </span>
                  ))}
              </div>
              {mix.savings > 0.005 && (
                <div style={{ fontSize: '13px', color: 'var(--gray-600)', marginTop: '4px' }}>
                  {t('invoiceView.savings').replace('{amount}', money(mix.savings))}
                </div>
              )}
            </div>
          )}

          {/* Sections */}
          {sections.map(s => {
            const sub = s.rows.reduce((a, r) => a + (r.amount || 0), 0);
            const isClosed = closed.has(s.key);
            return (
              <div key={s.key} style={{ marginTop: '16px', border: '1px solid var(--gray-200)', borderRadius: '14px', overflow: 'hidden' }}>
                <button
                  onClick={() => toggleSection(s.key)}
                  aria-expanded={!isClosed}
                  style={{
                    width: '100%', display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px',
                    padding: '13px 16px', border: 'none', cursor: 'pointer', backgroundColor: 'var(--gray-50)', color: 'var(--gray-900)', textAlign: 'left'
                  }}
                >
                  <span style={{ display: 'flex', alignItems: 'center', gap: '10px', fontSize: '16px', fontWeight: 700 }}>
                    <span style={{ width: '10px', height: '10px', borderRadius: '3px', backgroundColor: sectionColor[s.key], flexShrink: 0 }} />
                    {sectionTitle[s.key]}
                  </span>
                  <span style={{ display: 'flex', alignItems: 'center', gap: '8px', fontWeight: 700, fontSize: '15px', whiteSpace: 'nowrap' }}>
                    {money(sub)}
                    <ChevronDown size={16} color="var(--gray-400)" style={{ transform: isClosed ? 'rotate(-90deg)' : 'none', transition: 'transform .2s' }} />
                  </span>
                </button>
                {!isClosed && (
                  <div style={{ padding: '4px 16px 10px' }}>
                    {s.meta.length > 0 && (
                      <div style={{ fontSize: '13px', color: 'var(--gray-600)', padding: '8px 0 6px', borderBottom: '1px dashed var(--gray-200)', marginBottom: '2px' }}>
                        {s.meta.map((m, i) => <div key={i}>{m}</div>)}
                      </div>
                    )}
                    {s.warnings.map((w, i) => (
                      <div key={i} style={{ display: 'flex', gap: '8px', alignItems: 'flex-start', margin: '8px 0', padding: '10px 12px', borderRadius: '10px', backgroundColor: 'var(--amber-50, #fffbeb)', color: 'var(--amber-800, #92400e)', fontSize: '13px', fontWeight: 600 }}>
                        <AlertTriangle size={15} style={{ flexShrink: 0, marginTop: '1px' }} />
                        {w}
                      </div>
                    ))}
                    <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '15px' }}>
                      <tbody>
                        {s.rows.map((r, i) => (
                          <tr key={i}>
                            <td style={{ padding: '9px 0', verticalAlign: 'top', color: 'var(--gray-800)' }}>
                              {r.color && <span style={{ display: 'inline-block', width: '8px', height: '8px', borderRadius: '2px', backgroundColor: r.color, marginRight: '8px', verticalAlign: '1px' }} />}
                              {r.label}
                              {r.sub && <small style={{ display: 'block', color: 'var(--gray-500)', fontSize: '12px', marginTop: '1px' }}>{r.sub}</small>}
                              {isNarrow && r.qty && <small style={{ display: 'block', color: 'var(--gray-500)', fontSize: '12px' }}>{r.qty}</small>}
                            </td>
                            {!isNarrow && (
                              <td style={{ padding: '9px 16px 9px 8px', textAlign: 'right', color: 'var(--gray-500)', fontSize: '14px', whiteSpace: 'nowrap', verticalAlign: 'top' }}>
                                {r.qty || ''}
                              </td>
                            )}
                            <td style={{ padding: '9px 0', textAlign: 'right', fontWeight: 600, whiteSpace: 'nowrap', width: '1%', verticalAlign: 'top', color: 'var(--gray-900)' }}>
                              {r.amount !== undefined ? num(r.amount) : ''}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            );
          })}

          {/* Totals */}
          <div style={{ marginTop: '16px', fontSize: '15px' }}>
            {hasVat && (
              <>
                <div style={{ display: 'flex', justifyContent: 'space-between', padding: '5px 0', color: 'var(--gray-600)' }}>
                  <span>{t('invoiceView.net')}</span><strong style={{ color: 'var(--gray-900)', whiteSpace: 'nowrap' }}>{money(net)}</strong>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between', padding: '5px 0', color: 'var(--gray-600)' }}>
                  <span>{t('invoiceView.vat')} {num(vatRate, 1)} %</span><strong style={{ color: 'var(--gray-900)', whiteSpace: 'nowrap' }}>{money(vat)}</strong>
                </div>
              </>
            )}
            <div style={{ display: 'flex', justifyContent: 'space-between', padding: '10px 0 6px', marginTop: hasVat ? '6px' : 0, borderTop: '2px solid var(--gray-800)', fontSize: '18px', fontWeight: 800, color: 'var(--gray-900)' }}>
              <span>{t('billing.total')}</span><span style={{ whiteSpace: 'nowrap' }}>{money(invoice.total_amount)}</span>
            </div>
          </div>
        </div>

        {/* Footer */}
        <div style={{ display: 'flex', gap: '10px', padding: `14px ${pad} ${isNarrow ? 'max(16px, env(safe-area-inset-bottom))' : '20px'}`, borderTop: '1px solid var(--gray-100)', flexShrink: 0, flexWrap: 'wrap' }}>
          <button onClick={() => onOpenPDF(invoice)} style={{
            flex: '1 1 160px', minHeight: '46px', borderRadius: '10px', border: 'none', cursor: 'pointer',
            backgroundColor: 'var(--brand)', color: '#fff', fontSize: '15px', fontWeight: 600,
            display: 'flex', alignItems: 'center', justifyContent: 'center', gap: '8px'
          }}>
            <ExternalLink size={16} />
            {t('billing.openPdf')}
          </button>
          <button onClick={onClose} style={{
            flex: '1 1 160px', minHeight: '46px', borderRadius: '10px', cursor: 'pointer',
            border: '1px solid var(--gray-200)', backgroundColor: 'var(--surface)', color: 'var(--gray-800)', fontSize: '15px', fontWeight: 600
          }}>
            {t('common.close')}
          </button>
        </div>
      </div>
      <style>{`@keyframes iv-up{from{opacity:0;transform:translateY(12px)}to{opacity:1;transform:none}}@media (prefers-reduced-motion: reduce){[aria-labelledby="invoice-modal-title"] *{animation:none!important;transition:none!important}}`}</style>
    </div>
  );

  return createPortal(content, document.body);
}
