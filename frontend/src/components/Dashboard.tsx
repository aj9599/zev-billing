import { useState, useEffect, lazy, Suspense } from 'react';
import * as React from 'react';
import { Building, Zap, Car, Sun, Battery, BatteryCharging, LayoutDashboard, ChevronDown, ChevronRight, Activity, DollarSign, Wifi, WifiOff, AlertTriangle, CheckCircle2, Clock, Gauge } from 'lucide-react';
import { api } from '../api/client';
import type { DashboardStats, SelfConsumptionData, SystemHealth, CostOverview, EnergyFlowData, EnergyFlowLiveData } from '../types';
import { useTranslation } from '../i18n';
import { pollWhileVisible } from '../utils/polling';
import DataHealthCard from './DataHealthCard';
// The chart pulls in recharts (the largest library); load it after the
// rest of the dashboard so the key figures show up first.
const BuildingEnergyChart = lazy(() => import('./dashboard/BuildingEnergyChart'));
import StatCard from './ui/StatCard';
import InfoTip from './ui/InfoTip';
import SetupChecklist from './dashboard/SetupChecklist';
import CostPreviewCard from './dashboard/CostPreviewCard';

// ─── Local interfaces ────────────────────────────────────────────────

interface MeterData {
  meter_id: number;
  meter_name: string;
  meter_type: string;
  user_name?: string;
  data: Array<{
    timestamp: string;
    power: number;
    source: string;
  }>;
}

interface BuildingConsumption {
  building_id: number;
  building_name: string;
  meters: MeterData[];
}

// ─── Utility functions ───────────────────────────────────────────────

function formatKwh(value: number): string {
  if (value >= 1000) return `${(value / 1000).toFixed(1)} MWh`;
  return `${value.toFixed(1)} kWh`;
}

function formatKw(value: number): string {
  if (Math.abs(value) >= 1000) return `${(value / 1000).toFixed(1)} MW`;
  if (Math.abs(value) < 1) return `${(value * 1000).toFixed(0)} W`;
  return `${value.toFixed(2)} kW`;
}

function timeAgo(dateStr: string | null): string {
  if (!dateStr) return '-';
  const diff = Date.now() - new Date(dateStr).getTime();
  const mins = Math.floor(diff / 60000);
  if (mins < 1) return '<1 min';
  if (mins < 60) return `${mins} min`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}

// ─── Main component ──────────────────────────────────────────────────

export default function Dashboard() {
  const { t } = useTranslation();
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [selfConsumption, setSelfConsumption] = useState<SelfConsumptionData | null>(null);
  const [systemHealth, setSystemHealth] = useState<SystemHealth | null>(null);
  const [costOverview, setCostOverview] = useState<CostOverview | null>(null);
  const [buildingData, setBuildingData] = useState<BuildingConsumption[]>([]);
  const [period, setPeriod] = useState('24h');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [expandedBuildings, setExpandedBuildings] = useState<Set<number>>(new Set());
  const [healthExpanded, setHealthExpanded] = useState(false);

  // Energy flow interactive state
  const [energyFlowPeriod, setEnergyFlowPeriod] = useState<'live' | 'today' | 'week' | 'month'>('live');
  const [energyFlowBuildingId, setEnergyFlowBuildingId] = useState<number>(0);
  const [energyFlowData, setEnergyFlowData] = useState<EnergyFlowData | null>(null);
  const [energyFlowLiveData, setEnergyFlowLiveData] = useState<EnergyFlowLiveData | null>(null);
  const [energyFlowLoading, setEnergyFlowLoading] = useState(false);

  const buildingsInitialized = React.useRef(false);

  const loadData = React.useCallback(async () => {
    try {
      setError(null);
      const [statsData, buildingConsumption, selfConsData, healthData, costData] = await Promise.all([
        api.getDashboardStats(),
        api.getConsumptionByBuilding(period),
        api.getSelfConsumption().catch(() => null),
        api.getSystemHealth().catch(() => null),
        api.getCostOverview().catch(() => null),
      ]);
      setStats(statsData);
      setSelfConsumption(selfConsData);
      setSystemHealth(healthData);
      setCostOverview(costData);

      const buildings = Array.isArray(buildingConsumption) ? buildingConsumption : [];
      setBuildingData(buildings);

      // Auto-expand first building on initial load
      if (!buildingsInitialized.current && buildings.length > 0) {
        setExpandedBuildings(new Set([buildings[0].building_id]));
        buildingsInitialized.current = true;
      }


    } catch (err) {
      console.error('Failed to load dashboard data:', err);
      setError(err instanceof Error ? err.message : 'Failed to load dashboard data');
      setBuildingData([]);
    } finally {
      setLoading(false);
    }
  }, [period]);

  useEffect(() => {
    loadData();
    const stop = pollWhileVisible(loadData, 60000);
    return () => stop();
  }, [loadData]);

  // Load energy flow data independently
  useEffect(() => {
    let cancelled = false;
    // Only the first load after switching period/building shows the loading
    // overlay; the background refreshes (every 5 s in live mode) swap the
    // numbers in place, otherwise the diagram would blink on every update.
    let firstLoad = true;
    const loadEnergyFlow = async () => {
      const showLoading = firstLoad;
      firstLoad = false;
      if (showLoading) setEnergyFlowLoading(true);
      try {
        if (energyFlowPeriod === 'live') {
          // Use live endpoint for real-time power data
          const data = await api.getEnergyFlowLive(energyFlowBuildingId);
          if (!cancelled) {
            setEnergyFlowLiveData(data);
            setEnergyFlowData(null); // Clear non-live data
          }
        } else {
          // Use regular endpoint for historical energy data
          const data = await api.getEnergyFlow(energyFlowPeriod, energyFlowBuildingId);
          if (!cancelled) {
            setEnergyFlowData(data);
            setEnergyFlowLiveData(null); // Clear live data
          }
        }
      } catch (err) {
        console.error('Failed to load energy flow:', err);
        // A single failed background refresh keeps the last values on screen.
        if (!cancelled && showLoading) {
          setEnergyFlowData(null);
          setEnergyFlowLiveData(null);
        }
      } finally {
        if (!cancelled && showLoading) setEnergyFlowLoading(false);
      }
    };
    loadEnergyFlow();
    // Live mode refreshes every 5s (the backend reads the collectors' in-memory
    // live power, so this is cheap), otherwise every 60s.
    const refreshInterval = energyFlowPeriod === 'live' ? 5000 : 60000;
    const stop = pollWhileVisible(loadEnergyFlow, refreshInterval);
    return () => { cancelled = true; stop(); };
  }, [energyFlowPeriod, energyFlowBuildingId]);

  const toggleBuildingExpanded = (buildingId: number) => {
    setExpandedBuildings(prev => {
      const next = new Set(prev);
      if (next.has(buildingId)) {
        next.delete(buildingId);
      } else {
        next.add(buildingId);
      }
      return next;
    });
  };

  // ─── Loading state ───────────────────────────────────────────────
  if (loading) {
    return (
      <div className="dashboard-container">
        <div style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
          {/* Shimmer loading skeleton */}
          <div className="shimmer" style={{ height: '60px', borderRadius: '12px', background: 'var(--neutral-150)' }} />
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: '16px' }}>
            {[1,2,3,4].map(i => (
              <div key={i} className="shimmer" style={{ height: '120px', borderRadius: '12px', background: 'var(--neutral-150)' }} />
            ))}
          </div>
          <div className="shimmer" style={{ height: '200px', borderRadius: '12px', background: 'var(--neutral-150)' }} />
        </div>
      </div>
    );
  }

  // ─── Error state ─────────────────────────────────────────────────
  if (error) {
    return (
      <div className="dashboard-container">
        <div style={{
          padding: '30px',
          backgroundColor: 'var(--red-50)',
          borderRadius: '12px',
          border: '1px solid var(--red-200)',
          color: 'var(--red-800)',
          marginBottom: '20px'
        }}>
          <h3 style={{ marginTop: 0, display: 'flex', alignItems: 'center', gap: '8px' }}>
            <AlertTriangle size={20} />
            {t('dashboard.errorLoading')}
          </h3>
          <p style={{ color: 'var(--red-700)' }}>{error}</p>
          <button
            onClick={() => { setLoading(true); loadData(); }}
            style={{
              padding: '10px 20px',
              backgroundColor: 'var(--brand)',
              color: 'white',
              border: 'none',
              borderRadius: '8px',
              cursor: 'pointer',
              fontWeight: '600',
              fontSize: '14px'
            }}
          >
            {t('logs.refresh')}
          </button>
        </div>
      </div>
    );
  }

  // Self-consumption quality label
  const selfConsPct = selfConsumption?.today_self_consumption_pct ?? 0;
  const selfConsLabel = selfConsPct >= 60 ? t('dashboard.selfConsumptionGood') : selfConsPct >= 30 ? t('dashboard.selfConsumptionAverage') : t('dashboard.selfConsumptionLow');
  const selfConsColor = selfConsPct >= 60 ? '#16a34a' : selfConsPct >= 30 ? '#d97706' : '#dc2626';
  // Without solar production today a rate of 0 % means "no data", not "bad".
  const hasSolarToday = (stats?.today_solar ?? 0) > 0.01;

  // Health issue count
  const healthIssues = (systemHealth?.stale_count ?? 0) + (systemHealth?.offline_count ?? 0);

  return (
    <div className="dashboard-container">

      {/* ─── Header ───────────────────────────────────────────────── */}
      <div className="dashboard-header app-fade-in" style={{ marginBottom: '28px' }}>
        <h1 className="page-title dashboard-title">
          <LayoutDashboard className="dashboard-icon" size={32} style={{ color: 'var(--brand)' }} />
          {t('dashboard.title')}
        </h1>
        <p className="dashboard-subtitle" style={{ color: 'var(--gray-500)', fontSize: '15px', margin: 0 }}>
          {t('dashboard.subtitle')}
        </p>
      </div>

      {/* ─── First steps (hidden once the setup is complete) ────────── */}
      <SetupChecklist />

      {/* ─── Key figures (today, with month below) ─────────────────── */}
      <div className="hero-stats" style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
        gap: '16px',
        marginBottom: '24px'
      }}>
        <StatCard className="fade-in"
          label={t('dashboard.gridConsumption')}
          value={formatKwh(stats?.today_consumption ?? 0)}
          note={`${t('dashboard.consumptionMonth')}: ${formatKwh(stats?.month_consumption ?? 0)}`}
          icon={<Zap size={20} />} color="#257de0" />
        <StatCard className="fade-in" style={{ animationDelay: '0.05s' }}
          label={t('dashboard.solarToday')}
          value={formatKwh(stats?.today_solar ?? 0)}
          note={`${t('dashboard.solarMonth')}: ${formatKwh(stats?.month_solar ?? 0)}`}
          icon={<Sun size={20} />} color="#d48f00" />
        <StatCard className="fade-in" style={{ animationDelay: '0.1s' }}
          label={<>{t('dashboard.selfConsumptionRate')} <InfoTip term="selfConsumption" size={13} /></>}
          value={hasSolarToday ? `${selfConsPct.toFixed(0)} %` : '–'}
          note={hasSolarToday ? (
            <>
              <span style={{ color: selfConsColor, fontWeight: 600 }}>{selfConsLabel}</span>
              {selfConsumption && (
                <span style={{ marginLeft: 6 }}>
                  ({t('dashboard.selfConsumptionMonth')}: {(selfConsumption.month_self_consumption_pct ?? 0).toFixed(0)} %)
                </span>
              )}
            </>
          ) : t('dashboard.noSolarToday')}
          icon={<Activity size={20} />} color={hasSolarToday ? selfConsColor : '#6b7280'} />
        <StatCard className="fade-in" style={{ animationDelay: '0.15s' }}
          label={t('dashboard.chargingToday')}
          value={formatKwh(stats?.today_charging ?? 0)}
          note={`${t('dashboard.chargingMonth')}: ${formatKwh(stats?.month_charging ?? 0)}`}
          icon={<Car size={20} />} color="#6a4ce2" />
      </div>

      {/* ─── Energy Flow Diagram (Interactive) ─────────────────────── */}
      <div className="fade-in" style={{
        backgroundColor: 'var(--surface)',
        borderRadius: '12px',
        boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
        padding: '24px',
        marginBottom: '24px',
        animationDelay: '0.2s'
      }}>
        {/* Header with controls */}
        <div className="energy-flow-header" style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginBottom: '20px',
          flexWrap: 'wrap',
          gap: '12px'
        }}>
          <h2 style={{ fontSize: '16px', fontWeight: '700', margin: 0, color: 'var(--gray-700)' }}>
            {t('dashboard.energyFlow')}
          </h2>
          <div className="energy-flow-controls" style={{ display: 'flex', gap: '10px', alignItems: 'center', flexWrap: 'wrap' }}>
            {/* Period pills */}
            <div style={{
              display: 'flex',
              backgroundColor: 'var(--gray-100)',
              borderRadius: '8px',
              padding: '3px',
              gap: '2px'
            }}>
              {(['live', 'today', 'week', 'month'] as const).map(p => (
                <button
                  key={p}
                  onClick={() => setEnergyFlowPeriod(p)}
                  className={`ef-pill ${p === 'live' && energyFlowPeriod === 'live' ? 'ef-pill-live' : ''}`}
                  style={{
                    padding: '5px 14px',
                    border: 'none',
                    borderRadius: '6px',
                    fontSize: '12px',
                    fontWeight: energyFlowPeriod === p ? '700' : '500',
                    backgroundColor: energyFlowPeriod === p ? (p === 'live' ? 'var(--green-100)' : 'var(--surface)') : 'transparent',
                    color: energyFlowPeriod === p ? (p === 'live' ? 'var(--green-700)' : 'var(--brand)') : 'var(--gray-500)',
                    cursor: 'pointer',
                    transition: 'all 0.2s ease',
                    boxShadow: energyFlowPeriod === p ? '0 1px 3px rgba(0,0,0,0.1)' : 'none',
                    position: 'relative'
                  }}
                >
                  {p === 'live' && energyFlowPeriod === 'live' && (
                    <span style={{
                      position: 'absolute', top: '5px', right: '5px',
                      width: '6px', height: '6px', borderRadius: '50%',
                      backgroundColor: 'var(--green-500)',
                      animation: 'pulse-dot 1.5s infinite'
                    }} />
                  )}
                  {t(`dashboard.energyFlowPeriod${p.charAt(0).toUpperCase() + p.slice(1)}` as any)}
                </button>
              ))}
            </div>
            {/* Building selector */}
            <select
              value={energyFlowBuildingId}
              onChange={(e) => setEnergyFlowBuildingId(Number(e.target.value))}
              style={{
                padding: '5px 10px',
                border: '1px solid var(--gray-200)',
                borderRadius: '8px',
                fontSize: '12px',
                outline: 'none',
                backgroundColor: 'var(--surface)',
                cursor: 'pointer',
                color: 'var(--gray-700)',
                fontWeight: '500'
              }}
            >
              <option value={0}>{t('dashboard.energyFlowAllBuildings')}</option>
              {buildingData.map(b => (
                <option key={b.building_id} value={b.building_id}>{b.building_name}</option>
              ))}
            </select>
          </div>
        </div>

        {/* Energy flow diagram */}
        {energyFlowLoading && !energyFlowData && !energyFlowLiveData ? (
          <div style={{ display: 'flex', justifyContent: 'center', padding: '40px 0' }}>
            <div className="shimmer" style={{ width: '100%', height: '160px', borderRadius: '12px', background: 'var(--neutral-150)' }} />
          </div>
        ) : (energyFlowData || energyFlowLiveData) ? (() => {
          // Unified values - live mode uses kW (power), historical uses kWh (energy)
          const isLiveMode = energyFlowPeriod === 'live' && energyFlowLiveData;
          const formatValue = isLiveMode ? formatKw : formatKwh;

          let solarVal: number, consumptionVal: number, gridImportVal: number, gridExportVal: number, evVal: number, selfConsPctVal: number;
          let isImporting: boolean;

          if (isLiveMode && energyFlowLiveData) {
            const ef = energyFlowLiveData;
            solarVal = ef.solar_power_kw;
            consumptionVal = ef.consumption_power_kw;
            evVal = ef.ev_charging_power_kw;
            selfConsPctVal = ef.self_consumption_pct;
            isImporting = ef.grid_power_kw > 0;
            gridImportVal = ef.grid_power_kw > 0 ? ef.grid_power_kw : 0;
            gridExportVal = ef.grid_power_kw < 0 ? Math.abs(ef.grid_power_kw) : 0;
          } else if (energyFlowData) {
            const ef = energyFlowData;
            solarVal = ef.solar_produced_kwh;
            consumptionVal = ef.total_consumption_kwh;
            gridImportVal = ef.grid_import_kwh;
            gridExportVal = ef.solar_exported_kwh;
            evVal = ef.ev_charging_kwh;
            selfConsPctVal = ef.self_consumption_pct;
            isImporting = gridImportVal > gridExportVal;
          } else {
            return null;
          }

          const gridMainVal = isImporting ? gridImportVal : gridExportVal;
          const gridLabel = isImporting ? t('dashboard.energyFlowGridImport') : t('dashboard.energyFlowGridExport');
          const hasSolar = solarVal > 0.001;
          const hasEv = evVal > 0.001;
          const hasGrid = gridMainVal > 0.001;

          // Battery: charge = into battery, discharge = out to house. Live mode
          // reports power (kW) + SoC; historical reports energy (kWh), no SoC.
          let batteryChargeVal = 0, batteryDischargeVal = 0;
          let hasBattery = false;
          let batterySocPct: number | undefined;
          if (isLiveMode && energyFlowLiveData) {
            hasBattery = !!energyFlowLiveData.has_battery;
            batteryChargeVal = energyFlowLiveData.battery_charge_power_kw || 0;
            batteryDischargeVal = energyFlowLiveData.battery_discharge_power_kw || 0;
            batterySocPct = energyFlowLiveData.battery_soc_pct;
          } else if (energyFlowData) {
            hasBattery = !!energyFlowData.has_battery;
            batteryChargeVal = energyFlowData.battery_charged_kwh || 0;
            batteryDischargeVal = energyFlowData.battery_discharged_kwh || 0;
          }
          const batteryMainVal = Math.max(batteryChargeVal, batteryDischargeVal);
          const batteryCharging = batteryChargeVal > batteryDischargeVal + 0.001;
          const batteryDischarging = batteryDischargeVal > batteryChargeVal + 0.001;
          // Signed value for display: charging positive, discharging negative
          // (mirrors the solar/grid convention so the direction reads at a glance).
          const batterySignedVal = batteryChargeVal - batteryDischargeVal;
          const hasBatteryFlow = batteryMainVal > 0.001;
          const batteryColor = batteryCharging ? '#10b981' : '#14b8a6';
          const batteryLabel = batteryCharging
            ? t('dashboard.energyFlowBatteryCharging')
            : batteryDischarging
              ? t('dashboard.energyFlowBatteryDischarging')
              : t('dashboard.energyFlowBatteryIdle');

          return (
            <div style={{ position: 'relative' }}>
              {/* Live mode indicator */}
              {isLiveMode && energyFlowLiveData && (() => {
                // Say honestly whether these are true live values or the
                // average of the last stored 15-minute interval.
                const liveN = energyFlowLiveData.live_sources ?? 0;
                const avgN = energyFlowLiveData.average_sources ?? 0;
                const offN = energyFlowLiveData.offline_sources ?? 0;
                // Offline meters count as 0 (not their last old value); say so.
                const kind = liveN + avgN === 0 && offN > 0 ? 'offline'
                  : avgN === 0 ? 'live' : liveN === 0 ? 'average' : 'mixed';
                let label = kind === 'offline' ? t('dashboard.energyFlowOffline')
                  : kind === 'live' ? t('dashboard.energyFlowLiveTrue')
                  : kind === 'mixed' ? t('dashboard.energyFlowLiveMixed')
                  : t('dashboard.energyFlowLiveAverage');
                let hint = kind === 'offline' ? t('dashboard.energyFlowOfflineHint')
                  : kind === 'live' ? t('dashboard.energyFlowLiveTrueHint')
                  : kind === 'mixed' ? t('dashboard.energyFlowLiveMixedHint')
                  : t('dashboard.energyFlowLiveAverageHint');
                if (kind !== 'offline' && offN > 0) {
                  label += ' · ' + t('dashboard.energyFlowSomeOffline').replace('{count}', String(offN));
                  hint += ' ' + t('dashboard.energyFlowSomeOfflineHint').replace('{count}', String(offN));
                }
                const isLive = kind === 'live' || kind === 'mixed';
                const isOffline = kind === 'offline';
                return (
                  <div title={hint} style={{
                    position: 'absolute', top: '0', left: '0',
                    backgroundColor: isOffline ? 'var(--red-100)' : isLive ? 'var(--green-100)' : 'var(--amber-100)',
                    color: isOffline ? 'var(--red-700)' : isLive ? 'var(--green-700)' : 'var(--yellow-700)',
                    padding: '4px 10px',
                    borderRadius: '20px',
                    fontSize: '11px',
                    fontWeight: '600',
                    display: 'flex', alignItems: 'center', gap: '4px',
                    cursor: 'help'
                  }}>
                    <span style={{ width: '6px', height: '6px', borderRadius: '50%', backgroundColor: isOffline ? 'var(--red-500)' : isLive ? 'var(--green-500)' : 'var(--amber-500)', animation: isLive ? 'pulse-dot 1.5s infinite' : undefined }} />
                    {label}
                  </div>
                );
              })()}
              {/* Self-consumption badge */}
              {hasSolar && (
                <div style={{
                  position: 'absolute', top: '0', right: '0',
                  backgroundColor: selfConsPctVal >= 60 ? 'var(--green-100)' : selfConsPctVal >= 30 ? 'var(--amber-100)' : 'var(--red-100)',
                  color: selfConsPctVal >= 60 ? 'var(--green-700)' : selfConsPctVal >= 30 ? 'var(--yellow-700)' : 'var(--red-700)',
                  padding: '4px 12px',
                  borderRadius: '20px',
                  fontSize: '12px',
                  fontWeight: '700',
                  display: 'flex', alignItems: 'center', gap: '4px'
                }}>
                  <Activity size={13} />
                  {selfConsPctVal.toFixed(0)}% {t('dashboard.energyFlowSelfConsumed')}
                  <InfoTip term="selfConsumption" size={12} />
                </div>
              )}

              {/* ── Desktop layout: Grid ← Building → EV with Solar on top ── */}
              <div className="ef-desktop" style={{ padding: '10px 0 0' }}>
                {/* Solar at top */}
                <div style={{
                  textAlign: 'center',
                  opacity: hasSolar ? 1 : 0.3,
                  transition: 'opacity 0.3s'
                }}>
                  <div style={{
                    width: '68px', height: '68px', borderRadius: '50%',
                    background: hasSolar
                      ? 'linear-gradient(135deg, var(--amber-400) 0%, var(--amber-500) 100%)'
                      : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                    display: 'flex', alignItems: 'center', justifyContent: 'center',
                    margin: '0 auto 8px',
                    boxShadow: hasSolar ? '0 4px 14px rgba(245,158,11,0.3)' : 'none',
                    transition: 'all 0.3s'
                  }}>
                    <Sun size={30} color="white" />
                  </div>
                  <div style={{ fontSize: '13px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowSolar')}</div>
                  <div style={{ fontSize: '16px', fontWeight: '700', color: hasSolar ? 'var(--amber-500)' : 'var(--gray-400)' }}>
                    {formatValue(solarVal)}
                  </div>
                </div>

                {/* Vertical connector: Solar -> Building */}
                <div style={{
                  width: '3px', height: '32px', margin: '0 auto',
                  background: hasSolar ? 'linear-gradient(180deg, var(--amber-400), var(--blue-500))' : 'var(--gray-200)',
                  position: 'relative', transition: 'background 0.3s'
                }}>
                  {hasSolar && (
                    <div style={{
                      position: 'absolute', bottom: '-5px', left: '-4px',
                      width: 0, height: 0,
                      borderLeft: '5.5px solid transparent',
                      borderRight: '5.5px solid transparent',
                      borderTop: '8px solid var(--blue-500)'
                    }} />
                  )}
                </div>

                {/* Middle row: Grid ←→ Building → EV */}
                <div style={{
                  display: 'flex', alignItems: 'center', justifyContent: 'center',
                  gap: '0', width: '100%', maxWidth: '600px', margin: '0 auto'
                }}>
                  {/* Grid Node */}
                  <div style={{
                    textAlign: 'center', minWidth: '90px', flex: '0 0 auto',
                    opacity: hasGrid ? 1 : 0.3, transition: 'opacity 0.3s'
                  }}>
                    <div style={{
                      width: '56px', height: '56px', borderRadius: '50%',
                      background: hasGrid
                        ? (isImporting
                          ? 'linear-gradient(135deg, var(--gray-500) 0%, var(--gray-600) 100%)'
                          : 'linear-gradient(135deg, var(--emerald-500) 0%, var(--emerald-600) 100%)')
                        : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      margin: '0 auto 6px',
                      boxShadow: hasGrid ? '0 4px 12px rgba(107,114,128,0.25)' : 'none',
                      transition: 'all 0.3s'
                    }}>
                      <Zap size={24} color="white" />
                    </div>
                    <div style={{ fontSize: '12px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowGrid')}</div>
                    <div style={{ fontSize: '14px', fontWeight: '700', color: hasGrid ? (isImporting ? 'var(--gray-500)' : 'var(--emerald-500)') : 'var(--gray-400)' }}>
                      {formatValue(gridMainVal)}
                    </div>
                    <div style={{ fontSize: '10px', fontWeight: '600', color: isImporting ? 'var(--gray-400)' : '#6ee7b7', marginTop: '2px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                      {gridLabel}
                    </div>
                  </div>

                  {/* Horizontal connector: Grid ↔ Building */}
                  <div style={{
                    flex: '1', maxWidth: '90px', minWidth: '30px', height: '3px',
                    background: hasGrid ? (isImporting ? 'linear-gradient(90deg, var(--gray-500), var(--blue-500))' : 'linear-gradient(90deg, var(--blue-500), var(--emerald-500))') : 'var(--gray-200)',
                    position: 'relative', transition: 'background 0.3s'
                  }}>
                    {hasGrid && isImporting && (
                      <div style={{ position: 'absolute', right: '-6px', top: '-4px', width: 0, height: 0, borderTop: '5.5px solid transparent', borderBottom: '5.5px solid transparent', borderLeft: '8px solid var(--blue-500)' }} />
                    )}
                    {hasGrid && !isImporting && (
                      <div style={{ position: 'absolute', left: '-6px', top: '-4px', width: 0, height: 0, borderTop: '5.5px solid transparent', borderBottom: '5.5px solid transparent', borderRight: '8px solid var(--emerald-500)' }} />
                    )}
                  </div>

                  {/* Building Node (center hub) */}
                  <div style={{ textAlign: 'center', minWidth: '100px', flex: '0 0 auto' }}>
                    <div style={{
                      width: '72px', height: '72px', borderRadius: '50%',
                      background: 'linear-gradient(135deg, var(--blue-500) 0%, var(--blue-600) 100%)',
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      margin: '0 auto 8px',
                      boxShadow: '0 4px 14px rgba(59,130,246,0.3)',
                      border: '3px solid rgba(59,130,246,0.15)'
                    }}>
                      <Building size={32} color="white" />
                    </div>
                    <div style={{ fontSize: '13px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowBuilding')}</div>
                    <div style={{ fontSize: '17px', fontWeight: '800', color: 'var(--blue-500)' }}>{formatValue(consumptionVal)}</div>
                  </div>

                  {/* Horizontal connector: Building -> EV */}
                  <div style={{
                    flex: '1', maxWidth: '90px', minWidth: '30px', height: '3px',
                    background: hasEv ? 'linear-gradient(90deg, var(--blue-500), var(--violet-500))' : 'var(--gray-200)',
                    position: 'relative', transition: 'background 0.3s'
                  }}>
                    {hasEv && (
                      <div style={{ position: 'absolute', right: '-6px', top: '-4px', width: 0, height: 0, borderTop: '5.5px solid transparent', borderBottom: '5.5px solid transparent', borderLeft: '8px solid var(--violet-500)' }} />
                    )}
                  </div>

                  {/* EV Charging Node */}
                  <div style={{
                    textAlign: 'center', minWidth: '90px', flex: '0 0 auto',
                    opacity: hasEv ? 1 : 0.3, transition: 'opacity 0.3s'
                  }}>
                    <div style={{
                      width: '56px', height: '56px', borderRadius: '50%',
                      background: hasEv ? 'linear-gradient(135deg, var(--violet-500) 0%, var(--violet-600) 100%)' : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      margin: '0 auto 6px',
                      boxShadow: hasEv ? '0 4px 12px rgba(139,92,246,0.3)' : 'none',
                      transition: 'all 0.3s'
                    }}>
                      <Car size={24} color="white" />
                    </div>
                    <div style={{ fontSize: '12px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowCharging')}</div>
                    <div style={{ fontSize: '14px', fontWeight: '700', color: hasEv ? 'var(--violet-500)' : 'var(--gray-400)' }}>{formatValue(evVal)}</div>
                  </div>
                </div>

                {/* Battery (below the building hub, mirroring Solar on top).
                    Charging = flow down into the battery (green, fed by solar);
                    discharging = flow up to the house (teal). */}
                {hasBattery && (
                  <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center' }}>
                    <div style={{
                      width: '3px', height: '32px', margin: '0 auto',
                      background: hasBatteryFlow
                        ? (batteryCharging ? 'linear-gradient(180deg, var(--blue-500), var(--emerald-500))' : 'linear-gradient(180deg, var(--teal-500), var(--blue-500))')
                        : 'var(--gray-200)',
                      position: 'relative', transition: 'background 0.3s'
                    }}>
                      {hasBatteryFlow && batteryCharging && (
                        <div style={{ position: 'absolute', bottom: '-5px', left: '-4px', width: 0, height: 0, borderLeft: '5.5px solid transparent', borderRight: '5.5px solid transparent', borderTop: '8px solid var(--emerald-500)' }} />
                      )}
                      {hasBatteryFlow && batteryDischarging && (
                        <div style={{ position: 'absolute', top: '-5px', left: '-4px', width: 0, height: 0, borderLeft: '5.5px solid transparent', borderRight: '5.5px solid transparent', borderBottom: '8px solid var(--teal-500)' }} />
                      )}
                    </div>
                    <div style={{ textAlign: 'center', opacity: hasBatteryFlow ? 1 : 0.45, transition: 'opacity 0.3s' }}>
                      <div style={{
                        width: '60px', height: '60px', borderRadius: '50%',
                        background: hasBatteryFlow
                          ? (batteryCharging ? 'linear-gradient(135deg, #34d399 0%, var(--emerald-500) 100%)' : 'linear-gradient(135deg, #2dd4bf 0%, var(--teal-500) 100%)')
                          : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center',
                        margin: '0 auto 6px',
                        boxShadow: hasBatteryFlow ? '0 4px 12px rgba(20,184,166,0.3)' : 'none',
                        transition: 'all 0.3s'
                      }}>
                        {batteryCharging ? <BatteryCharging size={26} color="white" /> : <Battery size={26} color="white" />}
                      </div>
                      <div style={{ fontSize: '12px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowBattery')}</div>
                      <div style={{ fontSize: '14px', fontWeight: '700', color: hasBatteryFlow ? batteryColor : 'var(--gray-400)' }}>{formatValue(batterySignedVal)}</div>
                      <div style={{ fontSize: '10px', fontWeight: '600', color: 'var(--gray-400)', marginTop: '2px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                        {batteryLabel}{typeof batterySocPct === 'number' && batterySocPct > 0 ? ` · ${Math.round(batterySocPct)}%` : ''}
                      </div>
                    </div>
                  </div>
                )}

                {/* Secondary info: if both import AND export exist */}
                {gridImportVal > 0.01 && gridExportVal > 0.01 && (
                  <div style={{
                    marginTop: '12px', padding: '6px 16px', backgroundColor: 'var(--gray-50)',
                    borderRadius: '8px', fontSize: '12px', color: 'var(--gray-500)',
                    display: 'flex', gap: '16px', justifyContent: 'center'
                  }}>
                    <span>{t('dashboard.energyFlowGridImport')} <InfoTip term="gridImport" size={12} />: <strong style={{ color: 'var(--gray-600)' }}>{formatValue(gridImportVal)}</strong></span>
                    <span style={{ color: 'var(--gray-300)' }}>|</span>
                    <span>{t('dashboard.energyFlowGridExport')} <InfoTip term="feedIn" size={12} />: <strong style={{ color: 'var(--emerald-500)' }}>{formatValue(gridExportVal)}</strong></span>
                  </div>
                )}
              </div>

              {/* ── Mobile layout: vertical Solar → Building → Grid / EV side by side ── */}
              <div className="ef-mobile" style={{ padding: '38px 0 0' }}>
                {/* Solar */}
                <div style={{ textAlign: 'center', opacity: hasSolar ? 1 : 0.3 }}>
                  <div style={{
                    width: '60px', height: '60px', borderRadius: '50%',
                    background: hasSolar ? 'linear-gradient(135deg, var(--amber-400) 0%, var(--amber-500) 100%)' : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                    display: 'flex', alignItems: 'center', justifyContent: 'center',
                    margin: '0 auto 6px',
                    boxShadow: hasSolar ? '0 4px 12px rgba(245,158,11,0.3)' : 'none'
                  }}>
                    <Sun size={26} color="white" />
                  </div>
                  <div style={{ fontSize: '12px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowSolar')}</div>
                  <div style={{ fontSize: '15px', fontWeight: '700', color: hasSolar ? 'var(--amber-500)' : 'var(--gray-400)' }}>{formatValue(solarVal)}</div>
                </div>

                {/* Vertical connector */}
                <div style={{ width: '3px', height: '24px', margin: '0 auto', background: hasSolar ? 'linear-gradient(180deg, var(--amber-400), var(--blue-500))' : 'var(--gray-200)', position: 'relative' }}>
                  {hasSolar && <div style={{ position: 'absolute', bottom: '-4px', left: '-3.5px', width: 0, height: 0, borderLeft: '5px solid transparent', borderRight: '5px solid transparent', borderTop: '7px solid var(--blue-500)' }} />}
                </div>

                {/* Building (center) */}
                <div style={{ textAlign: 'center' }}>
                  <div style={{
                    width: '68px', height: '68px', borderRadius: '50%',
                    background: 'linear-gradient(135deg, var(--blue-500) 0%, var(--blue-600) 100%)',
                    display: 'flex', alignItems: 'center', justifyContent: 'center',
                    margin: '0 auto 6px',
                    boxShadow: '0 4px 14px rgba(59,130,246,0.3)',
                    border: '3px solid rgba(59,130,246,0.15)'
                  }}>
                    <Building size={28} color="white" />
                  </div>
                  <div style={{ fontSize: '13px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowBuilding')}</div>
                  <div style={{ fontSize: '16px', fontWeight: '800', color: 'var(--blue-500)' }}>{formatValue(consumptionVal)}</div>
                </div>

                {/* Bottom row: Grid and EV side by side */}
                <div style={{ display: 'flex', justifyContent: 'center', gap: '32px', marginTop: '4px' }}>
                  {/* Grid branch */}
                  <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', opacity: hasGrid ? 1 : 0.3 }}>
                    <div style={{ width: '3px', height: '20px', background: hasGrid ? (isImporting ? 'linear-gradient(180deg, var(--blue-500), var(--gray-500))' : 'linear-gradient(180deg, var(--blue-500), var(--emerald-500))') : 'var(--gray-200)', position: 'relative' }}>
                      {hasGrid && isImporting && <div style={{ position: 'absolute', top: '-4px', left: '-3.5px', width: 0, height: 0, borderLeft: '5px solid transparent', borderRight: '5px solid transparent', borderBottom: '7px solid var(--blue-500)' }} />}
                      {hasGrid && !isImporting && <div style={{ position: 'absolute', bottom: '-4px', left: '-3.5px', width: 0, height: 0, borderLeft: '5px solid transparent', borderRight: '5px solid transparent', borderTop: '7px solid var(--emerald-500)' }} />}
                    </div>
                    <div style={{
                      width: '50px', height: '50px', borderRadius: '50%',
                      background: hasGrid ? (isImporting ? 'linear-gradient(135deg, var(--gray-500) 0%, var(--gray-600) 100%)' : 'linear-gradient(135deg, var(--emerald-500) 0%, var(--emerald-600) 100%)') : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      margin: '0 auto 4px',
                      boxShadow: hasGrid ? '0 3px 10px rgba(107,114,128,0.25)' : 'none'
                    }}>
                      <Zap size={20} color="white" />
                    </div>
                    <div style={{ fontSize: '11px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowGrid')}</div>
                    <div style={{ fontSize: '13px', fontWeight: '700', color: hasGrid ? (isImporting ? 'var(--gray-500)' : 'var(--emerald-500)') : 'var(--gray-400)' }}>{formatValue(gridMainVal)}</div>
                    <div style={{ fontSize: '9px', fontWeight: '600', color: isImporting ? 'var(--gray-400)' : '#6ee7b7', textTransform: 'uppercase', letterSpacing: '0.5px' }}>{gridLabel}</div>
                  </div>

                  {/* EV branch */}
                  <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', opacity: hasEv ? 1 : 0.3 }}>
                    <div style={{ width: '3px', height: '20px', background: hasEv ? 'linear-gradient(180deg, var(--blue-500), var(--violet-500))' : 'var(--gray-200)', position: 'relative' }}>
                      {hasEv && <div style={{ position: 'absolute', bottom: '-4px', left: '-3.5px', width: 0, height: 0, borderLeft: '5px solid transparent', borderRight: '5px solid transparent', borderTop: '7px solid var(--violet-500)' }} />}
                    </div>
                    <div style={{
                      width: '50px', height: '50px', borderRadius: '50%',
                      background: hasEv ? 'linear-gradient(135deg, var(--violet-500) 0%, var(--violet-600) 100%)' : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                      display: 'flex', alignItems: 'center', justifyContent: 'center',
                      margin: '0 auto 4px',
                      boxShadow: hasEv ? '0 3px 10px rgba(139,92,246,0.3)' : 'none'
                    }}>
                      <Car size={20} color="white" />
                    </div>
                    <div style={{ fontSize: '11px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowCharging')}</div>
                    <div style={{ fontSize: '13px', fontWeight: '700', color: hasEv ? 'var(--violet-500)' : 'var(--gray-400)' }}>{formatValue(evVal)}</div>
                  </div>
                </div>

                {/* Battery (mobile) */}
                {hasBattery && (
                  <div style={{ display: 'flex', flexDirection: 'column', alignItems: 'center', marginTop: '8px' }}>
                    <div style={{
                      width: '3px', height: '20px',
                      background: hasBatteryFlow ? (batteryCharging ? 'linear-gradient(180deg, var(--blue-500), var(--emerald-500))' : 'linear-gradient(180deg, var(--teal-500), var(--blue-500))') : 'var(--gray-200)',
                      position: 'relative'
                    }}>
                      {hasBatteryFlow && batteryCharging && <div style={{ position: 'absolute', bottom: '-4px', left: '-3.5px', width: 0, height: 0, borderLeft: '5px solid transparent', borderRight: '5px solid transparent', borderTop: '7px solid var(--emerald-500)' }} />}
                      {hasBatteryFlow && batteryDischarging && <div style={{ position: 'absolute', top: '-4px', left: '-3.5px', width: 0, height: 0, borderLeft: '5px solid transparent', borderRight: '5px solid transparent', borderBottom: '7px solid var(--teal-500)' }} />}
                    </div>
                    <div style={{ textAlign: 'center', opacity: hasBatteryFlow ? 1 : 0.45 }}>
                      <div style={{
                        width: '50px', height: '50px', borderRadius: '50%',
                        background: hasBatteryFlow ? (batteryCharging ? 'linear-gradient(135deg, #34d399 0%, var(--emerald-500) 100%)' : 'linear-gradient(135deg, #2dd4bf 0%, var(--teal-500) 100%)') : 'linear-gradient(135deg, var(--gray-200) 0%, var(--gray-300) 100%)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center',
                        margin: '4px auto 4px',
                        boxShadow: hasBatteryFlow ? '0 3px 10px rgba(20,184,166,0.3)' : 'none'
                      }}>
                        {batteryCharging ? <BatteryCharging size={20} color="white" /> : <Battery size={20} color="white" />}
                      </div>
                      <div style={{ fontSize: '11px', fontWeight: '600', color: 'var(--gray-700)' }}>{t('dashboard.energyFlowBattery')}</div>
                      <div style={{ fontSize: '13px', fontWeight: '700', color: hasBatteryFlow ? batteryColor : 'var(--gray-400)' }}>{formatValue(batterySignedVal)}</div>
                      <div style={{ fontSize: '9px', fontWeight: '600', color: 'var(--gray-400)', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                        {batteryLabel}{typeof batterySocPct === 'number' && batterySocPct > 0 ? ` · ${Math.round(batterySocPct)}%` : ''}
                      </div>
                    </div>
                  </div>
                )}

                {/* Secondary info */}
                {gridImportVal > 0.01 && gridExportVal > 0.01 && (
                  <div style={{
                    marginTop: '12px', padding: '6px 12px', backgroundColor: 'var(--gray-50)',
                    borderRadius: '8px', fontSize: '11px', color: 'var(--gray-500)',
                    display: 'flex', gap: '10px', justifyContent: 'center', flexWrap: 'wrap'
                  }}>
                    <span>{t('dashboard.energyFlowGridImport')} <InfoTip term="gridImport" size={12} />: <strong style={{ color: 'var(--gray-600)' }}>{formatValue(gridImportVal)}</strong></span>
                    <span style={{ color: 'var(--gray-300)' }}>|</span>
                    <span>{t('dashboard.energyFlowGridExport')} <InfoTip term="feedIn" size={12} />: <strong style={{ color: 'var(--emerald-500)' }}>{formatValue(gridExportVal)}</strong></span>
                  </div>
                )}
              </div>

              {/* Loading overlay */}
              {energyFlowLoading && (
                <div style={{
                  position: 'absolute', top: 0, left: 0, right: 0, bottom: 0,
                  backgroundColor: 'color-mix(in srgb, var(--surface) 60%, transparent)',
                  borderRadius: '12px',
                  display: 'flex', alignItems: 'center', justifyContent: 'center',
                  backdropFilter: 'blur(2px)'
                }}>
                  <div style={{ fontSize: '13px', color: 'var(--gray-500)', fontWeight: '500' }}>...</div>
                </div>
              )}
            </div>
          );
        })() : (
          <div style={{ textAlign: 'center', padding: '40px 20px', color: 'var(--gray-400)' }}>
            <Zap size={32} color="#d1d5db" style={{ marginBottom: '8px' }} />
            <p style={{ margin: 0, fontSize: '13px' }}>{t('dashboard.noConsumptionData')}</p>
          </div>
        )}
      </div>

      {/* ─── Who would pay what (running estimate) ─────────────────── */}
      <CostPreviewCard buildingId={energyFlowBuildingId} />

      {/* ─── Building Consumption Section ──────────────────────────── */}
      <div className="consumption-controls fade-in" style={{
        backgroundColor: 'var(--surface)',
        padding: '16px 20px',
        borderRadius: '12px',
        boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
        marginBottom: '16px',
        animationDelay: '0.4s',
        display: 'flex',
        justifyContent: 'space-between',
        alignItems: 'center',
        flexWrap: 'wrap',
        gap: '12px'
      }}>
        <h2 style={{ fontSize: '16px', fontWeight: '700', margin: 0, color: 'var(--gray-700)' }}>
          {t('dashboard.consumptionByBuilding')}
        </h2>
        <div className="controls-group" style={{ display: 'flex', gap: '10px', alignItems: 'center', flexWrap: 'wrap' }}>
          <input
            type="text"
            placeholder={t('dashboard.searchBuildings')}
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="search-input"
            style={{
              padding: '7px 12px',
              border: '1px solid var(--gray-200)',
              borderRadius: '8px',
              fontSize: '13px',
              minWidth: '180px',
              outline: 'none',
              transition: 'border-color 0.2s'
            }}
          />
          <div className="bec-seg" role="group" aria-label={t('dashboard.consumptionByBuilding')}>
            {(['1h', '24h', '7d', '30d'] as const).map(p => (
              <button key={p} type="button" aria-pressed={period === p} onClick={() => setPeriod(p)}>
                {t(`dashboard.chart.period${p}`)}
              </button>
            ))}
          </div>
        </div>
      </div>

      {buildingData.length > 0 ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
          {(() => {
            const filteredBuildings = buildingData.filter(building =>
              building.building_name.toLowerCase().includes(searchQuery.toLowerCase())
            );

            if (filteredBuildings.length === 0 && searchQuery) {
              return (
                <div style={{
                  backgroundColor: 'var(--surface)',
                  padding: '48px 20px',
                  borderRadius: '12px',
                  boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
                  textAlign: 'center',
                  color: 'var(--gray-400)'
                }}>
                  <h3 style={{ marginTop: 0, color: 'var(--gray-500)' }}>{t('dashboard.noBuildings')}</h3>
                  <p>{t('dashboard.noBuildingsMatch').replace('{query}', searchQuery)}</p>
                  <button
                    onClick={() => setSearchQuery('')}
                    style={{
                      padding: '8px 16px',
                      backgroundColor: 'var(--brand)',
                      color: 'white',
                      border: 'none',
                      borderRadius: '8px',
                      cursor: 'pointer',
                      fontSize: '13px',
                      fontWeight: '600',
                      marginTop: '8px'
                    }}
                  >
                    {t('dashboard.clearSearch')}
                  </button>
                </div>
              );
            }

            return (
              <>
                {searchQuery && (
                  <div style={{
                    padding: '10px 14px',
                    backgroundColor: 'var(--sky-50)',
                    borderRadius: '8px',
                    fontSize: '13px',
                    color: 'var(--sky-700)',
                    border: '1px solid var(--sky-200)'
                  }}>
                    {t('dashboard.showingBuildings')
                      .replace('{count}', filteredBuildings.length.toString())
                      .replace('{total}', buildingData.length.toString())}
                  </div>
                )}
                {filteredBuildings.map((building) => {
                  const isExpanded = expandedBuildings.has(building.building_id);
                  const meters = building.meters || [];

                  return (
                    <div
                      key={building.building_id}
                      className="building-card"
                      style={{
                        backgroundColor: 'var(--surface)',
                        borderRadius: '12px',
                        boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
                        overflow: 'hidden',
                        transition: 'box-shadow 0.2s ease'
                      }}
                    >
                      {/* Collapsible header */}
                      <div
                        onClick={() => toggleBuildingExpanded(building.building_id)}
                        style={{
                          padding: '16px 24px',
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          cursor: 'pointer',
                          userSelect: 'none',
                          borderBottom: isExpanded ? '1px solid var(--gray-100)' : 'none',
                          transition: 'background-color 0.15s ease'
                        }}
                        onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'var(--neutral-50)'; }}
                        onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'transparent'; }}
                      >
                        <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
                          {isExpanded ? (
                            <ChevronDown size={18} color="#6b7280" />
                          ) : (
                            <ChevronRight size={18} color="#6b7280" />
                          )}
                          <h3 style={{
                            fontSize: '16px',
                            fontWeight: '600',
                            margin: 0,
                            color: 'var(--gray-800)'
                          }}>
                            {building.building_name}
                          </h3>
                        </div>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '8px', fontSize: '12px', color: 'var(--gray-400)' }}>
                          <span>{meters.length} {t('dashboard.chart.meters')}</span>
                        </div>
                      </div>

                      {/* Expanded content */}
                      {isExpanded && (
                        <div style={{ padding: '20px 24px' }}>
                          {meters.length > 0 ? (
                            <Suspense fallback={<div style={{ height: 460 }} aria-busy="true" />}>
                              <BuildingEnergyChart building={building} period={period} />
                            </Suspense>
                          ) : (
                            <div style={{ textAlign: 'center', padding: '48px 20px', color: 'var(--gray-400)' }}>
                              {t('dashboard.noMetersConfigured')}<br />
                              <small>{t('dashboard.addMeters')}</small>
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </>
            );
          })()}
        </div>
      ) : (
        <div style={{
          backgroundColor: 'var(--surface)',
          padding: '48px 20px',
          borderRadius: '12px',
          boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
          textAlign: 'center',
          color: 'var(--gray-400)'
        }}>
          <h3 style={{ marginTop: 0, color: 'var(--gray-500)' }}>{t('dashboard.noBuildings')}</h3>
          <p>{t('dashboard.createBuildings')}</p>
        </div>
      )}

      {/* ─── Status: data health, system health, costs ─────────────── */}
      <div style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fit, minmax(min(300px, 100%), 1fr))',
        gap: '16px',
        marginTop: '24px',
        marginBottom: '24px'
      }}>
        {/* Data Health (meter freshness + consumption anomalies) */}
        <DataHealthCard />

        {/* System Health */}
        {systemHealth && (
          <div className="fade-in" style={{
            backgroundColor: 'var(--surface)',
            borderRadius: '12px',
            boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
            padding: '20px',
            animationDelay: '0.25s'
          }}>
            <div style={{
              display: 'flex', justifyContent: 'space-between', alignItems: 'center',
              marginBottom: healthExpanded ? '16px' : '0',
              cursor: healthIssues > 0 ? 'pointer' : 'default'
            }}
              onClick={() => healthIssues > 0 && setHealthExpanded(!healthExpanded)}
            >
              <h2 style={{ fontSize: '16px', fontWeight: '700', margin: 0, color: 'var(--gray-700)', display: 'flex', alignItems: 'center', gap: '8px' }}>
                <Wifi size={18} color={healthIssues === 0 ? '#22c55e' : '#f59e0b'} />
                {t('dashboard.systemHealth')}
              </h2>
              <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                <span style={{ display: 'flex', alignItems: 'center', gap: '4px', fontSize: '13px', color: 'var(--green-500)', fontWeight: '600' }}>
                  <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: 'var(--green-500)', display: 'inline-block' }} />
                  {systemHealth.online_count}
                </span>
                {systemHealth.stale_count > 0 && (
                  <span style={{ display: 'flex', alignItems: 'center', gap: '4px', fontSize: '13px', color: 'var(--amber-500)', fontWeight: '600' }}>
                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: 'var(--amber-500)', display: 'inline-block' }} />
                    {systemHealth.stale_count}
                  </span>
                )}
                {systemHealth.offline_count > 0 && (
                  <span style={{ display: 'flex', alignItems: 'center', gap: '4px', fontSize: '13px', color: 'var(--red-500)', fontWeight: '600' }}>
                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: 'var(--red-500)', display: 'inline-block', animation: 'pulse-dot 2s infinite' }} />
                    {systemHealth.offline_count}
                  </span>
                )}
                {healthIssues > 0 && (
                  healthExpanded ? <ChevronDown size={16} color="#6b7280" /> : <ChevronRight size={16} color="#6b7280" />
                )}
              </div>
            </div>

            {healthIssues === 0 && (() => {
              const meterCount = systemHealth.devices.filter(d => d.type === 'meter').length;
              const chargerCount = systemHealth.devices.filter(d => d.type === 'charger').length;
              // ISO timestamps sort lexically, so the max string is the freshest reading.
              const freshest = systemHealth.devices
                .map(d => d.last_reading)
                .filter((v): v is string => !!v)
                .sort()
                .pop();

              const chip = (icon: React.ReactNode, label: string, value: string) => (
                <div style={{
                  flex: '1 1 90px', padding: '10px 12px', backgroundColor: 'var(--gray-50)',
                  borderRadius: '8px', border: '1px solid var(--neutral-150)'
                }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '6px', color: 'var(--gray-400)', fontSize: '11px', fontWeight: 600, marginBottom: '4px' }}>
                    {icon}{label}
                  </div>
                  <div style={{ fontSize: '16px', fontWeight: 700, color: 'var(--gray-800)' }}>{value}</div>
                </div>
              );

              return (
                <div style={{ marginTop: '8px' }}>
                  {/* Always-present "operational" banner */}
                  <div style={{
                    display: 'flex', alignItems: 'center', gap: '10px',
                    padding: '12px 14px', backgroundColor: 'var(--green-50)',
                    border: '1px solid var(--green-200)', borderRadius: '10px', marginBottom: '12px'
                  }}>
                    <CheckCircle2 size={20} color="#16a34a" />
                    <div>
                      <div style={{ fontSize: '14px', fontWeight: 700, color: 'var(--green-700)' }}>
                        {t('dashboard.allOperational')}
                      </div>
                      <div style={{ fontSize: '12px', color: 'var(--green-600)' }}>
                        {t('dashboard.allDevicesOnline')}
                      </div>
                    </div>
                  </div>

                  {/* Live summary chips */}
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
                    {chip(<Wifi size={13} color="#22c55e" />, t('dashboard.devicesOnline'), String(systemHealth.online_count))}
                    {meterCount > 0 && chip(<Gauge size={13} color="#3b82f6" />, t('dashboard.metersLabel'), String(meterCount))}
                    {chargerCount > 0 && chip(<Car size={13} color="#8b5cf6" />, t('dashboard.chargersLabel'), String(chargerCount))}
                    {chip(<Clock size={13} color="#6b7280" />, t('dashboard.lastUpdate'), freshest ? `${timeAgo(freshest)} ${t('dashboard.ago')}` : '—')}
                  </div>
                </div>
              );
            })()}

            {healthExpanded && healthIssues > 0 && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                {systemHealth.devices
                  .filter(d => d.status !== 'online')
                  .map(device => (
                    <div key={`${device.type}-${device.id}`} style={{
                      display: 'flex', alignItems: 'center', justifyContent: 'space-between',
                      padding: '8px 12px', backgroundColor: 'var(--gray-50)', borderRadius: '8px',
                      fontSize: '13px'
                    }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                        {device.status === 'offline' ? (
                          <WifiOff size={14} color="#ef4444" />
                        ) : (
                          <AlertTriangle size={14} color="#f59e0b" />
                        )}
                        <span style={{ fontWeight: '500' }}>{device.name}</span>
                        <span style={{ color: 'var(--gray-400)', fontSize: '12px' }}>{device.building_name}</span>
                      </div>
                      <div style={{ fontSize: '12px', color: 'var(--gray-400)' }}>
                        {device.last_reading ? `${timeAgo(device.last_reading)} ${t('dashboard.ago')}` : '-'}
                      </div>
                    </div>
                  ))
                }
              </div>
            )}
          </div>
        )}

        {/* Cost Overview */}
        {costOverview && costOverview.buildings.length > 0 && (
          <div className="fade-in" style={{
            backgroundColor: 'var(--surface)',
            borderRadius: '12px',
            boxShadow: '0 1px 3px rgba(0,0,0,0.08)',
            padding: '20px',
            animationDelay: '0.3s'
          }}>
            <h2 style={{ fontSize: '16px', fontWeight: '700', margin: '0 0 4px 0', color: 'var(--gray-700)', display: 'flex', alignItems: 'center', gap: '8px' }}>
              <DollarSign size={18} color="#0d6073" />
              {t('dashboard.costOverview')}
            </h2>
            <p style={{ fontSize: '12px', color: 'var(--gray-400)', margin: '0 0 16px 0' }}>{t('dashboard.costOverviewSubtitle')}</p>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
              {costOverview.buildings.map(b => {
                const maxCost = Math.max(...costOverview.buildings.map(x => x.total_cost), 1);
                const barWidth = (b.total_cost / maxCost) * 100;
                return (
                  <div key={b.building_id}>
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '4px' }}>
                      <span style={{ fontSize: '13px', fontWeight: '500', color: 'var(--gray-700)' }}>{b.building_name}</span>
                      <span style={{ fontSize: '14px', fontWeight: '700', color: 'var(--gray-800)' }}>
                        {b.currency} {b.total_cost.toFixed(2)}
                      </span>
                    </div>
                    <div style={{ height: '8px', backgroundColor: 'var(--gray-100)', borderRadius: '4px', overflow: 'hidden', display: 'flex' }}>
                      {b.grid_cost > 0 && (
                        <div style={{ width: `${(b.grid_cost / b.total_cost) * barWidth}%`, backgroundColor: 'var(--blue-500)', transition: 'width 0.6s ease' }} />
                      )}
                      {b.solar_cost > 0 && (
                        <div style={{ width: `${(b.solar_cost / b.total_cost) * barWidth}%`, backgroundColor: 'var(--amber-500)', transition: 'width 0.6s ease' }} />
                      )}
                      {b.charging_cost > 0 && (
                        <div style={{ width: `${(b.charging_cost / b.total_cost) * barWidth}%`, backgroundColor: 'var(--violet-500)', transition: 'width 0.6s ease' }} />
                      )}
                    </div>
                  </div>
                );
              })}
            </div>

            {/* Cost legend + total */}
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: '16px', paddingTop: '12px', borderTop: '1px solid var(--gray-100)' }}>
              <div style={{ display: 'flex', gap: '12px', fontSize: '11px', color: 'var(--gray-500)' }}>
                <span style={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
                  <span style={{ width: '8px', height: '8px', borderRadius: '2px', backgroundColor: 'var(--blue-500)', display: 'inline-block' }} />
                  {t('dashboard.gridCost')}
                </span>
                <span style={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
                  <span style={{ width: '8px', height: '8px', borderRadius: '2px', backgroundColor: 'var(--amber-500)', display: 'inline-block' }} />
                  {t('dashboard.solarCost')}
                </span>
                <span style={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
                  <span style={{ width: '8px', height: '8px', borderRadius: '2px', backgroundColor: 'var(--violet-500)', display: 'inline-block' }} />
                  {t('dashboard.chargingCost')}
                </span>
              </div>
              <div style={{ fontSize: '15px', fontWeight: '700', color: 'var(--gray-800)' }}>
                {t('dashboard.totalCost')}: {costOverview.currency} {costOverview.total_cost.toFixed(2)}
              </div>
            </div>
          </div>
        )}
      </div>

      {/* ─── Styles ─────────────────────────────────────────────────── */}
      <style>{`
        @keyframes fadeSlideIn {
          from { opacity: 0; transform: translateY(8px); }
          to { opacity: 1; transform: translateY(0); }
        }

        @keyframes shimmerAnim {
          0% { background-position: -200% 0; }
          100% { background-position: 200% 0; }
        }

        @keyframes pulse-dot {
          0%, 100% { opacity: 1; }
          50% { opacity: 0.4; }
        }

        .fade-in {
          animation: fadeSlideIn 0.4s ease-out both;
        }

        .shimmer {
          background: linear-gradient(90deg, var(--neutral-150) 25%, #e0e0e0 50%, var(--neutral-150) 75%) !important;
          background-size: 200% 100% !important;
          animation: shimmerAnim 1.5s infinite;
        }

        .hero-card {
          transition: transform 0.2s ease, box-shadow 0.2s ease;
        }
        .hero-card:hover {
          transform: translateY(-2px);
          box-shadow: 0 8px 16px rgba(0,0,0,0.08) !important;
        }

        .search-input:focus {
          border-color: var(--brand) !important;
          box-shadow: 0 0 0 3px rgba(13, 96, 115, 0.1);
        }

        .period-select:focus {
          border-color: var(--brand) !important;
          box-shadow: 0 0 0 3px rgba(13, 96, 115, 0.1);
        }

        .ef-pill:hover {
          color: var(--gray-700) !important;
        }

        /* Energy flow: desktop visible, mobile hidden by default */
        .ef-desktop { display: block; }
        .ef-mobile { display: none; }

        @media (max-width: 768px) {
          .dashboard-title {
            font-size: 24px !important;
          }
          .dashboard-icon {
            width: 24px !important;
            height: 24px !important;
          }
          .dashboard-subtitle {
            font-size: 13px !important;
          }
          .hero-stats {
            grid-template-columns: repeat(2, 1fr) !important;
            gap: 12px !important;
          }
          .hero-card {
            padding: 16px !important;
          }
          .hero-card .hero-value {
            font-size: 22px !important;
          }
          .energy-flow-header {
            flex-direction: column !important;
            align-items: flex-start !important;
          }
          .energy-flow-controls {
            width: 100% !important;
            justify-content: space-between !important;
          }
          /* Switch to mobile energy flow layout */
          .ef-desktop { display: none !important; }
          .ef-mobile { display: block !important; }
          .consumption-controls {
            flex-direction: column;
            align-items: stretch !important;
            padding: 12px !important;
          }
          .controls-group {
            width: 100%;
            flex-direction: column;
          }
          .search-input,
          .period-select {
            width: 100% !important;
            min-width: auto !important;
          }
          .building-card {
            border-radius: 10px !important;
          }
          .meter-legend {
            padding: 8px !important;
            gap: 6px !important;
          }
          .chart-container {
            height: 280px !important;
          }
          .system-overview-items {
            gap: 12px !important;
          }
        }

        @media (max-width: 480px) {
          .dashboard-title {
            font-size: 20px !important;
            gap: 8px !important;
          }
          .dashboard-icon {
            width: 20px !important;
            height: 20px !important;
          }
          .hero-stats {
            grid-template-columns: 1fr !important;
          }
          .chart-container {
            height: 240px !important;
          }
        }
      `}</style>
    </div>
  );
}
