import { Clock, Building, Users, Edit2, Trash2, Palette, FlaskConical, Loader2 } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import CardMenu from '../../ui/CardMenu';
import type { Building as BuildingType } from '../../../types';
import type { AutoBillingConfig, ApartmentSelection } from '../hooks/useAutoBillingConfig';

interface AutoBillingConfigCardProps {
  config: AutoBillingConfig;
  buildings: BuildingType[];
  onEdit: (config: AutoBillingConfig) => void;
  onEditLayout: (config: AutoBillingConfig) => void;
  onDelete: (id: number) => void;
  onToggleActive: (config: AutoBillingConfig) => void;
  onTestRun: (config: AutoBillingConfig) => void;
  testRunInProgress?: boolean;
  index?: number;
}

export default function AutoBillingConfigCard({
  config,
  buildings,
  onEdit,
  onEditLayout,
  onDelete,
  onToggleActive,
  onTestRun,
  testRunInProgress = false,
  index = 0
}: AutoBillingConfigCardProps) {
  const { t } = useTranslation();

  const getFrequencyLabel = (freq: string) => {
    return t(`autoBilling.frequency.${freq}`);
  };

  const formatDate = (dateStr?: string) => {
    if (!dateStr) return '-';
    return new Date(dateStr).toLocaleDateString('de-CH');
  };

  const getBuildingNames = (buildingIds: number[]) => {
    return buildingIds
      .map(id => buildings.find(b => b.id === id)?.name)
      .filter(Boolean)
      .join(', ');
  };

  const getApartmentCount = (apartments?: ApartmentSelection[]) => {
    if (!apartments || apartments.length === 0) return t('autoBilling.allUsers');
    return `${apartments.length} ${apartments.length === 1 ? t('billConfig.step1.apartment') : t('billConfig.step1.apartments')}`;
  };

  const handleDelete = () => {
    if (confirm(t('autoBilling.deleteConfirm'))) {
      onDelete(config.id);
    }
  };


  return (
    <div
      className="ab-config-card"
      style={{
        backgroundColor: 'var(--surface)',
        borderRadius: '14px',
        boxShadow: '0 1px 3px rgba(0,0,0,0.06)',
        padding: '0',
        border: '1px solid var(--gray-200)',
        transition: 'all 0.3s',
        overflow: 'hidden',
        animation: `ab-fadeSlideIn 0.4s ease-out ${index * 0.08}s both`
      }}
    >
      {/* Active indicator bar */}
      <div style={{
        height: '3px',
        background: config.is_active
          ? 'var(--brand)'
          : 'var(--gray-200)'
      }} />

      {/* Header */}
      <div style={{ padding: '20px 20px 0' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', marginBottom: '14px' }}>
          <div style={{ flex: 1 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '6px' }}>
              <h3 style={{ fontSize: '17px', fontWeight: '700', margin: 0, color: 'var(--gray-800)' }}>
                {config.name}
              </h3>
              {config.is_vzev && (
                <span style={{
                  display: 'inline-block',
                  padding: '2px 8px',
                  background: 'var(--brand)',
                  color: 'white',
                  borderRadius: '10px',
                  fontSize: '10px',
                  fontWeight: '600'
                }}>
                  vZEV
                </span>
              )}
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
              <Clock size={14} color="#9ca3af" />
              <span style={{ fontSize: '13px', color: 'var(--gray-500)' }}>
                {getFrequencyLabel(config.frequency)} · {t('autoBilling.day')} {config.generation_day}
              </span>
            </div>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexShrink: 0 }}>
          <button
            type="button"
            role="switch"
            aria-checked={config.is_active}
            onClick={() => onToggleActive(config)}
            className="ab-switch"
            title={config.is_active ? t('autoBilling.pause') : t('autoBilling.activate')}
            style={{
              display: 'flex', alignItems: 'center', gap: '8px', flexShrink: 0,
              padding: '4px 0 4px 8px', minHeight: 0, border: 'none', background: 'transparent', cursor: 'pointer',
              fontSize: '12px', fontWeight: 600, color: config.is_active ? 'var(--gray-600)' : 'var(--gray-400)'
            }}
          >
            {config.is_active ? t('autoBilling.switchActive') : t('autoBilling.switchPaused')}
            <span style={{
              position: 'relative', width: '36px', height: '20px', borderRadius: '10px', flexShrink: 0,
              backgroundColor: config.is_active ? 'var(--brand)' : 'var(--gray-300)', transition: 'background-color 0.2s'
            }}>
              <span style={{
                position: 'absolute', top: '2px', left: config.is_active ? '18px' : '2px',
                width: '16px', height: '16px', borderRadius: '50%', backgroundColor: '#fff',
                boxShadow: '0 1px 2px rgba(0,0,0,0.2)', transition: 'left 0.2s'
              }} />
            </span>
          </button>
          <CardMenu items={[
            { key: 'edit', label: t('common.edit'), icon: <Edit2 size={15} />, onClick: () => onEdit(config) },
            { key: 'layout', label: t('autoBilling.editLayout'), icon: <Palette size={15} />, onClick: () => onEditLayout(config) },
            { key: 'delete', label: t('common.delete'), icon: <Trash2 size={15} />, onClick: handleDelete, danger: true },
          ]} />
          </div>
        </div>
      </div>

      {/* Details */}
      <div style={{ padding: '0 20px 16px' }}>
        <div style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '6px',
          marginBottom: '12px'
        }}>
          <div style={{
            display: 'flex',
            alignItems: 'center',
            gap: '10px',
            padding: '10px 12px',
            backgroundColor: 'var(--gray-50)',
            borderRadius: '8px'
          }}>
            <Building size={15} color="#0d6073" style={{ flexShrink: 0 }} />
            <div style={{ flex: 1, minWidth: 0 }}>
              <div style={{ fontSize: '11px', fontWeight: '600', color: 'var(--gray-400)', textTransform: 'uppercase', letterSpacing: '0.3px' }}>
                {config.building_ids.length} {config.building_ids.length === 1 ? t('autoBilling.building') : t('autoBilling.buildings')}
              </div>
              <div style={{ fontSize: '13px', color: 'var(--gray-700)', fontWeight: '500', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                {getBuildingNames(config.building_ids) || t('autoBilling.noBuildings')}
              </div>
            </div>
          </div>
          <div style={{
            display: 'flex',
            alignItems: 'center',
            gap: '10px',
            padding: '10px 12px',
            backgroundColor: 'var(--gray-50)',
            borderRadius: '8px'
          }}>
            <Users size={15} color="#0d6073" style={{ flexShrink: 0 }} />
            <div style={{ flex: 1 }}>
              <div style={{ fontSize: '11px', fontWeight: '600', color: 'var(--gray-400)', textTransform: 'uppercase', letterSpacing: '0.3px' }}>
                {t('autoBilling.users')}
              </div>
              <div style={{ fontSize: '13px', color: 'var(--gray-700)', fontWeight: '500' }}>
                {getApartmentCount(config.apartments)}
              </div>
            </div>
          </div>
        </div>

        {/* Run Info */}
        <div style={{
          padding: '10px 12px',
          backgroundColor: '#0d607308',
          borderRadius: '8px',
          marginBottom: '14px',
          display: 'flex',
          justifyContent: 'space-between',
          gap: '12px'
        }}>
          <div>
            <div style={{ fontSize: '11px', color: 'var(--gray-400)', fontWeight: '600', textTransform: 'uppercase', letterSpacing: '0.3px', marginBottom: '2px' }}>
              {t('autoBilling.lastRun')}
            </div>
            <div style={{ fontSize: '13px', fontWeight: '600', color: 'var(--gray-700)' }}>
              {formatDate(config.last_run)}
            </div>
          </div>
          <div style={{ textAlign: 'right' }}>
            <div style={{ fontSize: '11px', color: 'var(--gray-400)', fontWeight: '600', textTransform: 'uppercase', letterSpacing: '0.3px', marginBottom: '2px' }}>
              {t('autoBilling.nextRun')}
            </div>
            <div style={{ fontSize: '13px', fontWeight: '700', color: 'var(--emerald-600)' }}>
              {formatDate(config.next_run)}
            </div>
          </div>
        </div>

        {/* Main action: test run (petrol, like every primary button in the
            app). Edit, layout and delete sit in the "⋯" menu at the top. */}
        <div style={{ display: 'flex' }}>
          <button
            onClick={() => onTestRun(config)}
            disabled={testRunInProgress}
            className="ab-btn-test"
            title={t('autoBilling.testRunHelp')}
            style={{
              flex: 1,
              height: '40px',
              padding: '0 14px',
              backgroundColor: 'var(--brand)',
              color: 'white',
              border: 'none',
              borderRadius: '9px',
              fontSize: '14px',
              fontWeight: 600,
              cursor: testRunInProgress ? 'wait' : 'pointer',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: '7px',
              opacity: testRunInProgress ? 0.75 : 1,
              transition: 'all 0.2s'
            }}
          >
            {testRunInProgress ? (
              <Loader2 size={16} style={{ animation: 'ab-spin 1s linear infinite' }} />
            ) : (
              <FlaskConical size={16} />
            )}
            {testRunInProgress ? t('autoBilling.testRunRunning') : t('autoBilling.testRun')}
          </button>
        </div>
      </div>

      <style>{`
        @keyframes ab-fadeSlideIn {
          from { opacity: 0; transform: translateY(12px); }
          to { opacity: 1; transform: translateY(0); }
        }
        @keyframes ab-spin {
          from { transform: rotate(0deg); }
          to { transform: rotate(360deg); }
        }
        .ab-config-card:hover {
          box-shadow: 0 4px 12px rgba(0,0,0,0.08);
          transform: translateY(-1px);
        }
        .ab-switch:hover { opacity: 0.85; }
        .ab-btn-test:not(:disabled):hover { background-color: var(--brand-strong) !important; }
      `}</style>
    </div>
  );
}
