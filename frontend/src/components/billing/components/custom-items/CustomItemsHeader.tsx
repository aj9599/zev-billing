import { Plus, DollarSign } from 'lucide-react';
import { useTranslation } from '../../../../i18n';

interface CustomItemsHeaderProps {
  onAddNew: () => void;
  itemCount: number;
}

export default function CustomItemsHeader({ onAddNew, itemCount }: CustomItemsHeaderProps) {
  const { t } = useTranslation();

  return (
    <div style={{
      display: 'flex',
      justifyContent: 'space-between',
      alignItems: 'center',
      marginBottom: '20px',
      gap: '16px',
      flexWrap: 'wrap'
    }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
        <div style={{
          width: '36px', height: '36px', borderRadius: '10px',
          backgroundColor: '#0d607315',
          color: 'var(--brand)',
          display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0
        }}>
          <DollarSign size={18} />
        </div>
        <div>
          <h2 style={{
            fontSize: '20px',
            fontWeight: '700',
            margin: 0,
            marginBottom: '2px',
            color: 'var(--gray-800)'
          }}>
            {t('customItems.title')}
          </h2>
          <p style={{
            fontSize: '13px',
            color: 'var(--gray-400)',
            margin: 0
          }}>
            {itemCount} {itemCount === 1 ? t('customItems.item') : t('customItems.items')} {t('customItems.configured')}
          </p>
        </div>
      </div>

      <button
        className="ci-btn-create"
        onClick={onAddNew}
        style={{
          display: 'flex',
          alignItems: 'center',
          gap: '8px',
          padding: '10px 18px',
          background: 'var(--brand)',
          color: 'white',
          border: 'none',
          borderRadius: '10px',
          fontSize: '14px',
          fontWeight: '600',
          cursor: 'pointer',
          transition: 'all 0.2s',
          boxShadow: '0 2px 8px rgba(13, 96, 115, 0.35)'
        }}
      >
        <Plus size={18} />
        <span>{t('customItems.addNew')}</span>
      </button>

      <style>{`
        .ci-btn-create:hover {
          transform: translateY(-1px);
          box-shadow: 0 4px 12px rgba(13, 96, 115, 0.45) !important;
        }
      `}</style>
    </div>
  );
}
