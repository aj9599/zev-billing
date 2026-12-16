import { useState, useEffect } from 'react';
import { X, Info, AlertCircle, Wifi, Rss, Cloud, Zap, Check, Plus, Trash2, Calculator, Cable, ShieldCheck } from 'lucide-react';
import { useTranslation } from '../../i18n';
import InfoTip from '../ui/InfoTip';
import type { Meter, Building, User, LoxoneControl, SmartMeDevice, MeterLiveReading } from '../../types';
import { api } from '../../api/client';
import { pollWhileVisible } from '../../utils/polling';
import LoxoneDiscovery from '../LoxoneDiscovery';
import SmartMeDiscovery from '../SmartMeDiscovery';
import ProfilePicker, { usePresetActive } from '../connections/ProfilePicker';
import MqttFieldMapping from './MqttFieldMapping';
import type { MqttFieldMap } from './hooks/useMeterForm';

interface ConnectionConfig {
    profile_id?: number;
    endpoint?: string;
    power_field?: string;
    ip_address?: string;
    port?: number;
    register_address?: number;
    register_count?: number;
    unit_id?: number;
    function_code?: number;
    data_type?: string;
    scale?: number; // multiplier for raw Modbus values (Kostal: 0.001 Wh→kWh)
    has_export_register?: boolean;
    export_register_address?: number;
    has_power_register?: boolean;
    power_register_address?: number;
    power_export_register_address?: number;
    power_scale?: number;
    listen_port?: number;
    data_key?: string;
    loxone_host?: string;
    loxone_mac_address?: string;
    loxone_connection_mode?: 'local' | 'remote';
    loxone_username?: string;
    loxone_password?: string;
    loxone_device_id?: string;
    loxone_mode?: 'meter_block' | 'energy_meter_block' | 'virtual_output_dual' | 'virtual_output_single' | 'battery_block';
    loxone_export_device_id?: string;
    mqtt_topic?: string;
    mqtt_broker?: string;
    mqtt_port?: number;
    mqtt_username?: string;
    mqtt_password?: string;
    mqtt_qos?: number;
    mqtt_fields?: MqttFieldMap;
    has_reactive_registers?: boolean;
    reactive_power_in_address?: number;
    reactive_power_out_address?: number;
    reactive_energy_in_address?: number;
    reactive_energy_out_address?: number;
    // Smart-me configuration
    auth_type?: 'basic' | 'apikey' | 'oauth';
    username?: string;
    password?: string;
    api_key?: string;
    client_id?: string;
    client_secret?: string;
    device_id?: string;
    serial?: string; // Smart-me serial number (backup identifier)
    // Virtual (computed) meter: combine other meters with +/- and a chosen channel
    virtual_sources?: { meter_id: number; op: '+' | '-'; field?: 'import' | 'export' }[];
    virtual_mode?: 'power' | 'energy';
    // E3/DC EMS metering (Modbus read-only, or RSCP)
    e3dc_protocol?: 'modbus' | 'rscp';
    e3dc_host?: string;
    e3dc_port?: number;
    e3dc_unit_id?: number;
    e3dc_user?: string;
    e3dc_password?: string;
    e3dc_rscp_key?: string;
    e3dc_value?: string;
    e3dc_external_power?: boolean;
}

interface MeterFormModalProps {
    editingMeter: Meter | null;
    formData: Partial<Meter>;
    connectionConfig: ConnectionConfig;
    buildings: Building[];
    users: User[];
    meters: Meter[];
    isTestingConnection: boolean;
    onSubmit: (e: React.FormEvent) => Promise<void>;
    onCancel: () => void;
    onFormDataChange: (data: Partial<Meter>) => void;
    onConnectionConfigChange: (config: ConnectionConfig) => void;
    onConnectionTypeChange: (connectionType: string, meterName: string, buildingName?: string, apartmentUnit?: string) => void;
    onNameChange: (name: string, connectionType: string, buildingName?: string, apartmentUnit?: string) => void;
    onShowInstructions: () => void;
    onTestConnection: () => Promise<void>;
}

// Focus/blur handlers for themed inputs
const focusHandler = (e: React.FocusEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    e.target.style.borderColor = 'var(--brand)';
    e.target.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)';
};
const blurHandler = (e: React.FocusEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
    e.target.style.borderColor = 'var(--gray-200)';
    e.target.style.boxShadow = 'none';
};

const inputStyle = (isMobile: boolean, mono?: boolean): React.CSSProperties => ({
    width: '100%',
    padding: '10px 12px',
    border: '1px solid #e5e7eb',
    borderRadius: '8px',
    fontSize: isMobile ? '16px' : '14px',
    transition: 'border-color 0.2s, box-shadow 0.2s',
    outline: 'none',
    backgroundColor: 'var(--surface)',
    ...(mono ? { fontFamily: 'monospace' } : {})
});

const labelStyle: React.CSSProperties = {
    display: 'block',
    marginBottom: '6px',
    fontWeight: '600',
    fontSize: '13px',
    color: 'var(--gray-700)'
};

// Format a signed power value (W) for the virtual-meter live preview:
// + = consumption/import, − = production/feed-in.
function fmtSignedW(w: number): string {
    const sign = w > 0 ? '+' : w < 0 ? '−' : '';
    const a = Math.abs(w);
    if (a >= 1000) return `${sign}${(a / 1000).toFixed(2)} kW`;
    return `${sign}${a.toFixed(0)} W`;
}

// Colour for a signed power value: production/feed-in green, consumption blue,
// ~zero grey, offline grey.
function signedPowerColor(w: number, online: boolean): string {
    if (!online) return '#9ca3af';
    if (Math.abs(w) < 1) return '#6b7280';
    return w < 0 ? '#10b981' : '#2563eb';
}

const helpTextStyle: React.CSSProperties = {
    fontSize: '11px',
    color: 'var(--gray-400)',
    marginTop: '4px',
    lineHeight: '1.4'
};

// Custom checkbox component
function CustomCheckbox({ checked, onChange, label }: { checked: boolean; onChange: (checked: boolean) => void; label: string }) {
    return (
        <label style={{ display: 'flex', alignItems: 'center', gap: '10px', cursor: 'pointer' }}>
            <div
                onClick={(e) => { e.preventDefault(); onChange(!checked); }}
                style={{
                    width: '20px',
                    height: '20px',
                    borderRadius: '6px',
                    border: checked ? '2px solid var(--brand)' : '2px solid var(--gray-300)',
                    backgroundColor: checked ? 'var(--brand)' : 'var(--surface)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    transition: 'all 0.2s',
                    flexShrink: 0,
                    cursor: 'pointer'
                }}
            >
                {checked && <Check size={14} color="white" strokeWidth={3} />}
            </div>
            <span style={{ fontWeight: '500', fontSize: '14px', color: 'var(--gray-700)' }}>{label}</span>
        </label>
    );
}

export default function MeterFormModal({
    editingMeter,
    formData,
    connectionConfig,
    buildings,
    users,
    meters,
    isTestingConnection,
    onSubmit,
    onCancel,
    onFormDataChange,
    onConnectionConfigChange,
    onConnectionTypeChange,
    onNameChange,
    onShowInstructions,
    onTestConnection
}: MeterFormModalProps) {
    const { t } = useTranslation();
    const [isMobile, setIsMobile] = useState(window.innerWidth < 768);
    // Linked to a preset: host, user and password come from it, the fields are hidden.
    const viaPreset = usePresetActive(formData.connection_type || '', connectionConfig as any);
    // Discovered Loxone controls (auto-discovery picker). Config-only, never billing.
    const [loxoneControls, setLoxoneControls] = useState<LoxoneControl[]>([]);
    // Discovered Smart-me devices (auto-discovery picker). Config-only, never billing.
    const [smartmeDevices, setSmartmeDevices] = useState<SmartMeDevice[]>([]);
    // Live power per meter (id → signed W), polled while editing a virtual meter so
    // the user can verify each source's flow direction. Config-only, never billing.
    const [liveMeters, setLiveMeters] = useState<Record<number, MeterLiveReading>>({});

    useEffect(() => {
        const handleResize = () => setIsMobile(window.innerWidth < 768);
        window.addEventListener('resize', handleResize);
        return () => window.removeEventListener('resize', handleResize);
    }, []);

    // Poll live meter readings while configuring a virtual meter.
    useEffect(() => {
        if (formData.connection_type !== 'virtual') return;
        const load = async () => {
            try {
                const rows = await api.getLiveMeters(0);
                const map: Record<number, MeterLiveReading> = {};
                rows.forEach(r => { map[r.meter_id] = r; });
                setLiveMeters(map);
            } catch {
                // Live preview is best-effort; ignore transient errors.
            }
        };
        load();
        return pollWhileVisible(load, 10000);
    }, [formData.connection_type]);

    // Helper to check if meter type supports export
    const supportsExport = formData.meter_type === 'total_meter' || formData.meter_type === 'solar_meter';
    const isBattery = formData.meter_type === 'battery_meter';

    // Default Loxone mode for the current meter type.
    const defaultLoxoneMode = isBattery ? 'battery_block' : supportsExport ? 'meter_block' : 'energy_meter_block';

    // Helper to get available modes for current meter type
    const getAvailableModes = () => {
        if (isBattery) {
            return [
                { value: 'battery_block', label: t('meters.loxoneModeBatteryBlock') }
            ];
        } else if (supportsExport) {
            return [
                { value: 'meter_block', label: t('meters.loxoneModeMeterBlock') },
                { value: 'virtual_output_dual', label: t('meters.loxoneModeVirtualOutputDual') }
            ];
        } else {
            return [
                { value: 'energy_meter_block', label: t('meters.loxoneModeEnergyMeterBlock') },
                { value: 'virtual_output_single', label: t('meters.loxoneModeVirtualOutputSingle') }
            ];
        }
    };

    // Keep the Loxone mode valid for the chosen meter type. Switching to/from a
    // battery meter (whose only mode is battery_block) must not leave a stale
    // mode like meter_block in the config — the backend keys SoC parsing off it.
    useEffect(() => {
        if (formData.connection_type !== 'loxone_api') return;
        const valid = getAvailableModes().map(m => m.value);
        if (connectionConfig.loxone_mode && !valid.includes(connectionConfig.loxone_mode)) {
            onConnectionConfigChange({ ...connectionConfig, loxone_mode: defaultLoxoneMode as any });
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [formData.meter_type, formData.connection_type]);

    const meterTypes = [
        { value: 'total_meter', label: t('meters.totalMeter') },
        { value: 'solar_meter', label: t('meters.solarMeter') },
        { value: 'apartment_meter', label: t('meters.apartmentMeter') },
        { value: 'battery_meter', label: t('meters.batteryMeter') },
        { value: 'house_meter', label: t('meters.houseMeter') },
        { value: 'heating_meter', label: t('meters.heatingMeter') },
        { value: 'other', label: t('meters.other') }
    ];

    const deviceTypes = [
        { value: 'generic', label: t('meters.deviceTypes.generic') },
        { value: 'whatwatt-go', label: t('meters.deviceTypes.whatwattGo') },
        { value: 'shelly-3em', label: t('meters.deviceTypes.shelly3em') },
        { value: 'shelly-em', label: t('meters.deviceTypes.shellyEm') },
        { value: 'shelly-2pm', label: t('meters.deviceTypes.shelly2pm') },
        { value: 'custom', label: t('meters.deviceTypes.custom') }
    ];

    // Media switched off in Settings › Verbindungen are hidden from the type
    // menu, except the one this meter already uses.
    const [disabledMedia, setDisabledMedia] = useState<string[]>([]);
    useEffect(() => { api.getDisabledMedia().then(setDisabledMedia).catch(() => {}); }, []);
    const showMedia = (type: string) => !disabledMedia.includes(type) || formData.connection_type === type;

    const handleNameChange = (name: string) => {
        const building = buildings.find(b => b.id === formData.building_id);
        onNameChange(name, formData.connection_type || 'loxone_api', building?.name, formData.apartment_unit);
    };

    const handleConnectionTypeChange = (connectionType: string) => {
        onFormDataChange({ ...formData, connection_type: connectionType });
        // Seed Kostal-specific Modbus defaults (port 1502, unit 71, Wh→kWh scale)
        // so the form doesn't carry over the generic Modbus TCP defaults (502/1).
        if (connectionType === 'kostal') {
            onConnectionConfigChange({
                ...connectionConfig,
                port: 1502,
                unit_id: 71,
                scale: 0.001
            });
        }
        // Auto-generate MQTT topic when switching to MQTT
        if (connectionType === 'mqtt' && formData.name) {
            const building = buildings.find(b => b.id === formData.building_id);
            onConnectionTypeChange(connectionType, formData.name, building?.name, formData.apartment_unit);
        }
    };

    const handleDeviceTypeChange = (deviceType: string) => {
        console.log('Device type changed to:', deviceType);
        onFormDataChange({ ...formData, device_type: deviceType });
    };

    return (
        <>
        {/* Backdrop */}
        <div style={{
            position: 'fixed',
            top: 0,
            left: 0,
            right: 0,
            bottom: 0,
            backgroundColor: 'rgba(0,0,0,0.4)',
            backdropFilter: 'blur(4px)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            zIndex: 1000,
            padding: '15px',
            animation: 'mfm-fadeIn 0.2s ease-out'
        }}>
            <div style={{
                backgroundColor: 'var(--surface)',
                borderRadius: '16px',
                width: '90%',
                maxWidth: '700px',
                maxHeight: '90vh',
                display: 'flex',
                flexDirection: 'column',
                overflow: 'hidden',
                boxShadow: '0 25px 50px rgba(0,0,0,0.15)',
                animation: 'mfm-slideUp 0.3s ease-out'
            }}>
                {/* Header */}
                <div style={{
                    padding: isMobile ? '16px 20px' : '20px 28px',
                    borderBottom: '1px solid var(--gray-100)',
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    flexShrink: 0
                }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                        <div style={{
                            width: '40px',
                            height: '40px',
                            borderRadius: '12px',
                            background: 'var(--brand)',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            flexShrink: 0
                        }}>
                            <Zap size={20} color="white" />
                        </div>
                        <div>
                            <h2 style={{
                                fontSize: isMobile ? '18px' : '20px',
                                fontWeight: '700',
                                color: 'var(--gray-800)',
                                margin: 0
                            }}>
                                {editingMeter ? t('meters.editMeter') : t('meters.addMeter')}
                            </h2>
                            <p style={{ fontSize: '12px', color: 'var(--gray-400)', margin: 0 }}>
                                {editingMeter ? formData.name || '' : t('meters.subtitle')}
                            </p>
                        </div>
                        <button
                            type="button"
                            onClick={onShowInstructions}
                            style={{
                                padding: '6px',
                                border: 'none',
                                background: 'none',
                                cursor: 'pointer',
                                color: 'var(--brand)',
                                borderRadius: '8px',
                                transition: 'background-color 0.2s'
                            }}
                            title={t('meters.setupInstructions')}
                            onMouseEnter={(e) => e.currentTarget.style.backgroundColor = 'var(--tint-f5f3ff)'}
                            onMouseLeave={(e) => e.currentTarget.style.backgroundColor = 'transparent'}
                        >
                            <Info size={20} />
                        </button>
                    </div>
                    <button
                        type="button"
                        onClick={onCancel}
                        style={{
                            width: '32px',
                            height: '32px',
                            border: 'none',
                            background: 'none',
                            cursor: 'pointer',
                            borderRadius: '8px',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            color: 'var(--gray-400)',
                            transition: 'all 0.2s'
                        }}
                        onMouseEnter={(e) => {
                            e.currentTarget.style.backgroundColor = 'var(--gray-100)';
                            e.currentTarget.style.color = 'var(--gray-700)';
                        }}
                        onMouseLeave={(e) => {
                            e.currentTarget.style.backgroundColor = 'transparent';
                            e.currentTarget.style.color = 'var(--gray-400)';
                        }}
                    >
                        <X size={20} />
                    </button>
                </div>

                {/* Scrollable Body */}
                <div style={{
                    flex: 1,
                    overflowY: 'auto',
                    padding: isMobile ? '16px 20px' : '24px 28px',
                    backgroundColor: 'var(--gray-50)'
                }}>
                    <form id="meter-form" onSubmit={onSubmit}>
                        {/* Basic Info Section */}
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            borderRadius: '12px',
                            padding: isMobile ? '16px' : '20px',
                            border: '1px solid var(--gray-200)',
                            marginBottom: '16px'
                        }}>
                            <h3 style={{
                                fontSize: '14px',
                                fontWeight: '700',
                                color: 'var(--gray-700)',
                                marginBottom: '16px',
                                textTransform: 'uppercase',
                                letterSpacing: '0.5px'
                            }}>
                                {t('common.name')} & {t('meters.meterType')}
                            </h3>

                            {/* Name Field */}
                            <div style={{ marginBottom: '14px' }}>
                                <label style={labelStyle}>
                                    {t('common.name')} *
                                </label>
                                <input
                                    type="text"
                                    required
                                    value={formData.name || ''}
                                    onChange={(e) => handleNameChange(e.target.value)}
                                    onFocus={focusHandler}
                                    onBlur={blurHandler}
                                    style={inputStyle(isMobile)}
                                />
                            </div>

                            {/* Meter Type */}
                            <div style={{ marginBottom: '14px' }}>
                                <label style={labelStyle}>
                                    {t('meters.meterType')} *
                                </label>
                                <select
                                    required
                                    value={formData.meter_type || 'total_meter'}
                                    onChange={(e) => onFormDataChange({ ...formData, meter_type: e.target.value })}
                                    onFocus={focusHandler}
                                    onBlur={blurHandler}
                                    style={inputStyle(isMobile)}
                                >
                                    {meterTypes.map(mt => (
                                        <option key={mt.value} value={mt.value}>{mt.label}</option>
                                    ))}
                                </select>
                            </div>

                            {/* Building */}
                            <div>
                                <label style={labelStyle}>
                                    {t('users.building')} *
                                </label>
                                <select
                                    required
                                    value={formData.building_id || 0}
                                    onChange={(e) => {
                                        const newBuildingId = parseInt(e.target.value);
                                        onFormDataChange({ ...formData, building_id: newBuildingId });
                                        if (formData.connection_type === 'mqtt' && formData.name) {
                                            const building = buildings.find(b => b.id === newBuildingId);
                                            onConnectionTypeChange('mqtt', formData.name, building?.name, formData.apartment_unit);
                                        }
                                    }}
                                    onFocus={focusHandler}
                                    onBlur={blurHandler}
                                    style={inputStyle(isMobile)}
                                >
                                    <option value={0}>{t('users.selectBuilding')}</option>
                                    {buildings.map(b => (
                                        <option key={b.id} value={b.id}>{b.name}</option>
                                    ))}
                                </select>
                            </div>
                        </div>

                        {/* Apartment Section (only for apartment meters) */}
                        {formData.meter_type === 'apartment_meter' && (
                            <div style={{
                                backgroundColor: 'var(--surface)',
                                borderRadius: '12px',
                                padding: isMobile ? '16px' : '20px',
                                border: '1px solid var(--gray-200)',
                                marginBottom: '16px'
                            }}>
                                <h3 style={{
                                    fontSize: '14px',
                                    fontWeight: '700',
                                    color: 'var(--gray-700)',
                                    marginBottom: '16px',
                                    textTransform: 'uppercase',
                                    letterSpacing: '0.5px'
                                }}>
                                    {t('meters.apartmentUnit')}
                                </h3>

                                {(() => {
                                    const selectedBuilding = buildings.find(b => b.id === formData.building_id);
                                    const hasApartments = selectedBuilding?.has_apartments && selectedBuilding?.floors_config && selectedBuilding.floors_config.length > 0;
                                    const allApartments = hasApartments
                                        ? selectedBuilding!.floors_config!.flatMap(floor =>
                                            floor.apartments.map(apt => `${floor.floor_name} - ${apt}`)
                                        )
                                        : [];

                                    const linkedUser = formData.apartment_unit
                                        ? users.find(u =>
                                            u.building_id === formData.building_id &&
                                            u.apartment_unit === formData.apartment_unit &&
                                            u.is_active
                                        )
                                        : null;

                                    return (
                                        <>
                                            {hasApartments && (
                                                <div style={{ marginBottom: '14px' }}>
                                                    <label style={labelStyle}>
                                                        {t('meters.apartmentUnit')} *
                                                    </label>
                                                    <select
                                                        required
                                                        value={formData.apartment_unit || ''}
                                                        onChange={(e) => {
                                                            const selectedApt = e.target.value;
                                                            const aptUser = users.find(u =>
                                                                u.building_id === formData.building_id &&
                                                                u.apartment_unit === selectedApt &&
                                                                u.is_active
                                                            );
                                                            onFormDataChange({
                                                                ...formData,
                                                                apartment_unit: selectedApt,
                                                                user_id: aptUser ? aptUser.id : undefined
                                                            });
                                                            if (formData.connection_type === 'mqtt' && formData.name) {
                                                                const building = buildings.find(b => b.id === formData.building_id);
                                                                onConnectionTypeChange('mqtt', formData.name, building?.name, selectedApt);
                                                            }
                                                        }}
                                                        onFocus={focusHandler}
                                                        onBlur={blurHandler}
                                                        style={inputStyle(isMobile)}
                                                    >
                                                        <option value="">{t('meters.selectApartment')}</option>
                                                        {allApartments.map((apt, idx) => (
                                                            <option key={idx} value={apt}>{apt}</option>
                                                        ))}
                                                    </select>
                                                    <p style={helpTextStyle}>
                                                        {t('meters.apartmentHelpText')}
                                                    </p>
                                                </div>
                                            )}

                                            {formData.apartment_unit && (
                                                <div>
                                                    <label style={labelStyle}>
                                                        {t('meters.linkedUser')}
                                                    </label>
                                                    {linkedUser ? (
                                                        <div style={{
                                                            padding: '12px',
                                                            backgroundColor: 'var(--sky-50)',
                                                            border: '2px solid var(--brand)',
                                                            borderRadius: '10px',
                                                            display: 'flex',
                                                            alignItems: 'center',
                                                            gap: '10px'
                                                        }}>
                                                            <div style={{
                                                                width: '36px',
                                                                height: '36px',
                                                                borderRadius: '50%',
                                                                background: 'var(--brand)',
                                                                color: 'white',
                                                                display: 'flex',
                                                                alignItems: 'center',
                                                                justifyContent: 'center',
                                                                fontWeight: '600',
                                                                fontSize: '14px',
                                                                flexShrink: 0
                                                            }}>
                                                                {linkedUser.first_name.charAt(0)}{linkedUser.last_name.charAt(0)}
                                                            </div>
                                                            <div style={{ flex: 1 }}>
                                                                <div style={{ fontWeight: '600', color: 'var(--gray-800)', fontSize: '14px' }}>
                                                                    {linkedUser.first_name} {linkedUser.last_name}
                                                                </div>
                                                                <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
                                                                    {linkedUser.email}
                                                                </div>
                                                            </div>
                                                            <div style={{
                                                                padding: '4px 10px',
                                                                backgroundColor: 'var(--emerald-500)',
                                                                color: 'white',
                                                                borderRadius: '12px',
                                                                fontSize: '11px',
                                                                fontWeight: '600'
                                                            }}>
                                                                ✓ {t('common.active')}
                                                            </div>
                                                        </div>
                                                    ) : (
                                                        <div style={{
                                                            padding: '12px',
                                                            backgroundColor: 'var(--amber-50)',
                                                            border: '1px solid var(--amber-500)',
                                                            borderRadius: '10px',
                                                            color: 'var(--amber-800)',
                                                            fontSize: '13px',
                                                            display: 'flex',
                                                            alignItems: 'center',
                                                            gap: '8px'
                                                        }}>
                                                            <AlertCircle size={16} color="#f59e0b" />
                                                            {t('meters.noUserLinked')}
                                                        </div>
                                                    )}
                                                    <p style={helpTextStyle}>
                                                        {t('meters.userOptionalHelpText')}
                                                    </p>
                                                </div>
                                            )}

                                            {!formData.apartment_unit && hasApartments && (
                                                <div style={{
                                                    padding: '12px',
                                                    backgroundColor: 'var(--gray-100)',
                                                    borderRadius: '10px',
                                                    color: 'var(--gray-500)',
                                                    fontSize: '13px',
                                                    display: 'flex',
                                                    alignItems: 'center',
                                                    gap: '8px'
                                                }}>
                                                    <Info size={16} />
                                                    {t('meters.apartmentNotSelected')}
                                                </div>
                                            )}
                                        </>
                                    );
                                })()}
                            </div>
                        )}

                        {/* Connection Type Section */}
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            borderRadius: '12px',
                            padding: isMobile ? '16px' : '20px',
                            border: '1px solid var(--gray-200)',
                            marginBottom: '16px'
                        }}>
                            <h3 style={{
                                fontSize: '14px',
                                fontWeight: '700',
                                color: 'var(--gray-700)',
                                marginBottom: '16px',
                                textTransform: 'uppercase',
                                letterSpacing: '0.5px'
                            }}>
                                {t('meters.connectionType')}
                            </h3>

                            <div style={{ marginBottom: '14px' }}>
                                <label style={labelStyle}>
                                    {t('meters.connectionType')} *
                                </label>
                                <select
                                    required
                                    value={formData.connection_type || 'loxone_api'}
                                    onChange={(e) => handleConnectionTypeChange(e.target.value)}
                                    onFocus={focusHandler}
                                    onBlur={blurHandler}
                                    style={inputStyle(isMobile)}
                                >
                                    {showMedia('loxone_api') && <option value="loxone_api">{t('meters.loxoneApiRecommended')}</option>}
                                    {showMedia('smartme') && <option value="smartme">{t('meters.smartmeApi')}</option>}
                                    {showMedia('mqtt') && <option value="mqtt">{t('meters.mqttProtocol')}</option>}
                                    {showMedia('udp') && <option value="udp">{t('meters.udpAlternative')}</option>}
                                    {showMedia('modbus_tcp') && <option value="modbus_tcp">{t('meters.modbusTcp')}</option>}
                                    {showMedia('kostal') && <option value="kostal">{t('meters.kostalInverter')}</option>}
                                    {showMedia('e3dc') && <option value="e3dc">E3/DC Hauskraftwerk</option>}
                                    {showMedia('virtual') && <option value="virtual">{t('meters.virtualMeter')}</option>}
                                </select>
                            </div>
                        </div>

                        {/* Connection Configuration Section */}
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            borderRadius: '12px',
                            padding: isMobile ? '16px' : '20px',
                            border: '1px solid var(--gray-200)',
                            marginBottom: '16px'
                        }}>
                            <h3 style={{
                                fontSize: '14px',
                                fontWeight: '700',
                                color: 'var(--gray-700)',
                                marginBottom: '16px',
                                textTransform: 'uppercase',
                                letterSpacing: '0.5px'
                            }}>
                                {t('meters.connectionConfig')}
                            </h3>

                            {/* Connection preset (Settings › Verbindungen) */}
                            <ProfilePicker
                                connectionType={formData.connection_type || ''}
                                config={connectionConfig as any}
                                onChange={(c) => onConnectionConfigChange(c)}
                            />

                            {/* ===== Loxone API Configuration ===== */}
                            {formData.connection_type === 'loxone_api' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--green-50)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--green-200)',
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '10px'
                                    }}>
                                        <Wifi size={18} color="#10b981" />
                                        <p style={{ fontSize: '13px', color: 'var(--emerald-800)', margin: 0, fontWeight: '500' }}>
                                            {t('meters.loxoneApiDescription')}
                                        </p>
                                    </div>

                                    {/* Connection Mode */}
                                    <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.loxoneConnectionMode')} *
                                        </label>
                                        <select
                                            required={!viaPreset}
                                            value={connectionConfig.loxone_connection_mode || 'local'}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                loxone_connection_mode: e.target.value as 'local' | 'remote'
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            <option value="local">{t('meters.loxoneConnectionModeLocal')}</option>
                                            <option value="remote">{t('meters.loxoneConnectionModeRemote')}</option>
                                        </select>
                                        <p style={helpTextStyle}>
                                            {connectionConfig.loxone_connection_mode === 'remote'
                                                ? t('meters.loxoneConnectionModeRemoteHelp')
                                                : t('meters.loxoneConnectionModeLocalHelp')}
                                        </p>
                                    </div>

                                    {/* Remote: MAC Address / Local: IP Address */}
                                    {connectionConfig.loxone_connection_mode === 'remote' ? (
                                        <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                            <label style={labelStyle}>
                                                {t('meters.loxoneMacAddress')} *
                                            </label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.loxone_mac_address || ''}
                                                onChange={(e) => {
                                                    const cleaned = e.target.value.toUpperCase().replace(/[^0-9A-F]/g, '');
                                                    onConnectionConfigChange({
                                                        ...connectionConfig,
                                                        loxone_mac_address: cleaned
                                                    });
                                                }}
                                                placeholder="504F94XXXXXX"
                                                maxLength={12}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={{ ...inputStyle(isMobile, true), textTransform: 'uppercase' }}
                                            />
                                            <p style={helpTextStyle}>
                                                {t('meters.loxoneMacAddressHelp')}
                                            </p>
                                            <div style={{
                                                backgroundColor: 'var(--amber-50)',
                                                padding: '12px',
                                                borderRadius: '8px',
                                                marginTop: '8px',
                                                border: '1px solid var(--amber-200)'
                                            }}>
                                                <p style={{ fontSize: '12px', color: 'var(--amber-800)', margin: 0 }}>
                                                    <strong>ℹ️ {t('meters.loxoneCloudDnsTitle')}</strong><br />
                                                    {t('meters.loxoneCloudDnsDescription')}
                                                    <br /><br />
                                                    <strong>{t('meters.loxoneMacAddressLocationTitle')}:</strong><br />
                                                    {t('meters.loxoneMacAddressLocation')}
                                                </p>
                                            </div>
                                        </div>
                                    ) : (
                                        <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                            <label style={labelStyle}>
                                                {t('meters.loxoneHost')} *
                                            </label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.loxone_host || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    loxone_host: e.target.value
                                                })}
                                                placeholder="192.168.1.100"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                            <p style={helpTextStyle}>
                                                {t('meters.loxoneHostDescription')}
                                            </p>
                                        </div>
                                    )}

                                    {/* Loxone Mode */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.loxoneMode')} *
                                        </label>
                                        <select
                                            required
                                            value={connectionConfig.loxone_mode || defaultLoxoneMode}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                loxone_mode: e.target.value as any
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            {getAvailableModes().map(mode => (
                                                <option key={mode.value} value={mode.value}>{mode.label}</option>
                                            ))}
                                        </select>
                                        <p style={helpTextStyle}>
                                            {connectionConfig.loxone_mode === 'meter_block' && t('meters.loxoneModeMeterBlockHelp')}
                                            {connectionConfig.loxone_mode === 'energy_meter_block' && t('meters.loxoneModeEnergyMeterBlockHelp')}
                                            {connectionConfig.loxone_mode === 'virtual_output_dual' && t('meters.loxoneModeVirtualOutputDualHelp')}
                                            {connectionConfig.loxone_mode === 'virtual_output_single' && t('meters.loxoneModeVirtualOutputSingleHelp')}
                                            {connectionConfig.loxone_mode === 'battery_block' && t('meters.loxoneModeBatteryBlockHelp')}
                                        </p>
                                    </div>

                                    {/* Device UUID */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {connectionConfig.loxone_mode === 'meter_block'
                                                ? t('meters.loxoneMeterUuid')
                                                : connectionConfig.loxone_mode === 'energy_meter_block'
                                                    ? t('meters.loxoneEnergyMeterUuid')
                                                    : connectionConfig.loxone_mode === 'battery_block'
                                                        ? t('meters.loxoneBatteryUuid')
                                                        : connectionConfig.loxone_mode === 'virtual_output_dual'
                                                            ? t('meters.loxoneDeviceUuidImport')
                                                            : t('meters.loxoneVirtualOutputUuid')
                                            } *
                                        </label>
                                        <input
                                            type="text"
                                            required
                                            value={connectionConfig.loxone_device_id || ''}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                loxone_device_id: e.target.value
                                            })}
                                            placeholder="1e475b8d-017e-c7b5-ffff336efb88726d"
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile, true)}
                                        />
                                        <p style={helpTextStyle}>
                                            {supportsExport && connectionConfig.loxone_mode === 'meter_block'
                                                ? t('meters.loxoneMeterUuidDescription')
                                                : t('meters.loxoneDeviceIdDescription')}
                                        </p>
                                    </div>

                                    {/* Export UUID for virtual_output_dual */}
                                    {connectionConfig.loxone_mode === 'virtual_output_dual' && (
                                        <div style={{ marginBottom: '14px' }}>
                                            <label style={labelStyle}>
                                                {t('meters.loxoneDeviceUuidExport')} *
                                            </label>
                                            <input
                                                type="text"
                                                required
                                                value={connectionConfig.loxone_export_device_id || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    loxone_export_device_id: e.target.value
                                                })}
                                                placeholder="1fa3ef88-035e-7e1b-ffffed57184a04d2"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile, true)}
                                            />
                                            <p style={helpTextStyle}>
                                                {t('meters.loxoneExportUuidDescription')}
                                            </p>
                                        </div>
                                    )}

                                    {/* Credentials */}
                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                                        gap: '12px',
                                        marginBottom: '14px'
                                    }}>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.loxoneUsername')} *
                                            </label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.loxone_username || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    loxone_username: e.target.value
                                                })}
                                                placeholder="admin"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.loxonePassword')} *
                                            </label>
                                            <input
                                                type="password"
                                                required={!viaPreset}
                                                value={connectionConfig.loxone_password || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    loxone_password: e.target.value
                                                })}
                                                placeholder="••••••••"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                    </div>
                                    <p data-preset-hidden={viaPreset ? "true" : undefined} style={{ ...helpTextStyle, marginBottom: '14px' }}>
                                        {t('meters.loxoneCredentialsDescription')}
                                    </p>

                                    {/* Auto-discovery: pick the meter block instead of typing the UUID */}
                                    <LoxoneDiscovery
                                        host={connectionConfig.loxone_host || ''}
                                        username={connectionConfig.loxone_username || ''}
                                        password={connectionConfig.loxone_password || ''}
                                        profileId={viaPreset ? (connectionConfig as any).profile_id : undefined}
                                        category="meter"
                                        onControls={setLoxoneControls}
                                        isMobile={isMobile}
                                    />
                                    {loxoneControls.length > 0 && (
                                        <>
                                            <div style={{ marginBottom: '14px' }}>
                                                <label style={labelStyle}>
                                                    {connectionConfig.loxone_mode === 'virtual_output_dual'
                                                        ? t('meters.loxonePickBlockImport')
                                                        : t('meters.loxonePickBlock')}
                                                </label>
                                                <select
                                                    value={connectionConfig.loxone_device_id || ''}
                                                    onChange={(e) => onConnectionConfigChange({
                                                        ...connectionConfig,
                                                        loxone_device_id: e.target.value
                                                    })}
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile)}
                                                >
                                                    <option value="">—</option>
                                                    {loxoneControls.map((c) => (
                                                        <option key={c.uuid} value={c.uuid}>
                                                            {c.room ? `${c.room} · ` : ''}{c.name} ({c.type})
                                                        </option>
                                                    ))}
                                                </select>
                                            </div>
                                            {connectionConfig.loxone_mode === 'virtual_output_dual' && (
                                                <div style={{ marginBottom: '14px' }}>
                                                    <label style={labelStyle}>{t('meters.loxonePickBlockExport')}</label>
                                                    <select
                                                        value={connectionConfig.loxone_export_device_id || ''}
                                                        onChange={(e) => onConnectionConfigChange({
                                                            ...connectionConfig,
                                                            loxone_export_device_id: e.target.value
                                                        })}
                                                        onFocus={focusHandler}
                                                        onBlur={blurHandler}
                                                        style={inputStyle(isMobile)}
                                                    >
                                                        <option value="">—</option>
                                                        {loxoneControls.map((c) => (
                                                            <option key={c.uuid} value={c.uuid}>
                                                                {c.room ? `${c.room} · ` : ''}{c.name} ({c.type})
                                                            </option>
                                                        ))}
                                                    </select>
                                                </div>
                                            )}
                                        </>
                                    )}

                                    {/* Setup Guide */}
                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        fontFamily: 'monospace',
                                        fontSize: '12px',
                                        border: '1px solid var(--gray-200)',
                                        lineHeight: '1.6'
                                    }}>
                                        <strong>{t('meters.loxoneSetupGuide')}</strong><br />
                                        {t('meters.loxoneSetupStep1')}<br />
                                        {t('meters.loxoneSetupStep2')}<br />
                                        {t('meters.loxoneSetupStep3')}<br />
                                        {t('meters.loxoneSetupStep4')}<br /><br />
                                        <div style={{
                                            backgroundColor: 'var(--green-50)',
                                            padding: '10px',
                                            borderRadius: '8px',
                                            fontSize: '11px',
                                            color: 'var(--emerald-800)'
                                        }}>
                                            <strong>{t('meters.loxoneFeatures')}</strong><br />
                                            {t('meters.loxoneFeature1')}<br />
                                            {t('meters.loxoneFeature2')}<br />
                                            {t('meters.loxoneFeature3')}
                                            {supportsExport && <><br />✓ Import/Export tracking with meter blocks or virtual outputs</>}
                                        </div>
                                    </div>
                                </>
                            )}

                            {/* ===== Smart-me API Configuration ===== */}
                            {formData.connection_type === 'smartme' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--blue-50)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--blue-200)',
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '10px'
                                    }}>
                                        <Cloud size={18} color="#3b82f6" />
                                        <p style={{ fontSize: '13px', color: 'var(--blue-800)', margin: 0, fontWeight: '500' }}>
                                            {t('meters.smartmeApiDescription')}
                                        </p>
                                    </div>

                                    {/* Auth Type */}
                                    <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.smartmeAuthType')} *
                                        </label>
                                        <select
                                            required={!viaPreset}
                                            value={connectionConfig.auth_type || 'apikey'}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                auth_type: e.target.value as 'basic' | 'apikey' | 'oauth'
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            <option value="apikey">{t('meters.smartmeAuthApiKey')}</option>
                                            <option value="basic">{t('meters.smartmeAuthBasic')}</option>
                                            <option value="oauth">{t('meters.smartmeAuthOAuth')}</option>
                                        </select>
                                        <p style={helpTextStyle}>
                                            {t('meters.smartmeAuthTypeHelp')}
                                        </p>
                                    </div>

                                    {/* API Key Auth */}
                                    {connectionConfig.auth_type === 'apikey' && (
                                        <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                            <label style={labelStyle}>
                                                {t('meters.smartmeApiKey')} *
                                            </label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.api_key || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    api_key: e.target.value
                                                })}
                                                placeholder="MTRH5eUjFXV8U4i1viZF2jHNoUNsnDTx"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile, true)}
                                            />
                                            <p style={helpTextStyle}>
                                                {t('meters.smartmeApiKeyHelp')}
                                            </p>
                                        </div>
                                    )}

                                    {/* Basic Auth */}
                                    {connectionConfig.auth_type === 'basic' && (
                                        <div style={{
                                            display: 'grid',
                                            gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                                            gap: '12px',
                                            marginBottom: '14px'
                                        }}>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                                <label style={labelStyle}>
                                                    {t('meters.smartmeUsername')} *
                                                </label>
                                                <input
                                                    type="text"
                                                    required={!viaPreset}
                                                    value={connectionConfig.username || ''}
                                                    onChange={(e) => onConnectionConfigChange({
                                                        ...connectionConfig,
                                                        username: e.target.value
                                                    })}
                                                    placeholder="user@example.com"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile)}
                                                />
                                            </div>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                                <label style={labelStyle}>
                                                    {t('meters.smartmePassword')} *
                                                </label>
                                                <input
                                                    type="password"
                                                    required={!viaPreset}
                                                    value={connectionConfig.password || ''}
                                                    onChange={(e) => onConnectionConfigChange({
                                                        ...connectionConfig,
                                                        password: e.target.value
                                                    })}
                                                    placeholder="••••••••"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile)}
                                                />
                                            </div>
                                        </div>
                                    )}

                                    {/* OAuth Auth */}
                                    {connectionConfig.auth_type === 'oauth' && (
                                        <div style={{
                                            display: 'grid',
                                            gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                                            gap: '12px',
                                            marginBottom: '14px'
                                        }}>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                                <label style={labelStyle}>
                                                    {t('meters.smartmeClientId')} *
                                                </label>
                                                <input
                                                    type="text"
                                                    required={!viaPreset}
                                                    value={connectionConfig.client_id || ''}
                                                    onChange={(e) => onConnectionConfigChange({
                                                        ...connectionConfig,
                                                        client_id: e.target.value
                                                    })}
                                                    placeholder="client_id_1234567890"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile, true)}
                                                />
                                            </div>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                                <label style={labelStyle}>
                                                    {t('meters.smartmeClientSecret')} *
                                                </label>
                                                <input
                                                    type="password"
                                                    required={!viaPreset}
                                                    value={connectionConfig.client_secret || ''}
                                                    onChange={(e) => onConnectionConfigChange({
                                                        ...connectionConfig,
                                                        client_secret: e.target.value
                                                    })}
                                                    placeholder="••••••••"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile, true)}
                                                />
                                            </div>
                                        </div>
                                    )}

                                    {/* Auto-discovery: list all meters for the entered credentials */}
                                    <SmartMeDiscovery
                                        authType={connectionConfig.auth_type || 'apikey'}
                                        apiKey={connectionConfig.api_key}
                                        username={connectionConfig.username}
                                        password={connectionConfig.password}
                                        clientId={connectionConfig.client_id}
                                        clientSecret={connectionConfig.client_secret}
                                        onDevices={setSmartmeDevices}
                                        isMobile={isMobile}
                                    />
                                    {smartmeDevices.length > 0 && (
                                        <div style={{ marginBottom: '14px' }}>
                                            <label style={labelStyle}>
                                                {t('meters.smartmePickDevice')}
                                            </label>
                                            <select
                                                value={connectionConfig.device_id || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    device_id: e.target.value,
                                                    serial: '' // a picked device uses its UUID, clear serial fallback
                                                })}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            >
                                                <option value="">—</option>
                                                {smartmeDevices.map((d) => (
                                                    <option key={d.id} value={d.id}>
                                                        {d.name || `Serial ${d.serial}`} · #{d.serial}
                                                        {d.counter_reading ? ` · ${d.counter_reading.toFixed(1)} ${d.unit || 'kWh'}` : ''}
                                                    </option>
                                                ))}
                                            </select>
                                        </div>
                                    )}

                                    {/* Device ID (manual entry / picked from discovery) */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.smartmeDeviceId')}
                                        </label>
                                        <input
                                            type="text"
                                            value={connectionConfig.device_id || ''}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                device_id: e.target.value
                                            })}
                                            placeholder="6a7fae30-c598-4778-8f1f-a14620550274"
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile, true)}
                                        />
                                        <p style={helpTextStyle}>
                                            {t('meters.smartmeDeviceIdHelp')}
                                        </p>
                                    </div>

                                    {/* Serial number — backup identifier when the UUID is unknown */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.smartmeSerial')}
                                        </label>
                                        <input
                                            type="text"
                                            value={connectionConfig.serial || ''}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                serial: e.target.value
                                            })}
                                            placeholder="12345678"
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile, true)}
                                        />
                                        <p style={helpTextStyle}>
                                            {t('meters.smartmeSerialHelp')}
                                        </p>
                                    </div>

                                    {/* Test Connection */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <button
                                            type="button"
                                            onClick={onTestConnection}
                                            disabled={isTestingConnection || (!connectionConfig.device_id && !connectionConfig.serial)}
                                            style={{
                                                width: '100%',
                                                padding: '12px',
                                                background: isTestingConnection ? 'var(--gray-500)' : 'linear-gradient(135deg, var(--emerald-500) 0%, var(--emerald-600) 100%)',
                                                color: 'white',
                                                border: 'none',
                                                borderRadius: '10px',
                                                fontSize: '14px',
                                                fontWeight: '600',
                                                cursor: isTestingConnection || (!connectionConfig.device_id && !connectionConfig.serial) ? 'not-allowed' : 'pointer',
                                                display: 'flex',
                                                alignItems: 'center',
                                                justifyContent: 'center',
                                                gap: '8px',
                                                opacity: isTestingConnection || (!connectionConfig.device_id && !connectionConfig.serial) ? 0.6 : 1,
                                                transition: 'all 0.2s'
                                            }}
                                        >
                                            {isTestingConnection ? (
                                                <>
                                                    <div style={{
                                                        width: '16px',
                                                        height: '16px',
                                                        border: '2px solid white',
                                                        borderTopColor: 'transparent',
                                                        borderRadius: '50%',
                                                        animation: 'mfm-spin 1s linear infinite'
                                                    }} />
                                                    {t('meters.testingConnection')}
                                                </>
                                            ) : (
                                                <>
                                                    <Wifi size={16} />
                                                    {t('meters.testConnection')}
                                                </>
                                            )}
                                        </button>
                                        <p style={{ ...helpTextStyle, textAlign: 'center' }}>
                                            {t('meters.testConnectionHelp')}
                                        </p>
                                    </div>

                                    {/* Setup Guide */}
                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        fontFamily: 'monospace',
                                        fontSize: '12px',
                                        border: '1px solid var(--gray-200)',
                                        lineHeight: '1.6'
                                    }}>
                                        <strong>{t('meters.smartmeSetupGuide')}</strong><br />
                                        {t('meters.smartmeSetupStep1')}<br />
                                        {t('meters.smartmeSetupStep2')}<br />
                                        {t('meters.smartmeSetupStep3')}<br />
                                        {t('meters.smartmeSetupStep4')}<br /><br />
                                        <div style={{
                                            backgroundColor: 'var(--blue-50)',
                                            padding: '10px',
                                            borderRadius: '8px',
                                            fontSize: '11px',
                                            color: 'var(--blue-800)'
                                        }}>
                                            <strong>{t('meters.smartmeFeatures')}</strong><br />
                                            {t('meters.smartmeFeature1')}<br />
                                            {t('meters.smartmeFeature2')}<br />
                                            {t('meters.smartmeFeature3')}
                                        </div>
                                    </div>
                                </>
                            )}

                            {/* ===== Virtual (computed) Meter Configuration ===== */}
                            {formData.connection_type === 'virtual' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--tint-fef3f9)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--pink-200)',
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '10px'
                                    }}>
                                        <Calculator size={18} color="#db2777" />
                                        <p style={{ fontSize: '13px', color: 'var(--pink-800)', margin: 0, fontWeight: '500' }}>
                                            {t('meters.virtualMeterDescription')}
                                        </p>
                                    </div>

                                    {/* Mode selector: power-based (recommended) vs legacy energy composition */}
                                    {(() => {
                                        const mode = connectionConfig.virtual_mode || 'power';
                                        const setMode = (m: 'power' | 'energy') =>
                                            onConnectionConfigChange({ ...connectionConfig, virtual_mode: m });
                                        const tab = (m: 'power' | 'energy', label: string) => (
                                            <button
                                                type="button"
                                                onClick={() => setMode(m)}
                                                style={{
                                                    flex: 1,
                                                    padding: '8px 10px',
                                                    border: 'none',
                                                    borderRadius: '8px',
                                                    cursor: 'pointer',
                                                    fontSize: '13px',
                                                    fontWeight: 600,
                                                    color: mode === m ? 'white' : 'var(--pink-800)',
                                                    backgroundColor: mode === m ? 'var(--pink-600)' : 'transparent'
                                                }}
                                            >
                                                {label}
                                            </button>
                                        );
                                        return (
                                            <div style={{ marginBottom: '14px' }}>
                                                <div style={{
                                                    display: 'flex',
                                                    gap: '4px',
                                                    padding: '4px',
                                                    backgroundColor: 'var(--tint-fdf2f8)',
                                                    border: '1px solid var(--pink-200)',
                                                    borderRadius: '10px'
                                                }}>
                                                    {tab('power', t('meters.virtualModePower'))}
                                                    {tab('energy', t('meters.virtualModeEnergy'))}
                                                </div>
                                                <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: '8px 2px 0' }}>
                                                    {mode === 'power' ? t('meters.virtualModePowerHint') : t('meters.virtualModeEnergyHint')}
                                                </p>
                                            </div>
                                        );
                                    })()}

                                    {(() => {
                                        const mode = connectionConfig.virtual_mode || 'power';
                                        const sources = connectionConfig.virtual_sources || [];
                                        // Candidate source meters: any real meter except this one and other virtual meters.
                                        const candidates = meters.filter(m =>
                                            m.id !== editingMeter?.id &&
                                            m.connection_type !== 'virtual' &&
                                            !m.is_archived
                                        );

                                        const updateSources = (next: { meter_id: number; op: '+' | '-'; field?: 'import' | 'export' }[]) =>
                                            onConnectionConfigChange({ ...connectionConfig, virtual_sources: next });

                                        // Template "Hausverbrauch total": grid + solar production + battery
                                        // discharge − battery charge. In power mode each source counts as
                                        // consumption +, production/feed-in −, battery charge +, so the
                                        // house load is Netz (+), Solar (−), Batterie (−).
                                        const sameBuilding = candidates.filter(m => m.building_id === formData.building_id);
                                        const tplSources = [
                                            ...sameBuilding.filter(m => m.meter_type === 'total_meter').map(m => ({ meter_id: m.id, op: '+' as const })),
                                            ...sameBuilding.filter(m => m.meter_type === 'solar_meter').map(m => ({ meter_id: m.id, op: '-' as const })),
                                            ...sameBuilding.filter(m => m.meter_type === 'battery_meter').map(m => ({ meter_id: m.id, op: '-' as const })),
                                        ];
                                        const canTemplate = sameBuilding.some(m => m.meter_type === 'total_meter');
                                        const applyTemplate = () => {
                                            onFormDataChange({
                                                ...formData,
                                                meter_type: 'house_meter',
                                                name: formData.name?.trim() ? formData.name : t('meters.virtualTemplateHouseName'),
                                            });
                                            onConnectionConfigChange({ ...connectionConfig, virtual_mode: 'power', virtual_sources: tplSources });
                                        };

                                        return (
                                            <>
                                                {canTemplate && (
                                                    <div style={{
                                                        display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '12px', flexWrap: 'wrap',
                                                        padding: '12px', marginBottom: '12px', borderRadius: '10px',
                                                        border: '1px solid var(--gray-200)', backgroundColor: 'var(--gray-50)'
                                                    }}>
                                                        <div style={{ fontSize: '13px', color: 'var(--gray-600)', flex: '1 1 220px' }}>
                                                            <strong style={{ color: 'var(--gray-800)' }}>{t('meters.virtualTemplateHouse')}</strong><br />
                                                            {t('meters.virtualTemplateHouseHint')}
                                                        </div>
                                                        <button type="button" onClick={applyTemplate} style={{
                                                            padding: '8px 14px', minHeight: '40px', borderRadius: '9px', cursor: 'pointer',
                                                            border: '1px solid var(--brand)', backgroundColor: 'var(--surface)', color: 'var(--brand)',
                                                            fontSize: '14px', fontWeight: 600
                                                        }}>
                                                            {t('meters.virtualTemplateApply')}
                                                        </button>
                                                    </div>
                                                )}
                                                {sources.length === 0 && (
                                                    <div style={{
                                                        padding: '12px',
                                                        backgroundColor: 'var(--amber-50)',
                                                        border: '1px solid var(--amber-200)',
                                                        borderRadius: '10px',
                                                        color: 'var(--amber-800)',
                                                        fontSize: '13px',
                                                        marginBottom: '12px',
                                                        display: 'flex',
                                                        alignItems: 'center',
                                                        gap: '8px'
                                                    }}>
                                                        <AlertCircle size={16} color="#f59e0b" />
                                                        {t('meters.virtualNoSources')}
                                                    </div>
                                                )}

                                                {sources.map((src, idx) => (
                                                    <div key={idx} style={{
                                                        display: 'flex',
                                                        gap: '8px',
                                                        alignItems: 'center',
                                                        flexWrap: 'wrap',
                                                        marginBottom: '10px'
                                                    }}>
                                                        {/* +/- operation toggle */}
                                                        <button
                                                            type="button"
                                                            onClick={() => {
                                                                const next = [...sources];
                                                                next[idx] = { ...src, op: src.op === '-' ? '+' : '-' };
                                                                updateSources(next);
                                                            }}
                                                            title={src.op === '-' ? t('meters.virtualSubtract') : t('meters.virtualAdd')}
                                                            style={{
                                                                width: '40px',
                                                                height: '40px',
                                                                flexShrink: 0,
                                                                borderRadius: '8px',
                                                                border: 'none',
                                                                cursor: 'pointer',
                                                                fontSize: '20px',
                                                                fontWeight: 700,
                                                                color: 'white',
                                                                backgroundColor: src.op === '-' ? 'var(--red-500)' : 'var(--emerald-500)'
                                                            }}
                                                        >
                                                            {src.op === '-' ? '−' : '+'}
                                                        </button>

                                                        {/* Source meter picker */}
                                                        <select
                                                            value={src.meter_id || 0}
                                                            onChange={(e) => {
                                                                const next = [...sources];
                                                                next[idx] = { ...src, meter_id: parseInt(e.target.value) };
                                                                updateSources(next);
                                                            }}
                                                            onFocus={focusHandler}
                                                            onBlur={blurHandler}
                                                            style={{ ...inputStyle(isMobile), flex: 1, minWidth: '120px' }}
                                                        >
                                                            <option value={0}>{t('meters.virtualSelectMeter')}</option>
                                                            {candidates.map(m => (
                                                                <option key={m.id} value={m.id}>{m.name}</option>
                                                            ))}
                                                        </select>

                                                        {/* Live power of this source (power mode), so the user can
                                                            verify the sign before relying on the result. */}
                                                        {mode === 'power' && src.meter_id > 0 && liveMeters[src.meter_id] && (
                                                            <span
                                                                title={t('meters.virtualLivePowerHint')}
                                                                style={{
                                                                    flexShrink: 0,
                                                                    minWidth: '80px',
                                                                    textAlign: 'right',
                                                                    fontSize: '13px',
                                                                    fontWeight: 700,
                                                                    fontVariantNumeric: 'tabular-nums',
                                                                    color: signedPowerColor(liveMeters[src.meter_id].signed_power_w, liveMeters[src.meter_id].is_online)
                                                                }}
                                                            >
                                                                {liveMeters[src.meter_id].is_online ? fmtSignedW(liveMeters[src.meter_id].signed_power_w) : '—'}
                                                            </span>
                                                        )}

                                                        {/* Channel: import vs export/production — only in legacy energy mode.
                                                            Power mode derives direction from the sign of the net flow. */}
                                                        {mode === 'energy' && (
                                                            <select
                                                                value={src.field || 'import'}
                                                                onChange={(e) => {
                                                                    const next = [...sources];
                                                                    next[idx] = { ...src, field: e.target.value as 'import' | 'export' };
                                                                    updateSources(next);
                                                                }}
                                                                onFocus={focusHandler}
                                                                onBlur={blurHandler}
                                                                title={t('meters.virtualChannel')}
                                                                style={{ ...inputStyle(isMobile), width: 'auto', minWidth: '130px', flexShrink: 0 }}
                                                            >
                                                                <option value="import">{t('meters.virtualChannelImport')}</option>
                                                                <option value="export">{t('meters.virtualChannelExport')}</option>
                                                            </select>
                                                        )}

                                                        {/* Remove row */}
                                                        <button
                                                            type="button"
                                                            onClick={() => updateSources(sources.filter((_, i) => i !== idx))}
                                                            title={t('common.delete')}
                                                            style={{
                                                                width: '40px',
                                                                height: '40px',
                                                                flexShrink: 0,
                                                                borderRadius: '8px',
                                                                border: 'none',
                                                                cursor: 'pointer',
                                                                color: 'var(--red-500)',
                                                                backgroundColor: 'rgba(239,68,68,0.1)',
                                                                display: 'flex',
                                                                alignItems: 'center',
                                                                justifyContent: 'center'
                                                            }}
                                                        >
                                                            <Trash2 size={16} />
                                                        </button>
                                                    </div>
                                                ))}

                                                <button
                                                    type="button"
                                                    onClick={() => updateSources([...sources, { meter_id: 0, op: '+', field: 'import' }])}
                                                    style={{
                                                        width: '100%',
                                                        padding: '10px',
                                                        marginTop: '4px',
                                                        marginBottom: '14px',
                                                        backgroundColor: 'var(--surface)',
                                                        color: 'var(--pink-600)',
                                                        border: '1px dashed #f9a8d4',
                                                        borderRadius: '8px',
                                                        fontSize: '14px',
                                                        fontWeight: 600,
                                                        cursor: 'pointer',
                                                        display: 'flex',
                                                        alignItems: 'center',
                                                        justifyContent: 'center',
                                                        gap: '6px'
                                                    }}
                                                >
                                                    <Plus size={16} /> {t('meters.virtualAddSource')}
                                                </button>

                                                {/* Live formula preview: shows the actual expression and current result */}
                                                {(() => {
                                                    const picked = sources.filter(s => s.meter_id && s.meter_id > 0);
                                                    if (picked.length === 0) return null;

                                                    const terms = picked.map(s => {
                                                        const m = meters.find(mm => mm.id === s.meter_id);
                                                        const field = s.field || 'import';
                                                        const val = mode === 'power'
                                                            ? (m?.last_reading || 0) - (m?.last_reading_export || 0)
                                                            : (field === 'export'
                                                                ? (m?.last_reading_export || 0)
                                                                : (m?.last_reading || 0));
                                                        return {
                                                            op: s.op,
                                                            name: m?.name || `#${s.meter_id}`,
                                                            channel: mode === 'power'
                                                                ? t('meters.virtualChannelNet')
                                                                : (field === 'export' ? t('meters.virtualChannelExport') : t('meters.virtualChannelImport')),
                                                            val
                                                        };
                                                    });

                                                    let sum = 0;
                                                    terms.forEach(tm => { sum += tm.op === '-' ? -tm.val : tm.val; });

                                                    // Live net power of the virtual meter (power mode): sum each
                                                    // online source's signed power with its +/- op.
                                                    const liveSources = picked.filter(s => {
                                                        const lm = liveMeters[s.meter_id];
                                                        return lm && lm.is_online;
                                                    });
                                                    const liveNet = liveSources.reduce((acc, s) => {
                                                        const w = liveMeters[s.meter_id].signed_power_w;
                                                        return acc + (s.op === '-' ? -w : w);
                                                    }, 0);
                                                    const hasLive = mode === 'power' && liveSources.length > 0;

                                                    return (
                                                        <div style={{
                                                            backgroundColor: 'var(--tint-fdf2f8)',
                                                            padding: '14px',
                                                            borderRadius: '10px',
                                                            border: '1px solid var(--pink-200)',
                                                            marginBottom: '14px'
                                                        }}>
                                                            <div style={{ fontSize: '11px', fontWeight: 700, color: 'var(--pink-800)', textTransform: 'uppercase', letterSpacing: '0.5px', marginBottom: '8px' }}>
                                                                {t('meters.virtualLivePreview')}
                                                            </div>
                                                            {/* Expression with meter names + channel */}
                                                            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '6px', marginBottom: '10px' }}>
                                                                {terms.map((tm, i) => (
                                                                    <span key={i} style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
                                                                        <span style={{
                                                                            fontSize: '16px',
                                                                            fontWeight: 700,
                                                                            color: tm.op === '-' ? 'var(--red-500)' : 'var(--emerald-500)',
                                                                            visibility: (i === 0 && tm.op === '+') ? 'hidden' : 'visible',
                                                                            width: i === 0 && tm.op === '+' ? 0 : 'auto'
                                                                        }}>
                                                                            {tm.op === '-' ? '−' : '+'}
                                                                        </span>
                                                                        <span style={{
                                                                            display: 'inline-flex',
                                                                            flexDirection: 'column',
                                                                            alignItems: 'flex-start',
                                                                            padding: '3px 10px',
                                                                            backgroundColor: 'var(--surface)',
                                                                            border: '1px solid #f9a8d4',
                                                                            borderRadius: '8px',
                                                                            fontSize: '13px',
                                                                            fontWeight: 600,
                                                                            color: 'var(--gray-800)'
                                                                        }}>
                                                                            {tm.name}
                                                                            <span style={{ fontSize: '10px', fontWeight: 600, color: 'var(--pink-800)' }}>{tm.channel}</span>
                                                                        </span>
                                                                    </span>
                                                                ))}
                                                            </div>
                                                            {/* Live net power (power mode) — the headline number the
                                                                user verifies; consumption +, feed-in −. */}
                                                            {hasLive && (
                                                                <div style={{ display: 'flex', alignItems: 'baseline', gap: '8px', flexWrap: 'wrap', marginBottom: '6px' }}>
                                                                    <span style={{ fontSize: '24px', fontWeight: 800, color: signedPowerColor(liveNet, true) }}>
                                                                        {fmtSignedW(liveNet)}
                                                                    </span>
                                                                    <span style={{ fontSize: '12px', fontWeight: 600, color: 'var(--gray-500)' }}>
                                                                        {liveNet < 0 ? t('meters.virtualChannelExport') : t('meters.virtualChannelImport')}
                                                                    </span>
                                                                </div>
                                                            )}
                                                            {/* Cumulative energy result from latest readings */}
                                                            <div style={{ display: 'flex', alignItems: 'baseline', gap: '8px', flexWrap: 'wrap' }}>
                                                                <span style={{ fontSize: '16px', fontWeight: 700, color: 'var(--pink-600)' }}>
                                                                    = {(mode === 'power' ? sum : Math.max(0, sum)).toFixed(3)} kWh
                                                                </span>
                                                            </div>
                                                            <p style={{ fontSize: '11px', color: 'var(--pink-800)', margin: '8px 0 0 0' }}>
                                                                {mode === 'power' ? t('meters.virtualLivePowerNote') : t('meters.virtualPreviewNote')}
                                                            </p>
                                                        </div>
                                                    );
                                                })()}

                                                <div style={{
                                                    backgroundColor: 'var(--gray-50)',
                                                    padding: '12px 14px',
                                                    borderRadius: '10px',
                                                    fontSize: '12px',
                                                    color: 'var(--gray-500)',
                                                    border: '1px solid var(--gray-200)',
                                                    lineHeight: '1.6'
                                                }}>
                                                    <strong>{t('meters.virtualHowItWorks')}</strong> <InfoTip term="virtualMeter" size={12} /><br />
                                                    {mode === 'power' ? t('meters.virtualModePowerHint') : t('meters.virtualHowItWorksDesc')}
                                                </div>
                                            </>
                                        );
                                    })()}
                                </>
                            )}

                            {/* ===== MQTT Configuration ===== */}
                            {formData.connection_type === 'mqtt' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--tint-faf5ff)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--purple-200)',
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '10px'
                                    }}>
                                        <Rss size={18} color="#8b5cf6" />
                                        <p style={{ fontSize: '13px', color: 'var(--violet-800)', margin: 0, fontWeight: '500' }}>
                                            {t('meters.mqttProtocolDescription')}
                                        </p>
                                    </div>

                                    {/* Device Type */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.deviceType')} *
                                        </label>
                                        <select
                                            required
                                            value={formData.device_type || 'generic'}
                                            onChange={(e) => handleDeviceTypeChange(e.target.value)}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            {deviceTypes.map(dt => (
                                                <option key={dt.value} value={dt.value}>{dt.label}</option>
                                            ))}
                                        </select>
                                        <p style={helpTextStyle}>
                                            {t('meters.deviceTypeHelp')}
                                        </p>
                                    </div>

                                    {/* MQTT Topic */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.mqttTopic')} *
                                        </label>
                                        <input
                                            type="text"
                                            required
                                            value={connectionConfig.mqtt_topic || ''}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                mqtt_topic: e.target.value
                                            })}
                                            placeholder="meters/building_name/apartment/meter_name"
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile, true)}
                                        />
                                        <p style={helpTextStyle}>
                                            {editingMeter
                                                ? t('meters.mqttTopicHelpEdit')
                                                : t('meters.mqttTopicHelpNew')}
                                        </p>
                                    </div>

                                    {/* Broker + Port */}
                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: isMobile ? '1fr' : '2fr 1fr',
                                        gap: '12px',
                                        marginBottom: '14px'
                                    }}>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.mqttBrokerHost')} *
                                            </label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.mqtt_broker || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    mqtt_broker: e.target.value
                                                })}
                                                placeholder={t('meters.mqttBrokerPlaceholder')}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.port')} *
                                            </label>
                                            <input
                                                type="number"
                                                required={!viaPreset}
                                                value={connectionConfig.mqtt_port || 1883}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    mqtt_port: parseInt(e.target.value) || 1883
                                                })}
                                                placeholder="1883"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                    </div>

                                    {/* MQTT Credentials */}
                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                                        gap: '12px',
                                        marginBottom: '14px'
                                    }}>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.mqttUsername')} ({t('common.optional')})
                                            </label>
                                            <input
                                                type="text"
                                                value={connectionConfig.mqtt_username || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    mqtt_username: e.target.value
                                                })}
                                                placeholder={t('meters.mqttAuthPlaceholder')}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.mqttPassword')} ({t('common.optional')})
                                            </label>
                                            <input
                                                type="password"
                                                value={connectionConfig.mqtt_password || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    mqtt_password: e.target.value
                                                })}
                                                placeholder={t('meters.mqttAuthPlaceholder')}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                    </div>

                                    <div style={{
                                        backgroundColor: 'var(--blue-50)',
                                        padding: '10px 14px',
                                        borderRadius: '8px',
                                        marginBottom: '14px',
                                        fontSize: '12px',
                                        color: 'var(--blue-800)',
                                        border: '1px solid var(--blue-200)'
                                    }}>
                                        ℹ️ <strong>{t('meters.mqttAuthInfo')}</strong> {t('meters.mqttAuthDescription')}
                                    </div>

                                    {/* QoS */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.mqttQos')} *
                                        </label>
                                        <select
                                            value={connectionConfig.mqtt_qos || 1}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                mqtt_qos: parseInt(e.target.value)
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            <option value={0}>{t('meters.mqttQos0')}</option>
                                            <option value={1}>{t('meters.mqttQos1')}</option>
                                            <option value={2}>{t('meters.mqttQos2')}</option>
                                        </select>
                                        <p style={helpTextStyle}>
                                            {t('meters.mqttQosHelp')}
                                        </p>
                                    </div>

                                    {/* WhatWatt Go: what to set on the device */}
                                    {formData.device_type === 'whatwatt-go' && (
                                        <div style={{
                                            backgroundColor: 'var(--blue-50)',
                                            padding: '14px',
                                            borderRadius: '10px',
                                            marginBottom: '14px',
                                            border: '1px solid var(--blue-200)',
                                            fontSize: '13px',
                                            color: 'var(--blue-800)',
                                            lineHeight: 1.6
                                        }}>
                                            <strong>{t('meters.whatwattSetupTitle')}</strong><br />
                                            {t('meters.whatwattSetupUrl')}: <code>{`mqtt://${(connectionConfig.mqtt_broker && !['localhost', '127.0.0.1'].includes(connectionConfig.mqtt_broker)) ? connectionConfig.mqtt_broker : window.location.hostname}:${connectionConfig.mqtt_port || 1883}`}</code><br />
                                            {t('meters.whatwattSetupTopic')}: <code>{connectionConfig.mqtt_topic || '…'}</code><br />
                                            {t('meters.whatwattSetupTemplate')}:
                                            <pre style={{ margin: '6px 0 0', padding: '8px', background: 'var(--surface)', borderRadius: '6px', fontSize: '12px', overflowX: 'auto' }}>{`{
  "P_In": \${1_7_0}, "P_Out": \${2_7_0},
  "E_In": \${1_8_0}, "E_Out": \${2_8_0},
  "rP_In": \${3_7_0}, "rP_Out": \${4_7_0},
  "rE_In": \${3_8_0}, "rE_Out": \${4_8_0}
}`}</pre>
                                            <span style={{ fontSize: '12px' }}>{t('meters.whatwattSetupHint')}</span>
                                        </div>
                                    )}

                                    {/* Optional: which JSON key holds which value */}
                                    <MqttFieldMapping
                                        value={connectionConfig.mqtt_fields}
                                        onChange={(fm) => onConnectionConfigChange({ ...connectionConfig, mqtt_fields: fm })}
                                        meterId={editingMeter?.id}
                                        isMobile={isMobile}
                                    />

                                    {/* Supported Formats */}
                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        fontFamily: 'monospace',
                                        fontSize: '12px',
                                        border: '1px solid var(--gray-200)',
                                        lineHeight: '1.6'
                                    }}>
                                        <strong>{t('meters.mqttSupportedFormats')}</strong><br /><br />
                                        <strong>{t('meters.mqttShellyFormat')}:</strong><br />
                                        {`{ "id": 0, "total_act": 12345.67, "total_act_ret": 678.9 }`}<br /><br />

                                        <strong>{t('meters.mqttShelly2pmFormat')}:</strong><br />
                                        {`{ "id": 1, "aenergy": {"total": 170204.016}, "ret_aenergy": {"total": 168518.016} }`}<br /><br />

                                        <strong>WhatWatt Go (Payload Template):</strong><br />
                                        {`{ "P_In": 1.2, "P_Out": 0, "E_In": 12345.678, "E_Out": 2345.6 }`}<br /><br />

                                        <strong>{t('meters.mqttFormat1')}</strong><br />
                                        {`{ "device_id": "...", "energy": 123.456, "power": 1500 }`}<br /><br />

                                        <strong>{t('meters.mqttFormat2')}</strong><br />
                                        {`{ "energy": 123.456 }`} {t('common.or')} {`{ "power_kwh": 123.456 }`}<br /><br />

                                        <strong>{t('meters.mqttFormat3')}</strong><br />
                                        123.456
                                    </div>
                                </>
                            )}

                            {/* ===== UDP Configuration ===== */}
                            {formData.connection_type === 'udp' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--amber-50)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--amber-200)',
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '10px'
                                    }}>
                                        <AlertCircle size={18} color="#f59e0b" />
                                        <p style={{ fontSize: '13px', color: 'var(--amber-800)', margin: 0, fontWeight: '500' }}>
                                            {editingMeter ? t('chargers.existingUuidKeys') : t('meters.udpDeprecatedWarning')}
                                        </p>
                                    </div>

                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: isMobile ? '1fr' : '1fr 2fr',
                                        gap: '12px',
                                        marginBottom: '14px'
                                    }}>
                                        <div>
                                            <label style={labelStyle}>
                                                {t('meters.listenPort')} *
                                            </label>
                                            <input
                                                type="number"
                                                required
                                                value={connectionConfig.listen_port || 8888}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    listen_port: parseInt(e.target.value)
                                                })}
                                                placeholder="8888"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                            <p style={helpTextStyle}>
                                                {t('meters.samePort')}
                                            </p>
                                        </div>
                                        <div>
                                            <label style={labelStyle}>
                                                {t('meters.dataKey')} * ({t('meters.uuidPowerKwh')})
                                            </label>
                                            <input
                                                type="text"
                                                required
                                                value={connectionConfig.data_key || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    data_key: e.target.value
                                                })}
                                                placeholder="uuid_power_kwh"
                                                readOnly={!editingMeter}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={{ ...inputStyle(isMobile, true), fontSize: '12px' }}
                                            />
                                            <p style={helpTextStyle}>
                                                {editingMeter ? t('meters.dataKeyModifiable') : t('meters.dataKeyAutoGenerated')}
                                            </p>
                                        </div>
                                    </div>

                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        fontFamily: 'monospace',
                                        fontSize: '12px',
                                        border: '1px solid var(--gray-200)',
                                        lineHeight: '1.6'
                                    }}>
                                        <strong>{t('meters.loxoneConfiguration')}</strong><br />
                                        {t('meters.udpVirtualOutput')} {connectionConfig.listen_port || 8888}<br />
                                        {t('meters.udpCommand')} {"{\""}
                                        <span style={{ color: 'var(--brand)', fontWeight: 'bold' }}>
                                            {connectionConfig.data_key || 'YOUR_UUID_power_kwh'}
                                        </span>
                                        {"\": <v>}"}
                                    </div>
                                </>
                            )}

                            {/* ===== Modbus TCP Configuration ===== */}
                            {formData.connection_type === 'modbus_tcp' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--blue-50)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--blue-200)'
                                    }}>
                                        <p style={{ fontSize: '13px', color: 'var(--blue-800)', margin: 0 }}>
                                            <strong>{t('meters.modbusConfigTitle')}</strong><br />
                                            {t('meters.modbusConfigDescription')}
                                        </p>
                                    </div>

                                    {/* Device templates (fill the register map in one click) */}
                                    <div style={{ display: 'flex', alignItems: 'center', gap: '10px', flexWrap: 'wrap', marginBottom: '16px' }}>
                                        <span style={{ fontSize: '13px', color: 'var(--gray-600)', fontWeight: 600 }}>{t('meters.modbusTemplate')}:</span>
                                        <button
                                            type="button"
                                            className="ui-btn"
                                            onClick={() => onConnectionConfigChange({
                                                ...connectionConfig,
                                                port: connectionConfig.port || 502,
                                                unit_id: 1,
                                                function_code: 4,
                                                data_type: 'float32',
                                                register_count: 2,
                                                register_address: 549,
                                                has_export_register: true,
                                                export_register_address: 553,
                                                scale: 0.001,
                                                has_power_register: true,
                                                power_register_address: 501,
                                                power_export_register_address: 505,
                                                power_scale: 1,
                                                has_reactive_registers: true,
                                                reactive_power_in_address: 503,
                                                reactive_power_out_address: 507,
                                                reactive_energy_in_address: 551,
                                                reactive_energy_out_address: 555
                                            })}
                                            style={{ padding: '6px 12px', fontSize: '13px', borderRadius: '8px', border: '1px solid var(--blue-200)', background: 'var(--surface)', color: 'var(--blue-800)', cursor: 'pointer', fontWeight: 600 }}
                                        >
                                            WhatWatt Go
                                        </button>
                                        <span style={{ fontSize: '12px', color: 'var(--gray-500)' }}>{t('meters.modbusTemplateWhatwattHelp')}</span>
                                    </div>

                                    {/* IP + Port */}
                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: isMobile ? '1fr' : '2fr 1fr',
                                        gap: '12px',
                                        marginBottom: '14px'
                                    }}>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.ipAddress')} *
                                            </label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.ip_address || ''}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    ip_address: e.target.value
                                                })}
                                                placeholder="192.168.1.100"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>
                                                {t('meters.port')} *
                                            </label>
                                            <input
                                                type="number"
                                                required={!viaPreset}
                                                value={connectionConfig.port || 502}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    port: parseInt(e.target.value)
                                                })}
                                                placeholder="502"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                    </div>

                                    {/* Unit ID */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.modbusUnitId')} *
                                        </label>
                                        <input
                                            type="number"
                                            required
                                            value={connectionConfig.unit_id || 1}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                unit_id: parseInt(e.target.value)
                                            })}
                                            placeholder="1"
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        />
                                        <p style={helpTextStyle}>
                                            {t('meters.modbusUnitIdHelp')}
                                        </p>
                                    </div>

                                    {/* Function Code */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.modbusFunctionCode')} *
                                        </label>
                                        <select
                                            required
                                            value={connectionConfig.function_code || 3}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                function_code: parseInt(e.target.value)
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            <option value={3}>{t('meters.modbusFc03')}</option>
                                            <option value={4}>{t('meters.modbusFc04')}</option>
                                            <option value={1}>{t('meters.modbusFc01')}</option>
                                            <option value={2}>{t('meters.modbusFc02')}</option>
                                        </select>
                                        <p style={helpTextStyle}>
                                            {t('meters.modbusFunctionCodeHelp')}
                                        </p>
                                    </div>

                                    {/* Data Type */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>
                                            {t('meters.modbusDataType')} *
                                        </label>
                                        <select
                                            required
                                            value={connectionConfig.data_type || 'float32'}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                data_type: e.target.value,
                                                register_count: e.target.value === 'float32' ? 2 :
                                                    e.target.value === 'float64' ? 4 :
                                                        e.target.value === 'int32' ? 2 : 1
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            <option value="float32">{t('meters.modbusFloat32')}</option>
                                            <option value="float64">{t('meters.modbusFloat64')}</option>
                                            <option value="int32">{t('meters.modbusInt32')}</option>
                                            <option value="int16">{t('meters.modbusInt16')}</option>
                                            <option value="uint32">{t('meters.modbusUint32')}</option>
                                            <option value="uint16">{t('meters.modbusUint16')}</option>
                                        </select>
                                        <p style={helpTextStyle}>
                                            {t('meters.modbusDataTypeHelp')}
                                        </p>
                                    </div>

                                    {/* Scale */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>{t('meters.modbusScale')}</label>
                                        <input
                                            type="number"
                                            step="any"
                                            value={connectionConfig.scale ?? 1}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                scale: parseFloat(e.target.value) || 1
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        />
                                        <p style={helpTextStyle}>{t('meters.modbusScaleHelp')}</p>
                                    </div>

                                    {/* Import Energy */}
                                    <div style={{
                                        backgroundColor: 'var(--green-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        marginBottom: '14px',
                                        border: '1px solid var(--green-200)'
                                    }}>
                                        <strong style={{ color: 'var(--green-700)', fontSize: '13px' }}>{t('meters.modbusImportEnergy')}</strong>
                                        <div style={{ marginTop: '12px' }}>
                                            <label style={labelStyle}>
                                                {t('meters.modbusRegisterAddress')} *
                                            </label>
                                            <input
                                                type="number"
                                                required
                                                value={connectionConfig.register_address || 0}
                                                onChange={(e) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    register_address: parseInt(e.target.value)
                                                })}
                                                placeholder="0"
                                                onFocus={(e) => {
                                                    e.target.style.borderColor = 'var(--green-500)';
                                                    e.target.style.boxShadow = '0 0 0 3px rgba(34,197,94,0.1)';
                                                }}
                                                onBlur={(e) => {
                                                    e.target.style.borderColor = 'var(--green-200)';
                                                    e.target.style.boxShadow = 'none';
                                                }}
                                                style={{
                                                    ...inputStyle(isMobile),
                                                    borderColor: 'var(--green-200)'
                                                }}
                                            />
                                            <p style={{ fontSize: '11px', color: 'var(--green-700)', marginTop: '4px' }}>
                                                {t('meters.modbusRegisterAddressHelp')}
                                            </p>
                                        </div>
                                    </div>

                                    {/* Export Energy */}
                                    {(formData.meter_type === 'total_meter' || formData.meter_type === 'solar_meter') && (
                                        <div style={{
                                            backgroundColor: 'var(--amber-50)',
                                            padding: '14px',
                                            borderRadius: '10px',
                                            marginBottom: '14px',
                                            border: '1px solid var(--amber-200)'
                                        }}>
                                            <CustomCheckbox
                                                checked={connectionConfig.has_export_register === true}
                                                onChange={(checked) => onConnectionConfigChange({
                                                    ...connectionConfig,
                                                    has_export_register: checked
                                                })}
                                                label={t('meters.modbusExportRegister')}
                                            />

                                            {connectionConfig.has_export_register && (
                                                <div style={{ marginTop: '12px' }}>
                                                    <label style={labelStyle}>
                                                        {t('meters.modbusExportAddress')} *
                                                    </label>
                                                    <input
                                                        type="number"
                                                        required={connectionConfig.has_export_register}
                                                        value={connectionConfig.export_register_address || 0}
                                                        onChange={(e) => onConnectionConfigChange({
                                                            ...connectionConfig,
                                                            export_register_address: parseInt(e.target.value)
                                                        })}
                                                        placeholder="0"
                                                        onFocus={(e) => {
                                                            e.target.style.borderColor = 'var(--amber-500)';
                                                            e.target.style.boxShadow = '0 0 0 3px rgba(245,158,11,0.1)';
                                                        }}
                                                        onBlur={(e) => {
                                                            e.target.style.borderColor = 'var(--amber-200)';
                                                            e.target.style.boxShadow = 'none';
                                                        }}
                                                        style={{
                                                            ...inputStyle(isMobile),
                                                            borderColor: 'var(--amber-200)'
                                                        }}
                                                    />
                                                    <p style={{ fontSize: '11px', color: 'var(--amber-800)', marginTop: '4px' }}>
                                                        {t('meters.modbusExportAddressHelp')}
                                                    </p>
                                                </div>
                                            )}
                                        </div>
                                    )}

                                    {/* Live power (optional) */}
                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        marginBottom: '14px',
                                        border: '1px solid var(--gray-200)'
                                    }}>
                                        <CustomCheckbox
                                            checked={connectionConfig.has_power_register === true}
                                            onChange={(checked) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                has_power_register: checked
                                            })}
                                            label={t('meters.modbusPowerRegister')}
                                        />
                                        {connectionConfig.has_power_register && (
                                            <div style={{ display: 'grid', gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr 1fr', gap: '12px', marginTop: '12px' }}>
                                                <div>
                                                    <label style={labelStyle}>{t('meters.modbusPowerImportAddress')}</label>
                                                    <input type="number" value={connectionConfig.power_register_address ?? 0}
                                                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_register_address: parseInt(e.target.value) })}
                                                        onFocus={focusHandler} onBlur={blurHandler} style={inputStyle(isMobile)} />
                                                </div>
                                                <div>
                                                    <label style={labelStyle}>{t('meters.modbusPowerExportAddress')}</label>
                                                    <input type="number" value={connectionConfig.power_export_register_address ?? -1}
                                                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_export_register_address: parseInt(e.target.value) })}
                                                        onFocus={focusHandler} onBlur={blurHandler} style={inputStyle(isMobile)} />
                                                </div>
                                                <div>
                                                    <label style={labelStyle}>{t('meters.modbusPowerScale')}</label>
                                                    <input type="number" step="any" value={connectionConfig.power_scale ?? 1}
                                                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_scale: parseFloat(e.target.value) || 1 })}
                                                        onFocus={focusHandler} onBlur={blurHandler} style={inputStyle(isMobile)} />
                                                </div>
                                                <p style={{ ...helpTextStyle, gridColumn: '1 / -1', margin: 0 }}>{t('meters.modbusPowerHelp')}</p>
                                            </div>
                                        )}
                                        <div style={{ marginTop: '12px' }}>
                                            <CustomCheckbox
                                                checked={connectionConfig.has_reactive_registers === true}
                                                onChange={(checked) => onConnectionConfigChange({ ...connectionConfig, has_reactive_registers: checked })}
                                                label={t('meters.modbusReactiveRegisters')}
                                            />
                                        </div>
                                        {connectionConfig.has_reactive_registers && (
                                            <div style={{ display: 'grid', gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr', gap: '12px', marginTop: '12px' }}>
                                                {([
                                                    ['reactive_power_in_address', 'meters.fieldReactivePowerIn'],
                                                    ['reactive_power_out_address', 'meters.fieldReactivePowerOut'],
                                                    ['reactive_energy_in_address', 'meters.fieldReactiveEnergyIn'],
                                                    ['reactive_energy_out_address', 'meters.fieldReactiveEnergyOut'],
                                                ] as const).map(([key, label]) => (
                                                    <div key={key}>
                                                        <label style={labelStyle}>{t(label)}</label>
                                                        <input type="number" value={connectionConfig[key] ?? -1}
                                                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, [key]: parseInt(e.target.value) })}
                                                            onFocus={focusHandler} onBlur={blurHandler} style={inputStyle(isMobile)} />
                                                    </div>
                                                ))}
                                                <p style={{ ...helpTextStyle, gridColumn: '1 / -1', margin: 0 }}>{t('meters.modbusReactiveHelp')}</p>
                                            </div>
                                        )}
                                    </div>

                                    {/* Summary */}
                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        fontFamily: 'monospace',
                                        fontSize: '12px',
                                        border: '1px solid var(--gray-200)',
                                        lineHeight: '1.6'
                                    }}>
                                        <strong>{t('meters.modbusSummary')}:</strong><br />
                                        {connectionConfig.ip_address || '192.168.1.100'}:{connectionConfig.port || 502}<br />
                                        {t('meters.modbusUnit')}: {connectionConfig.unit_id || 1} | FC{String(connectionConfig.function_code || 3).padStart(2, '0')}<br />
                                        {t('meters.modbusType')}: {connectionConfig.data_type || 'float32'}<br />
                                        {t('meters.modbusImport')}@{connectionConfig.register_address || 0}
                                        {connectionConfig.has_export_register && ` | ${t('meters.modbusExport')}@${connectionConfig.export_register_address || 0}`}
                                    </div>
                                </>
                            )}

                            {/* ===== Kostal Inverter Configuration ===== */}
                            {formData.connection_type === 'kostal' && (
                                <>
                                    <div style={{
                                        backgroundColor: 'var(--blue-50)',
                                        padding: '12px 14px',
                                        borderRadius: '10px',
                                        marginBottom: '16px',
                                        border: '1px solid var(--blue-200)',
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '10px'
                                    }}>
                                        <Cable size={18} color="#3b82f6" />
                                        <p style={{ fontSize: '13px', color: 'var(--blue-800)', margin: 0, fontWeight: '500' }}>
                                            {t('meters.kostalDescription')}
                                        </p>
                                    </div>

                                    {/* IP + Port */}
                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: isMobile ? '1fr' : '2fr 1fr',
                                        gap: '12px',
                                        marginBottom: '14px'
                                    }}>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>{t('meters.ipAddress')} *</label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.ip_address || ''}
                                                onChange={(e) => onConnectionConfigChange({ ...connectionConfig, ip_address: e.target.value })}
                                                placeholder="192.168.1.100"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>{t('meters.port')}</label>
                                            <input
                                                type="number"
                                                value={connectionConfig.port ?? 1502}
                                                onChange={(e) => onConnectionConfigChange({ ...connectionConfig, port: parseInt(e.target.value) || 1502 })}
                                                placeholder="1502"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                    </div>

                                    {/* Unit ID */}
                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>{t('meters.modbusUnitId')}</label>
                                        <input
                                            type="number"
                                            value={connectionConfig.unit_id ?? 71}
                                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, unit_id: parseInt(e.target.value) || 71 })}
                                            placeholder="71"
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        />
                                        <p style={helpTextStyle}>{t('meters.kostalUnitIdHelp')}</p>
                                    </div>

                                    <div style={{
                                        backgroundColor: 'var(--gray-50)',
                                        padding: '14px',
                                        borderRadius: '10px',
                                        fontSize: '12px',
                                        border: '1px solid var(--gray-200)',
                                        lineHeight: '1.6',
                                        color: 'var(--gray-500)'
                                    }}>
                                        <strong>{t('meters.kostalReadsTitle')}</strong><br />
                                        {t('meters.kostalReadsBody')}
                                    </div>
                                </>
                            )}

                            {/* ===== E3/DC Hauskraftwerk Configuration ===== */}
                            {formData.connection_type === 'e3dc' && (
                                <>
                                    <p style={{ fontSize: '13px', color: 'var(--gray-500)', marginBottom: '14px', lineHeight: 1.5 }}>
                                        {t('meters.e3dcIntro')}
                                    </p>

                                    <div style={{ marginBottom: '14px' }}>
                                        <label style={labelStyle}>{t('meters.e3dcProtocol')} *</label>
                                        <select
                                            required
                                            value={connectionConfig.e3dc_protocol || 'modbus'}
                                            onChange={(e) => onConnectionConfigChange({
                                                ...connectionConfig,
                                                e3dc_protocol: e.target.value as 'modbus' | 'rscp',
                                                e3dc_port: e.target.value === 'rscp' ? 5033 : 502
                                            })}
                                            onFocus={focusHandler}
                                            onBlur={blurHandler}
                                            style={inputStyle(isMobile)}
                                        >
                                            <option value="modbus">{t('meters.e3dcProtocolModbus')}</option>
                                            <option value="rscp">{t('meters.e3dcProtocolRscp')}</option>
                                        </select>
                                        {/* The value read is derived from the meter type chosen above —
                                            no separate (contradictory) selection. */}
                                        <p style={helpTextStyle}>
                                            {t('meters.e3dcReads')}:{' '}
                                            <strong>{
                                                formData.meter_type === 'solar_meter' ? t('meters.e3dcValuePv')
                                                : formData.meter_type === 'battery_meter' ? t('meters.e3dcValueBattery')
                                                : formData.meter_type === 'house_meter' ? t('meters.e3dcValueHome')
                                                : t('meters.e3dcValueGrid')
                                            }</strong>
                                        </p>
                                    </div>

                                    <div style={{ display: 'grid', gridTemplateColumns: '2fr 1fr', gap: '12px', marginBottom: '14px' }}>
                                        <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                            <label style={labelStyle}>{t('meters.e3dcHost')} *</label>
                                            <input
                                                type="text"
                                                required={!viaPreset}
                                                value={connectionConfig.e3dc_host || ''}
                                                onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_host: e.target.value })}
                                                placeholder="192.168.1.50"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                        <div>
                                            <label style={labelStyle}>{t('meters.e3dcPort')}</label>
                                            <input
                                                type="number"
                                                value={connectionConfig.e3dc_port ?? (connectionConfig.e3dc_protocol === 'rscp' ? 5033 : 502)}
                                                onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_port: parseInt(e.target.value) || 0 })}
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                        </div>
                                    </div>

                                    {connectionConfig.e3dc_protocol === 'rscp' ? (
                                        <>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                                <label style={labelStyle}>{t('meters.e3dcUser')} *</label>
                                                <input
                                                    type="text"
                                                    required={!viaPreset}
                                                    value={connectionConfig.e3dc_user || ''}
                                                    onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_user: e.target.value })}
                                                    placeholder="your.email@example.com"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile)}
                                                />
                                            </div>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                                                <label style={labelStyle}>{t('meters.e3dcPassword')} *</label>
                                                <input
                                                    type="password"
                                                    required={!viaPreset}
                                                    value={connectionConfig.e3dc_password || ''}
                                                    onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_password: e.target.value })}
                                                    placeholder="••••••••"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile)}
                                                />
                                            </div>
                                            <div data-preset-hidden={viaPreset ? "true" : undefined}>
                                                <label style={labelStyle}>{t('meters.e3dcRscpKey')} *</label>
                                                <input
                                                    type="password"
                                                    required={!viaPreset}
                                                    value={connectionConfig.e3dc_rscp_key || ''}
                                                    onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_rscp_key: e.target.value })}
                                                    placeholder="RSCP password set on the device screen"
                                                    onFocus={focusHandler}
                                                    onBlur={blurHandler}
                                                    style={inputStyle(isMobile)}
                                                />
                                                <p style={helpTextStyle}>
                                                    {t('meters.e3dcRscpKeyHint')}
                                                </p>
                                            </div>
                                        </>
                                    ) : (
                                        <div style={{ marginBottom: '14px' }}>
                                            <label style={labelStyle}>{t('meters.e3dcUnitId')}</label>
                                            <input
                                                type="number"
                                                value={connectionConfig.e3dc_unit_id ?? 1}
                                                onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_unit_id: parseInt(e.target.value) || 1 })}
                                                placeholder="1"
                                                onFocus={focusHandler}
                                                onBlur={blurHandler}
                                                style={inputStyle(isMobile)}
                                            />
                                            <p style={helpTextStyle}>
                                                {t('meters.e3dcUnitIdHint')}
                                            </p>
                                        </div>
                                    )}

                                    {formData.meter_type === 'solar_meter' && (
                                        <div style={{ marginTop: '14px' }}>
                                            <CustomCheckbox
                                                checked={connectionConfig.e3dc_external_power === true}
                                                onChange={(checked) => onConnectionConfigChange({ ...connectionConfig, e3dc_external_power: checked })}
                                                label={t('meters.e3dcExternalPower')}
                                            />
                                        </div>
                                    )}
                                </>
                            )}
                        </div>

                        {/* Options Section */}
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            borderRadius: '12px',
                            padding: isMobile ? '16px' : '20px',
                            border: '1px solid var(--gray-200)',
                            marginBottom: '16px'
                        }}>
                            <h3 style={{
                                fontSize: '14px',
                                fontWeight: '700',
                                color: 'var(--gray-700)',
                                marginBottom: '16px',
                                textTransform: 'uppercase',
                                letterSpacing: '0.5px'
                            }}>
                                {t('common.options') || 'Options'}
                            </h3>

                            {/* Active Checkbox */}
                            <div style={{ marginBottom: '14px' }}>
                                <CustomCheckbox
                                    checked={formData.is_active !== false}
                                    onChange={(checked) => onFormDataChange({
                                        ...formData,
                                        is_active: checked
                                    })}
                                    label={t('meters.activeCollectData')}
                                />
                            </div>

                            {/* MID-certified Checkbox — billing validity.
                                Not shown for virtual (computed) meters, which are
                                never physical billing meters. */}
                            {formData.connection_type !== 'virtual' && (
                                <div style={{
                                    marginBottom: '14px',
                                    padding: '14px',
                                    borderRadius: '10px',
                                    border: `1px solid ${formData.is_mid_certified !== false ? 'var(--green-200)' : 'var(--amber-200)'}`,
                                    backgroundColor: formData.is_mid_certified !== false ? 'var(--green-50)' : 'var(--amber-50)'
                                }}>
                                    <CustomCheckbox
                                        checked={formData.is_mid_certified !== false}
                                        onChange={(checked) => onFormDataChange({
                                            ...formData,
                                            is_mid_certified: checked
                                        })}
                                        label={t('meters.midCertified')}
                                    />
                                    <p style={{ ...helpTextStyle, marginTop: '8px', display: 'flex', alignItems: 'center', gap: '6px' }}>
                                        <ShieldCheck size={13} color={formData.is_mid_certified !== false ? '#16a34a' : '#d97706'} />
                                        <span>
                                            {formData.is_mid_certified !== false
                                                ? t('meters.midCertifiedHelp')
                                                : t('meters.midNotCertifiedHelp')}
                                            {' '}<InfoTip term="mid" size={12} />
                                        </span>
                                    </p>
                                </div>
                            )}

                            {/* Notes */}
                            <div>
                                <label style={labelStyle}>
                                    {t('common.notes')}
                                </label>
                                <textarea
                                    value={formData.notes || ''}
                                    onChange={(e) => onFormDataChange({ ...formData, notes: e.target.value })}
                                    rows={2}
                                    onFocus={focusHandler as any}
                                    onBlur={blurHandler as any}
                                    style={{
                                        ...inputStyle(isMobile),
                                        fontFamily: 'inherit',
                                        resize: 'vertical',
                                        minHeight: '60px'
                                    }}
                                />
                            </div>
                        </div>
                    </form>
                </div>

                {/* Footer */}
                <div style={{
                    padding: isMobile ? '16px 20px' : '16px 28px',
                    borderTop: '1px solid var(--gray-100)',
                    display: 'flex',
                    gap: '12px',
                    flexShrink: 0,
                    backgroundColor: 'var(--surface)'
                }}>
                    <button
                        type="button"
                        onClick={onCancel}
                        style={{
                            flex: 1,
                            padding: '12px',
                            backgroundColor: 'var(--surface)',
                            color: 'var(--gray-700)',
                            border: '1px solid var(--gray-200)',
                            borderRadius: '10px',
                            fontSize: '14px',
                            fontWeight: '600',
                            cursor: 'pointer',
                            transition: 'all 0.2s'
                        }}
                        onMouseEnter={(e) => {
                            e.currentTarget.style.backgroundColor = 'var(--gray-50)';
                            e.currentTarget.style.borderColor = 'var(--gray-300)';
                        }}
                        onMouseLeave={(e) => {
                            e.currentTarget.style.backgroundColor = 'var(--surface)';
                            e.currentTarget.style.borderColor = 'var(--gray-200)';
                        }}
                    >
                        {t('common.cancel')}
                    </button>
                    <button
                        type="submit"
                        form="meter-form"
                        style={{
                            flex: 1,
                            padding: '12px',
                            background: 'var(--brand)',
                            color: 'white',
                            border: 'none',
                            borderRadius: '10px',
                            fontSize: '14px',
                            fontWeight: '600',
                            cursor: 'pointer',
                            boxShadow: '0 2px 8px rgba(13, 96, 115, 0.3)',
                            transition: 'all 0.2s'
                        }}
                        onMouseEnter={(e) => {
                            e.currentTarget.style.boxShadow = '0 4px 12px rgba(13, 96, 115, 0.4)';
                            e.currentTarget.style.transform = 'translateY(-1px)';
                        }}
                        onMouseLeave={(e) => {
                            e.currentTarget.style.boxShadow = '0 2px 8px rgba(13, 96, 115, 0.3)';
                            e.currentTarget.style.transform = 'translateY(0)';
                        }}
                    >
                        {editingMeter ? t('common.update') : t('common.create')}
                    </button>
                </div>
            </div>
        </div>

        <style>{`
            @keyframes mfm-spin {
                0% { transform: rotate(0deg); }
                100% { transform: rotate(360deg); }
            }
            @keyframes mfm-fadeIn {
                from { opacity: 0; }
                to { opacity: 1; }
            }
            @keyframes mfm-slideUp {
                from { opacity: 0; transform: translateY(20px) scale(0.98); }
                to { opacity: 1; transform: translateY(0) scale(1); }
            }
        `}</style>
        </>
    );
}
