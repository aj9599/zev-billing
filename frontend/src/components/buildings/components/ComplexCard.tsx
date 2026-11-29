import { Edit2, Trash2, ChevronDown, ChevronRight, Folder } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import CardMenu from '../../ui/CardMenu';
import { api } from '../../../api/client';
import { getBuildingsInComplex } from '../utils/buildingUtils';
import EnergyFlowCard from './EnergyFlowCard';
import type { Building, Meter, Charger, BuildingConsumption } from '../../../types';

interface ComplexCardProps {
  complex: Building;
  buildings: Building[];
  meters: Meter[];
  chargers: Charger[];
  consumptionData: BuildingConsumption[];
  isExpanded: boolean;
  onToggleExpand: (complexId: number) => void;
  onEdit: (building: Building) => void;
  onDelete: () => void;
  isMobile: boolean;
}

export default function ComplexCard({
  complex,
  buildings,
  meters,
  chargers,
  consumptionData,
  isExpanded,
  onToggleExpand,
  onEdit,
  onDelete,
  isMobile
}: ComplexCardProps) {
  const { t } = useTranslation();
  const buildingsInComplex = getBuildingsInComplex(complex, buildings);

  const handleDelete = async () => {
    if (confirm(t('buildings.deleteConfirm'))) {
      try {
        await api.deleteBuilding(complex.id);
        onDelete();
      } catch (err) {
        alert(t('buildings.deleteFailed'));
      }
    }
  };

  return (
    <div style={{ marginBottom: '8px' }}>
      <div
        onClick={() => onToggleExpand(complex.id)}
        style={{
          backgroundColor: 'var(--surface)',
          borderRadius: '12px',
          padding: isMobile ? '14px 16px' : '16px 24px',
          boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
          borderLeft: '4px solid var(--brand)',
          position: 'relative',
          cursor: 'pointer',
          transition: 'all 0.2s ease',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between'
        }}
        onMouseEnter={(e) => {
          if (!isMobile) {
            e.currentTarget.style.boxShadow = '0 4px 12px rgba(0,0,0,0.1)';
          }
        }}
        onMouseLeave={(e) => {
          if (!isMobile) {
            e.currentTarget.style.boxShadow = '0 1px 3px rgba(0,0,0,0.08)';
          }
        }}
      >
        <div style={{
          display: 'flex',
          alignItems: 'center',
          gap: isMobile ? '8px' : '12px',
          flex: 1,
          minWidth: 0
        }}>
          {isExpanded ? (
            <ChevronDown size={18} color="#0d6073" />
          ) : (
            <ChevronRight size={18} color="#0d6073" />
          )}
          <Folder size={18} color="#0d6073" style={{ flexShrink: 0 }} />
          <div style={{ minWidth: 0, flex: 1 }}>
            <h3 style={{
              fontSize: isMobile ? '15px' : '16px',
              fontWeight: '600',
              margin: 0,
              color: 'var(--brand)',
              whiteSpace: 'nowrap',
              overflow: 'hidden',
              textOverflow: 'ellipsis'
            }}>
              {complex.name}
            </h3>
            <p style={{
              fontSize: '12px',
              color: 'var(--gray-400)',
              margin: '2px 0 0 0'
            }}>
              {buildingsInComplex.length} {t('buildings.buildingsInComplex')}
            </p>
          </div>
        </div>

        <CardMenu items={[
          { key: 'edit', label: t('common.edit'), icon: <Edit2 size={15} />, onClick: () => onEdit(complex) },
          { key: 'delete', label: t('common.delete'), icon: <Trash2 size={15} />, onClick: handleDelete, danger: true },
        ]} />
      </div>

      {isExpanded && (
        <div style={{ marginTop: '8px', marginLeft: isMobile ? '0' : '20px' }}>
          {buildingsInComplex.map(building => (
            <div
              key={building.id}
              style={{
                backgroundColor: 'var(--surface)',
                borderRadius: '12px',
                boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
                marginBottom: '8px',
                overflow: 'hidden'
              }}
            >
              <EnergyFlowCard
                building={building}
                meters={meters}
                chargers={chargers}
                consumptionData={consumptionData}
                onEdit={onEdit}
                onDelete={onDelete}
                isMobile={isMobile}
              />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
