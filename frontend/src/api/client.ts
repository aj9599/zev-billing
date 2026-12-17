import type {
  User, Building, Meter, Charger, BillingSettings,
  Invoice, DashboardStats, ConsumptionData, AdminLog,
  BuildingConsumption, SharedMeterConfig, CustomLineItem,
  GenerateBillsRequest, GenerateBillsResult, DataCheckResult, MeterReplacement, MeterReplacementRequest,
  SelfConsumptionData, SystemHealth, DataHealth, CostOverview, EnergyFlowData, EnergyFlowLiveData, BuildingCostPreview,
  EmailAlertSettings, PortalMailStatus, Device, DeviceLiveStatus, DeviceSwitchEvent, LoxoneControl,
  LicenseStatus, SmartMeDevice, MeterLiveReading, BillingProfile,
  AnnualReport, BillLayout,
  ConnectionsOverview, ConnectionProfile, MqttBrokerStatus, MqttFieldPreviewResponse, MqttMonitorTarget, MqttMonitorSnapshot,
} from '../types';
import type { UpdateInfo, VersionInfo } from '../components/admin-logs/types';

const API_BASE = '/api';

class ApiClient {
  private token: string | null = localStorage.getItem('token');
  private refreshingToken: Promise<void> | null = null;

  // Decode the JWT payload (no verification needed, just reading claims)
  private getTokenClaims(): { exp?: number; iat?: number } | null {
    if (!this.token) return null;
    try {
      const parts = this.token.split('.');
      if (parts.length !== 3) return null;
      return JSON.parse(atob(parts[1].replace(/-/g, '+').replace(/_/g, '/')));
    } catch {
      return null;
    }
  }

  // A login lasts 30 days without use and is renewed while the app is used
  // (the server caps it at 90 days after sign-in). Renew once the token is
  // older than 12 hours, so opening the app now and then keeps you signed in.
  private isTokenExpiringSoon(): boolean {
    const c = this.getTokenClaims();
    if (!c || !c.exp) return false;
    const now = Math.floor(Date.now() / 1000);
    if (!c.iat) return true; // token from before sliding logins: renew once
    return now - c.iat > 12 * 3600 || c.exp - now < 86400;
  }

  /** Renew the login when the app is opened or comes back to the foreground. */
  async keepSessionAlive(): Promise<void> {
    if (this.token) await this.ensureFreshToken();
  }

  /** The session is over: drop the token and sign in again. Through mein-zev.ch
   *  that happens without typing while the portal account is signed in. */
  handleUnauthorized() {
    this.logout();
    window.location.href = this.isRemoteSession() ? '/__mein-zev/login' : '/login';
  }

  // Silently refresh the token if it's expiring soon
  private async ensureFreshToken(): Promise<void> {
    if (!this.token || !this.isTokenExpiringSoon()) return;

    // Prevent multiple concurrent refresh calls
    if (this.refreshingToken) {
      await this.refreshingToken;
      return;
    }

    this.refreshingToken = (async () => {
      try {
        const response = await fetch(`${API_BASE}/auth/refresh`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'Authorization': `Bearer ${this.token}`,
          },
        });

        if (response.ok) {
          const data = await response.json();
          this.token = data.token;
          localStorage.setItem('token', data.token);
        }
        // If refresh fails silently, the current token may still be valid
      } catch {
        // Network error during refresh — ignore, retry on next request
      } finally {
        this.refreshingToken = null;
      }
    })();

    await this.refreshingToken;
  }

  private async request(endpoint: string, options: RequestInit = {}) {
    // Silently refresh token if expiring soon (before making the actual request)
    if (endpoint !== '/auth/refresh') {
      await this.ensureFreshToken();
    }

    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
    };

    if (this.token) {
      headers['Authorization'] = `Bearer ${this.token}`;
    }

    if (options.headers) {
      Object.assign(headers, options.headers);
    }

    const response = await fetch(`${API_BASE}${endpoint}`, {
      ...options,
      headers,
    });

    if (response.status === 401) {
      this.handleUnauthorized();
    }

    if (!response.ok) {
      const error = await response.text();
      throw new Error(error || 'Request failed');
    }

    if (response.status === 204) {
      return null;
    }

    return response.json();
  }

  // Auth
  async login(username: string, password: string) {
    const response = await fetch(`${API_BASE}/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    });

    if (!response.ok) {
      // Surface the server's message (e.g. throttle / invalid credentials).
      let msg = 'Login failed';
      try {
        const text = (await response.text()).trim();
        if (text) msg = text;
      } catch { /* keep default */ }
      throw new Error(msg);
    }

    const data = await response.json();
    this.token = data.token;
    localStorage.setItem('token', data.token);
    // Flag a still-default password so the app can force a change.
    if (data.must_change_password) localStorage.setItem('must_change_password', '1');
    else localStorage.removeItem('must_change_password');
    return data;
  }

  /** True when this browser came in through the mein-zev.ch portal. */
  isRemoteSession(): boolean {
    return document.cookie.split(';').some(c => c.trim() === 'zevr_remote=1');
  }

  logout() {
    this.token = null;
    localStorage.removeItem('token');
    localStorage.removeItem('must_change_password');
  }

  async changePassword(old_password: string, new_password: string) {
    const data = await this.request('/auth/change-password', {
      method: 'POST',
      body: JSON.stringify({ old_password, new_password }),
    });
    // Changing the password signs out every other device; this one gets a
    // fresh token so it stays signed in.
    if (data?.token) {
      this.token = data.token;
      localStorage.setItem('token', data.token);
    }
    return data;
  }

  // Users
  async getUsers(building_id?: number, include_inactive?: boolean): Promise<User[]> {
    const params = new URLSearchParams();
    if (building_id) params.append('building_id', building_id.toString());
    if (include_inactive) params.append('include_inactive', 'true');
    const query = params.toString() ? `?${params}` : '';
    return this.request(`/users${query}`);
  }

  async getUser(id: number): Promise<User> {
    return this.request(`/users/${id}`);
  }

  async createUser(user: Partial<User>): Promise<User> {
    return this.request('/users', {
      method: 'POST',
      body: JSON.stringify(user),
    });
  }

  async updateUser(id: number, user: Partial<User>): Promise<User> {
    return this.request(`/users/${id}`, {
      method: 'PUT',
      body: JSON.stringify(user),
    });
  }

  async deleteUser(id: number) {
    return this.request(`/users/${id}`, { method: 'DELETE' });
  }

  async getAdminUsersForBuildings(buildingIds: string): Promise<User[]> {
    return this.request(`/users/admin-for-buildings?building_ids=${buildingIds}`);
  }

  // Buildings
  async getBuildings(): Promise<Building[]> {
    return this.request('/buildings');
  }

  async getBuilding(id: number): Promise<Building> {
    return this.request(`/buildings/${id}`);
  }

  async createBuilding(building: Partial<Building>): Promise<Building> {
    return this.request('/buildings', {
      method: 'POST',
      body: JSON.stringify(building),
    });
  }

  async updateBuilding(id: number, building: Partial<Building>): Promise<Building> {
    return this.request(`/buildings/${id}`, {
      method: 'PUT',
      body: JSON.stringify(building),
    });
  }

  async deleteBuilding(id: number) {
    return this.request(`/buildings/${id}`, { method: 'DELETE' });
  }

  // Meters
  async getMeters(building_id?: number, include_archived?: boolean): Promise<Meter[]> {
    const params = new URLSearchParams();
    if (building_id) params.append('building_id', building_id.toString());
    if (include_archived) params.append('include_archived', 'true');
    const query = params.toString() ? `?${params}` : '';
    return this.request(`/meters${query}`);
  }

  async getMeter(id: number): Promise<Meter> {
    return this.request(`/meters/${id}`);
  }

  async createMeter(meter: Partial<Meter>): Promise<Meter> {
    return this.request('/meters', {
      method: 'POST',
      body: JSON.stringify(meter),
    });
  }

  async updateMeter(id: number, meter: Partial<Meter>): Promise<Meter> {
    return this.request(`/meters/${id}`, {
      method: 'PUT',
      body: JSON.stringify(meter),
    });
  }

  async deleteMeter(id: number) {
    return this.request(`/meters/${id}`, { method: 'DELETE' });
  }

  // Archive a meter (e.g. an old one superseded by a manually added new meter).
  // Archiving also deactivates it so collectors stop polling.
  async archiveMeter(id: number): Promise<{ success: boolean; id: number; is_archived: boolean }> {
    return this.request(`/meters/${id}/archive`, { method: 'POST' });
  }

  async unarchiveMeter(id: number): Promise<{ success: boolean; id: number; is_archived: boolean }> {
    return this.request(`/meters/${id}/unarchive`, { method: 'POST' });
  }

  // Persist a custom display order for meter cards (ids in display order).
  async reorderMeters(ids: number[]): Promise<{ success: boolean }> {
    return this.request('/meters/reorder', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    });
  }

  async testSmartMeConnection(config: {
    auth_type: 'basic' | 'apikey' | 'oauth';
    device_id?: string;
    serial?: string;
    username?: string;
    password?: string;
    api_key?: string;
    client_id?: string;
    client_secret?: string;
  }): Promise<{ success: boolean; message: string }> {
    return this.request('/meters/test-smartme', {
      method: 'POST',
      body: JSON.stringify(config),
    });
  }

  // Lists all Smart-me devices for the given credentials so the user can pick a
  // meter by name (like Loxone discovery) instead of entering a UUID.
  async discoverSmartMeDevices(config: {
    auth_type: 'basic' | 'apikey' | 'oauth';
    username?: string;
    password?: string;
    api_key?: string;
    client_id?: string;
    client_secret?: string;
  }): Promise<SmartMeDevice[]> {
    return this.request('/meters/discover-smartme', {
      method: 'POST',
      body: JSON.stringify(config),
    });
  }

  async getMeterDeletionImpact(id: number): Promise<{
    meter_id: number;
    meter_name: string;
    readings_count: number;
    oldest_reading: string;
    newest_reading: string;
    has_data: boolean;
  }> {
    return this.request(`/meters/${id}/deletion-impact`);
  }

  // NEW: Meter Replacement endpoints
  async replaceMeter(request: MeterReplacementRequest): Promise<{
    replacement: MeterReplacement;
    new_meter: Meter;
    old_meter: Meter;
  }> {
    return this.request('/meters/replace', {
      method: 'POST',
      body: JSON.stringify(request),
    });
  }

  async getMeterReplacementHistory(meterId: number): Promise<MeterReplacement[]> {
    return this.request(`/meters/${meterId}/replacement-history`);
  }

  async getMeterReplacementChain(meterId: number): Promise<{
    current_meter: Meter;
    predecessor_meters: Meter[];
    successor_meters: Meter[];
    replacements: MeterReplacement[];
  }> {
    return this.request(`/meters/${meterId}/replacement-chain`);
  }

  async getArchivedMeters(building_id?: number): Promise<Meter[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/meters/archived${query}`);
  }

  // Chargers
  async getChargers(building_id?: number): Promise<Charger[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/chargers${query}`);
  }

  async getCharger(id: number): Promise<Charger> {
    return this.request(`/chargers/${id}`);
  }

  async createCharger(charger: Partial<Charger>): Promise<Charger> {
    return this.request('/chargers', {
      method: 'POST',
      body: JSON.stringify(charger),
    });
  }

  async updateCharger(id: number, charger: Partial<Charger>): Promise<Charger> {
    return this.request(`/chargers/${id}`, {
      method: 'PUT',
      body: JSON.stringify(charger),
    });
  }

  async deleteCharger(id: number) {
    return this.request(`/chargers/${id}`, { method: 'DELETE' });
  }

  // Persist a custom display order for charger cards (ids in display order).
  async reorderChargers(ids: number[]): Promise<{ success: boolean }> {
    return this.request('/chargers/reorder', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    });
  }

  // Controllable devices (solar-driven on/off control)
  async getDevices(building_id?: number): Promise<Device[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/devices${query}`);
  }

  async getDevice(id: number): Promise<Device> {
    return this.request(`/devices/${id}`);
  }

  async createDevice(device: Partial<Device>): Promise<Device> {
    return this.request('/devices', { method: 'POST', body: JSON.stringify(device) });
  }

  async updateDevice(id: number, device: Partial<Device>): Promise<Device> {
    return this.request(`/devices/${id}`, { method: 'PUT', body: JSON.stringify(device) });
  }

  async deleteDevice(id: number) {
    return this.request(`/devices/${id}`, { method: 'DELETE' });
  }

  async controlDevice(id: number, mode: 'auto' | 'on' | 'off', duration_seconds?: number): Promise<{ status: string }> {
    return this.request(`/devices/${id}/control`, {
      method: 'POST',
      body: JSON.stringify({ mode, duration_seconds: duration_seconds ?? 0 }),
    });
  }

  async updateDeviceSchedule(id: number, schedule_json: string | null): Promise<{ status: string }> {
    return this.request(`/devices/${id}/schedule`, {
      method: 'PUT',
      body: JSON.stringify({ schedule_json }),
    });
  }

  async updateDeviceGuarantee(id: number, guarantee_hours: number, guarantee_by: string | null): Promise<{ status: string }> {
    return this.request(`/devices/${id}/guarantee`, {
      method: 'PUT',
      body: JSON.stringify({ guarantee_hours, guarantee_by }),
    });
  }

  async getDeviceLiveStatus(building_id?: number): Promise<DeviceLiveStatus[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/devices/status/live${query}`);
  }

  async testDevice(id: number): Promise<{ online: boolean; state: string; error?: string }> {
    return this.request(`/devices/${id}/test`, { method: 'POST' });
  }

  async getDeviceEvents(id: number): Promise<DeviceSwitchEvent[]> {
    return this.request(`/devices/${id}/events`);
  }

  async discoverLoxoneControls(payload: { host: string; username: string; password: string; category?: string; profile_id?: number }): Promise<LoxoneControl[]> {
    return this.request('/devices/discover', {
      method: 'POST',
      body: JSON.stringify({ driver: 'loxone', ...payload }),
    });
  }

  async getChargerDeletionImpact(id: number): Promise<{
    charger_id: number;
    charger_name: string;
    sessions_count: number;
    oldest_session: string;
    newest_session: string;
    has_data: boolean;
  }> {
    return this.request(`/chargers/${id}/deletion-impact`);
  }

  // NEW: Import charger sessions from CSV
  async importChargerSessionsFromCSV(chargerId: number, file: File): Promise<{
    status: string;
    charger_id: number;
    charger_name: string;
    processed: number;
    imported: number;
    errors: number;
    deleted_count: number;
    first_error?: string;
  }> {
    const formData = new FormData();
    formData.append('csv', file);

    const response = await fetch(`${this.getBaseUrl()}/chargers/${chargerId}/import-sessions`, {
      method: 'POST',
      headers: {
        'Authorization': `Bearer ${this.token}`,
      },
      body: formData,
    });

    if (!response.ok) {
      const error = await response.text();
      throw new Error(error || 'Import failed');
    }

    return response.json();
  }

  // Backfill history from an E3/DC wallbox session export (myE3DC CSV).
  async importE3dcSessionsCSV(chargerId: number, file: File): Promise<{
    status: string;
    sessions_imported: number;
    slots_written: number;
    total_kwh: number;
    skipped: number;
    from: string;
    to: string;
  }> {
    const formData = new FormData();
    formData.append('csv', file);
    const response = await fetch(`${this.getBaseUrl()}/chargers/${chargerId}/import-e3dc-csv`, {
      method: 'POST',
      headers: { 'Authorization': `Bearer ${this.token}` },
      body: formData,
    });
    if (!response.ok) {
      throw new Error((await response.text()) || 'Import failed');
    }
    return response.json();
  }

  // NEW: Get sessions for a charger
  async getChargerSessions(chargerId: number, limit: number = 100): Promise<any[]> {
    return this.request(`/chargers/${chargerId}/sessions?limit=${limit}`);
  }

  // E3/DC per-session charging history (device-captured + backfilled).
  async getE3dcSessionHistory(chargerId: number, limit: number = 200): Promise<Array<{
    id: number;
    session_key: string;
    start_time: string;
    end_time: string;
    total_kwh: number;
    solar_kwh: number;
    grid_kwh: number;
    rfid: string;
    source: string;
  }>> {
    return this.request(`/chargers/${chargerId}/e3dc-session-history?limit=${limit}`);
  }

  // Rebuild the reconstructed (backfill) E3/DC history for a date range. Device-
  // captured sessions are never touched; only backfill rows in the window change.
  async rescanE3dcBackfill(chargerId: number, from: string, to: string): Promise<{
    status: string;
    deleted: number;
    inserted: number;
  }> {
    return this.request(`/chargers/${chargerId}/e3dc-backfill-rescan`, {
      method: 'POST',
      body: JSON.stringify({ from, to }),
    });
  }

  // Charges recorded without a card (e.g. before the Loxone release existed):
  // preview a date range, assign it to a card, list / undo past assignments.
  async previewUnassignedCharges(chargerId: number, from: string, to: string): Promise<{
    from: string; to: string; rows: number; sessions: number; kwh: number; first?: string; last?: string;
  }> {
    return this.request(`/chargers/${chargerId}/unassigned?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`);
  }

  async assignUnassignedCharges(chargerId: number, from: string, to: string, token: string): Promise<{
    status: string; batch_id: number; rows: number; sessions: number; kwh: number;
  }> {
    return this.request(`/chargers/${chargerId}/unassigned/assign`, {
      method: 'POST',
      body: JSON.stringify({ from, to, token }),
    });
  }

  async getAssignBatches(chargerId: number): Promise<Array<{
    id: number; token: string; from: string; to: string; rows: number; kwh: number; sessions: number;
    created_at: string; undone_at: string;
  }>> {
    return this.request(`/chargers/${chargerId}/assign-batches`);
  }

  async undoAssignBatch(chargerId: number, batchId: number): Promise<{ status: string; rows: number }> {
    return this.request(`/chargers/${chargerId}/assign-batches/${batchId}/undo`, { method: 'POST' });
  }

  // Assign (or clear) the RFID/user for one E3/DC history session. Also updates
  // the underlying 15-min rows so billing attributes the energy. rfid='' clears.
  async assignE3dcSession(chargerId: number, sessionId: number, rfid: string): Promise<{
    status: string;
    sessions_updated: number;
  }> {
    return this.request(`/chargers/${chargerId}/e3dc-session-history/${sessionId}/assign`, {
      method: 'POST',
      body: JSON.stringify({ rfid }),
    });
  }

  // NEW: Delete all sessions for a charger
  async deleteChargerSessions(chargerId: number): Promise<{
    status: string;
    deleted_count: number;
  }> {
    return this.request(`/chargers/${chargerId}/sessions`, { method: 'DELETE' });
  }

  private getBaseUrl(): string {
    return '/api';
  }

  // Billing
  async getBillingSettings(building_id?: number): Promise<BillingSettings | BillingSettings[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/billing/settings${query}`);
  }

  async createBillingSettings(settings: Partial<BillingSettings>): Promise<BillingSettings> {
    return this.request('/billing/settings', {
      method: 'POST',
      body: JSON.stringify(settings),
    });
  }

  // License / plan
  async getLicense(): Promise<LicenseStatus> {
    return this.request('/license');
  }

  async activateLicense(key: string): Promise<LicenseStatus> {
    return this.request('/license/activate', {
      method: 'POST',
      body: JSON.stringify({ key }),
    });
  }

  async deactivateLicense(): Promise<LicenseStatus> {
    return this.request('/license/deactivate', {
      method: 'POST',
    });
  }

  async updateBillingSettings(settings: Partial<BillingSettings>): Promise<BillingSettings> {
    return this.request('/billing/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    });
  }

  async deleteBillingSettings(id: number) {
    return this.request(`/billing/settings/${id}`, { method: 'DELETE' });
  }

  async checkBillingData(data: GenerateBillsRequest): Promise<DataCheckResult> {
    return this.request('/billing/check-data', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async generateBills(data: GenerateBillsRequest): Promise<GenerateBillsResult> {
    return this.request('/billing/generate', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async getInvoices(user_id?: number, building_id?: number): Promise<Invoice[]> {
    const params = new URLSearchParams();
    if (user_id) params.append('user_id', user_id.toString());
    if (building_id) params.append('building_id', building_id.toString());
    const query = params.toString() ? `?${params}` : '';
    return this.request(`/billing/invoices${query}`);
  }

  async getInvoice(id: number): Promise<Invoice> {
    return this.request(`/billing/invoices/${id}`);
  }

  async updateInvoicePayment(id: number, payment_status: 'unpaid' | 'partial' | 'paid', paid_amount?: number): Promise<Invoice> {
    return this.request(`/billing/invoices/${id}/payment`, {
      method: 'PUT',
      body: JSON.stringify({ payment_status, paid_amount }),
    });
  }

  async deleteInvoice(id: number) {
    return this.request(`/billing/invoices/${id}`, { method: 'DELETE' });
  }

  async getBillingProfiles(): Promise<BillingProfile[]> {
    return this.request('/billing/profiles');
  }

  async createBillingProfile(profile: Omit<BillingProfile, 'id'>): Promise<BillingProfile> {
    return this.request('/billing/profiles', { method: 'POST', body: JSON.stringify(profile) });
  }

  async deleteBillingProfile(id: number) {
    return this.request(`/billing/profiles/${id}`, { method: 'DELETE' });
  }

  // Invoice PDFs require auth, so fetch with the token and open a blob URL.
  // The window is opened before the await so popup blockers allow it.
  async openInvoicePDF(id: number): Promise<void> {
    const win = window.open('', '_blank');
    try {
      await this.ensureFreshToken();
      const response = await fetch(`${API_BASE}/billing/invoices/${id}/pdf`, {
        headers: this.token ? { Authorization: `Bearer ${this.token}` } : {},
      });
      if (response.status === 401) {
        win?.close();
        this.handleUnauthorized();
        return;
      }
      if (!response.ok) throw new Error(`PDF download failed (${response.status})`);
      const url = URL.createObjectURL(await response.blob());
      if (win) {
        win.location.href = url;
      } else {
        window.location.href = url;
      }
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
    } catch (err) {
      win?.close();
      throw err;
    }
  }

  // Shared Meters
  async getSharedMeterConfigs(building_id?: number): Promise<SharedMeterConfig[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/shared-meters${query}`);
  }

  async getSharedMeterConfig(id: number): Promise<SharedMeterConfig> {
    return this.request(`/shared-meters/${id}`);
  }

  async createSharedMeterConfig(config: Partial<SharedMeterConfig>): Promise<SharedMeterConfig> {
    return this.request('/shared-meters', {
      method: 'POST',
      body: JSON.stringify(config),
    });
  }

  async updateSharedMeterConfig(id: number, config: Partial<SharedMeterConfig>): Promise<SharedMeterConfig> {
    return this.request(`/shared-meters/${id}`, {
      method: 'PUT',
      body: JSON.stringify(config),
    });
  }

  async deleteSharedMeterConfig(id: number) {
    return this.request(`/shared-meters/${id}`, { method: 'DELETE' });
  }

  // Custom Line Items
  async getCustomLineItems(building_id?: number): Promise<CustomLineItem[]> {
    const query = building_id ? `?building_id=${building_id}` : '';
    return this.request(`/custom-line-items${query}`);
  }

  async getCustomLineItem(id: number): Promise<CustomLineItem> {
    return this.request(`/custom-line-items/${id}`);
  }

  async createCustomLineItem(item: Partial<CustomLineItem>): Promise<CustomLineItem> {
    return this.request('/custom-line-items', {
      method: 'POST',
      body: JSON.stringify(item),
    });
  }

  async updateCustomLineItem(id: number, item: Partial<CustomLineItem>): Promise<CustomLineItem> {
    return this.request(`/custom-line-items/${id}`, {
      method: 'PUT',
      body: JSON.stringify(item),
    });
  }

  async deleteCustomLineItem(id: number) {
    return this.request(`/custom-line-items/${id}`, { method: 'DELETE' });
  }

  // Auto Billing
  async getAutoBillingConfigs(): Promise<any[]> {
    return this.request('/billing/auto-configs');
  }

  async getAutoBillingConfig(id: number): Promise<any> {
    return this.request(`/billing/auto-configs/${id}`);
  }

  async createAutoBillingConfig(config: any): Promise<any> {
    return this.request('/billing/auto-configs', {
      method: 'POST',
      body: JSON.stringify(config),
    });
  }

  async updateAutoBillingConfig(id: number, config: any): Promise<any> {
    return this.request(`/billing/auto-configs/${id}`, {
      method: 'PUT',
      body: JSON.stringify(config),
    });
  }

  async deleteAutoBillingConfig(id: number) {
    return this.request(`/billing/auto-configs/${id}`, { method: 'DELETE' });
  }

  // Manually run an auto-billing config now (test run). Generates the bill
  // for the period that the next scheduled run would cover, produces the
  // PDF, and (when the config has auto_send_email enabled) e-mails it via
  // the configured SMTP. Does not advance the scheduled next_run.
  async runAutoBillingConfigNow(id: number): Promise<{
    status: string;
    result?: {
      config_id: number;
      config_name: string;
      period_start: string;
      period_end: string;
      invoices_generated: number;
      pdfs_generated: number;
      emails_sent: number;
      emails_failed: number;
      email_requested: boolean;
      smtp_configured: boolean;
      first_invoice_id: number;
      invoice_ids: number[];
      warnings: string[] | null;
    };
    message?: string;
  }> {
    return this.request(`/billing/auto-configs/${id}/run-now`, { method: 'POST' });
  }

  // Backfill charger_sessions from the Zaptec chargehistory API for a date range.
  // Safe to re-run thanks to the unique index on (charger_id, session_time).
  async syncZaptecHistory(chargerId: number, from: string, to: string): Promise<{
    charger_id: number;
    charger_name: string;
    from: string;
    to: string;
    fetched: number;
    ocmf_parsed: number;
    fallback: number;
    skipped: number;
    errors: number;
    error?: string;
  }> {
    return this.request(`/chargers/${chargerId}/sync-zaptec-history`, {
      method: 'POST',
      body: JSON.stringify({ from, to }),
    });
  }

  // Bill layout (per building, main invoice page only)
  async getBillLayout(buildingId: number): Promise<BillLayout> {
    return this.request(`/billing/layouts/${buildingId}`);
  }

  async updateBillLayout(buildingId: number, layout: BillLayout): Promise<BillLayout> {
    return this.request(`/billing/layouts/${buildingId}`, {
      method: 'PUT',
      body: JSON.stringify(layout),
    });
  }

  // Renders a sample invoice with the (unsaved) layout; returns the HTML.
  async previewBillLayout(buildingId: number, layout: BillLayout, lang: string, signal?: AbortSignal): Promise<string> {
    await this.ensureFreshToken();
    const headers: Record<string, string> = { 'Content-Type': 'application/json' };
    if (this.token) headers['Authorization'] = `Bearer ${this.token}`;
    const response = await fetch(`${API_BASE}/billing/layouts/${buildingId}/preview?lang=${encodeURIComponent(lang)}`, {
      method: 'POST',
      headers,
      body: JSON.stringify(layout),
      signal,
    });
    if (!response.ok) throw new Error((await response.text()) || 'Preview failed');
    return response.text();
  }

  // Dashboard
  async getDashboardStats(): Promise<DashboardStats> {
    return this.request('/dashboard/stats');
  }

  async getConsumption(period: string = '24h'): Promise<ConsumptionData[]> {
    return this.request(`/dashboard/consumption?period=${period}`);
  }

  async getConsumptionByBuilding(period: string = '24h'): Promise<BuildingConsumption[]> {
    return this.request(`/dashboard/consumption-by-building?period=${period}`);
  }

  async getSelfConsumption(): Promise<SelfConsumptionData> {
    return this.request('/dashboard/self-consumption');
  }

  async getSystemHealth(): Promise<SystemHealth> {
    return this.request('/dashboard/system-health');
  }

  async getDataHealth(): Promise<DataHealth> {
    return this.request('/dashboard/data-health');
  }

  async getCostOverview(): Promise<CostOverview> {
    return this.request('/dashboard/cost-overview');
  }

  async getEnergyFlow(period: string = 'today', buildingId: number = 0): Promise<EnergyFlowData> {
    return this.request(`/dashboard/energy-flow?period=${period}&building_id=${buildingId}`);
  }

  async getEnergyFlowLive(buildingId: number = 0): Promise<EnergyFlowLiveData> {
    return this.request(`/dashboard/energy-flow-live?building_id=${buildingId}`);
  }

  async getCostPreview(buildingId: number = 0, period: 'month' | 'today' = 'month'): Promise<BuildingCostPreview[]> {
    return this.request(`/dashboard/cost-preview?building_id=${buildingId}&period=${period}`);
  }

  async getAnnualReport(buildingId: number, year: number): Promise<AnnualReport> {
    return this.request(`/dashboard/annual-report?building_id=${buildingId}&year=${year}`);
  }

  // The annual report PDF needs auth: fetch it with the token, then save it.
  async downloadAnnualReportPDF(buildingId: number, year: number, lang: string, fileName: string): Promise<void> {
    await this.ensureFreshToken();
    const response = await fetch(`${API_BASE}/dashboard/annual-report/pdf?building_id=${buildingId}&year=${year}&lang=${encodeURIComponent(lang)}`, {
      headers: this.token ? { Authorization: `Bearer ${this.token}` } : {},
    });
    if (response.status === 401) {
      this.handleUnauthorized();
      return;
    }
    if (!response.ok) throw new Error(`PDF download failed (${response.status})`);
    const url = URL.createObjectURL(await response.blob());
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 60_000);
  }

  async getLiveMeters(buildingId: number = 0): Promise<MeterLiveReading[]> {
    return this.request(`/dashboard/live-meters?building_id=${buildingId}`);
  }

  async getLogs(limit: number = 100, since?: string): Promise<AdminLog[]> {
    if (since) {
      return this.request(`/dashboard/logs?since=${encodeURIComponent(since)}`);
    }
    return this.request(`/dashboard/logs?limit=${limit}`);
  }

  // Settings › Verbindungen
  async getConnectionsOverview(): Promise<ConnectionsOverview> {
    return this.request('/connections');
  }

  async getDisabledMedia(): Promise<string[]> {
    const r = await this.request('/connections/media');
    return r?.disabled_media || [];
  }

  async setDisabledMedia(disabled: string[]): Promise<string[]> {
    const r = await this.request('/connections/media', { method: 'PUT', body: JSON.stringify({ disabled }) });
    return r?.disabled_media || [];
  }

  async getConnectionProfiles(): Promise<ConnectionProfile[]> {
    return this.request('/connections/profiles');
  }

  async saveConnectionProfile(id: number | null, data: { name: string; type: string; config: Record<string, any>; notes?: string; clear_secrets?: string[] }): Promise<{ id: number; devices_updated: number }> {
    return this.request(id ? `/connections/profiles/${id}` : '/connections/profiles', {
      method: id ? 'PUT' : 'POST',
      body: JSON.stringify(data),
    });
  }

  async deleteConnectionProfile(id: number): Promise<void> {
    await this.request(`/connections/profiles/${id}`, { method: 'DELETE' });
  }

  async getMqttBroker(): Promise<MqttBrokerStatus> {
    return this.request('/connections/mqtt/broker');
  }

  async updateMqttBroker(data: { enabled: boolean; port: number; allow_anonymous: boolean }): Promise<MqttBrokerStatus> {
    return this.request('/connections/mqtt/broker', { method: 'PUT', body: JSON.stringify(data) });
  }

  async setMqttBrokerUser(username: string, password: string): Promise<MqttBrokerStatus> {
    return this.request('/connections/mqtt/broker/users', { method: 'POST', body: JSON.stringify({ username, password }) });
  }

  async deleteMqttBrokerUser(username: string): Promise<MqttBrokerStatus> {
    return this.request(`/connections/mqtt/broker/users/${encodeURIComponent(username)}`, { method: 'DELETE' });
  }

  async getMqttMonitorTarget(): Promise<MqttMonitorTarget> {
    return this.request('/connections/mqtt/monitor/target');
  }

  async setMqttMonitorTarget(t: { source: string; host: string; port: number; username: string; password?: string }): Promise<MqttMonitorTarget> {
    return this.request('/connections/mqtt/monitor/target', { method: 'PUT', body: JSON.stringify(t) });
  }

  async startMqttMonitor(): Promise<MqttMonitorSnapshot> {
    return this.request('/connections/mqtt/monitor/start', { method: 'POST' });
  }

  async stopMqttMonitor(): Promise<void> {
    await this.request('/connections/mqtt/monitor/stop', { method: 'POST' });
  }

  async previewMqttFields(data: { payload?: string; meter_id?: number; fields?: Record<string, string> }): Promise<MqttFieldPreviewResponse> {
    return this.request('/connections/mqtt/preview', { method: 'POST', body: JSON.stringify(data) });
  }

  async getMqttMonitor(since: number): Promise<MqttMonitorSnapshot> {
    return this.request(`/connections/mqtt/monitor?since=${since}`);
  }

  // Debug/System
  async getDebugStatus(): Promise<any> {
    return this.request('/debug/status');
  }

  async getHealthHistory(): Promise<{ timestamp: number; cpu_usage: number; memory_percent: number; disk_percent: number; temperature: number }[]> {
    return this.request('/debug/health-history');
  }

  // Backup methods
  async createBackup(): Promise<{ status: string; backup_name: string; backup_path: string }> {
    return this.request('/system/backup', { method: 'POST' });
  }

  downloadBackup(fileName: string): string {
    return `${API_BASE}/system/backup/download?file=${encodeURIComponent(fileName)}`;
  }

  async restoreBackup(file: File): Promise<{ status: string; message: string }> {
    const formData = new FormData();
    formData.append('backup', file);

    const response = await fetch(`${API_BASE}/system/backup/restore`, {
      method: 'POST',
      headers: {
        'Authorization': `Bearer ${this.token}`,
      },
      body: formData,
    });

    if (!response.ok) {
      const error = await response.text();
      throw new Error(error || 'Restore failed');
    }

    return response.json();
  }

  // Remote access via mein-zev.ch
  async getRemoteAccess(): Promise<RemoteAccessStatus> {
    return this.request('/remote-access');
  }

  async updateRemoteAccess(body: { enabled?: boolean; portal_url?: string }): Promise<RemoteAccessStatus> {
    return this.request('/remote-access', { method: 'PUT', body: JSON.stringify(body) });
  }

  async startRemotePairing(): Promise<RemoteAccessStatus> {
    return this.request('/remote-access/pairing', { method: 'POST' });
  }

  async cancelRemotePairing(): Promise<RemoteAccessStatus> {
    return this.request('/remote-access/pairing', { method: 'DELETE' });
  }

  async unpairRemoteAccess(): Promise<RemoteAccessStatus> {
    return this.request('/remote-access', { method: 'DELETE' });
  }

  async listBackups(): Promise<Array<{ name: string; size: number; modified: string; auto: boolean }>> {
    return this.request('/system/backups');
  }

  async getBackupStatus(): Promise<{
    hour: number;
    retention: number;
    last_run: string | null;
    last_name: string;
    last_error: string;
    next_run: string;
    directory: string;
  }> {
    return this.request('/system/backup/status');
  }

  async runBackupNow(): Promise<{ last_name: string; last_error: string }> {
    return this.request('/system/backup/run', { method: 'POST' });
  }

  // Download a backup file with auth, triggering a browser save.
  async downloadBackupFile(fileName: string): Promise<void> {
    const response = await fetch(`${API_BASE}/system/backup/download?file=${encodeURIComponent(fileName)}`, {
      headers: { 'Authorization': `Bearer ${this.token}` },
    });
    if (!response.ok) throw new Error('Download failed');
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  // Update methods
  async checkForUpdates(): Promise<UpdateInfo> {
    return this.request('/system/update/check');
  }

  async getVersion(): Promise<VersionInfo> {
    return this.request('/system/version');
  }

  async applyUpdate(): Promise<{ phase: string; message: string }> {
    return this.request('/system/update/apply', { method: 'POST' });
  }

  async getUpdateStatus(): Promise<{ phase: string; message: string; progress: number; error: string }> {
    return this.request('/system/update/status');
  }

  // NEW: Factory Reset method
  async factoryReset(): Promise<{
    status: string;
    message: string;
    backup_name: string;
    backup_path: string
  }> {
    return this.request('/system/factory-reset', { method: 'POST' });
  }

  // Email Alert Settings
  async getEmailAlertSettings(): Promise<EmailAlertSettings> {
    return this.request('/settings/email-alerts');
  }

  async updateEmailAlertSettings(settings: Partial<EmailAlertSettings>): Promise<{ message: string }> {
    return this.request('/settings/email-alerts', {
      method: 'PUT',
      body: JSON.stringify(settings),
    });
  }

  async testEmailAlert(): Promise<{ status: string; message: string }> {
    return this.request('/settings/email-alerts/test', { method: 'POST' });
  }

  // Push notifications (sent by mein-zev.ch, see Settings › Push-Nachrichten)
  async getPush(): Promise<PushStatus> {
    return this.request('/push');
  }

  async pushSubscribe(body: { endpoint: string; keys: { p256dh: string; auth: string }; label: string; prefs: PushPrefs }): Promise<{ ok: boolean }> {
    return this.request('/push/subscribe', { method: 'POST', body: JSON.stringify(body) });
  }

  async pushUnsubscribe(endpoint: string): Promise<{ ok: boolean }> {
    return this.request('/push/unsubscribe', { method: 'POST', body: JSON.stringify({ endpoint }) });
  }

  async pushTest(endpoint?: string): Promise<{ sent: number; failed: number; errors?: string[] }> {
    return this.request('/push/test', { method: 'POST', body: JSON.stringify({ endpoint: endpoint || '' }) });
  }

  async setMeterOfflineMinutes(minutes: number): Promise<{ meter_offline_minutes: number }> {
    return this.request('/push/meter-offline', { method: 'PUT', body: JSON.stringify({ minutes }) });
  }

  async getPortalMailStatus(): Promise<PortalMailStatus> {
    return this.request('/settings/email-alerts/portal-status');
  }

  async testHealthReport(): Promise<{ status: string; message: string }> {
    return this.request('/settings/email-alerts/test-health', { method: 'POST' });
  }

  // --- Tenant portal (uses a separate 'portal_token', not the admin token) ---
  private async portalRequest(path: string): Promise<any> {
    const token = localStorage.getItem('portal_token');
    const res = await fetch(`${API_BASE}/portal${path}`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
    if (res.status === 401 || res.status === 403) throw new Error('unauthorized');
    if (!res.ok) throw new Error((await res.text()) || 'Request failed');
    return res.json();
  }

  async portalMe(): Promise<{ name: string; email: string; apartment: string; building: string; rent_start: string; rent_end: string; language: string }> {
    return this.portalRequest('/me');
  }

  async portalInvoices(): Promise<Array<{
    id: number; invoice_number: string; period_start: string; period_end: string;
    total_amount: number; currency: string; status: string; payment_status: string; has_pdf: boolean;
  }>> {
    return this.portalRequest('/invoices');
  }

  async portalSummary(period: 'month' | 'last_month'): Promise<{
    period: string; period_start: string; period_end: string; currency: string;
    estimate: null | {
      solar_kwh: number; grid_kwh: number; battery_kwh: number; charging_kwh: number;
      energy_cost: number; charging_cost: number; total_cost: number; solar_savings: number; solar_share_pct: number;
    };
    days: Array<{ date: string; kwh: number }>;
    error?: string;
  }> {
    return this.portalRequest(`/summary?period=${period}`);
  }

  async portalYears(): Promise<Array<{
    id: number; invoice_number: string; period_start: string; period_end: string; total_amount: number; currency: string;
    solar_kwh: number; grid_kwh: number; battery_kwh: number; charging_kwh: number;
  }>> {
    return this.portalRequest('/years');
  }

  async portalCharging(): Promise<Array<{
    start_time: string; end_time: string; charger_name?: string; total_kwh: number; solar_kwh: number; grid_kwh: number;
    normal_kwh?: number; priority_kwh?: number;
  }>> {
    return this.portalRequest('/charging');
  }

  async portalDownloadInvoice(id: number, invoiceNumber: string): Promise<void> {
    const token = localStorage.getItem('portal_token');
    const res = await fetch(`${API_BASE}/portal/invoices/${id}/pdf`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
    if (!res.ok) throw new Error('Download failed');
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${invoiceNumber}.pdf`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }
}

export const api = new ApiClient();
export interface PushPrefs {
  meters: boolean;
  device: boolean;
  recovery: boolean;
  device_after_min: number;
}

export interface PushSubscriptionInfo {
  endpoint: string;
  label: string;
  user: string;
  prefs: PushPrefs;
  created_at: string;
  last_ok?: string;
  last_error?: string;
}

export interface PushStatus {
  paired: boolean;
  public_key?: string;
  error?: string;
  meter_offline_minutes: number;
  subscriptions: PushSubscriptionInfo[];
  device_choices: number[];
}

export interface RemoteAccessStatus {
  portal_url: string;
  enabled: boolean;
  paired: boolean;
  device_name: string;
  hostname: string;
  paired_at?: string;
  last_heartbeat?: string;
  last_error?: string;
  has_tunnel: boolean;
  tunnel_state: 'off' | 'starting' | 'running' | 'error' | 'missing';
  tunnel_error?: string;
  allowed_count: number;
  pairing_code?: string;
  pairing_expires?: string;
  cloudflared_path?: string;
}
