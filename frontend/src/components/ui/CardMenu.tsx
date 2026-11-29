import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { MoreHorizontal } from 'lucide-react';
import { useTranslation } from '../../i18n';

// The one "⋯" button every card uses for its actions (edit, archive, history,
// …). Delete always goes last, in red, below a divider. Rendered in a portal
// so cards with overflow:hidden or transforms never clip it.

export interface CardMenuItem {
  key: string;
  label: string;
  icon?: ReactNode;
  onClick: () => void;
  danger?: boolean;
  hidden?: boolean;
  disabled?: boolean;
}

interface Props {
  items: CardMenuItem[];
  /** Accessible name of the button; defaults to "Aktionen". */
  label?: string;
}

const MENU_WIDTH = 220;

export default function CardMenu({ items, label }: Props) {
  const { t } = useTranslation();
  const btn = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState(false);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);

  const visible = items.filter(i => !i.hidden);
  const normal = visible.filter(i => !i.danger);
  const danger = visible.filter(i => i.danger);

  useLayoutEffect(() => {
    if (!open || !btn.current) return;
    const r = btn.current.getBoundingClientRect();
    const h = menu.current?.offsetHeight ?? 180;
    const vw = window.innerWidth;
    const left = Math.max(8, Math.min(r.right - MENU_WIDTH, vw - MENU_WIDTH - 8));
    const below = r.bottom + 6;
    const top = below + h > window.innerHeight - 8 && r.top - 6 - h > 8 ? r.top - 6 - h : below;
    setPos({ left, top });
  }, [open, visible.length]);

  useEffect(() => {
    if (!open) return;
    const close = () => setOpen(false);
    const onDown = (e: PointerEvent) => {
      const target = e.target as Node;
      if (btn.current?.contains(target) || menu.current?.contains(target)) return;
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

  if (visible.length === 0) return null;

  const renderItem = (item: CardMenuItem) => (
    <button
      key={item.key}
      type="button"
      role="menuitem"
      className="card-menu-item"
      disabled={item.disabled}
      onClick={(e) => {
        e.stopPropagation();
        setOpen(false);
        item.onClick();
      }}
      style={{
        width: '100%', display: 'flex', alignItems: 'center', gap: '10px',
        padding: '9px 10px', minHeight: '40px', border: 'none', borderRadius: '6px',
        background: 'transparent', textAlign: 'left',
        color: item.danger ? 'var(--red-600)' : 'var(--gray-700)',
        fontSize: '14px', fontWeight: 500,
        cursor: item.disabled ? 'not-allowed' : 'pointer',
        opacity: item.disabled ? 0.5 : 1
      }}
    >
      {item.icon && <span style={{ display: 'flex', width: 16, justifyContent: 'center', flexShrink: 0 }}>{item.icon}</span>}
      {item.label}
    </button>
  );

  return (
    <>
      <button
        ref={btn}
        type="button"
        className="card-menu-btn"
        aria-label={label || t('common.actions')}
        title={label || t('common.actions')}
        aria-haspopup="menu"
        aria-expanded={open}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={(e) => { e.preventDefault(); e.stopPropagation(); setOpen(o => !o); }}
        style={{
          width: '40px', height: '40px', minHeight: '40px', flexShrink: 0, padding: 0,
          display: 'inline-flex', alignItems: 'center', justifyContent: 'center',
          borderRadius: '9px', border: '1px solid var(--gray-200)',
          backgroundColor: open ? 'var(--gray-100)' : 'var(--surface)',
          color: 'var(--gray-600)', cursor: 'pointer'
        }}
      >
        <MoreHorizontal size={18} />
      </button>
      {open && createPortal(
        <div
          ref={menu}
          role="menu"
          onPointerDown={(e) => e.stopPropagation()}
          onClick={(e) => e.stopPropagation()}
          style={{
            position: 'fixed', zIndex: 10000,
            left: pos?.left ?? -9999, top: pos?.top ?? -9999,
            width: MENU_WIDTH, padding: '6px', boxSizing: 'border-box',
            backgroundColor: 'var(--surface)',
            border: '1px solid var(--gray-200)',
            borderRadius: '10px',
            boxShadow: '0 8px 24px rgba(0,0,0,0.16)'
          }}
        >
          {normal.map(renderItem)}
          {normal.length > 0 && danger.length > 0 && (
            <div style={{ height: '1px', backgroundColor: 'var(--gray-200)', margin: '4px 2px' }} />
          )}
          {danger.map(renderItem)}
        </div>,
        document.body
      )}
    </>
  );
}
