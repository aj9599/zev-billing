import { Edit2, Trash2 } from 'lucide-react';
import CardMenu from '../../../ui/CardMenu';
import type { CustomLineItem } from '../../../../types';
import { useTranslation } from '../../../../i18n';
import { getCategoryColor } from '../../utils/billingUtils';

interface CustomItemCardProps {
  item: CustomLineItem;
  onEdit: (item: CustomLineItem) => void;
  onDelete: (id: number) => void;
}

export default function CustomItemCard({
  item,
  onEdit,
  onDelete
}: CustomItemCardProps) {
  const { t } = useTranslation();

  const getCategoryLabel = (category: string) => {
    const labels: Record<string, string> = {
      meter_rent: t('customItems.category.meterRent'),
      maintenance: t('customItems.category.maintenance'),
      service: t('customItems.category.service'),
      other: t('customItems.category.other')
    };
    return labels[category] || category;
  };

  const getFrequencyLabel = (frequency: string) => {
    const labels: Record<string, string> = {
      once: t('customItems.frequency.once'),
      monthly: t('customItems.frequency.monthly'),
      quarterly: t('customItems.frequency.quarterly'),
      yearly: t('customItems.frequency.yearly')
    };
    return labels[frequency] || frequency;
  };

  const catColor = getCategoryColor(item.category);

  return (
    <div
      className="ci-card"
      style={{
        padding: '14px 16px',
        border: '1px solid var(--gray-200)',
        borderRadius: '10px',
        backgroundColor: item.is_active ? 'var(--surface)' : 'var(--neutral-50)',
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'center',
        borderLeft: `3px solid ${catColor}`,
        transition: 'all 0.2s',
        cursor: 'default',
        gap: '12px'
      }}
    >
      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{
          display: 'flex',
          alignItems: 'center',
          gap: '8px',
          marginBottom: '6px',
          flexWrap: 'wrap'
        }}>
          <h5 style={{
            fontSize: '14px',
            fontWeight: '700',
            margin: 0,
            color: 'var(--gray-800)'
          }}>
            {item.description}
          </h5>
          {!item.is_active && (
            <span style={{
              fontSize: '10px',
              padding: '2px 8px',
              backgroundColor: 'var(--amber-100)',
              color: 'var(--amber-800)',
              borderRadius: '10px',
              fontWeight: '600'
            }}>
              {t('customItems.inactiveLabel')}
            </span>
          )}
        </div>
        <div style={{
          display: 'flex',
          gap: '12px',
          fontSize: '12px',
          color: 'var(--gray-500)',
          flexWrap: 'wrap',
          alignItems: 'center'
        }}>
          <span style={{
            display: 'flex',
            alignItems: 'center',
            gap: '5px',
            fontWeight: '600'
          }}>
            <span style={{
              width: '7px',
              height: '7px',
              borderRadius: '50%',
              backgroundColor: catColor
            }} />
            {getCategoryLabel(item.category)}
          </span>
          <span style={{ color: 'var(--gray-300)' }}>|</span>
          {item.amount_type === 'percent' ? (
            <span style={{ fontWeight: '700', color: 'var(--gray-800)', fontSize: '13px' }}>
              {item.amount.toLocaleString('de-CH', { maximumFractionDigits: 2 })} % {t('customItems.ofEnergyCost')}
            </span>
          ) : (
            <>
              <span>{getFrequencyLabel(item.frequency)}</span>
              <span style={{ color: 'var(--gray-300)' }}>|</span>
              <span style={{ fontWeight: '700', color: 'var(--gray-800)', fontSize: '13px' }}>
                CHF {item.amount.toFixed(2)}
              </span>
            </>
          )}
        </div>
      </div>
      <CardMenu items={[
        { key: 'edit', label: t('common.edit'), icon: <Edit2 size={15} />, onClick: () => onEdit(item) },
        { key: 'delete', label: t('common.delete'), icon: <Trash2 size={15} />, onClick: () => onDelete(item.id), danger: true },
      ]} />

      <style>{`
        .ci-card:hover {
          box-shadow: 0 2px 8px rgba(0,0,0,0.06);
        }
        .ci-btn-edit:hover {
          background-color: rgba(13, 96, 115, 0.2) !important;
          transform: translateY(-1px);
        }
        .ci-btn-delete:hover {
          background-color: rgba(239, 68, 68, 0.2) !important;
          transform: translateY(-1px);
        }
      `}</style>
    </div>
  );
}
