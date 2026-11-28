import { Calendar, HelpCircle, Plus } from 'lucide-react';
import { useTranslation } from '../../../i18n';

interface AutoBillingHeaderProps {
  onShowInstructions: () => void;
  onAddConfig: () => void;
}

export default function AutoBillingHeader({
  onShowInstructions,
  onAddConfig
}: AutoBillingHeaderProps) {
  const { t } = useTranslation();

  return (
    <div
      className="ab-header"
      style={{
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'center',
        marginBottom: '30px',
        gap: '15px',
        flexWrap: 'wrap'
      }}
    >
      <div style={{ flex: 1 }}>
        <h1 className="page-title">
          <Calendar size={36} style={{ color: 'var(--brand)' }} />
          {t('autoBilling.title')}
        </h1>
        <p style={{ color: 'var(--gray-500)', fontSize: '16px', margin: 0 }}>
          {t('autoBilling.subtitle')}
        </p>
      </div>
      <div style={{ display: 'flex', gap: '10px', alignItems: 'center' }}>
        <button
          onClick={onShowInstructions}
          className="ab-btn-instructions"
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: '8px',
            padding: '10px 18px',
            backgroundColor: 'var(--surface)',
            color: 'var(--brand)',
            border: '1px solid var(--gray-200)',
            borderRadius: '10px',
            fontSize: '14px',
            fontWeight: '600',
            cursor: 'pointer',
            transition: 'all 0.2s'
          }}
        >
          <HelpCircle size={18} />
          {t('autoBilling.setupInstructions')}
        </button>
        <button
          onClick={onAddConfig}
          className="ab-btn-create"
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
          {t('autoBilling.addConfig')}
        </button>
      </div>

      <style>{`
        .ab-btn-instructions:hover {
          border-color: var(--brand);
          background-color: #0d607308 !important;
        }
        .ab-btn-create:hover {
          transform: translateY(-1px);
          box-shadow: 0 4px 12px rgba(13, 96, 115, 0.45) !important;
        }
      `}</style>
    </div>
  );
}
