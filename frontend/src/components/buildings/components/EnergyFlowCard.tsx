import { useEffect, useState } from 'react';
import { Edit2, Trash2, Sun, Zap, Building2, Car, Layers, Home, Battery, BarChart3, WifiOff } from 'lucide-react';
import { useNavigate } from 'react-router-dom';
import { useTranslation } from '../../../i18n';
import { api } from '../../../api/client';
import { useBuildingConsumption } from '../hooks/useBuildingConsumption';
import { getBuildingMeters, getBuildingChargers, hasSolarMeter, getTotalApartments } from '../utils/buildingUtils';
import EnergyFlowHub from '../../shared/EnergyFlowHub';
import CardMenu from '../../ui/CardMenu';
import { pollWhileVisible } from '../../../utils/polling';
import type { Building, Meter, Charger, BuildingConsumption, FloorConfig, EnergyFlowLiveData } from '../../../types';

interface EnergyFlowCardProps {
  building: Building;
  meters: Meter[];
  chargers: Charger[];
  consumptionData: BuildingConsumption[];
  onEdit: (building: Building) => void;
  onDelete: () => void;
  isMobile: boolean;
  /** Show the ⋯ menu inside the card (off when the list header shows it). */
  showActions?: boolean;
}

function formatPower(kw: number): string {
  if (Math.abs(kw) < 0.001) return '0 W';
  if (Math.abs(kw) < 1) return `${(kw * 1000).toFixed(0)} W`;
  return `${kw.toFixed(2)} kW`;
}

export default function EnergyFlowCard({
  building,
  meters,
  chargers,
  consumptionData,
  onEdit,
  onDelete,
  isMobile,
  showActions = true
}: EnergyFlowCardProps) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { getBuildingConsumption } = useBuildingConsumption(consumptionData);
  const stored = getBuildingConsumption(building.id);

  // Same live source as the dashboard energy flow, so both always show the
  // same values. Falls back to the last stored 15-minute interval.
  const [live, setLive] = useState<EnergyFlowLiveData | null>(null);
  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      try {
        const res = await api.getEnergyFlowLive(building.id);
        if (!cancelled) setLive(res);
      } catch { /* keep last values */ }
    };
    load();
    const stop = pollWhileVisible(load, 5000);
    return () => { cancelled = true; stop(); };
  }, [building.id]);

  const consumption = live ? {
    ...stored,
    solarProduction: live.solar_power_kw || 0,
    actualHouseConsumption: live.consumption_power_kw || 0,
    gridPower: live.grid_power_kw || 0,
    charging: live.ev_charging_power_kw || 0,
    hasBattery: !!live.has_battery,
    batteryCharge: live.battery_charge_power_kw || 0,
    batteryDischarge: live.battery_discharge_power_kw || 0,
    batteryNet: (live.battery_charge_power_kw || 0) - (live.battery_discharge_power_kw || 0),
  } : stored;
  const batterySoc = live?.battery_soc_pct;
  // Meters/chargers without a current value count as 0 on the server; say so
  // instead of showing an empty or misleading diagram.
  const offlineN = live?.offline_sources ?? 0;
  const allOffline = offlineN > 0 && (live?.live_sources ?? 0) + (live?.average_sources ?? 0) === 0;

  const buildingMeters = getBuildingMeters(building.id, meters);
  const buildingChargers = getBuildingChargers(building.id, chargers);
  const hasSolar = hasSolarMeter(building.id, meters);
  const hasCharging = consumption.charging > 0;
  const hasData = consumption.actualHouseConsumption > 0 || consumption.solarProduction > 0 || Math.abs(consumption.gridPower) > 0 || (consumption.hasBattery && Math.abs(consumption.batteryNet) > 0);

  // Calculate solar coverage
  const solarCoverage = consumption.actualHouseConsumption > 0 && consumption.solarProduction > 0
    ? Math.min((consumption.solarProduction / consumption.actualHouseConsumption) * 100, 100)
    : 0;

  const handleDelete = async () => {
    if (confirm(t('buildings.deleteConfirm'))) {
      try {
        await api.deleteBuilding(building.id);
        onDelete();
      } catch {
        alert(t('buildings.deleteFailed'));
      }
    }
  };

  return (
    <div style={{
      padding: isMobile ? '16px' : '20px 24px',
      position: 'relative'
    }}>
      {/* Actions: the shared "⋯" menu (in the list header when there is one) */}
      {showActions && (
        <div style={{ position: 'absolute', top: isMobile ? '12px' : '16px', right: isMobile ? '12px' : '16px', zIndex: 10 }}>
          <CardMenu items={[
            { key: 'annual', label: t('buildings.annualReport'), icon: <BarChart3 size={15} />, onClick: () => navigate(`/annual-report?building=${building.id}`) },
            { key: 'edit', label: t('common.edit'), icon: <Edit2 size={15} />, onClick: () => onEdit(building) },
            { key: 'delete', label: t('common.delete'), icon: <Trash2 size={15} />, onClick: handleDelete, danger: true },
          ]} />
        </div>
      )}

      {/* ─── Energy Flow - compact horizontal layout ─── */}
      {hasData ? (
        <div style={{ marginBottom: '16px' }}>
          {offlineN > 0 && (
            <div
              title={t('dashboard.energyFlowSomeOfflineHint').replace('{count}', String(offlineN))}
              style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 600, color: 'var(--red-700)', marginBottom: '8px' }}
            >
              <WifiOff size={14} />
              {t('dashboard.energyFlowSomeOffline').replace('{count}', String(offlineN))}
            </div>
          )}
          {/* Shared energy-flow hub — same diagram as the dashboard. */}
          <EnergyFlowHub
            isMobile={isMobile}
            formatValue={formatPower}
            solar={consumption.solarProduction}
            hasSolar={hasSolar}
            consumption={consumption.actualHouseConsumption}
            gridMain={Math.abs(consumption.gridPower)}
            isImporting={consumption.gridPower >= 0}
            hasGrid={buildingMeters.some(m => m.meter_type === 'total_meter')}
            ev={consumption.charging}
            hasEv={hasCharging}
            gridImport={consumption.gridPower > 0 ? consumption.gridPower : 0}
            gridExport={consumption.gridPower < 0 ? -consumption.gridPower : 0}
            hasBattery={consumption.hasBattery}
            batteryCharge={consumption.batteryCharge}
            batteryDischarge={consumption.batteryDischarge}
            batterySoc={batterySoc}
          />

          {/* Solar coverage bar */}
          {hasSolar && solarCoverage > 0 && (
            <div style={{
              marginTop: '12px',
              padding: '10px 14px',
              backgroundColor: 'var(--gray-50)',
              borderRadius: '10px'
            }}>
              <div style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                marginBottom: '6px'
              }}>
                <span style={{ fontSize: '12px', color: 'var(--gray-500)', fontWeight: '500' }}>
                  {t('buildings.energyFlow.solarCoverage')}
                </span>
                <span style={{
                  fontSize: '13px',
                  fontWeight: '700',
                  color: solarCoverage >= 50 ? 'var(--emerald-600)' : solarCoverage >= 25 ? 'var(--amber-600)' : 'var(--gray-500)'
                }}>
                  {solarCoverage.toFixed(0)}%
                </span>
              </div>
              <div style={{
                height: '6px',
                backgroundColor: 'var(--gray-200)',
                borderRadius: '3px',
                overflow: 'hidden'
              }}>
                <div style={{
                  height: '100%',
                  width: `${Math.min(solarCoverage, 100)}%`,
                  background: solarCoverage >= 50
                    ? 'linear-gradient(90deg, var(--emerald-500), var(--emerald-600))'
                    : solarCoverage >= 25
                    ? 'linear-gradient(90deg, var(--amber-500), var(--amber-600))'
                    : 'linear-gradient(90deg, var(--gray-400), var(--gray-500))',
                  borderRadius: '3px',
                  transition: 'width 0.6s ease'
                }} />
              </div>
            </div>
          )}
        </div>
      ) : (
        <div style={{
          textAlign: 'center',
          padding: '20px',
          color: 'var(--gray-400)',
          fontSize: '13px'
        }}>
          {allOffline ? (
            <>
              <WifiOff size={24} color="var(--red-500)" style={{ marginBottom: '8px' }} />
              <p style={{ margin: 0, fontWeight: 600, color: 'var(--red-700)' }}>{t('dashboard.energyFlowOffline')}</p>
              <p style={{ margin: '4px auto 0', maxWidth: '420px' }}>{t('dashboard.energyFlowOfflineHint')}</p>
            </>
          ) : (
            <>
              <Zap size={24} color="#d1d5db" style={{ marginBottom: '8px' }} />
              <p style={{ margin: 0 }}>{t('buildings.noConsumptionData')}</p>
            </>
          )}
        </div>
      )}

      {/* ─── Compact stats bar ─── */}
      <div style={{
        display: 'flex',
        gap: '8px',
        flexWrap: 'wrap',
        paddingTop: '12px',
        borderTop: '1px solid var(--gray-100)'
      }}>
        <StatChip icon={Zap} label={t('buildings.metersCount')} value={buildingMeters.length} color="#f59e0b" />
        {buildingChargers.length > 0 && (
          <StatChip icon={Car} label={t('buildings.chargersCount')} value={buildingChargers.length} color="#8b5cf6" />
        )}
        {building.has_apartments && (
          <StatChip icon={Building2} label={t('buildings.apartmentsCount')} value={getTotalApartments(building)} color="#3b82f6" />
        )}
        {hasSolar && (
          <StatChip icon={Sun} label="Solar" value={buildingMeters.filter(m => m.meter_type === 'solar_meter').length} color="#f59e0b" />
        )}
        {buildingMeters.some(m => m.meter_type === 'battery_meter') && (
          <StatChip icon={Battery} label={t('buildings.energyFlow.battery')} value={buildingMeters.filter(m => m.meter_type === 'battery_meter').length} color="#14b8a6" />
        )}
      </div>

      {/* ─── Floor map (apartment buildings only) ─── */}
      {building.has_apartments && building.floors_config && building.floors_config.length > 0 && (
        <FloorMap floors={building.floors_config} isMobile={isMobile} />
      )}
    </div>
  );
}

// ─── Sub-components ────────────────────────────────────────────────

function StatChip({ icon: Icon, label, value, color }: {
  icon: any;
  label: string;
  value: number;
  color: string;
}) {
  return (
    <div style={{
      display: 'flex',
      alignItems: 'center',
      gap: '6px',
      padding: '6px 12px',
      backgroundColor: 'var(--gray-50)',
      borderRadius: '8px',
      fontSize: '12px'
    }}>
      <Icon size={13} color={color} />
      <span style={{ color: 'var(--gray-500)', fontWeight: '500' }}>{label}</span>
      <span style={{ fontWeight: '700', color: 'var(--gray-800)' }}>{value}</span>
    </div>
  );
}

// ─── Floor map ─────────────────────────────────────────────────────

function FloorMap({ floors, isMobile }: { floors: FloorConfig[]; isMobile: boolean }) {
  // Sort: attic first, then normal (high to low), then underground
  const sorted = [...floors].sort((a, b) => {
    const order = { attic: 0, normal: 1, underground: 2 };
    const aType = order[a.floor_type || 'normal'] ?? 1;
    const bType = order[b.floor_type || 'normal'] ?? 1;
    if (aType !== bType) return aType - bType;
    return b.floor_number - a.floor_number;
  });

  return (
    <div style={{
      marginTop: '12px',
      borderTop: '1px solid var(--gray-100)',
      paddingTop: '12px'
    }}>
      <div style={{
        display: 'flex',
        alignItems: 'center',
        gap: '6px',
        marginBottom: '8px'
      }}>
        <Layers size={13} color="#0d6073" />
        <span style={{ fontSize: '12px', fontWeight: '600', color: 'var(--gray-700)' }}>
          Apartments
        </span>
      </div>
      <div style={{ display: 'flex', flexDirection: 'column', gap: '2px' }}>
        {sorted.map((floor, idx) => {
          const isUnderground = floor.floor_type === 'underground';
          const isAttic = floor.floor_type === 'attic';

          return (
            <div key={idx} style={{
              display: 'flex',
              alignItems: 'center',
              gap: '8px',
              padding: isMobile ? '6px 8px' : '6px 10px',
              backgroundColor: isAttic ? 'var(--amber-50)' : isUnderground ? 'var(--gray-100)' : 'var(--slate-50)',
              borderRadius: '6px',
              borderLeft: `3px solid ${isAttic ? 'var(--amber-500)' : isUnderground ? 'var(--gray-400)' : 'var(--brand)'}`
            }}>
              {/* Floor label */}
              <span style={{
                fontSize: '11px',
                fontWeight: '600',
                color: isAttic ? 'var(--amber-800)' : isUnderground ? 'var(--gray-500)' : 'var(--gray-700)',
                minWidth: isMobile ? '50px' : '60px',
                flexShrink: 0,
                whiteSpace: 'nowrap',
                overflow: 'hidden',
                textOverflow: 'ellipsis'
              }}>
                {floor.floor_name}
              </span>

              {/* Apartment chips */}
              <div style={{
                display: 'flex',
                gap: '4px',
                flexWrap: 'wrap',
                flex: 1
              }}>
                {floor.apartments.length > 0 ? (
                  floor.apartments.map((apt, i) => (
                    <span key={i} style={{
                      fontSize: '10px',
                      fontWeight: '600',
                      padding: '2px 6px',
                      backgroundColor: 'var(--surface)',
                      borderRadius: '4px',
                      color: 'var(--gray-700)',
                      border: '1px solid var(--gray-200)',
                      display: 'flex',
                      alignItems: 'center',
                      gap: '3px'
                    }}>
                      <Home size={8} color="#9ca3af" />
                      {apt}
                    </span>
                  ))
                ) : (
                  <span style={{ fontSize: '10px', color: 'var(--gray-400)', fontStyle: 'italic' }}>—</span>
                )}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

// ─── Shared styles ─────────────────────────────────────────────────

