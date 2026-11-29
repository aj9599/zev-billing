import { DollarSign } from 'lucide-react';
import type { Building, CustomLineItem } from '../../../../types';
import { useTranslation } from '../../../../i18n';

interface ConfigStep4CustomItemsProps {
  buildings: Building[];
  customItems: CustomLineItem[];
  selectedCustomItems: number[];
  onToggle: (itemId: number) => void;
}

export default function ConfigStep4CustomItems({
  buildings,
  customItems,
  selectedCustomItems,
  onToggle
}: ConfigStep4CustomItemsProps) {
  const { t } = useTranslation();

  return (
    <div>
      <h3 style={{ fontSize: '20px', fontWeight: '600', marginBottom: '16px' }}>
        {t('billConfig.step4.title')}
      </h3>
      <p style={{ color: 'var(--bs-gray-600)', marginBottom: '24px', fontSize: '14px' }}>
        {t('billConfig.step4.description')}
      </p>

      {customItems.length === 0 ? (
        <div style={{
          padding: '40px',
          textAlign: 'center',
          backgroundColor: 'var(--bs-gray-100)',
          borderRadius: '8px',
          color: 'var(--bs-gray-600)'
        }}>
          <DollarSign size={48} style={{ margin: '0 auto 16px', opacity: 0.3 }} />
          <p>{t('billConfig.step4.noItems')}</p>
        </div>
      ) : (
        <div style={{
          border: '1px solid var(--bs-gray-300)',
          borderRadius: '6px',
          backgroundColor: 'var(--surface)'
        }}>
          {customItems.map(item => {
            const building = buildings.find(b => b.id === item.building_id);
            return (
              <label
                key={item.id}
                style={{
                  display: 'flex',
                  alignItems: 'start',
                  padding: '16px',
                  cursor: 'pointer',
                  borderBottom: '1px solid var(--neutral-150)',
                  transition: 'background-color 0.2s',
                  backgroundColor: selectedCustomItems.includes(item.id) ? 'var(--info-bg)' : 'var(--surface)'
                }}
                onMouseOver={(e) => {
                  if (!selectedCustomItems.includes(item.id)) {
                    e.currentTarget.style.backgroundColor = 'var(--bs-gray-100)';
                  }
                }}
                onMouseOut={(e) => {
                  if (!selectedCustomItems.includes(item.id)) {
                    e.currentTarget.style.backgroundColor = 'var(--surface)';
                  }
                }}
              >
                <input
                  type="checkbox"
                  checked={selectedCustomItems.includes(item.id)}
                  onChange={() => onToggle(item.id)}
                  style={{
                    marginRight: '12px',
                    marginTop: '2px',
                    cursor: 'pointer',
                    width: '18px',
                    height: '18px'
                  }}
                />
                <div style={{ flex: 1 }}>
                  <div style={{ fontSize: '15px', fontWeight: '600', marginBottom: '4px' }}>
                    {item.description}
                  </div>
                  <div style={{ fontSize: '13px', color: 'var(--bs-gray-600)' }}>
                    {building?.name} • {item.amount_type === 'percent'
                      ? `${item.amount} % ${t('customItems.ofEnergyCost')}`
                      : `CHF ${item.amount.toFixed(2)} • ${item.frequency}`} • {item.category}
                  </div>
                </div>
              </label>
            );
          })}
        </div>
      )}

      <div style={{
        marginTop: '20px',
        padding: '16px',
        backgroundColor: 'var(--info-bg)',
        borderRadius: '6px',
        fontSize: '14px',
        color: 'var(--info-text)'
      }}>
        <strong>{t('billConfig.step4.selected')}:</strong> {selectedCustomItems.length} {t('billConfig.step4.items')}
      </div>
    </div>
  );
}