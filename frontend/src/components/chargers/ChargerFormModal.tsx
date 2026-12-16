import React, { useState, useEffect } from 'react';
import { X, Info, Wifi, AlertCircle, AlertTriangle, Car, Check } from 'lucide-react';
import type { Charger, Building as BuildingType, LoxoneControl } from '../../types';
import type { ChargerConnectionConfig } from './hooks/useChargerForm';
import { CHARGER_PRESETS, getPreset } from '../chargerPresets';
import LoxoneDiscovery from '../LoxoneDiscovery';
import ProfilePicker, { usePresetActive } from '../connections/ProfilePicker';
import { api } from '../../api/client';

interface ChargerFormModalProps {
  editingCharger: Charger | null;
  formData: Partial<Charger>;
  connectionConfig: ChargerConnectionConfig;
  buildings: BuildingType[];
  onSubmit: (e: React.FormEvent) => void;
  onClose: () => void;
  onFormDataChange: (data: Partial<Charger>) => void;
  onConnectionConfigChange: (config: ChargerConnectionConfig) => void;
  onPresetChange: (preset: string) => void;
  onShowInstructions: () => void;
  t: (key: string) => string;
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

const helpTextStyle: React.CSSProperties = {
    fontSize: '11px',
    color: 'var(--gray-400)',
    marginTop: '4px',
    lineHeight: '1.4'
};

const smallLabelStyle: React.CSSProperties = {
    display: 'block',
    marginBottom: '4px',
    fontSize: '12px',
    fontWeight: '600',
    color: 'var(--gray-700)'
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

export default function ChargerFormModal({
  editingCharger,
  formData,
  connectionConfig,
  buildings,
  onSubmit,
  onClose,
  onFormDataChange,
  onConnectionConfigChange,
  onPresetChange,
  onShowInstructions,
  t
}: ChargerFormModalProps) {
  const [isMobile, setIsMobile] = useState(window.innerWidth < 768);
  // Linked to a preset: host, user and password come from it, the fields are hidden.
  const viaPreset = usePresetActive(formData.connection_type || '', connectionConfig as any);
  // Discovered Loxone controls (auto-discovery picker). Config-only, never billing.
  const [loxoneControls, setLoxoneControls] = useState<LoxoneControl[]>([]);

  useEffect(() => {
    const handleResize = () => setIsMobile(window.innerWidth < 768);
    window.addEventListener('resize', handleResize);
    return () => window.removeEventListener('resize', handleResize);
  }, []);

  const getCurrentPreset = () => {
    return getPreset(formData.preset || 'weidmuller');
  };

  // Determine if we're using single-block mode
  // Media switched off in Settings › Verbindungen are hidden from the menus,
  // except the one this charger already uses.
  const [disabledMedia, setDisabledMedia] = useState<string[]>([]);
  useEffect(() => { api.getDisabledMedia().then(setDisabledMedia).catch(() => {}); }, []);
  const showMedia = (type: string) => !disabledMedia.includes(type) || formData.connection_type === type;

  const isSingleBlockMode = connectionConfig.loxone_uuid_mode === 'single';
  const isMultiUuidMode = !isSingleBlockMode && formData.connection_type === 'loxone_api';

  // Debug logging
  React.useEffect(() => {
    console.log('🖨️ MODAL RENDER STATE:');
    console.log('  Preset:', formData.preset);
    console.log('  UUID Mode:', connectionConfig.loxone_uuid_mode);
    console.log('  Is Single Block Mode:', isSingleBlockMode);
    console.log('  Is Multi UUID Mode:', isMultiUuidMode);
    console.log('  Connection Type:', formData.connection_type);
    console.log('  Block UUID from connectionConfig:', connectionConfig.loxone_charger_block_uuid);
    console.log('  Has block UUID:', !!connectionConfig.loxone_charger_block_uuid);
  }, [formData.preset, connectionConfig.loxone_uuid_mode, isSingleBlockMode, isMultiUuidMode, formData.connection_type, connectionConfig.loxone_charger_block_uuid]);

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
      animation: 'cfm-fadeIn 0.2s ease-out'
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
        animation: 'cfm-slideUp 0.3s ease-out'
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
              <Car size={20} color="white" />
            </div>
            <div>
              <h2 style={{
                fontSize: isMobile ? '18px' : '20px',
                fontWeight: '700',
                color: 'var(--gray-800)',
                margin: 0
              }}>
                {editingCharger ? t('chargers.editCharger') : t('chargers.addCharger')}
              </h2>
              <p style={{ fontSize: '12px', color: 'var(--gray-400)', margin: 0 }}>
                {editingCharger ? formData.name || '' : t('chargers.subtitle')}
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
              title={t('chargers.setupInstructions')}
              onMouseEnter={(e) => e.currentTarget.style.backgroundColor = 'var(--tint-f5f3ff)'}
              onMouseLeave={(e) => e.currentTarget.style.backgroundColor = 'transparent'}
            >
              <Info size={20} />
            </button>
          </div>
          <button
            type="button"
            onClick={onClose}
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
          <form id="charger-form" onSubmit={onSubmit}>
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
                {t('common.name')} & {t('chargers.brandPreset')}
              </h3>

              {/* Name */}
              <div style={{ marginBottom: '14px' }}>
                <label style={labelStyle}>{t('common.name')} *</label>
                <input
                  type="text"
                  required
                  value={formData.name}
                  onChange={(e) => onFormDataChange({ ...formData, name: e.target.value })}
                  onFocus={focusHandler}
                  onBlur={blurHandler}
                  style={inputStyle(isMobile)}
                />
              </div>

              {/* Brand/Preset */}
              <div style={{ marginBottom: '14px' }}>
                <label style={labelStyle}>{t('chargers.brandPreset')} *</label>
                <select
                  required
                  value={formData.brand}
                  onChange={(e) => onPresetChange(e.target.value)}
                  onFocus={focusHandler}
                  onBlur={blurHandler}
                  style={inputStyle(isMobile)}
                >
                  {Object.values(CHARGER_PRESETS)
                    .filter(preset => !(preset.name === 'zaptec' || preset.name === 'e3dc') || !disabledMedia.includes(preset.name) || formData.brand === preset.name)
                    .map(preset => (
                    <option key={preset.name} value={preset.name}>{preset.label}</option>
                  ))}
                </select>
                <p style={helpTextStyle}>
                  {getCurrentPreset().description}
                </p>
              </div>

              {/* Building */}
              <div style={{ marginBottom: '14px' }}>
                <label style={labelStyle}>{t('users.building')} *</label>
                <select
                  required
                  value={formData.building_id}
                  onChange={(e) => onFormDataChange({ ...formData, building_id: parseInt(e.target.value) })}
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

              {/* Billing Method */}
              <div style={{ marginBottom: '14px' }}>
                <label style={labelStyle}>{t('chargers.billingMethod')}</label>
                <select
                  value={formData.billing_method || 'mode_based'}
                  onChange={(e) => onFormDataChange({ ...formData, billing_method: e.target.value })}
                  onFocus={focusHandler}
                  onBlur={blurHandler}
                  style={inputStyle(isMobile)}
                >
                  <option value="mode_based">{t('chargers.billingModeBased')}</option>
                  <option value="solar_split">{t('chargers.billingSolarSplit')}</option>
                  <option value="pvision_mode">{t('chargers.billingPVisionMode')}</option>
                </select>
                <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: '6px 2px 0' }}>
                  {(formData.billing_method || 'mode_based') === 'pvision_mode'
                    ? t('chargers.billingPVisionModeHint')
                    : (formData.billing_method || 'mode_based') === 'solar_split'
                    ? t('chargers.billingSolarSplitHint')
                    : formData.preset === 'e3dc'
                      ? t('chargers.billingE3dcModeHint')
                      : t('chargers.billingModeBasedHint')}
                </p>
                {formData.billing_method === 'pvision_mode' && (
                  <div style={{ marginTop: '10px' }}>
                    <label style={labelStyle}>{t('chargers.pvisionFallback')}</label>
                    <select
                      value={connectionConfig.pvision_fallback || 'solar'}
                      onChange={(e) => onConnectionConfigChange({ ...connectionConfig, pvision_fallback: e.target.value })}
                      onFocus={focusHandler}
                      onBlur={blurHandler}
                      style={inputStyle(isMobile)}
                    >
                      <option value="solar">{t('chargers.pvisionModeSolar')}</option>
                      <option value="soft">{t('chargers.pvisionModeSoft')}</option>
                      <option value="full">{t('chargers.pvisionModeFull')}</option>
                    </select>
                    <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: '6px 2px 0' }}>{t('chargers.pvisionFallbackHint')}</p>
                  </div>
                )}
              </div>

              {/* Connection Type (not for Zaptec or E3/DC, which force their own) */}
              {formData.preset !== 'zaptec' && formData.preset !== 'e3dc' && (
                <div>
                  <label style={labelStyle}>{t('meters.connectionType')} *</label>
                  <select
                    required
                    value={formData.connection_type}
                    onChange={(e) => onFormDataChange({ ...formData, connection_type: e.target.value })}
                    onFocus={focusHandler}
                    onBlur={blurHandler}
                    style={inputStyle(isMobile)}
                  >
                    {showMedia('loxone_api') && <option value="loxone_api">{t('chargers.loxoneApiRecommended')}</option>}
                    {showMedia('udp') && <option value="udp">{t('chargers.udpAlternative')}</option>}
                    {showMedia('http') && <option value="http">{t('meters.http')}</option>}
                    {showMedia('modbus_tcp') && <option value="modbus_tcp">{t('meters.modbusTcp')}</option>}
                  </select>
                </div>
              )}
            </div>

            {/* Connection Config Section */}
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
                {t('chargers.connectionConfig')}
              </h3>

              {/* Connection preset (Settings › Verbindungen) */}
              <ProfilePicker
                connectionType={formData.connection_type || ''}
                config={connectionConfig as any}
                onChange={(c) => onConnectionConfigChange(c)}
              />

              {/* ===== Loxone API ===== */}
              {(isSingleBlockMode || isMultiUuidMode) && (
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
                      {isSingleBlockMode ? t('chargers.singleBlockMode') : t('chargers.loxoneApiDescription')}
                    </p>
                  </div>

                  {/* Connection Mode */}
                  <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('meters.loxoneConnectionMode')} *</label>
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

                  {/* UUID Mode (Weidmüller only) */}
                  {formData.preset === 'weidmuller' && (
                    <div style={{ marginBottom: '14px' }}>
                      <label style={labelStyle}>{t('chargers.loxoneUuidMode')} *</label>
                      <select
                        required
                        value={connectionConfig.loxone_uuid_mode || 'multi'}
                        onChange={(e) => onConnectionConfigChange({
                          ...connectionConfig,
                          loxone_uuid_mode: e.target.value as 'single' | 'multi'
                        })}
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      >
                        <option value="multi">{t('chargers.loxoneUuidModeMulti')}</option>
                        <option value="single">{t('chargers.loxoneUuidModeSingle')}</option>
                      </select>
                      <p style={helpTextStyle}>
                        {connectionConfig.loxone_uuid_mode === 'single'
                          ? t('chargers.loxoneUuidModeSingleHelp')
                          : t('chargers.loxoneUuidModeMultiHelp')}
                      </p>
                    </div>
                  )}

                  {/* Remote: MAC / Local: IP */}
                  {connectionConfig.loxone_connection_mode === 'remote' ? (
                    <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                      <label style={labelStyle}>{t('meters.loxoneMacAddress')} *</label>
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
                      <p style={helpTextStyle}>{t('meters.loxoneMacAddressHelp')}</p>
                      <div style={{
                        backgroundColor: 'var(--amber-50)',
                        padding: '12px',
                        borderRadius: '8px',
                        marginTop: '8px',
                        border: '1px solid var(--amber-200)'
                      }}>
                        <p style={{ fontSize: '12px', color: 'var(--amber-800)', margin: 0 }}>
                          <strong style={{ display: 'inline-flex', alignItems: 'center', gap: '4px' }}>
                            <AlertTriangle size={14} style={{ display: 'inline' }} />
                            {t('meters.loxoneCloudDnsTitle')}
                          </strong><br />
                          {t('meters.loxoneCloudDnsDescription')}
                          <br /><br />
                          <strong>{t('meters.loxoneMacAddressLocationTitle')}:</strong><br />
                          {t('meters.loxoneMacAddressLocation')}
                        </p>
                      </div>
                    </div>
                  ) : (
                    <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                      <label style={labelStyle}>{t('chargers.loxoneHost')} *</label>
                      <input
                        type="text"
                        required={!viaPreset}
                        value={connectionConfig.loxone_host || ''}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_host: e.target.value })}
                        placeholder="192.168.1.100"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                      <p style={helpTextStyle}>{t('chargers.loxoneHostDescription')}</p>
                    </div>
                  )}

                  {isSingleBlockMode ? (
                    /* SINGLE-BLOCK MODE */
                    <div style={{ marginBottom: '14px' }}>
                      <label style={labelStyle}>{t('chargers.chargerBlockUuid')} *</label>
                      <input
                        type="text"
                        required
                        value={connectionConfig.loxone_charger_block_uuid || ''}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_charger_block_uuid: e.target.value })}
                        placeholder="1ea26192-03d0-8c9b-ffff..."
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile, true)}
                      />
                      <p style={helpTextStyle}>{t('chargers.chargerBlockUuidDescription')}</p>
                    </div>
                  ) : (
                    /* MULTI-UUID MODE */
                    <>
                      <div style={{
                        display: 'grid',
                        gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                        gap: '12px',
                        marginBottom: '14px'
                      }}>
                        <div>
                          <label style={labelStyle}>{t('chargers.loxonePowerUuid')} *</label>
                          <input
                            type="text"
                            required
                            value={connectionConfig.loxone_power_uuid || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_power_uuid: e.target.value })}
                            placeholder="1a2b3c4d-..."
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                        <div>
                          <label style={labelStyle}>{t('chargers.loxoneStateUuid')} *</label>
                          <input
                            type="text"
                            required
                            value={connectionConfig.loxone_state_uuid || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_state_uuid: e.target.value })}
                            placeholder="2b3c4d5e-..."
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                      </div>

                      <div style={{
                        display: 'grid',
                        gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                        gap: '12px',
                        marginBottom: '14px'
                      }}>
                        <div>
                          <label style={labelStyle}>{t('chargers.loxoneUserIdUuid')} *</label>
                          <input
                            type="text"
                            required
                            value={connectionConfig.loxone_user_id_uuid || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_user_id_uuid: e.target.value })}
                            placeholder="3c4d5e6f-..."
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                        <div>
                          <label style={labelStyle}>{t('chargers.loxoneModeUuid')} *</label>
                          <input
                            type="text"
                            required
                            value={connectionConfig.loxone_mode_uuid || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_mode_uuid: e.target.value })}
                            placeholder="4d5e6f7g-..."
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                      </div>

                      <p style={helpTextStyle}>{t('chargers.loxoneUuidsDescription')}</p>
                    </>
                  )}

                  {/* Credentials */}
                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                    gap: '12px',
                    marginBottom: '14px'
                  }}>
                    <div data-preset-hidden={viaPreset ? "true" : undefined}>
                      <label style={labelStyle}>{t('chargers.loxoneUsername')} *</label>
                      <input
                        type="text"
                        required={!viaPreset}
                        value={connectionConfig.loxone_username || ''}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_username: e.target.value })}
                        placeholder="admin"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div data-preset-hidden={viaPreset ? "true" : undefined}>
                      <label style={labelStyle}>{t('chargers.loxonePassword')} *</label>
                      <input
                        type="password"
                        required={!viaPreset}
                        value={connectionConfig.loxone_password || ''}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_password: e.target.value })}
                        placeholder="••••••••"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>

                  {/* Auto-discovery: pick the charger block instead of typing the UUID */}
                  <LoxoneDiscovery
                    host={connectionConfig.loxone_host || ''}
                    username={connectionConfig.loxone_username || ''}
                    password={connectionConfig.loxone_password || ''}
                                        profileId={viaPreset ? (connectionConfig as any).profile_id : undefined}
                    category="charger"
                    onControls={setLoxoneControls}
                    isMobile={isMobile}
                  />
                  {loxoneControls.length > 0 && (
                    isSingleBlockMode ? (
                      <div style={{ marginBottom: '14px' }}>
                        <label style={labelStyle}>{t('chargers.loxonePickBlock')}</label>
                        <select
                          value={connectionConfig.loxone_charger_block_uuid || ''}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, loxone_charger_block_uuid: e.target.value })}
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
                    ) : (
                      <>
                        {([
                          { key: 'loxone_power_uuid', label: t('chargers.loxonePowerUuid') },
                          { key: 'loxone_state_uuid', label: t('chargers.loxoneStateUuid') },
                          { key: 'loxone_user_id_uuid', label: t('chargers.loxoneUserIdUuid') },
                          { key: 'loxone_mode_uuid', label: t('chargers.loxoneModeUuid') },
                        ] as const).map(({ key, label }) => (
                          <div key={key} style={{ marginBottom: '14px' }}>
                            <label style={labelStyle}>{t('chargers.loxonePickFor')} {label}</label>
                            <select
                              value={(connectionConfig as any)[key] || ''}
                              onChange={(e) => onConnectionConfigChange({ ...connectionConfig, [key]: e.target.value })}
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
                        ))}
                      </>
                    )
                  )}
                </>
              )}

              {/* ===== UDP ===== */}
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
                      {editingCharger ? t('chargers.existingUuidKeys') : t('chargers.udpDeprecatedWarning')}
                    </p>
                  </div>

                  <div style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('meters.listenPort')} *</label>
                    <input
                      type="number"
                      required
                      value={connectionConfig.listen_port}
                      onChange={(e) => onConnectionConfigChange({ ...connectionConfig, listen_port: parseInt(e.target.value) })}
                      placeholder="8888"
                      onFocus={focusHandler}
                      onBlur={blurHandler}
                      style={inputStyle(isMobile)}
                    />
                  </div>

                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                    gap: '12px',
                    marginBottom: '14px'
                  }}>
                    <div>
                      <label style={labelStyle}>{t('chargers.powerKey')} *</label>
                      <input
                        type="text"
                        required
                        value={connectionConfig.power_key}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_key: e.target.value })}
                        readOnly={!editingCharger}
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile, true)}
                      />
                    </div>
                    <div>
                      <label style={labelStyle}>{t('chargers.stateKey')} *</label>
                      <input
                        type="text"
                        required
                        value={connectionConfig.state_key}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_key: e.target.value })}
                        readOnly={!editingCharger}
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile, true)}
                      />
                    </div>
                  </div>
                </>
              )}

              {/* ===== Zaptec API ===== */}
              {formData.connection_type === 'zaptec_api' && (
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
                      {t('chargers.zaptecCloudApi')}
                    </p>
                  </div>

                  <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('chargers.zaptecUsernameEmail')} *</label>
                    <input
                      type="email"
                      required={!viaPreset}
                      value={connectionConfig.zaptec_username || ''}
                      onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_username: e.target.value })}
                      placeholder="your.email@example.com"
                      onFocus={focusHandler}
                      onBlur={blurHandler}
                      style={inputStyle(isMobile)}
                    />
                  </div>

                  <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('chargers.zaptecPassword')} *</label>
                    <input
                      type="password"
                      required={!viaPreset}
                      value={connectionConfig.zaptec_password || ''}
                      onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_password: e.target.value })}
                      placeholder="••••••••"
                      onFocus={focusHandler}
                      onBlur={blurHandler}
                      style={inputStyle(isMobile)}
                    />
                  </div>

                  <div style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('chargers.zaptecChargerId')} *</label>
                    <input
                      type="text"
                      required
                      value={connectionConfig.zaptec_charger_id || ''}
                      onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_charger_id: e.target.value })}
                      placeholder="XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX"
                      onFocus={focusHandler}
                      onBlur={blurHandler}
                      style={inputStyle(isMobile, true)}
                    />
                  </div>

                  <div>
                    <label style={labelStyle}>{t('chargers.zaptecInstallationId')}</label>
                    <input
                      type="text"
                      value={connectionConfig.zaptec_installation_id || ''}
                      onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_installation_id: e.target.value })}
                      placeholder="XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX"
                      onFocus={focusHandler}
                      onBlur={blurHandler}
                      style={inputStyle(isMobile, true)}
                    />
                  </div>

                  {/* Release gate: Loxone (or Solhus) releases each charge for a user */}
                  <div style={{
                    marginTop: '8px',
                    padding: '12px 14px',
                    borderRadius: '10px',
                    border: '1px solid var(--gray-200)',
                    backgroundColor: 'var(--gray-50)'
                  }}>
                    <label style={{ display: 'flex', alignItems: 'center', gap: '8px', fontWeight: 600, cursor: 'pointer' }}>
                      <input
                        type="checkbox"
                        checked={!!connectionConfig.zaptec_release_required}
                        onChange={(e) => onConnectionConfigChange({
                          ...connectionConfig,
                          zaptec_release_required: e.target.checked,
                          zaptec_release_key: connectionConfig.zaptec_release_key ||
                            (e.target.checked ? Math.random().toString(36).slice(2, 10) + Math.random().toString(36).slice(2, 10) : '')
                        })}
                      />
                      {t('chargers.release.required')}
                    </label>
                    <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: '6px 0 0 0' }}>
                      {t('chargers.release.requiredHelp')}
                    </p>

                    {connectionConfig.zaptec_release_required && (
                      <div style={{ marginTop: '12px', display: 'grid', gap: '12px' }}>
                        <div>
                          <label style={labelStyle}>{t('chargers.release.token1')} *</label>
                          <input
                            type="text"
                            value={connectionConfig.zaptec_release_token_1 || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_release_token_1: e.target.value })}
                            placeholder="lox-privat"
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                        <div>
                          <label style={labelStyle}>{t('chargers.release.token2')}</label>
                          <input
                            type="text"
                            value={connectionConfig.zaptec_release_token_2 || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_release_token_2: e.target.value })}
                            placeholder="lox-geschaeft"
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                        <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: 0 }}>{t('chargers.release.tokenHelp')}</p>
                        <div>
                          <label style={labelStyle}>{t('chargers.release.reminder')}</label>
                          <input
                            type="number"
                            min={5}
                            value={connectionConfig.zaptec_release_reminder_min || 30}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_release_reminder_min: parseInt(e.target.value) || 30 })}
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                        <label style={{ display: 'flex', alignItems: 'center', gap: '8px', cursor: 'pointer' }}>
                          <input
                            type="checkbox"
                            checked={!!connectionConfig.zaptec_release_enforce}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_release_enforce: e.target.checked })}
                          />
                          {t('chargers.release.enforce')}
                        </label>
                        <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: 0 }}>{t('chargers.release.enforceHelp')}</p>
                        {connectionConfig.zaptec_release_enforce && (
                          <div>
                            <label style={labelStyle}>{t('chargers.release.restoreA')}</label>
                            <input
                              type="number"
                              min={6}
                              max={32}
                              value={connectionConfig.zaptec_release_restore_a || 16}
                              onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_release_restore_a: parseInt(e.target.value) || 16 })}
                              onFocus={focusHandler}
                              onBlur={blurHandler}
                              style={inputStyle(isMobile, true)}
                            />
                          </div>
                        )}
                        <div>
                          <label style={labelStyle}>{t('chargers.release.key')}</label>
                          <input
                            type="text"
                            value={connectionConfig.zaptec_release_key || ''}
                            onChange={(e) => onConnectionConfigChange({ ...connectionConfig, zaptec_release_key: e.target.value })}
                            onFocus={focusHandler}
                            onBlur={blurHandler}
                            style={inputStyle(isMobile, true)}
                          />
                        </div>
                        <p style={{ fontSize: '12px', color: 'var(--gray-500)', margin: 0, wordBreak: 'break-all' }}>
                          {t('chargers.release.urlHelp')}<br />
                          <code>{window.location.origin}/api/webhook/charger-release?charger_id={editingCharger?.id ?? 'ID'}&amp;key={connectionConfig.zaptec_release_key || 'KEY'}</code>
                        </p>
                      </div>
                    )}
                  </div>
                </>
              )}

              {/* ===== E3/DC wallbox (RSCP) ===== */}
              {formData.connection_type === 'e3dc_api' && (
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
                      {t('chargers.e3dcInfo')}
                    </p>
                  </div>

                  <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('chargers.e3dcHost')} *</label>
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

                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginBottom: '14px' }}>
                    <div>
                      <label style={labelStyle}>{t('chargers.e3dcPort')}</label>
                      <input
                        type="number"
                        value={connectionConfig.e3dc_port ?? 5033}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_port: parseInt(e.target.value) || 5033 })}
                        placeholder="5033"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={labelStyle}>{t('chargers.e3dcWallboxIndex')}</label>
                      <input
                        type="number"
                        min={0}
                        value={connectionConfig.e3dc_wallbox_index ?? 0}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, e3dc_wallbox_index: parseInt(e.target.value) || 0 })}
                        placeholder="0"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>

                  <div data-preset-hidden={viaPreset ? "true" : undefined} style={{ marginBottom: '14px' }}>
                    <label style={labelStyle}>{t('chargers.e3dcUser')} *</label>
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
                    <label style={labelStyle}>{t('chargers.e3dcPassword')} *</label>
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
                    <label style={labelStyle}>{t('chargers.e3dcRscpKey')} *</label>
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
                      {t('chargers.e3dcRscpKeyHint')}
                    </p>
                  </div>
                </>
              )}

              {/* ===== HTTP ===== */}
              {formData.connection_type === 'http' && (
                <>
                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                    gap: '12px',
                    marginBottom: '14px'
                  }}>
                    <div>
                      <label style={labelStyle}>{t('chargers.powerEndpoint')} *</label>
                      <input
                        type="url"
                        required
                        value={connectionConfig.power_endpoint}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_endpoint: e.target.value })}
                        placeholder="http://192.168.1.100/api/power"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={labelStyle}>{t('chargers.stateEndpoint')} *</label>
                      <input
                        type="url"
                        required
                        value={connectionConfig.state_endpoint}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_endpoint: e.target.value })}
                        placeholder="http://192.168.1.100/api/state"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>
                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                    gap: '12px'
                  }}>
                    <div>
                      <label style={labelStyle}>{t('chargers.userIdEndpoint')}</label>
                      <input
                        type="url"
                        value={connectionConfig.user_id_endpoint}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, user_id_endpoint: e.target.value })}
                        placeholder="http://192.168.1.100/api/user_id"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={labelStyle}>{t('chargers.modeEndpoint')} *</label>
                      <input
                        type="url"
                        required
                        value={connectionConfig.mode_endpoint}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, mode_endpoint: e.target.value })}
                        placeholder="http://192.168.1.100/api/mode"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>
                  <p style={{ ...helpTextStyle, marginTop: '10px' }}>
                    {t('chargers.httpHelp')}
                  </p>
                </>
              )}

              {/* ===== Modbus TCP ===== */}
              {formData.connection_type === 'modbus_tcp' && (
                <>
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
                        value={connectionConfig.ip_address}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, ip_address: e.target.value })}
                        placeholder="192.168.1.100"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div data-preset-hidden={viaPreset ? "true" : undefined}>
                      <label style={labelStyle}>{t('meters.port')} *</label>
                      <input
                        type="number"
                        required={!viaPreset}
                        value={connectionConfig.port}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, port: parseInt(e.target.value) })}
                        placeholder="502"
                        onFocus={focusHandler}
                        onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>
                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? 'repeat(2, 1fr)' : 'repeat(5, 1fr)',
                    gap: '10px'
                  }}>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.powerReg')} *</label>
                      <input
                        type="number" required value={connectionConfig.power_register}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_register: parseInt(e.target.value) })}
                        placeholder="0" onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.stateReg')} *</label>
                      <input
                        type="number" required value={connectionConfig.state_register}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_register: parseInt(e.target.value) })}
                        placeholder="1" onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.userReg')}</label>
                      <input
                        type="number" value={connectionConfig.user_id_register ?? ''}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, user_id_register: e.target.value === '' ? undefined : parseInt(e.target.value) })}
                        placeholder="2" onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.modeReg')} *</label>
                      <input
                        type="number" required value={connectionConfig.mode_register}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, mode_register: parseInt(e.target.value) })}
                        placeholder="3" onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                    <div>
                      <label style={smallLabelStyle}>{t('meters.unitId')} *</label>
                      <input
                        type="number" required value={connectionConfig.unit_id}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, unit_id: parseInt(e.target.value) })}
                        placeholder="1" onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>
                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? '1fr' : 'repeat(3, 1fr)',
                    gap: '10px',
                    marginTop: '12px'
                  }}>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.modbusRegisterType')}</label>
                      <select
                        value={connectionConfig.function_code ?? 3}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, function_code: parseInt(e.target.value) })}
                        onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      >
                        <option value={3}>{t('chargers.modbusHolding')}</option>
                        <option value={4}>{t('chargers.modbusInput')}</option>
                      </select>
                    </div>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.modbusEnergyType')}</label>
                      <select
                        value={connectionConfig.power_data_type || 'float32'}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_data_type: e.target.value })}
                        onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      >
                        <option value="float32">float32</option>
                        <option value="float32s">float32 (word-swapped)</option>
                        <option value="uint32">uint32</option>
                        <option value="int32">int32</option>
                        <option value="uint16">uint16</option>
                        <option value="int16">int16</option>
                        <option value="float64">float64</option>
                      </select>
                    </div>
                    <div>
                      <label style={smallLabelStyle}>{t('chargers.modbusEnergyScale')}</label>
                      <input
                        type="number" step="any" min="0" value={connectionConfig.power_scale ?? 1}
                        onChange={(e) => onConnectionConfigChange({ ...connectionConfig, power_scale: parseFloat(e.target.value) })}
                        placeholder="1" onFocus={focusHandler} onBlur={blurHandler}
                        style={inputStyle(isMobile)}
                      />
                    </div>
                  </div>
                  <p style={{ ...helpTextStyle, marginTop: '10px' }}>
                    {t('chargers.modbusHelp')}
                  </p>
                </>
              )}

              {/* State & Mode Mappings (hide for single-block, Zaptec & E3/DC —
                  their states/modes are fixed on the device side) */}
              {formData.preset !== 'zaptec' && formData.preset !== 'e3dc' && (
                <>
                  {!isSingleBlockMode && (
                  <div style={{
                    marginTop: '16px',
                    padding: '16px',
                    backgroundColor: 'var(--gray-50)',
                    borderRadius: '10px',
                    border: '1px solid var(--gray-200)'
                  }}>
                    <h4 style={{ fontSize: '13px', fontWeight: '700', marginBottom: '10px', color: 'var(--gray-700)', textTransform: 'uppercase', letterSpacing: '0.3px' }}>
                      {t('chargers.stateValueMappings')}
                    </h4>
                    <p style={{ ...helpTextStyle, marginBottom: '12px' }}>
                      {t('chargers.configureStateValues')}
                    </p>
                    <div style={{
                      display: 'grid',
                      gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                      gap: '10px'
                    }}>
                      <div>
                        <label style={smallLabelStyle}>{t('chargers.stateCableLocked')}</label>
                        <input type="text" required value={connectionConfig.state_cable_locked}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_cable_locked: e.target.value })}
                          placeholder="65" onFocus={focusHandler} onBlur={blurHandler}
                          style={{ ...inputStyle(isMobile), padding: '8px 12px' }}
                        />
                      </div>
                      <div>
                        <label style={smallLabelStyle}>{t('chargers.stateWaitingAuth')}</label>
                        <input type="text" required value={connectionConfig.state_waiting_auth}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_waiting_auth: e.target.value })}
                          placeholder="66" onFocus={focusHandler} onBlur={blurHandler}
                          style={{ ...inputStyle(isMobile), padding: '8px 12px' }}
                        />
                      </div>
                      <div>
                        <label style={smallLabelStyle}>{t('chargers.stateCharging')}</label>
                        <input type="text" required value={connectionConfig.state_charging}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_charging: e.target.value })}
                          placeholder="67" onFocus={focusHandler} onBlur={blurHandler}
                          style={{ ...inputStyle(isMobile), padding: '8px 12px' }}
                        />
                      </div>
                      <div>
                        <label style={smallLabelStyle}>{t('chargers.stateIdle')}</label>
                        <input type="text" required value={connectionConfig.state_idle}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, state_idle: e.target.value })}
                          placeholder="50" onFocus={focusHandler} onBlur={blurHandler}
                          style={{ ...inputStyle(isMobile), padding: '8px 12px' }}
                        />
                      </div>
                    </div>
                  </div>
                  )}

                  <div style={{
                    marginTop: '12px',
                    padding: '16px',
                    backgroundColor: 'var(--gray-50)',
                    borderRadius: '10px',
                    border: '1px solid var(--gray-200)'
                  }}>
                    <h4 style={{ fontSize: '13px', fontWeight: '700', marginBottom: '10px', color: 'var(--gray-700)', textTransform: 'uppercase', letterSpacing: '0.3px' }}>
                      {t('chargers.modeValueMappings')}
                    </h4>
                    <p style={{ ...helpTextStyle, marginBottom: '12px' }}>
                      {t('chargers.configureModeValues')}
                    </p>
                    <div style={{
                      display: 'grid',
                      gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr',
                      gap: '10px'
                    }}>
                      <div>
                        <label style={smallLabelStyle}>{t('chargers.modeNormal')}</label>
                        <input type="text" required value={connectionConfig.mode_normal}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, mode_normal: e.target.value })}
                          placeholder="2,3" onFocus={focusHandler} onBlur={blurHandler}
                          style={{ ...inputStyle(isMobile), padding: '8px 12px' }}
                        />
                      </div>
                      <div>
                        <label style={smallLabelStyle}>{t('chargers.modePriority')}</label>
                        <input type="text" required value={connectionConfig.mode_priority}
                          onChange={(e) => onConnectionConfigChange({ ...connectionConfig, mode_priority: e.target.value })}
                          placeholder="1,99" onFocus={focusHandler} onBlur={blurHandler}
                          style={{ ...inputStyle(isMobile), padding: '8px 12px' }}
                        />
                      </div>
                    </div>
                  </div>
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

              <div style={{ marginBottom: '14px' }}>
                <CustomCheckbox
                  checked={formData.is_active === true}
                  onChange={(checked) => onFormDataChange({ ...formData, is_active: checked })}
                  label={t('meters.activeCollectData')}
                />
              </div>

              <div>
                <label style={labelStyle}>{t('common.notes')}</label>
                <textarea
                  value={formData.notes}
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
            onClick={onClose}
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
            form="charger-form"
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
            {editingCharger ? t('common.update') : t('common.create')}
          </button>
        </div>
      </div>
    </div>

    <style>{`
      @keyframes cfm-fadeIn {
        from { opacity: 0; }
        to { opacity: 1; }
      }
      @keyframes cfm-slideUp {
        from { opacity: 0; transform: translateY(20px) scale(0.98); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }
    `}</style>
    </>
  );
}
