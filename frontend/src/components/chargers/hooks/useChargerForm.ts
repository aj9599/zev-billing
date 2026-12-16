import { notify } from '../../../utils/toast';
import { useState, useCallback } from 'react';
import { api } from '../../../api/client';
import type { Charger } from '../../../types';
import { getPreset } from '../../chargerPresets';
import { profileTypeFor } from '../../connections/media';

export interface ChargerConnectionConfig {
  profile_id?: number; // connection preset (Settings › Verbindungen)
  power_endpoint?: string;
  state_endpoint?: string;
  user_id_endpoint?: string;
  mode_endpoint?: string;
  ip_address?: string;
  port?: number;
  power_register?: number;
  state_register?: number;
  user_id_register?: number;
  mode_register?: number;
  unit_id?: number;
  function_code?: number;      // Modbus: 3 = holding (default), 4 = input registers
  power_data_type?: string;    // Modbus: data type of the energy register (default float32)
  power_scale?: number;        // Modbus: factor to get kWh (e.g. 0.001 for Wh)
  listen_port?: number;
  power_key?: string;
  state_key?: string;
  user_id_key?: string;
  mode_key?: string;
  state_cable_locked?: string;
  state_waiting_auth?: string;
  state_charging?: string;
  state_idle?: string;
  mode_normal?: string;
  mode_priority?: string;
  loxone_host?: string;
  loxone_mac_address?: string;
  loxone_connection_mode?: 'local' | 'remote';
  loxone_uuid_mode?: 'single' | 'multi';
  loxone_username?: string;
  loxone_password?: string;
  loxone_power_uuid?: string;
  loxone_state_uuid?: string;
  loxone_user_id_uuid?: string;
  loxone_mode_uuid?: string;
  loxone_charger_block_uuid?: string;
  zaptec_username?: string;
  zaptec_password?: string;
  zaptec_charger_id?: string;
  zaptec_installation_id?: string;
  // Release gate (Loxone decides who charges)
  zaptec_release_required?: boolean;
  zaptec_release_key?: string;
  zaptec_release_token_1?: string;
  zaptec_release_token_2?: string;
  zaptec_release_reminder_min?: number;
  zaptec_release_enforce?: boolean;
  pvision_fallback?: string;
  zaptec_release_restore_a?: number;
  // E3/DC integrated wallbox (RSCP, read+write control)
  e3dc_protocol?: string;
  e3dc_host?: string;
  e3dc_port?: number;
  e3dc_user?: string;
  e3dc_password?: string;
  e3dc_rscp_key?: string;
  e3dc_wallbox_index?: number;
}

export const useChargerForm = (onSubmitSuccess: () => void) => {
  const [showModal, setShowModal] = useState(false);
  const [editingCharger, setEditingCharger] = useState<Charger | null>(null);
  const [formData, setFormData] = useState<Partial<Charger>>({
    name: '',
    brand: 'weidmuller',
    preset: 'weidmuller',
    building_id: 0,
    connection_type: 'loxone_api',
    connection_config: '{}',
    billing_method: 'mode_based',
    notes: '',
    is_active: true
  });
  const [connectionConfig, setConnectionConfig] = useState<ChargerConnectionConfig>({
    power_endpoint: '',
    state_endpoint: '',
    user_id_endpoint: '',
    mode_endpoint: '',
    ip_address: '',
    port: 502,
    power_register: 0,
    state_register: 1,
    user_id_register: 2,
    mode_register: 3,
    unit_id: 1,
    function_code: 3,
    power_data_type: 'float32',
    power_scale: 1,
    listen_port: 8888,
    power_key: '',
    state_key: '',
    user_id_key: '',
    mode_key: '',
    state_cable_locked: '65',
    state_waiting_auth: '66',
    state_charging: '67',
    state_idle: '50',
    mode_normal: '2,3',
    mode_priority: '1,99',
    loxone_host: '',
    loxone_mac_address: '',
    loxone_connection_mode: 'local',
    loxone_uuid_mode: 'multi',
    loxone_username: '',
    loxone_password: '',
    loxone_power_uuid: '',
    loxone_state_uuid: '',
    loxone_user_id_uuid: '',
    loxone_mode_uuid: '',
    loxone_charger_block_uuid: '',
    zaptec_username: '',
    zaptec_password: '',
    zaptec_charger_id: '',
    zaptec_installation_id: '',
    zaptec_release_required: false,
    zaptec_release_key: '',
    zaptec_release_token_1: '',
    zaptec_release_token_2: '',
    zaptec_release_reminder_min: 30,
    e3dc_host: '',
    e3dc_port: 5033,
    e3dc_user: '',
    e3dc_password: '',
    e3dc_rscp_key: '',
    e3dc_wallbox_index: 0
  });

  const generateUUID = (): string => {
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function (c) {
      const r = Math.random() * 16 | 0;
      const v = c === 'x' ? r : (r & 0x3 | 0x8);
      return v.toString(16);
    });
  };

  const generateUniqueKeys = () => {
    const baseUUID = generateUUID();
    return {
      power_key: `${baseUUID}_power`,
      state_key: `${baseUUID}_state`,
      user_id_key: `${baseUUID}_user`,
      mode_key: `${baseUUID}_mode`
    };
  };

  const resetForm = useCallback(() => {
    const preset = getPreset('weidmuller');
    setFormData({
      name: '',
      brand: 'weidmuller',
      preset: 'weidmuller',
      building_id: 0,
      connection_type: 'loxone_api',
      connection_config: '{}',
      billing_method: 'mode_based',
      notes: '',
      is_active: true
    });
    setConnectionConfig({
      power_endpoint: '',
      state_endpoint: '',
      user_id_endpoint: '',
      mode_endpoint: '',
      ip_address: '',
      port: 502,
      power_register: 0,
      state_register: 1,
      user_id_register: 2,
      mode_register: 3,
      unit_id: 1,
      function_code: 3,
      power_data_type: 'float32',
      power_scale: 1,
      listen_port: 8888,
      power_key: '',
      state_key: '',
      user_id_key: '',
      mode_key: '',
      state_cable_locked: preset.defaultStateMappings.cable_locked,
      state_waiting_auth: preset.defaultStateMappings.waiting_auth,
      state_charging: preset.defaultStateMappings.charging,
      state_idle: preset.defaultStateMappings.idle,
      mode_normal: preset.defaultModeMappings.normal,
      mode_priority: preset.defaultModeMappings.priority,
      loxone_host: '',
      loxone_mac_address: '',
      loxone_connection_mode: 'local',
      loxone_uuid_mode: 'multi',
      loxone_username: '',
      loxone_password: '',
      loxone_power_uuid: '',
      loxone_state_uuid: '',
      loxone_user_id_uuid: '',
      loxone_mode_uuid: '',
      loxone_charger_block_uuid: '',
      zaptec_username: '',
      zaptec_password: '',
      zaptec_charger_id: '',
      zaptec_installation_id: '',
      zaptec_release_required: false,
      zaptec_release_key: '',
      zaptec_release_token_1: '',
      zaptec_release_token_2: '',
      zaptec_release_reminder_min: 30
    });
  }, []);

  const handleAddCharger = useCallback(() => {
    resetForm();
    const uniqueKeys = generateUniqueKeys();
    setConnectionConfig(prev => ({
      ...prev,
      ...uniqueKeys
    }));
    setShowModal(true);
  }, [resetForm]);

  const handleEdit = useCallback((charger: Charger) => {
    setEditingCharger(charger);
    setFormData(charger);

    try {
      const config = JSON.parse(charger.connection_config);
      const preset = getPreset(charger.preset);

      // ðŸ” DEBUG: Log what we're loading
      console.log('ðŸ” EDIT CHARGER DEBUG:');
      console.log('  Charger ID:', charger.id);
      console.log('  Charger Name:', charger.name);
      console.log('  Preset:', charger.preset);
      console.log('  Connection Type:', charger.connection_type);
      console.log('  Raw connection_config:', charger.connection_config);
      console.log('  Parsed config:', config);
      console.log('  Has loxone_charger_block_uuid:', 'loxone_charger_block_uuid' in config);
      console.log('  Block UUID value:', config.loxone_charger_block_uuid);
      console.log('  Block UUID type:', typeof config.loxone_charger_block_uuid);
      console.log('  All config keys:', Object.keys(config));

      // Determine UUID mode: if loxone_uuid_mode is explicitly set, use it
      // Otherwise, infer from presence of loxone_charger_block_uuid
      let uuidMode: 'single' | 'multi' = 'multi';
      if (config.loxone_uuid_mode) {
        uuidMode = config.loxone_uuid_mode;
      } else if (config.loxone_charger_block_uuid && !config.loxone_power_uuid) {
        // Legacy single-block charger (has block UUID but no individual UUIDs)
        uuidMode = 'single';
      }

      console.log('  Detected UUID mode:', uuidMode);

      setConnectionConfig({
        power_endpoint: config.power_endpoint || '',
        state_endpoint: config.state_endpoint || '',
        user_id_endpoint: config.user_id_endpoint || '',
        mode_endpoint: config.mode_endpoint || '',
        ip_address: config.ip_address || '',
        port: config.port || 502,
        // ?? instead of ||: register 0 is a valid address
        power_register: config.power_register ?? 0,
        state_register: config.state_register ?? 1,
        user_id_register: config.user_id_register ?? 2,
        mode_register: config.mode_register ?? 3,
        unit_id: config.unit_id ?? 1,
        function_code: config.function_code ?? 3,
        power_data_type: config.power_data_type || 'float32',
        power_scale: config.power_scale || 1,
        listen_port: config.listen_port || 8888,
        power_key: config.power_key || '',
        state_key: config.state_key || '',
        user_id_key: config.user_id_key || '',
        mode_key: config.mode_key || '',
        state_cable_locked: config.state_cable_locked || preset.defaultStateMappings.cable_locked,
        state_waiting_auth: config.state_waiting_auth || preset.defaultStateMappings.waiting_auth,
        state_charging: config.state_charging || preset.defaultStateMappings.charging,
        state_idle: config.state_idle || preset.defaultStateMappings.idle,
        mode_normal: config.mode_normal || preset.defaultModeMappings.normal,
        mode_priority: config.mode_priority || preset.defaultModeMappings.priority,
        loxone_host: config.loxone_host || '',
        loxone_mac_address: config.loxone_mac_address || '',
        loxone_connection_mode: config.loxone_connection_mode || 'local',
        loxone_uuid_mode: uuidMode,
        loxone_username: config.loxone_username || '',
        loxone_password: config.loxone_password || '',
        loxone_power_uuid: config.loxone_power_uuid || '',
        loxone_state_uuid: config.loxone_state_uuid || '',
        loxone_user_id_uuid: config.loxone_user_id_uuid || '',
        loxone_mode_uuid: config.loxone_mode_uuid || '',
        loxone_charger_block_uuid: config.loxone_charger_block_uuid || '',
        zaptec_username: config.zaptec_username || '',
        zaptec_password: config.zaptec_password || '',
        zaptec_charger_id: config.zaptec_charger_id || '',
        zaptec_installation_id: config.zaptec_installation_id || '',
        zaptec_release_required: !!config.zaptec_release_required,
        zaptec_release_key: config.zaptec_release_key || '',
        zaptec_release_token_1: config.zaptec_release_token_1 || '',
        zaptec_release_token_2: config.zaptec_release_token_2 || '',
        zaptec_release_reminder_min: config.zaptec_release_reminder_min || 30,
        zaptec_release_enforce: !!config.zaptec_release_enforce,
        pvision_fallback: config.pvision_fallback || 'solar',
        zaptec_release_restore_a: config.zaptec_release_restore_a || 16,
        e3dc_host: config.e3dc_host || '',
        e3dc_port: config.e3dc_port || 5033,
        e3dc_user: config.e3dc_user || '',
        e3dc_password: config.e3dc_password || '',
        e3dc_rscp_key: config.e3dc_rscp_key || '',
        e3dc_wallbox_index: config.e3dc_wallbox_index || 0,
        profile_id: config.profile_id || undefined
      });
    } catch (e) {
      console.error('Failed to parse config:', e);
    }

    setShowModal(true);
  }, []);

  const handlePresetChange = useCallback((presetName: string) => {
    const preset = getPreset(presetName);
    setFormData(prev => ({
      ...prev,
      brand: presetName,
      preset: presetName,
      connection_type:
        presetName === 'zaptec' ? 'zaptec_api'
        : presetName === 'e3dc' ? 'e3dc_api'
        : prev.connection_type,
      // Zaptec and E3/DC report no usable charge mode, so default them to the
      // proportional solar split; other presets keep classic mode-based billing.
      billing_method:
        presetName === 'zaptec' || presetName === 'e3dc' ? 'solar_split'
        : (prev.billing_method || 'mode_based')
    }));
    setConnectionConfig(prev => ({
      ...prev,
      state_cable_locked: preset.defaultStateMappings.cable_locked,
      state_waiting_auth: preset.defaultStateMappings.waiting_auth,
      state_charging: preset.defaultStateMappings.charging,
      state_idle: preset.defaultStateMappings.idle,
      mode_normal: preset.defaultModeMappings.normal,
      mode_priority: preset.defaultModeMappings.priority
    }));
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
  
    let config: ChargerConnectionConfig = {};
  
    if (formData.connection_type === 'loxone_api') {
      // Check if this is single-block mode based on UUID mode setting
      const isSingleBlock = connectionConfig.loxone_uuid_mode === 'single';
      
      // ðŸ” DEBUG: Log what we're about to save
      console.log('ðŸ’¾ SAVE CHARGER DEBUG:');
      console.log('  Preset:', formData.preset);
      console.log('  UUID Mode:', connectionConfig.loxone_uuid_mode);
      console.log('  Is Single Block:', isSingleBlock);
      console.log('  Connection Type:', formData.connection_type);
      console.log('  Connection Mode:', connectionConfig.loxone_connection_mode);
      console.log('  Block UUID from form:', connectionConfig.loxone_charger_block_uuid);
      console.log('  Block UUID length:', connectionConfig.loxone_charger_block_uuid?.length);
      
      config = {
        loxone_connection_mode: connectionConfig.loxone_connection_mode,
        loxone_uuid_mode: connectionConfig.loxone_uuid_mode,
        loxone_username: connectionConfig.loxone_username,
        loxone_password: connectionConfig.loxone_password,
        // ðŸ”§ Conditionally save UUIDs based on mode
        ...(isSingleBlock ? {
          // Single-block mode: only save the charger block UUID
          loxone_charger_block_uuid: connectionConfig.loxone_charger_block_uuid,
        } : {
          // Original mode: save all four separate UUIDs
          loxone_power_uuid: connectionConfig.loxone_power_uuid,
          loxone_state_uuid: connectionConfig.loxone_state_uuid,
          loxone_user_id_uuid: connectionConfig.loxone_user_id_uuid,
          loxone_mode_uuid: connectionConfig.loxone_mode_uuid,
        }),
      };

      // Add host or MAC address depending on connection mode
      if (connectionConfig.loxone_connection_mode === 'remote') {
        config.loxone_mac_address = connectionConfig.loxone_mac_address;
      } else {
        config.loxone_host = connectionConfig.loxone_host;
      }

      // State mappings are only used in multi-UUID mode (single-block derives
      // state from Vc/Cac). Mode mappings drive billing in BOTH modes, so
      // always save them — otherwise the backend falls back to defaults.
      if (!isSingleBlock) {
        config.state_cable_locked = connectionConfig.state_cable_locked;
        config.state_waiting_auth = connectionConfig.state_waiting_auth;
        config.state_charging = connectionConfig.state_charging;
        config.state_idle = connectionConfig.state_idle;
      }
      config.mode_normal = connectionConfig.mode_normal;
      config.mode_priority = connectionConfig.mode_priority;
      
      // ðŸ” DEBUG: Log the final config being saved
      console.log('  Final config object:', config);
      console.log('  Config has block UUID:', 'loxone_charger_block_uuid' in config);
      console.log('  Config block UUID value:', config.loxone_charger_block_uuid);
    } else if (formData.connection_type === 'zaptec_api') {
      config = {
        zaptec_username: connectionConfig.zaptec_username,
        zaptec_password: connectionConfig.zaptec_password,
        zaptec_charger_id: connectionConfig.zaptec_charger_id,
        zaptec_installation_id: connectionConfig.zaptec_installation_id,
        zaptec_release_required: !!connectionConfig.zaptec_release_required,
        zaptec_release_key: connectionConfig.zaptec_release_key || '',
        zaptec_release_token_1: connectionConfig.zaptec_release_token_1 || '',
        zaptec_release_token_2: connectionConfig.zaptec_release_token_2 || '',
        zaptec_release_reminder_min: Number(connectionConfig.zaptec_release_reminder_min) || 30,
        zaptec_release_enforce: !!connectionConfig.zaptec_release_enforce,
        pvision_fallback: connectionConfig.pvision_fallback || 'solar',
        zaptec_release_restore_a: Number(connectionConfig.zaptec_release_restore_a) || 16
      };
    } else if (formData.connection_type === 'e3dc_api') {
      // The integrated E3/DC wallbox requires RSCP (the only protocol that can
      // read wallbox energy and control charging).
      config = {
        e3dc_protocol: 'rscp',
        e3dc_host: connectionConfig.e3dc_host,
        e3dc_port: connectionConfig.e3dc_port,
        e3dc_user: connectionConfig.e3dc_user,
        e3dc_password: connectionConfig.e3dc_password,
        e3dc_rscp_key: connectionConfig.e3dc_rscp_key,
        e3dc_wallbox_index: connectionConfig.e3dc_wallbox_index,
        // For mode_based billing the collector tags each slot "solar" or "grid"
        // from the E3/DC's own solar/grid split; these map them to the car
        // charging normal (solar, cheaper) and priority (grid, dearer) rates.
        mode_normal: 'solar',
        mode_priority: 'grid'
      } as ChargerConnectionConfig;
    } else if (formData.connection_type === 'http') {
      config = {
        power_endpoint: connectionConfig.power_endpoint,
        state_endpoint: connectionConfig.state_endpoint,
        user_id_endpoint: connectionConfig.user_id_endpoint,
        mode_endpoint: connectionConfig.mode_endpoint,
        state_cable_locked: connectionConfig.state_cable_locked,
        state_waiting_auth: connectionConfig.state_waiting_auth,
        state_charging: connectionConfig.state_charging,
        state_idle: connectionConfig.state_idle,
        mode_normal: connectionConfig.mode_normal,
        mode_priority: connectionConfig.mode_priority
      };
    } else if (formData.connection_type === 'modbus_tcp') {
      config = {
        ip_address: connectionConfig.ip_address,
        port: connectionConfig.port,
        power_register: connectionConfig.power_register,
        state_register: connectionConfig.state_register,
        user_id_register: connectionConfig.user_id_register,
        mode_register: connectionConfig.mode_register,
        unit_id: connectionConfig.unit_id,
        function_code: connectionConfig.function_code,
        power_data_type: connectionConfig.power_data_type,
        power_scale: connectionConfig.power_scale,
        state_cable_locked: connectionConfig.state_cable_locked,
        state_waiting_auth: connectionConfig.state_waiting_auth,
        state_charging: connectionConfig.state_charging,
        state_idle: connectionConfig.state_idle,
        mode_normal: connectionConfig.mode_normal,
        mode_priority: connectionConfig.mode_priority
      };
    } else if (formData.connection_type === 'udp') {
      config = {
        listen_port: connectionConfig.listen_port,
        power_key: connectionConfig.power_key,
        state_key: connectionConfig.state_key,
        user_id_key: connectionConfig.user_id_key,
        mode_key: connectionConfig.mode_key,
        state_cable_locked: connectionConfig.state_cable_locked,
        state_waiting_auth: connectionConfig.state_waiting_auth,
        state_charging: connectionConfig.state_charging,
        state_idle: connectionConfig.state_idle,
        mode_normal: connectionConfig.mode_normal,
        mode_priority: connectionConfig.mode_priority
      };
    }
  
    // Keep the link to a connection preset (the server fills host/user/password).
    if (connectionConfig.profile_id && profileTypeFor(formData.connection_type || '')) {
      (config as any).profile_id = connectionConfig.profile_id;
    }

    const dataToSend = {
      ...formData,
      connection_config: JSON.stringify(config)
    };
    
    // ðŸ” DEBUG: Log the final payload
    console.log('ðŸ“¤ FINAL PAYLOAD TO API:');
    console.log('  Full data:', dataToSend);
    console.log('  connection_config (stringified):', dataToSend.connection_config);
    console.log('  Re-parsed config:', JSON.parse(dataToSend.connection_config));
  
    try {
      if (editingCharger) {
        await api.updateCharger(editingCharger.id, dataToSend);
      } else {
        await api.createCharger(dataToSend);
      }
      setShowModal(false);
      setEditingCharger(null);
      resetForm();
      onSubmitSuccess();
    } catch (err) {
      notify('Failed to save charger. Please try again.');
    }
  };

  const handleCloseModal = useCallback(() => {
    setShowModal(false);
    setEditingCharger(null);
  }, []);

  return {
    showModal,
    editingCharger,
    formData,
    connectionConfig,
    setFormData,
    setConnectionConfig,
    handleSubmit,
    handleEdit,
    handleAddCharger,
    handleCloseModal,
    handlePresetChange
  };
};