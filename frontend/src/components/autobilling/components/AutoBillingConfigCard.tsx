import { Clock, Building, Users, Edit2, Trash2, PlayCircle, PauseCircle, Palette, FlaskConical, Loader2 } from 'lucide-react';
import { useTranslation } from '../../../i18n';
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
          <button
            onClick={() => onToggleActive(config)}
            className="ab-btn-toggle"
            style={{
              padding: '6px 10px',
              backgroundColor: config.is_active ? 'rgba(16, 185, 129, 0.1)' : 'rgba(156, 163, 175, 0.1)',
              color: config.is_active ? 'var(--emerald-600)' : 'var(--gray-400)',
              border: 'none',
              borderRadius: '8px',
              cursor: 'pointer',
              display: 'flex',
              alignItems: 'center',
              gap: '5px',
              transition: 'all 0.2s',
              fontSize: '12px',
              fontWeight: '600'
            }}
            title={config.is_active ? t('autoBilling.pause') : t('autoBilling.activate')}
          >
            {config.is_active ? <PauseCircle size={14} /> : <PlayCircle size={14} />}
            {config.is_active ? t('autoBilling.pause') : t('autoBilling.activate')}
          </button>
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

        {/* Test run button — runs the auto-billing config now so the
            user can verify the bill (and e-mail delivery) before the
            scheduled run fires. Spans the full row so it stands out. */}
        <button
          onClick={() => onTestRun(config)}
          disabled={testRunInProgress}
          className="ab-btn-test"
          style={{
            width: '100%',
            padding: '10px',
            marginBottom: '8px',
            background: testRunInProgress
              ? 'rgba(245, 158, 11, 0.6)'
              : 'linear-gradient(135deg, var(--amber-500) 0%, #ea580c 100%)',
            color: 'white',
            border: 'none',
            borderRadius: '8px',
            fontSize: '13px',
            fontWeight: '700',
            cursor: testRunInProgress ? 'wait' : 'pointer',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            gap: '6px',
            transition: 'all 0.2s',
            boxShadow: '0 2px 6px rgba(245, 158, 11, 0.25)',
            opacity: testRunInProgress ? 0.85 : 1
          }}
          title={t('autoBilling.testRunHelp')}
        >
          {testRunInProgress ? (
            <Loader2 size={14} style={{ animation: 'ab-spin 1s linear infinite' }} />
          ) : (
            <FlaskConical size={14} />
          )}
          {testRunInProgress ? t('autoBilling.testRunRunning') : t('autoBilling.testRun')}
        </button>

        {/* Actions */}
        <div style={{ display: 'flex', gap: '8px' }}>
          <button
            onClick={() => onEdit(config)}
            className="ab-btn-edit"
            style={{
              flex: 1,
              padding: '8px',
              backgroundColor: 'rgba(13, 96, 115, 0.1)',
              color: 'var(--brand)',
              border: 'none',
              borderRadius: '8px',
              fontSize: '13px',
              fontWeight: '600',
              cursor: 'pointer',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: '6px',
              transition: 'all 0.2s'
            }}
          >
            <Edit2 size={14} />
            {t('common.edit')}
          </button>
          <button
            onClick={() => onEditLayout(config)}
            className="ab-btn-layout"
            style={{
              flex: 1,
              padding: '8px',
              backgroundColor: 'rgba(168, 85, 247, 0.1)',
              color: 'var(--purple-500)',
              border: 'none',
              borderRadius: '8px',
              fontSize: '13px',
              fontWeight: '600',
              cursor: 'pointer',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: '6px',
              transition: 'all 0.2s'
            }}
          >
            <Palette size={14} />
            {t('autoBilling.editLayout')}
          </button>
          <button
            onClick={handleDelete}
            className="ab-btn-delete"
            style={{
              flex: 1,
              padding: '8px',
              backgroundColor: 'rgba(239, 68, 68, 0.1)',
              color: 'var(--red-500)',
              border: 'none',
              borderRadius: '8px',
              fontSize: '13px',
              fontWeight: '600',
              cursor: 'pointer',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: '6px',
              transition: 'all 0.2s'
            }}
          >
            <Trash2 size={14} />
            {t('common.delete')}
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
        .ab-btn-toggle:hover {
          opacity: 0.85;
        }
        .ab-btn-edit:hover {
          background-color: rgba(13, 96, 115, 0.18) !important;
        }
        .ab-btn-delete:hover {
          background-color: rgba(239, 68, 68, 0.18) !important;
        }
        .ab-btn-test:not(:disabled):hover {
          filter: brightness(1.05);
          transform: translateY(-1px);
          box-shadow: 0 4px 10px rgba(245, 158, 11, 0.35) !important;
        }
      `}</style>
    </div>
  );
}
