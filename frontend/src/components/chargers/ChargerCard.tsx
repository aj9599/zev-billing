import { Edit2, Trash2, Wifi, WifiOff, Battery, TrendingUp, Info, History, CreditCard, Sun, Zap, UserCheck, Lock } from 'lucide-react';
import type { Charger } from '../../types';
import type { LiveChargerData, LoxoneConnectionStatus, ZaptecConnectionStatus, GenericChargerConnectionStatus } from './hooks/useChargerStatus';
import { getPreset } from '../chargerPresets';
import { getStateDisplay } from './utils/chargerUtils';
import ChargerDetailModal from './ChargerDetailModal';

interface ChargerCardProps {
    charger: Charger;
    liveData?: LiveChargerData;
    loxoneStatus?: LoxoneConnectionStatus[number];
    zaptecStatus?: ZaptecConnectionStatus[number];
    udpChargerStatus?: GenericChargerConnectionStatus[number];
    mqttChargerStatus?: GenericChargerConnectionStatus[number];
    onEdit: () => void;
    onDelete: () => void;
    onSyncHistory?: () => void;
    onShowHistory?: () => void;
    isDetailOpen: boolean;
    onShowDetail: (show: boolean) => void;
    t: (key: string) => string;
}

export default function ChargerCard({
    charger,
    liveData,
    loxoneStatus,
    zaptecStatus,
    udpChargerStatus,
    mqttChargerStatus,
    onEdit,
    onDelete,
    onSyncHistory,
    onShowHistory,
    isDetailOpen,
    onShowDetail,
    t
}: ChargerCardProps) {
    const chargerPreset = getPreset(charger.preset);

    // Determine state
    const stateValue = charger.connection_type === 'zaptec_api'
        ? (zaptecStatus?.state_description ?
            (zaptecStatus.state_description === 'Unknown' ? '0' :
                zaptecStatus.state_description === 'Disconnected' ? '1' :
                    zaptecStatus.state_description === 'Waiting for Authorization' ? '2' :
                        zaptecStatus.state_description === 'Charging' ? '3' :
                            zaptecStatus.state_description === 'Finished Charging' ? '5' : '0')
            : liveData?.state ?? '0')
        : liveData?.state ?? '0';

    const stateDescription = charger.connection_type === 'loxone_api' ? liveData?.state_description : undefined;

    // Zaptec and E3/DC both report native numeric states (1/2/3/5).
    const numericState = charger.connection_type === 'zaptec_api' || charger.connection_type === 'e3dc_api';

    const isCharging = numericState
        ? stateValue === '3'
        : charger.connection_type === 'loxone_api'
            ? (stateDescription === 'Charging' || stateValue === '3')
            : stateValue === '67';

    const isCompleted = numericState
        ? stateValue === '5'
        : charger.connection_type === 'loxone_api'
            ? (stateValue === '5' || stateDescription === 'Complete')
            : false;

    const isAwaitingStart = numericState
        ? stateValue === '2'
        : charger.connection_type === 'loxone_api'
            ? false
            : stateValue === '66';

    const isDisconnected = numericState
        ? stateValue === '1'
        : charger.connection_type === 'loxone_api'
            ? (stateDescription === 'Disconnected' || stateValue === '1')
            : stateValue === '50';

    const totalEnergy = charger.connection_type === 'zaptec_api'
        ? (zaptecStatus?.last_reading ?? liveData?.total_energy ?? 0)
        : charger.connection_type === 'loxone_api'
            ? (loxoneStatus?.last_reading ?? liveData?.total_energy ?? 0)
            : (liveData?.total_energy ?? 0);

    const sessionEnergy = charger.connection_type === 'zaptec_api'
        ? (isAwaitingStart ? 0 : (zaptecStatus?.session_energy ?? zaptecStatus?.live_session?.energy ?? liveData?.session_energy ?? 0))
        : (liveData?.session_energy ?? 0);

    const currentPowerKW = charger.connection_type === 'zaptec_api'
        ? (zaptecStatus?.current_power_kw ?? liveData?.current_power_kw ?? 0)
        : (liveData?.current_power_kw ?? 0);

    const isOnline = charger.connection_type === 'zaptec_api'
        ? (zaptecStatus?.is_online ?? liveData?.is_online ?? false)
        : charger.connection_type === 'loxone_api'
            ? (loxoneStatus?.is_connected ?? liveData?.is_online ?? false)
            : charger.connection_type === 'udp'
                ? (udpChargerStatus?.is_connected ?? false)
                : charger.connection_type === 'mqtt'
                    ? (mqttChargerStatus?.is_connected ?? false)
                    : charger.connection_type === 'e3dc_api'
                        ? (liveData?.is_online ?? false)
                        : false;

    // Zaptec "finished" (5) while the car is still plugged in with an open
    // session: charging is paused or the car is full, but the session is the
    // current one, not a past one.
    const sessionOpen = charger.connection_type === 'zaptec_api' && isCompleted
        && !!(zaptecStatus?.session_open ?? liveData?.session_open);
    const stateDisplay = sessionOpen ? t('chargers.state.connectedPaused') : getStateDisplay(charger, stateValue, t);

    // Power gauge
    const powerPercentage = currentPowerKW ? Math.min((currentPowerKW / 22) * 100, 100) : 0;
    const circleSize = 88;
    const strokeWidth = 8;
    const radius = (circleSize - strokeWidth) / 2;
    const circumference = 2 * Math.PI * radius;
    const strokeDashoffset = circumference - (powerPercentage / 100) * circumference;

    // Colors by state
    const accentColor = isCharging ? '#22c55e' : isCompleted ? '#3b82f6' : isAwaitingStart ? '#fbbf24' : '#9ca3af';
    const accentBg = isCharging ? 'var(--tint-d1fae5)' : isCompleted ? 'var(--tint-dbeafe)' : isAwaitingStart ? 'var(--tint-fef3c7)' : 'var(--tint-f3f4f6)';
    const accentText = isCharging ? '#059669' : isCompleted ? '#2563eb' : isAwaitingStart ? '#d97706' : '#6b7280';

    // RFID of the card on the active session (E3/DC). Empty until a card is read.
    const isE3dc = charger.connection_type === 'e3dc_api';
    const rfid = liveData?.rfid;

    // E3/DC reports the session's solar vs grid split from its own accounting
    // (the same basis as mode_based billing). Shown as current or last session.
    const sessionSolar = liveData?.session_solar_kwh ?? 0;
    const sessionGrid = liveData?.session_grid_kwh ?? 0;
    const hasSessionSplit = isE3dc && (sessionSolar > 0 || sessionGrid > 0);

    // Status text. For E3/DC "awaiting start" (vehicle connected, state 2) there is
    // no separate authorization step: once a card has been read the vehicle is
    // simply connected; only when no card is present yet is it "waiting for auth".
    const statusText = isCharging ? t('chargers.status.chargingInProgress')
        : sessionOpen ? t('chargers.status.connectedNotCharging')
        : isCompleted ? t('chargers.status.chargingFinished')
            : isAwaitingStart
                ? (isE3dc && rfid ? t('chargers.status.vehicleConnected') : t('chargers.status.waitingForAuth'))
                : isDisconnected ? t('chargers.status.noCarConnected')
                    : t('chargers.status.ready');

    // Release gate (Loxone Privat/Geschäftlich) for Zaptec: who is charging / waiting.
    const release = charger.connection_type === 'zaptec_api' ? zaptecStatus?.release : undefined;
    const releaseUser = release?.released ? (release.user_name || release.token) : '';
    const releaseWaiting = !!(release?.enabled && release?.waiting);

    // Last session energy for display
    const lastSessionEnergy = liveData?.last_session_energy;
    const displaySessionEnergy = sessionEnergy > 0 ? sessionEnergy : (lastSessionEnergy ?? 0);

    return (
        <>
            <div
                className="charger-card"
                style={{
                    backgroundColor: 'var(--surface)',
                    borderRadius: '20px',
                    padding: '20px',
                    boxShadow: '0 2px 8px rgba(0,0,0,0.06)',
                    border: isCharging ? `2px solid ${accentColor}` : '1px solid var(--gray-200)',
                    position: 'relative',
                    transition: 'all 0.2s ease',
                    // Fill the grid cell so every charger card is the same height.
                    height: '100%',
                    display: 'flex',
                    flexDirection: 'column',
                    boxSizing: 'border-box',
                }}
                onMouseEnter={(e) => {
                    e.currentTarget.style.boxShadow = '0 6px 16px rgba(0,0,0,0.1)';
                    e.currentTarget.style.transform = 'translateY(-1px)';
                    e.currentTarget.style.zIndex = '10';
                }}
                onMouseLeave={(e) => {
                    e.currentTarget.style.boxShadow = '0 2px 8px rgba(0,0,0,0.06)';
                    e.currentTarget.style.transform = 'translateY(0)';
                    e.currentTarget.style.zIndex = '1';
                }}
            >
                {isCharging && (
                    <style dangerouslySetInnerHTML={{ __html: `
                        @keyframes chargingPulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.7; } }
                        @keyframes ringPulse { 0% { transform: scale(0.9); opacity: 0.3; } 70% { transform: scale(1.2); opacity: 0; } 100% { opacity: 0; } }
                    `}} />
                )}

                {/* Top Row: Name + Badge + Actions */}
                <div style={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between', marginBottom: '12px' }}>
                    <div style={{ flex: 1, minWidth: 0, paddingRight: '8px' }}>
                        <h3 style={{
                            fontSize: '17px', fontWeight: '600', color: 'var(--gray-800)',
                            margin: '0 0 2px 0', lineHeight: '1.3',
                            overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap'
                        }}>
                            {charger.name}
                        </h3>
                        <p style={{ fontSize: '12px', color: 'var(--gray-400)', margin: 0 }}>
                            {chargerPreset.label}
                        </p>
                    </div>

                    <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexShrink: 0 }}>
                        <span style={{
                            padding: '4px 10px', borderRadius: '8px',
                            fontSize: '11px', fontWeight: '700',
                            backgroundColor: accentBg, color: accentText,
                            textTransform: 'uppercase', letterSpacing: '0.3px',
                            border: `1.5px solid ${accentColor}`,
                            animation: isCharging ? 'chargingPulse 2s ease-in-out infinite' : 'none'
                        }}>
                            {stateDisplay}
                        </span>
                        {charger.connection_type === 'zaptec_api' && onSyncHistory && (
                            <button onClick={onSyncHistory} title={t('chargers.syncZaptecHistory')} style={{
                                width: '28px', height: '28px', borderRadius: '8px', border: 'none',
                                backgroundColor: 'rgba(168,85,247,0.08)', color: 'var(--purple-500)',
                                display: 'flex', alignItems: 'center', justifyContent: 'center',
                                cursor: 'pointer', transition: 'all 0.15s', flexShrink: 0
                            }}
                                onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'rgba(168,85,247,0.15)'; }}
                                onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'rgba(168,85,247,0.08)'; }}
                            >
                                <History size={13} />
                            </button>
                        )}
                        {charger.connection_type === 'zaptec_api' && onShowHistory && (
                            <button onClick={onShowHistory} title={t('chargers.assign.title')} style={{
                                width: '28px', height: '28px', borderRadius: '8px', border: 'none',
                                backgroundColor: 'rgba(124,58,237,0.08)', color: 'var(--violet-600)',
                                display: 'flex', alignItems: 'center', justifyContent: 'center',
                                cursor: 'pointer', transition: 'all 0.15s', flexShrink: 0
                            }}
                                onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'rgba(124,58,237,0.15)'; }}
                                onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'rgba(124,58,237,0.08)'; }}
                            >
                                <UserCheck size={13} />
                            </button>
                        )}
                        {charger.connection_type === 'e3dc_api' && onShowHistory && (
                            <button onClick={onShowHistory} title={t('chargers.chargingHistory')} style={{
                                width: '28px', height: '28px', borderRadius: '8px', border: 'none',
                                backgroundColor: 'rgba(245,158,11,0.1)', color: 'var(--amber-600)',
                                display: 'flex', alignItems: 'center', justifyContent: 'center',
                                cursor: 'pointer', transition: 'all 0.15s', flexShrink: 0
                            }}
                                onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'rgba(245,158,11,0.2)'; }}
                                onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'rgba(245,158,11,0.1)'; }}
                            >
                                <History size={13} />
                            </button>
                        )}
                        <button onClick={onEdit} title={t('common.edit')} style={{
                            width: '28px', height: '28px', borderRadius: '8px', border: 'none',
                            backgroundColor: 'rgba(59,130,246,0.08)', color: 'var(--blue-500)',
                            display: 'flex', alignItems: 'center', justifyContent: 'center',
                            cursor: 'pointer', transition: 'all 0.15s', flexShrink: 0
                        }}
                            onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'rgba(59,130,246,0.15)'; }}
                            onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'rgba(59,130,246,0.08)'; }}
                        >
                            <Edit2 size={13} />
                        </button>
                        <button onClick={onDelete} title={t('common.delete')} style={{
                            width: '28px', height: '28px', borderRadius: '8px', border: 'none',
                            backgroundColor: 'rgba(239,68,68,0.08)', color: 'var(--red-500)',
                            display: 'flex', alignItems: 'center', justifyContent: 'center',
                            cursor: 'pointer', transition: 'all 0.15s', flexShrink: 0
                        }}
                            onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'rgba(239,68,68,0.15)'; }}
                            onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'rgba(239,68,68,0.08)'; }}
                        >
                            <Trash2 size={13} />
                        </button>
                    </div>
                </div>

                {/* Status text */}
                <p style={{ fontSize: '13px', color: 'var(--gray-500)', margin: '0 0 14px 0' }}>
                    {statusText}
                </p>

                {/* Main content: Gauge + Energy */}
                <div style={{
                    display: 'flex', alignItems: 'center', gap: '16px',
                    padding: '16px', backgroundColor: 'var(--gray-50)',
                    borderRadius: '14px', border: '1px solid var(--neutral-150)'
                }}>
                    {/* Compact Power Gauge */}
                    <div style={{
                        position: 'relative', width: circleSize, height: circleSize,
                        display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0
                    }}>
                        {isCharging && (
                            <div style={{
                                position: 'absolute', inset: -6, borderRadius: '999px',
                                border: `1px solid ${accentColor}`,
                                animation: 'ringPulse 1.6s ease-out infinite'
                            }} />
                        )}
                        <svg width={circleSize} height={circleSize} style={{ transform: 'rotate(-90deg)' }}>
                            <circle cx={circleSize/2} cy={circleSize/2} r={radius}
                                stroke="rgba(209,213,219,0.4)" strokeWidth={strokeWidth} fill="transparent" />
                            <circle cx={circleSize/2} cy={circleSize/2} r={radius}
                                stroke={accentColor} strokeWidth={strokeWidth} fill="transparent"
                                strokeDasharray={circumference} strokeDashoffset={strokeDashoffset}
                                strokeLinecap="round"
                                style={{
                                    transition: 'stroke-dashoffset 0.5s ease, stroke 0.3s ease',
                                    filter: isCharging ? `drop-shadow(0 0 8px ${accentColor})` : 'none'
                                }} />
                        </svg>
                        <div style={{
                            position: 'absolute', display: 'flex', flexDirection: 'column',
                            alignItems: 'center', justifyContent: 'center'
                        }}>
                            <span style={{ fontSize: '22px', fontWeight: '700', color: accentText }}>
                                {currentPowerKW.toFixed(1)}
                            </span>
                            <span style={{ fontSize: '11px', color: accentText, fontWeight: '600' }}>kW</span>
                        </div>
                    </div>

                    {/* Energy Info */}
                    <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '10px', minWidth: 0 }}>
                        {totalEnergy > 0 && (
                            <div>
                                <div style={{ display: 'flex', alignItems: 'center', gap: '5px', marginBottom: '2px' }}>
                                    <Battery size={13} color="#0284c7" />
                                    <span style={{ fontSize: '11px', color: 'var(--sky-700)', fontWeight: '600', textTransform: 'uppercase', letterSpacing: '0.3px' }}>
                                        {t('chargers.energy.total')}
                                    </span>
                                </div>
                                <span style={{ fontSize: '19px', fontWeight: '700', color: 'var(--gray-800)' }}>
                                    {totalEnergy.toFixed(3)} <span style={{ fontSize: '13px', fontWeight: '600', color: 'var(--gray-400)' }}>kWh</span>
                                </span>
                            </div>
                        )}

                        {displaySessionEnergy > 0 && (
                            <div>
                                <div style={{ display: 'flex', alignItems: 'center', gap: '5px', marginBottom: '2px' }}>
                                    <TrendingUp size={13} color={isCharging ? '#16a34a' : '#64748b'} />
                                    <span style={{ fontSize: '11px', color: isCharging ? 'var(--green-700)' : 'var(--slate-500)', fontWeight: '600', textTransform: 'uppercase', letterSpacing: '0.3px' }}>
                                        {isCharging || sessionOpen ? t('chargers.energy.currentSession') : t('chargers.energy.lastSession')}
                                    </span>
                                </div>
                                <span style={{ fontSize: '16px', fontWeight: '700', color: isCharging ? 'var(--green-600)' : 'var(--gray-700)' }}>
                                    {displaySessionEnergy.toFixed(3)} <span style={{ fontSize: '12px', fontWeight: '600', color: 'var(--gray-400)' }}>kWh</span>
                                </span>
                            </div>
                        )}

                        {hasSessionSplit && (
                            <div style={{ display: 'flex', gap: '8px', flexWrap: 'wrap' }}>
                                <span style={{
                                    display: 'flex', alignItems: 'center', gap: '4px',
                                    padding: '3px 8px', borderRadius: '7px',
                                    backgroundColor: 'rgba(245,158,11,0.12)', color: 'var(--amber-700)',
                                    fontSize: '11px', fontWeight: '700'
                                }}>
                                    <Sun size={12} color="#f59e0b" />
                                    {t('chargers.session.solar')} {sessionSolar.toFixed(2)} kWh
                                </span>
                                <span style={{
                                    display: 'flex', alignItems: 'center', gap: '4px',
                                    padding: '3px 8px', borderRadius: '7px',
                                    backgroundColor: 'rgba(100,116,139,0.12)', color: 'var(--slate-600)',
                                    fontSize: '11px', fontWeight: '700'
                                }}>
                                    <Zap size={12} color="#64748b" />
                                    {t('chargers.session.grid')} {sessionGrid.toFixed(2)} kWh
                                </span>
                            </div>
                        )}

                        {rfid && (
                            <div style={{ display: 'flex', alignItems: 'center', gap: '5px', minWidth: 0 }}>
                                <CreditCard size={13} color="#7c3aed" style={{ flexShrink: 0 }} />
                                <span style={{ fontSize: '11px', color: 'var(--violet-600)', fontWeight: '600', textTransform: 'uppercase', letterSpacing: '0.3px', flexShrink: 0 }}>
                                    {t('chargers.rfidTag')}:
                                </span>
                                <span style={{
                                    fontSize: '12px', fontWeight: '700', color: 'var(--violet-800)',
                                    fontFamily: 'monospace', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap'
                                }} title={rfid}>
                                    {rfid}
                                </span>
                            </div>
                        )}

                        {releaseUser && (
                            <div style={{ display: 'flex', alignItems: 'center', gap: '5px', minWidth: 0 }}>
                                <UserCheck size={13} color="#7c3aed" style={{ flexShrink: 0 }} />
                                <span style={{ fontSize: '11px', color: 'var(--violet-600)', fontWeight: '600', textTransform: 'uppercase', letterSpacing: '0.3px', flexShrink: 0 }}>
                                    {t('chargers.release.activeUser')}:
                                </span>
                                <span style={{
                                    fontSize: '12px', fontWeight: '700', color: 'var(--violet-800)',
                                    overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap'
                                }} title={release?.token}>
                                    {releaseUser}
                                </span>
                            </div>
                        )}

                        {releaseWaiting && (
                            <div style={{
                                display: 'flex', alignItems: 'center', gap: '6px',
                                padding: '6px 10px', backgroundColor: 'rgba(251,191,36,0.1)',
                                borderRadius: '8px', border: '1px solid rgba(251,191,36,0.25)',
                                fontSize: '11px', fontWeight: '600', color: 'var(--amber-600)'
                            }}>
                                <Lock size={12} /> {t('chargers.release.waiting')}
                            </div>
                        )}

                        {isAwaitingStart && sessionEnergy === 0 && !rfid && !release?.enabled && (
                            <div style={{
                                padding: '6px 10px', backgroundColor: 'rgba(251,191,36,0.1)',
                                borderRadius: '8px', border: '1px solid rgba(251,191,36,0.25)',
                                fontSize: '11px', fontWeight: '600', color: 'var(--amber-600)'
                            }}>
                                {t('chargers.status.scanRFID')}
                            </div>
                        )}
                    </div>
                </div>

                {/* Footer: Connection + Details button (pinned to bottom for equal-height cards) */}
                <div style={{
                    display: 'flex', alignItems: 'center', justifyContent: 'space-between',
                    marginTop: 'auto', paddingTop: '12px', borderTop: '1px solid var(--gray-100)'
                }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
                        {isOnline ? <Wifi size={14} color="#22c55e" /> : <WifiOff size={14} color="#ef4444" />}
                        <span style={{ fontSize: '12px', fontWeight: '500', color: isOnline ? 'var(--green-500)' : 'var(--red-500)' }}>
                            {isOnline ? t('chargers.status.online') : t('chargers.status.offline')}
                        </span>
                        <span style={{ fontSize: '11px', color: 'var(--gray-300)' }}>|</span>
                        <span style={{ fontSize: '11px', color: 'var(--gray-400)' }}>
                            {charger.connection_type === 'loxone_api' ? 'Loxone' :
                                charger.connection_type === 'zaptec_api' ? 'Zaptec' :
                                    charger.connection_type === 'udp' ? 'UDP' : charger.connection_type}
                        </span>
                    </div>

                    <button
                        onClick={() => onShowDetail(!isDetailOpen)}
                        style={{
                            display: 'flex', alignItems: 'center', gap: '5px',
                            padding: '5px 12px', borderRadius: '8px',
                            border: '1px solid var(--gray-200)', backgroundColor: 'var(--surface)',
                            fontSize: '12px', fontWeight: '500', color: 'var(--gray-500)',
                            cursor: 'pointer', transition: 'all 0.15s'
                        }}
                        onMouseEnter={(e) => {
                            e.currentTarget.style.backgroundColor = 'var(--gray-50)';
                            e.currentTarget.style.borderColor = 'var(--gray-300)';
                            e.currentTarget.style.color = 'var(--gray-700)';
                        }}
                        onMouseLeave={(e) => {
                            e.currentTarget.style.backgroundColor = 'var(--surface)';
                            e.currentTarget.style.borderColor = 'var(--gray-200)';
                            e.currentTarget.style.color = 'var(--gray-500)';
                        }}
                    >
                        <Info size={13} />
                        {t('chargers.details') || 'Details'}
                    </button>
                </div>
            </div>

            {isDetailOpen && (
                <ChargerDetailModal
                    charger={charger}
                    liveData={liveData}
                    loxoneStatus={loxoneStatus}
                    zaptecStatus={zaptecStatus}
                    onClose={() => onShowDetail(false)}
                    t={t}
                />
            )}
        </>
    );
}
