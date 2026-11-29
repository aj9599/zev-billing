import type { ReactNode } from 'react';

interface StatCardProps {
  label: ReactNode;
  value: ReactNode;
  note?: ReactNode;
  icon?: ReactNode;
  /** Icon colour; the tile behind it uses a light tint of it. */
  color?: string;
  className?: string;
  style?: React.CSSProperties;
}

/** Key-figure card: label, big value, optional note and icon tile. */
export default function StatCard({ label, value, note, icon, color = 'var(--brand)', className = '', style }: StatCardProps) {
  const tint = color.startsWith('#') ? `${color}1a` : 'var(--brand-soft)';
  return (
    <div className={`ui-card ui-stat ${className}`} style={style}>
      <div style={{ minWidth: 0 }}>
        <div className="ui-stat-label">{label}</div>
        <div className="ui-stat-value">{value}</div>
        {note !== undefined && <div className="ui-stat-note">{note}</div>}
      </div>
      {icon && <div className="ui-stat-icon" style={{ background: tint, color }}>{icon}</div>}
    </div>
  );
}
