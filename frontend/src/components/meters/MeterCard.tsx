import { Edit2, Trash2, RefreshCw, Building, Archive, ArchiveRestore, TrendingUp, TrendingDown, Sun, Calculator, ShieldCheck, ShieldAlert, Waves } from 'lucide-react';
import { useTranslation } from '../../i18n';
import CardMenu from '../ui/CardMenu';
import InfoTip from '../ui/InfoTip';
import type { Meter, MeterReactive, User } from '../../types';
import { getMeterTypeLabel } from './utils/meterUtils';
import MeterConnectionStatus from './MeterConnectionStatus';

interface MeterCardProps {
    meter: Meter;
    users: User[];
    loxoneStatus: any;
    mqttStatus: any;
    mqttBrokerConnected?: boolean;
    smartmeStatus: any;
    udpStatus: any;
    modbusStatus: any;
    e3dcStatus?: any;
    onEdit: (meter: Meter) => void;
    onReplace: (meter: Meter) => void;
    onArchive: (meter: Meter) => void;
    onUnarchive: (meter: Meter) => void;
    onDelete: (meter: Meter) => void;
    onTariffBreakdown: (meter: Meter) => void;
}

export default function MeterCard({
    meter,
    users,
    loxoneStatus,
    mqttStatus,
    mqttBrokerConnected,
    smartmeStatus,
    udpStatus,
    modbusStatus,
    e3dcStatus,
    onEdit,
    onReplace,
    onArchive,
    onUnarchive,
    onDelete,
    onTariffBreakdown
}: MeterCardProps) {
    const { t } = useTranslation();

    // Meters are colour-coded by billing role:
    //   • virtual (computed)      → pink/red  (never a physical billing meter)
    //   • physical, MID-certified → green     (valid for billing)
    //   • physical, not certified → yellow    (monitoring only, e.g. a solar inverter)
    const isVirtual = meter.connection_type === 'virtual';
    const isNonMid = !isVirtual && meter.is_mid_certified === false;
    const isMid = !isVirtual && !isNonMid;

    // Data freshness — independent of the "Active" config flag and the billing
    // colour. A meter can be Active yet not actually reading (e.g. a Modbus
    // read timing out), so we surface whether real data is arriving. A
    // never-set timestamp parses to year 1 (renders as a nonsense local time),
    // so anything before 2000 counts as "never reported".
    // Until the first 15-minute value is stored, fall back to what the live
    // connection (MQTT / Modbus) already reports, so a freshly connected meter
    // does not show «Noch keine Daten» while values are arriving.
    const liveStatus = meter.connection_type === 'mqtt' ? mqttStatus?.[meter.id]
        : (meter.connection_type === 'modbus_tcp' || meter.connection_type === 'kostal') ? modbusStatus?.[meter.id] : undefined;
    const dbHasReading = !!meter.last_reading_time && new Date(meter.last_reading_time).getFullYear() > 2000;
    const liveOk = !!liveStatus?.is_connected && (liveStatus?.last_reading || 0) > 0
        && !!liveStatus?.last_update && new Date(liveStatus.last_update).getFullYear() > 2000;
    const shown = (!dbHasReading && liveOk)
        ? { ...meter, last_reading: liveStatus.last_reading, last_reading_export: liveStatus.last_reading_export || 0, last_reading_time: liveStatus.last_update }
        : meter;
    const lastTs = shown.last_reading_time;
    const hasReading = !!lastTs && new Date(lastTs).getFullYear() > 2000;
    const ageMinutes = hasReading ? (Date.now() - new Date(lastTs as string).getTime()) / 60000 : Infinity;
    // Meters poll every 15 min; flag as stale after ~2.5 missed cycles.
    const isStale = ageMinutes > 40;
    const timeAgo = (iso: string) => {
        const sec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
        if (sec < 60) return `${sec}s`;
        const min = Math.floor(sec / 60);
        if (min < 60) return `${min}m`;
        const hr = Math.floor(min / 60);
        if (hr < 24) return `${hr}h`;
        return `${Math.floor(hr / 24)}d`;
    };

    // Find linked user
    const linkedUser = meter.apartment_unit
        ? users.find(u =>
            u.building_id === meter.building_id &&
            u.apartment_unit === meter.apartment_unit &&
            u.is_active
        )
        : meter.user_id
            ? users.find(u => u.id === meter.user_id)
            : null;

    return (
        <div
            style={{
                background: isVirtual
                    ? 'linear-gradient(135deg, var(--tint-fdf2f8) 0%, var(--surface) 55%)'
                    : isNonMid
                        ? 'linear-gradient(135deg, var(--amber-50) 0%, var(--surface) 55%)'
                        : 'var(--surface)',
                borderRadius: '16px',
                padding: '24px',
                boxShadow: '0 4px 6px rgba(0,0,0,0.07)',
                border: isVirtual
                    ? '1px dashed #f472b6'
                    : isNonMid
                        ? '1px solid var(--amber-300)'
                        : '1px solid var(--neutral-150)',
                // Green accent strip down the left edge marks billing-valid meters.
                borderLeft: isMid ? '4px solid var(--green-500)' : undefined,
                position: 'relative',
                transition: 'all 0.2s ease',
                opacity: meter.is_archived ? 0.7 : 1,
                // Fill the grid cell so every card in the grid is the same height.
                height: '100%',
                display: 'flex',
                flexDirection: 'column',
                boxSizing: 'border-box'
            }}
            onMouseEnter={(e) => {
                e.currentTarget.style.boxShadow = '0 8px 12px rgba(0,0,0,0.12)';
                e.currentTarget.style.transform = 'translateY(-2px)';
            }}
            onMouseLeave={(e) => {
                e.currentTarget.style.boxShadow = '0 4px 6px rgba(0,0,0,0.07)';
                e.currentTarget.style.transform = 'translateY(0)';
            }}
        >
            {/* Actions: the shared "⋯" menu, same on every card */}
            <div style={{ position: 'absolute', top: '16px', right: '16px' }}>
                <CardMenu items={[
                    { key: 'edit', label: t('common.edit'), icon: <Edit2 size={15} />, onClick: () => onEdit(meter) },
                    { key: 'tariff', label: t('tariff.title') || 'Tariff Breakdown', icon: <Sun size={15} />, onClick: () => onTariffBreakdown(meter), hidden: meter.meter_type !== 'apartment_meter' },
                    { key: 'replace', label: t('meters.replaceMeter'), icon: <RefreshCw size={15} />, onClick: () => onReplace(meter), hidden: !!meter.is_archived },
                    { key: 'archive', label: t('meters.archiveMeter'), icon: <Archive size={15} />, onClick: () => onArchive(meter), hidden: !!meter.is_archived },
                    { key: 'unarchive', label: t('meters.unarchiveMeter'), icon: <ArchiveRestore size={15} />, onClick: () => onUnarchive(meter), hidden: !meter.is_archived },
                    { key: 'delete', label: t('common.delete'), icon: <Trash2 size={15} />, onClick: () => onDelete(meter), danger: true },
                ]} />
            </div>

            {/* Meter Info; the title leaves room for the ⋯ button. */}
            <div>
                <h3 style={{
                    paddingRight: '52px',
                    minHeight: '32px',
                    fontSize: '20px',
                    fontWeight: '600',
                    marginBottom: '6px',
                    color: 'var(--gray-800)',
                    lineHeight: '1.3'
                }}>
                    {meter.name}
                </h3>
                <p style={{
                    fontSize: '14px',
                    color: 'var(--gray-500)',
                    margin: 0
                }}>
                    {getMeterTypeLabel(meter.meter_type, t)}
                </p>

                {/* Virtual (computed) Badge */}
                {isVirtual && (
                    <div style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '6px',
                        padding: '4px 12px',
                        backgroundColor: 'var(--tint-fce7f3)',
                        border: '1px solid #f472b6',
                        borderRadius: '12px',
                        marginTop: '8px'
                    }}>
                        <Calculator size={14} color="#db2777" />
                        <span style={{ fontSize: '12px', fontWeight: '600', color: 'var(--pink-600)' }}>
                            {t('meters.virtualBadge')}
                        </span>
                        <InfoTip term="virtualMeter" size={12} />
                    </div>
                )}

                {/* MID-certified Badge (green) — billing-valid physical meter */}
                {isMid && (
                    <div style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '6px',
                        padding: '4px 12px',
                        backgroundColor: 'var(--green-100)',
                        border: '1px solid var(--green-300)',
                        borderRadius: '12px',
                        marginTop: '8px'
                    }}>
                        <ShieldCheck size={14} color="#16a34a" />
                        <span style={{ fontSize: '12px', fontWeight: '600', color: 'var(--green-600)' }}>
                            {t('meters.midBadge')}
                        </span>
                        <InfoTip term="mid" size={12} />
                    </div>
                )}

                {/* Not MID-certified Badge (yellow) — monitoring only, not for billing */}
                {isNonMid && (
                    <div style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '6px',
                        padding: '4px 12px',
                        backgroundColor: 'var(--amber-100)',
                        border: '1px solid var(--amber-300)',
                        borderRadius: '12px',
                        marginTop: '8px'
                    }}>
                        <ShieldAlert size={14} color="#d97706" />
                        <span style={{ fontSize: '12px', fontWeight: '600', color: 'var(--amber-600)' }}>
                            {t('meters.nonMidBadge')}
                        </span>
                        <InfoTip term="mid" size={12} />
                    </div>
                )}

                {/* Archived Badge */}
                {meter.is_archived && (
                    <div style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '6px',
                        padding: '4px 12px',
                        backgroundColor: 'var(--amber-100)',
                        border: '1px solid var(--amber-500)',
                        borderRadius: '12px',
                        marginTop: '8px'
                    }}>
                        <Archive size={14} color="#f59e0b" />
                        <span style={{ fontSize: '12px', fontWeight: '600', color: 'var(--amber-500)' }}>
                            {t('meters.archived')}
                            {meter.replaced_by_meter_id && (
                                <> - {t('meters.replacedBy')} #{meter.replaced_by_meter_id}</>
                            )}
                        </span>
                    </div>
                )}

                {meter.apartment_unit && (
                    <p style={{
                        fontSize: '13px',
                        color: 'var(--brand)',
                        margin: '4px 0 0 0',
                        fontWeight: '500',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '6px'
                    }}>
                        <Building size={14} />
                        {meter.apartment_unit}
                    </p>
                )}

                {linkedUser && (
                    <p style={{
                        fontSize: '12px',
                        color: 'var(--emerald-500)',
                        margin: '4px 0 0 0',
                        fontWeight: '500',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '6px'
                    }}>
                        <div style={{
                            width: '14px',
                            height: '14px',
                            borderRadius: '50%',
                            backgroundColor: 'var(--emerald-500)',
                            color: 'white',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            fontSize: '8px',
                            fontWeight: '600'
                        }}>
                            {linkedUser.first_name.charAt(0)}
                        </div>
                        {linkedUser.first_name} {linkedUser.last_name}
                    </p>
                )}
            </div>

            {/* Meter Details (pinned to the bottom so equal-height cards align) */}
            <div style={{ marginTop: 'auto', paddingTop: '20px', borderTop: '1px solid var(--gray-100)' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
                    <span style={{ fontSize: '13px', color: 'var(--gray-400)', fontWeight: '500' }}>
                        {t('meters.connection')}
                    </span>
                    <span style={{
                        fontSize: '13px',
                        fontWeight: '600',
                        color: 'var(--brand)',
                        textTransform: 'uppercase',
                        letterSpacing: '0.5px'
                    }}>
                        {meter.connection_type === 'loxone_api' ? t('meters.loxoneWebSocket') :
                            meter.connection_type === 'mqtt' ? 'MQTT' :
                                meter.connection_type === 'virtual' ? t('meters.virtualBadge') :
                                    meter.connection_type}
                    </span>
                </div>
                
                {/* Energy Readings */}
                {meter.meter_type === 'total_meter' ? (
                    /* Grid meters move energy both ways — show import + export. */
                    <div style={{
                        display: 'grid',
                        gridTemplateColumns: '1fr 1fr',
                        gap: '12px',
                        marginBottom: '12px'
                    }}>
                        {/* Import Energy */}
                        <div style={{
                            padding: '10px',
                            backgroundColor: 'var(--sky-50)',
                            borderRadius: '8px',
                            border: '1px solid var(--sky-100)'
                        }}>
                            <div style={{
                                display: 'flex',
                                alignItems: 'center',
                                gap: '6px',
                                marginBottom: '4px'
                            }}>
                                <TrendingUp size={14} style={{ color: 'var(--sky-600)' }} />
                                <span style={{ fontSize: '11px', color: 'var(--sky-700)', fontWeight: '600' }}>
                                    {t('meters.import')}
                                </span>
                            </div>
                            <div style={{ fontSize: '15px', fontWeight: '600', color: 'var(--gray-800)' }}>
                                {shown.last_reading ? `${shown.last_reading.toFixed(3)} kWh` : '-'}
                            </div>
                        </div>

                        {/* Export Energy */}
                        <div style={{
                            padding: '10px',
                            backgroundColor: 'var(--green-50)',
                            borderRadius: '8px',
                            border: '1px solid var(--green-100)'
                        }}>
                            <div style={{
                                display: 'flex',
                                alignItems: 'center',
                                gap: '6px',
                                marginBottom: '4px'
                            }}>
                                <TrendingDown size={14} style={{ color: 'var(--green-600)' }} />
                                <span style={{ fontSize: '11px', color: 'var(--green-700)', fontWeight: '600' }}>
                                    {t('meters.export')}
                                </span>
                            </div>
                            <div style={{ fontSize: '15px', fontWeight: '600', color: 'var(--gray-800)' }}>
                                {shown.last_reading_export ? `${shown.last_reading_export.toFixed(3)} kWh` : '0.000 kWh'}
                            </div>
                        </div>
                    </div>
                ) : meter.meter_type === 'solar_meter' ? (
                    /* Solar meters/inverters only produce energy — show production.
                       A bidirectional meter block stores production in the export
                       column (Mrd); a simple single-value meter (Mr) stores it in
                       last_reading. Fall back so both kinds show a value. */
                    <div style={{
                        padding: '10px',
                        backgroundColor: 'var(--green-50)',
                        borderRadius: '8px',
                        border: '1px solid var(--green-100)',
                        marginBottom: '12px'
                    }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '4px' }}>
                            <Sun size={14} style={{ color: 'var(--green-600)' }} />
                            <span style={{ fontSize: '11px', color: 'var(--green-700)', fontWeight: '600' }}>
                                {t('meters.production')}
                            </span>
                        </div>
                        <div style={{ fontSize: '15px', fontWeight: '600', color: 'var(--gray-800)' }}>
                            {(() => {
                                const production = shown.last_reading_export || shown.last_reading;
                                return production ? `${production.toFixed(3)} kWh` : '0.000 kWh';
                            })()}
                        </div>
                    </div>
                ) : (
                    /* Single reading display for other meter types */
                    <div style={{ marginBottom: '12px' }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                            <span style={{ fontSize: '13px', color: 'var(--gray-400)', fontWeight: '500' }}>
                                {t('meters.lastReading')}
                            </span>
                            <span style={{ fontSize: '15px', fontWeight: '600', color: 'var(--gray-800)' }}>
                                {shown.last_reading ? `${shown.last_reading.toFixed(3)} kWh` : '-'}
                            </span>
                        </div>
                    </div>
                )}
                
                {/* Data freshness — shows whether readings are actually arriving,
                    regardless of the Active flag. Hidden for inactive meters
                    (intentionally not collected). */}
                {meter.is_active && (
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
                        <span style={{ fontSize: '13px', color: 'var(--gray-400)', fontWeight: '500' }}>
                            {t('meters.lastUpdate')}
                        </span>
                        {(() => {
                            const color = !hasReading ? '#ef4444' : isStale ? '#d97706' : '#22c55e';
                            const bg = !hasReading ? 'rgba(239,68,68,0.1)' : isStale ? 'rgba(217,119,6,0.12)' : 'rgba(34,197,94,0.1)';
                            const text = !hasReading
                                ? t('meters.noDataYet')
                                : `${timeAgo(lastTs as string)} ${t('dashboard.ago')}`;
                            return (
                                <span style={{
                                    display: 'flex', alignItems: 'center', gap: '6px',
                                    padding: '4px 12px', borderRadius: '20px',
                                    fontSize: '12px', fontWeight: 600, color, backgroundColor: bg
                                }}>
                                    <span style={{ width: '8px', height: '8px', borderRadius: '50%', backgroundColor: color, display: 'inline-block' }} />
                                    {text}
                                </span>
                            );
                        })()}
                    </div>
                )}

                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span style={{ fontSize: '13px', color: 'var(--gray-400)', fontWeight: '500' }}>
                        {t('common.status')}
                    </span>
                    <span style={{
                        padding: '4px 12px',
                        borderRadius: '20px',
                        fontSize: '12px',
                        fontWeight: '600',
                        backgroundColor: meter.is_active ? 'rgba(34, 197, 94, 0.1)' : 'rgba(239, 68, 68, 0.1)',
                        color: meter.is_active ? 'var(--green-500)' : 'var(--red-500)'
                    }}>
                        {meter.is_active ? t('common.active') : t('common.inactive')}
                    </span>
                </div>
            </div>

            {/* Reactive power: only when the device sends it (info, not billing) */}
            {(() => {
                const st = meter.connection_type === 'mqtt' ? mqttStatus?.[meter.id]
                    : (meter.connection_type === 'modbus_tcp' ? modbusStatus?.[meter.id] : undefined);
                const r: MeterReactive | undefined = st?.reactive;
                if (!r) return null;
                const n = (v: number | undefined, d: number) => v === undefined ? '–' : v.toLocaleString('de-CH', { minimumFractionDigits: d, maximumFractionDigits: d });
                const row = (label: string, value: string) => (
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '13px', marginTop: '4px' }}>
                        <span style={{ color: 'var(--gray-500)' }}>{label}</span>
                        <span style={{ fontWeight: 600, color: 'var(--gray-800)', fontVariantNumeric: 'tabular-nums' }}>{value}</span>
                    </div>
                );
                return (
                    <div style={{ margin: '16px 0 12px', padding: '10px 12px', borderRadius: '10px', background: 'var(--gray-50)', border: '1px solid var(--gray-200)' }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '12px', fontWeight: 600, color: 'var(--gray-600)', textTransform: 'uppercase', letterSpacing: '0.03em' }}>
                            <Waves size={14} /> {t('meters.reactiveTitle')}
                        </div>
                        {r.q_in_kvar !== undefined && row(`${t('meters.reactivePower')} ${t('meters.reactiveIn')} / ${t('meters.reactiveOut')}`, `${n(r.q_in_kvar, 2)} / ${n(r.q_out_kvar, 2)} kvar`)}
                        {r.cos_phi !== undefined && row(`${t('meters.powerFactor')} cos φ`, n(r.cos_phi, 2))}
                        {r.e_in_kvarh !== undefined && row(`${t('meters.reactiveEnergy')} ${t('meters.reactiveIn')}`, `${n(r.e_in_kvarh, 1)} kvarh`)}
                        {r.e_out_kvarh !== undefined && row(`${t('meters.reactiveEnergy')} ${t('meters.reactiveOut')}`, `${n(r.e_out_kvarh, 1)} kvarh`)}
                        {((r.q_in_kvar || 0) > 100 || (r.q_out_kvar || 0) > 100) && (
                            <div style={{ marginTop: '6px', fontSize: '12px', color: '#d97706', lineHeight: 1.4 }}>{t('meters.reactiveImplausible')}</div>
                        )}
                    </div>
                );
            })()}

            {/* Connection Status */}
            <MeterConnectionStatus
                meter={meter}
                loxoneStatus={loxoneStatus}
                mqttStatus={mqttStatus}
                mqttBrokerConnected={mqttBrokerConnected}
                smartmeStatus={smartmeStatus}
                udpStatus={udpStatus}
                modbusStatus={modbusStatus}
                e3dcStatus={e3dcStatus}
            />
        </div>
    );
}