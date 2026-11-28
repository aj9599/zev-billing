import { FileText, Settings, DollarSign } from 'lucide-react';
import { useTranslation } from '../../../../i18n';

interface ViewSwitcherProps {
  currentView: 'invoices' | 'shared-meters' | 'custom-items';
  onViewChange: (view: 'invoices' | 'shared-meters' | 'custom-items') => void;
}

export default function ViewSwitcher({ currentView, onViewChange }: ViewSwitcherProps) {
  const { t } = useTranslation();

  const views = [
    { id: 'invoices' as const, icon: FileText, label: t('billing.tabs.invoices') },
    { id: 'shared-meters' as const, icon: Settings, label: t('billing.tabs.sharedMeters') },
    { id: 'custom-items' as const, icon: DollarSign, label: t('billing.tabs.customItems') }
  ];

  return (
    <div style={{
      display: 'flex',
      backgroundColor: 'var(--gray-100)',
      borderRadius: '10px',
      padding: '3px'
    }}>
      {views.map(({ id, icon: Icon, label }) => (
        <button
          key={id}
          onClick={() => onViewChange(id)}
          style={{
            padding: '8px 16px',
            background: currentView === id ? 'var(--brand)' : 'transparent',
            color: currentView === id ? 'white' : 'var(--gray-500)',
            border: 'none',
            borderRadius: '8px',
            cursor: 'pointer',
            fontSize: '13px',
            fontWeight: currentView === id ? '600' : '500',
            transition: 'all 0.2s',
            display: 'flex',
            alignItems: 'center',
            gap: '6px',
            boxShadow: currentView === id ? '0 2px 6px rgba(13, 96, 115, 0.3)' : 'none'
          }}
        >
          <Icon size={14} />
          {label}
        </button>
      ))}
    </div>
  );
}
