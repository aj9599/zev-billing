import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Info, X } from 'lucide-react';
import { useTranslation } from '../../i18n';

// Small ⓘ next to a technical term. Tapping it (or hovering with a mouse)
// opens a short explanation in everyday language. The texts live in the
// translations under glossary.<term> (title) and glossary.<term>.text.

export type GlossaryTerm =
  | 'zev' | 'vzev' | 'complex' | 'mid'
  | 'selfConsumption' | 'autarky' | 'gridImport' | 'feedIn' | 'peakLoad'
  | 'kw' | 'solarSplit' | 'vzevExportPrice' | 'chargingPriority'
  | 'totalMeter' | 'sharedMeter' | 'virtualMeter' | 'battery' | 'vat';

interface Props {
  term: GlossaryTerm;
  size?: number;
}

const WIDTH = 280;

export default function InfoTip({ term, size = 14 }: Props) {
  const { t } = useTranslation();
  const btn = useRef<HTMLButtonElement>(null);
  const pop = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [pinned, setPinned] = useState(false);
  const [pos, setPos] = useState<{ left: number; top: number; above: boolean } | null>(null);

  const title = t(`glossary.${term}`);
  const text = t(`glossary.${term}.text`);

  useLayoutEffect(() => {
    if (!open || !btn.current) return;
    const r = btn.current.getBoundingClientRect();
    const vw = window.innerWidth;
    const width = Math.min(WIDTH, vw - 16);
    const left = Math.max(8, Math.min(r.left + r.width / 2 - width / 2, vw - width - 8));
    const h = pop.current?.offsetHeight ?? 120;
    const above = r.bottom + 8 + h > window.innerHeight && r.top - 8 - h > 0;
    setPos({ left, top: above ? r.top - 8 - h : r.bottom + 8, above });
  }, [open, text]);

  useEffect(() => {
    if (!open) return;
    const close = () => { setOpen(false); setPinned(false); };
    const onDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (btn.current?.contains(target) || pop.current?.contains(target)) return;
      close();
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') close(); };
    document.addEventListener('pointerdown', onDown);
    document.addEventListener('keydown', onKey);
    window.addEventListener('scroll', close, true);
    window.addEventListener('resize', close);
    return () => {
      document.removeEventListener('pointerdown', onDown);
      document.removeEventListener('keydown', onKey);
      window.removeEventListener('scroll', close, true);
      window.removeEventListener('resize', close);
    };
  }, [open]);

  const hoverCapable = typeof window !== 'undefined' && window.matchMedia?.('(hover: hover)').matches;

  return (
    <>
      <button
        ref={btn}
        type="button"
        className="info-tip"
        aria-label={`${t('glossary.whatIs')} ${title}`}
        aria-expanded={open}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          if (open && pinned) { setOpen(false); setPinned(false); } else { setOpen(true); setPinned(true); }
        }}
        onMouseEnter={() => { if (hoverCapable && !pinned) setOpen(true); }}
        onMouseLeave={() => { if (hoverCapable && !pinned) setOpen(false); }}
        style={{
          display: 'inline-flex', alignItems: 'center', justifyContent: 'center',
          verticalAlign: 'middle', flexShrink: 0,
          position: 'relative', width: size + 10, height: size + 10, minHeight: 0, minWidth: 0,
          margin: '-5px -3px -5px 1px', padding: 0,
          border: 'none', borderRadius: '50%', background: 'transparent', cursor: 'help',
          color: open ? 'var(--brand)' : 'var(--gray-400)'
        }}
      >
        <Info size={size} strokeWidth={2.2} />
      </button>
      {open && createPortal(
        <div
          ref={pop}
          role="tooltip"
          onMouseEnter={() => { if (hoverCapable) setOpen(true); }}
          onMouseLeave={() => { if (hoverCapable && !pinned) setOpen(false); }}
          style={{
            position: 'fixed', zIndex: 10000,
            left: pos?.left ?? -9999, top: pos?.top ?? -9999,
            width: Math.min(WIDTH, window.innerWidth - 16),
            padding: '12px 14px', borderRadius: '10px',
            background: 'var(--surface)', color: 'var(--gray-700)',
            border: '1px solid var(--gray-200)',
            boxShadow: '0 8px 24px rgba(0,0,0,0.16)', boxSizing: 'border-box',
            fontSize: '13px', lineHeight: 1.5, fontWeight: 400,
            textAlign: 'left', textTransform: 'none', letterSpacing: 'normal', whiteSpace: 'normal'
          }}
        >
          <div style={{ marginBottom: '4px', paddingRight: pinned ? '24px' : 0 }}>
            <strong style={{ fontSize: '14px', color: 'var(--gray-900)' }}>{title}</strong>
            {pinned && (
              <button type="button" aria-label={t('common.close')} onClick={() => { setOpen(false); setPinned(false); }} style={{
                position: 'absolute', top: 4, right: 4, width: 32, height: 32, minHeight: 0, minWidth: 0,
                border: 'none', background: 'transparent', padding: 0, cursor: 'pointer', color: 'var(--gray-400)',
                display: 'flex', alignItems: 'center', justifyContent: 'center'
              }}>
                <X size={14} />
              </button>
            )}
          </div>
          {text}
        </div>,
        document.body
      )}
    </>
  );
}
