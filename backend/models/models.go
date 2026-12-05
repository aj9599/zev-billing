package models

import (
	"strings"
	"time"
)

type AdminUser struct {
	ID           int       `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type User struct {
	ID                int     `json:"id"`
	FirstName         string  `json:"first_name"`
	LastName          string  `json:"last_name"`
	Email             string  `json:"email"`
	Phone             string  `json:"phone"`
	AddressStreet     string  `json:"address_street"`
	AddressCity       string  `json:"address_city"`
	AddressZip        string  `json:"address_zip"`
	AddressCountry    string  `json:"address_country"`
	BankName          string  `json:"bank_name"`
	BankIBAN          string  `json:"bank_iban"`
	BankAccountHolder string  `json:"bank_account_holder"`
	ChargerIDs        string  `json:"charger_ids"`
	Notes             string  `json:"notes"`
	BuildingID        *int    `json:"building_id"`
	ApartmentUnit     string  `json:"apartment_unit"`
	UserType          string  `json:"user_type"`
	ManagedBuildings  string  `json:"managed_buildings"`
	Language          string  `json:"language"`
	IsActive          bool    `json:"is_active"`
	RentStartDate     *string `json:"rent_start_date"`
	RentEndDate       *string `json:"rent_end_date"`
	// Tenant portal status (read-only, filled by the user list): when the
	// tenant was last invited by mail to the address they have now, and when
	// they last opened the tenant portal. Empty = never.
	PortalInvitedAt string    `json:"portal_invited_at,omitempty"`
	PortalLastLogin string    `json:"portal_last_login,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Building struct {
	ID             int           `json:"id"`
	Name           string        `json:"name"`
	AddressStreet  string        `json:"address_street"`
	AddressCity    string        `json:"address_city"`
	AddressZip     string        `json:"address_zip"`
	AddressCountry string        `json:"address_country"`
	Notes          string        `json:"notes"`
	IsGroup        bool          `json:"is_group"`
	GroupBuildings []int         `json:"group_buildings,omitempty"`
	HasApartments  bool          `json:"has_apartments"`
	FloorsConfig   []FloorConfig `json:"floors_config,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

type FloorConfig struct {
	FloorNumber int      `json:"floor_number"`
	FloorName   string   `json:"floor_name"`
	FloorType   string   `json:"floor_type"`
	Apartments  []string `json:"apartments"`
}

type Meter struct {
	ID                int        `json:"id"`
	Name              string     `json:"name"`
	MeterType         string     `json:"meter_type"`
	BuildingID        int        `json:"building_id"`
	UserID            *int       `json:"user_id"`
	ApartmentUnit     string     `json:"apartment_unit"`
	ConnectionType    string     `json:"connection_type"`
	ConnectionConfig  string     `json:"connection_config"`
	DeviceType        string     `json:"device_type"`
	Notes             string     `json:"notes"`
	LastReading       float64    `json:"last_reading"`
	LastReadingTime   *time.Time `json:"last_reading_time"`
	LastReadingExport float64    `json:"last_reading_export"`
	IsActive          bool       `json:"is_active"`
	// IsMidCertified marks a physical meter as MID-certified (eichrechtskonform)
	// and therefore valid for billing. Non-certified meters (e.g. a solar inverter
	// read-out like Kostal) can still be monitored but are flagged in the UI.
	// Virtual (computed) meters ignore this flag. Defaults to true so existing
	// meters keep their billing behaviour.
	IsMidCertified    bool       `json:"is_mid_certified"`
	IsArchived        bool       `json:"is_archived"`
	ReplacedByMeterID *int       `json:"replaced_by_meter_id"`
	ReplacesMetterID  *int       `json:"replaces_meter_id"`
	ReplacementDate   *time.Time `json:"replacement_date"`
	ReplacementNotes  string     `json:"replacement_notes"`
	SortOrder         int        `json:"sort_order"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type MeterReplacement struct {
	ID                     int       `json:"id"`
	OldMeterID             int       `json:"old_meter_id"`
	NewMeterID             int       `json:"new_meter_id"`
	ReplacementDate        time.Time `json:"replacement_date"`
	OldMeterFinalReading   float64   `json:"old_meter_final_reading"`
	NewMeterInitialReading float64   `json:"new_meter_initial_reading"`
	ReadingOffset          float64   `json:"reading_offset"`
	Notes                  string    `json:"notes"`
	PerformedBy            string    `json:"performed_by,omitempty"`
	CreatedAt              time.Time `json:"created_at"`
}

type MeterReplacementRequest struct {
	OldMeterID             int     `json:"old_meter_id"`
	NewMeterName           string  `json:"new_meter_name"`
	NewMeterType           string  `json:"new_meter_type"`
	NewConnectionType      string  `json:"new_connection_type"`
	NewConnectionConfig    string  `json:"new_connection_config"`
	ReplacementDate        string  `json:"replacement_date"`
	OldMeterFinalReading   float64 `json:"old_meter_final_reading"`
	NewMeterInitialReading float64 `json:"new_meter_initial_reading"`
	ReplacementNotes       string  `json:"replacement_notes"`
	CopySettings           bool    `json:"copy_settings"`
}

type Charger struct {
	ID               int    `json:"id"`
	Name             string `json:"name"`
	Brand            string `json:"brand"`
	Preset           string `json:"preset"`
	BuildingID       int    `json:"building_id"`
	ConnectionType   string `json:"connection_type"`
	ConnectionConfig string `json:"connection_config"`
	SupportsPriority bool   `json:"supports_priority"`
	// BillingMethod controls how this charger's energy is billed:
	//   "mode_based"  – bill by session charge mode (normal vs priority).
	//   "solar_split" – treat like a meter; its consumption joins the building
	//                   pool and gets a proportional share of solar production.
	BillingMethod string    `json:"billing_method"`
	Notes         string    `json:"notes"`
	IsActive      bool      `json:"is_active"`
	SortOrder     int       `json:"sort_order"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type MeterReading struct {
	ID                int       `json:"id"`
	MeterID           int       `json:"meter_id"`
	ReadingTime       time.Time `json:"reading_time"`
	PowerKWh          float64   `json:"power_kwh"`
	PowerKWhExport    float64   `json:"power_kwh_export"`
	ConsumptionKWh    float64   `json:"consumption_kwh"`
	ConsumptionExport float64   `json:"consumption_export"`
	CreatedAt         time.Time `json:"created_at"`
}

type ChargerSession struct {
	ID          int       `json:"id"`
	ChargerID   int       `json:"charger_id"`
	UserID      string    `json:"user_id"`
	SessionTime time.Time `json:"session_time"`
	PowerKWh    float64   `json:"power_kwh"`
	Mode        string    `json:"mode"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"created_at"`
}

type BillingSettings struct {
	ID                       int     `json:"id"`
	BuildingID               int     `json:"building_id"`
	IsComplex                bool    `json:"is_complex"`
	NormalPowerPrice         float64 `json:"normal_power_price"`
	SolarPowerPrice          float64 `json:"solar_power_price"`
	BatteryPowerPrice        float64 `json:"battery_power_price"`
	BatteryChargingPrice     float64 `json:"battery_charging_price"`
	CarChargingNormalPrice   float64 `json:"car_charging_normal_price"`
	CarChargingPriorityPrice float64 `json:"car_charging_priority_price"`
	VZEVExportPrice          float64 `json:"vzev_export_price"`
	// SolarSplitMode selects how solar is allocated across consumers:
	//   "metered" — share solar only among metered participants (default, legacy).
	//   "total"   — split solar across the building's true total consumption so
	//               every consumed Watt (metered or not) draws the same solar share.
	SolarSplitMode string    `json:"solar_split_mode"`
	VATIncluded    bool      `json:"vat_included"`
	VATRate        float64   `json:"vat_rate"`
	Currency       string    `json:"currency"`
	ValidFrom      string    `json:"valid_from"`
	ValidTo        string    `json:"valid_to"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// BillingProfile is a saved sender + banking detail set, selectable when
// creating a bill manually so the admin doesn't retype it each time.
type BillingProfile struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	SenderName        string `json:"sender_name"`
	SenderAddress     string `json:"sender_address"`
	SenderZip         string `json:"sender_zip"`
	SenderCity        string `json:"sender_city"`
	SenderCountry     string `json:"sender_country"`
	BankName          string `json:"bank_name"`
	BankIBAN          string `json:"bank_iban"`
	BankAccountHolder string `json:"bank_account_holder"`
}

type Invoice struct {
	ID            int           `json:"id"`
	InvoiceNumber string        `json:"invoice_number"`
	UserID        int           `json:"user_id"`
	BuildingID    int           `json:"building_id"`
	PeriodStart   string        `json:"period_start"`
	PeriodEnd     string        `json:"period_end"`
	TotalAmount   float64       `json:"total_amount"`
	NetAmount     float64       `json:"net_amount"`
	VATAmount     float64       `json:"vat_amount"`
	VATRate       float64       `json:"vat_rate"`
	VATIncluded   bool          `json:"vat_included"`
	Currency      string        `json:"currency"`
	Status        string        `json:"status"`
	PaymentStatus string        `json:"payment_status"` // "unpaid" | "partial" | "paid"
	PaidAmount    float64       `json:"paid_amount"`
	PaidAt        *string       `json:"paid_at,omitempty"`
	PDFPath       string        `json:"pdf_path,omitempty"`
	IsVZEV        bool          `json:"is_vzev"`
	Items         []InvoiceItem `json:"items,omitempty"`
	User          *User         `json:"user,omitempty"`
	GeneratedAt   time.Time     `json:"generated_at"`
}

type InvoiceItem struct {
	ID          int     `json:"id"`
	InvoiceID   int     `json:"invoice_id"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	TotalPrice  float64 `json:"total_price"`
	ItemType    string  `json:"item_type"`
}

// CustomLineItem represents a custom charge item that can be added to invoices
type CustomLineItem struct {
	ID          int       `json:"id"`
	BuildingID  int       `json:"building_id"`
	Description string    `json:"description"`
	Amount      float64   `json:"amount"`
	Frequency   string    `json:"frequency"` // once, monthly, quarterly, yearly
	Category    string    `json:"category"`  // meter_rent, maintenance, service, other
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type AutoBillingConfig struct {
	ID                 int        `json:"id"`
	Name               string     `json:"name"`
	BuildingIDs        string     `json:"building_ids"`
	UserIDs            string     `json:"user_ids"`
	CustomItemIDs      string     `json:"custom_item_ids"` // NEW: Comma-separated list of custom item IDs to include
	Frequency          string     `json:"frequency"`
	GenerationDay      int        `json:"generation_day"`
	FirstExecutionDate *string    `json:"first_execution_date,omitempty"`
	IsActive           bool       `json:"is_active"`
	IsVZEV             bool       `json:"is_vzev"`
	BillingMode        string     `json:"billing_mode,omitempty"` // "apartments" (default), "building", "charger"
	BillContent        string     `json:"bill_content,omitempty"` // "both" (default), "meters", "chargers"
	ChargerID          *int       `json:"charger_id,omitempty"`   // required when BillingMode == "charger"
	AutoSendEmail      bool       `json:"auto_send_email"`        // when true, e-mail the generated PDF to the bill recipient
	LastRun            *time.Time `json:"last_run,omitempty"`
	NextRun            *time.Time `json:"next_run,omitempty"`
	SenderName         string     `json:"sender_name,omitempty"`
	SenderAddress      string     `json:"sender_address,omitempty"`
	SenderCity         string     `json:"sender_city,omitempty"`
	SenderZip          string     `json:"sender_zip,omitempty"`
	SenderCountry      string     `json:"sender_country,omitempty"`
	BankName           string     `json:"bank_name,omitempty"`
	BankIBAN           string     `json:"bank_iban,omitempty"`
	BankAccountHolder  string     `json:"bank_account_holder,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// BillLayout customizes the editable parts of the invoice main page (the QR
// page is intentionally not customizable to keep Swiss QR-bill compliance).
type BillLayout struct {
	ID           int       `json:"id"`
	BuildingID   int       `json:"building_id"`
	Title        string    `json:"title"`         // overrides translated "Invoice"
	IntroText    string    `json:"intro_text"`    // optional paragraph before line items
	FooterText   string    `json:"footer_text"`   // optional paragraph after line items
	PrimaryColor string    `json:"primary_color"` // hex; overrides the default accent (DefaultBillAccent)
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type AdminLog struct {
	ID        int       `json:"id"`
	Action    string    `json:"action"`
	Details   string    `json:"details"`
	UserID    *int      `json:"user_id"`
	IPAddress string    `json:"ip_address"`
	CreatedAt time.Time `json:"created_at"`
}

type EmailAlertSettings struct {
	ID                    int        `json:"id"`
	SMTPHost              string     `json:"smtp_host"`
	SMTPPort              int        `json:"smtp_port"`
	SMTPUser              string     `json:"smtp_user"`
	SMTPPassword          string     `json:"smtp_password"`
	SMTPFrom              string     `json:"smtp_from"`
	AlertRecipient        string     `json:"alert_recipient"`
	IsEnabled             bool       `json:"is_enabled"`
	RateLimitMinutes      int        `json:"rate_limit_minutes"`
	LastAlertSent         *time.Time `json:"last_alert_sent"`
	HealthReportEnabled   bool       `json:"health_report_enabled"`
	HealthReportFrequency string     `json:"health_report_frequency"`
	HealthReportDay       int        `json:"health_report_day"`
	HealthReportHour      int        `json:"health_report_hour"`
	LastHealthReportSent  *time.Time `json:"last_health_report_sent"`
}

type DashboardStats struct {
	TotalUsers       int     `json:"total_users"`
	RegularUsers     int     `json:"regular_users"`
	AdminUsers       int     `json:"admin_users"`
	ActiveUsers      int     `json:"active_users"`
	InactiveUsers    int     `json:"inactive_users"`
	TotalBuildings   int     `json:"total_buildings"`
	TotalComplexes   int     `json:"total_complexes"`
	TotalMeters      int     `json:"total_meters"`
	TotalChargers    int     `json:"total_chargers"`
	ActiveMeters     int     `json:"active_meters"`
	ActiveChargers   int     `json:"active_chargers"`
	TodayConsumption float64 `json:"today_consumption"`
	MonthConsumption float64 `json:"month_consumption"`
	TodaySolar       float64 `json:"today_solar"`
	MonthSolar       float64 `json:"month_solar"`
	TodayCharging    float64 `json:"today_charging"`
	MonthCharging    float64 `json:"month_charging"`
}

type ConsumptionData struct {
	Timestamp time.Time `json:"timestamp"`
	Power     float64   `json:"power"`
	Source    string    `json:"source"`
}

type SelfConsumptionData struct {
	TodaySolarProduced   float64 `json:"today_solar_produced"`
	TodaySolarConsumed   float64 `json:"today_solar_consumed"`
	TodaySelfConsumption float64 `json:"today_self_consumption_pct"`
	MonthSolarProduced   float64 `json:"month_solar_produced"`
	MonthSolarConsumed   float64 `json:"month_solar_consumed"`
	MonthSelfConsumption float64 `json:"month_self_consumption_pct"`
}

type DeviceHealth struct {
	ID           int        `json:"id"`
	Name         string     `json:"name"`
	Type         string     `json:"type"`
	MeterType    string     `json:"meter_type,omitempty"`
	BuildingName string     `json:"building_name"`
	IsActive     bool       `json:"is_active"`
	LastReading  *time.Time `json:"last_reading"`
	Status       string     `json:"status"`
}

type SystemHealth struct {
	Devices      []DeviceHealth `json:"devices"`
	OnlineCount  int            `json:"online_count"`
	StaleCount   int            `json:"stale_count"`
	OfflineCount int            `json:"offline_count"`
}

// MeterDataHealth describes the data-quality state of a single meter: how fresh
// its latest reading is and how many implausible per-interval consumption
// values it has logged in the recent window.
type MeterDataHealth struct {
	ID               int        `json:"id"`
	Name             string     `json:"name"`
	BuildingName     string     `json:"building_name"`
	LastReading      *time.Time `json:"last_reading"`
	AgeMinutes       int        `json:"age_minutes"` // -1 when there is no reading at all
	Status           string     `json:"status"`      // "fresh" | "stale" | "missing"
	AnomalyCount     int        `json:"anomaly_count"`
	LastAnomalyValue float64    `json:"last_anomaly_value,omitempty"`
	LastAnomalyTime  *time.Time `json:"last_anomaly_time,omitempty"`
}

// DataHealth is the data-quality overview: per-meter reading freshness plus a
// count of implausible consumption spikes/negatives detected in the window.
type DataHealth struct {
	Meters            []MeterDataHealth `json:"meters"`
	TotalMeters       int               `json:"total_meters"`
	StaleCount        int               `json:"stale_count"`
	MissingCount      int               `json:"missing_count"`
	AnomalyMeterCount int               `json:"anomaly_meter_count"`
	TotalAnomalies    int               `json:"total_anomalies"`
	WindowDays        int               `json:"window_days"`
	SpikeThreshold    float64           `json:"spike_threshold"`
	GeneratedAt       time.Time         `json:"generated_at"`
}

type BuildingCostEstimate struct {
	BuildingID   int     `json:"building_id"`
	BuildingName string  `json:"building_name"`
	GridCost     float64 `json:"grid_cost"`
	SolarCost    float64 `json:"solar_cost"`
	ChargingCost float64 `json:"charging_cost"`
	TotalCost    float64 `json:"total_cost"`
	Currency     string  `json:"currency"`
}

type CostOverview struct {
	Buildings []BuildingCostEstimate `json:"buildings"`
	TotalCost float64                `json:"total_cost"`
	Currency  string                 `json:"currency"`
}

type EnergyFlowData struct {
	Period               string               `json:"period"`
	SolarProducedKwh     float64              `json:"solar_produced_kwh"`
	SolarSelfConsumedKwh float64              `json:"solar_self_consumed_kwh"`
	SolarExportedKwh     float64              `json:"solar_exported_kwh"`
	TotalConsumptionKwh  float64              `json:"total_consumption_kwh"`
	GridImportKwh        float64              `json:"grid_import_kwh"`
	EvChargingKwh        float64              `json:"ev_charging_kwh"`
	SelfConsumptionPct   float64              `json:"self_consumption_pct"`
	HasBattery           bool                 `json:"has_battery"`
	BatteryChargedKwh    float64              `json:"battery_charged_kwh"`
	BatteryDischargedKwh float64              `json:"battery_discharged_kwh"`
	PerBuilding          []BuildingEnergyFlow `json:"per_building,omitempty"`
}

type BuildingEnergyFlow struct {
	BuildingID           int     `json:"building_id"`
	BuildingName         string  `json:"building_name"`
	SolarProducedKwh     float64 `json:"solar_produced_kwh"`
	SolarSelfConsumedKwh float64 `json:"solar_self_consumed_kwh"`
	TotalConsumptionKwh  float64 `json:"total_consumption_kwh"`
	GridImportKwh        float64 `json:"grid_import_kwh"`
	EvChargingKwh        float64 `json:"ev_charging_kwh"`
	HasBattery           bool    `json:"has_battery"`
	BatteryChargedKwh    float64 `json:"battery_charged_kwh"`
	BatteryDischargedKwh float64 `json:"battery_discharged_kwh"`
}

// EnergyFlowLiveData holds real-time power data (instantaneous, in Watts/kW)
// This is separate from EnergyFlowData which holds cumulative energy (kWh)
type EnergyFlowLiveData struct {
	Period                  string                   `json:"period"`               // Always "live"
	SolarPowerKw            float64                  `json:"solar_power_kw"`       // Current solar production power
	ConsumptionPowerKw      float64                  `json:"consumption_power_kw"` // Current building consumption power
	GridPowerKw             float64                  `json:"grid_power_kw"`        // Current grid power (positive=import, negative=export)
	EvChargingPowerKw       float64                  `json:"ev_charging_power_kw"` // Current EV charging power
	SelfConsumptionPct      float64                  `json:"self_consumption_pct"` // Current self-consumption percentage
	IsExporting             bool                     `json:"is_exporting"`         // True if exporting to grid
	Timestamp               string                   `json:"timestamp"`            // ISO timestamp of reading
	HasBattery              bool                     `json:"has_battery"`
	BatteryChargePowerKw    float64                  `json:"battery_charge_power_kw"`    // Power flowing into the battery (charging)
	BatteryDischargePowerKw float64                  `json:"battery_discharge_power_kw"` // Power flowing out of the battery (discharging to house)
	BatterySocPct           float64                  `json:"battery_soc_pct"`            // Latest state of charge %, 0 if unknown
	LiveSources             int                      `json:"live_sources"`               // Meters/chargers shown with true live power
	AverageSources          int                      `json:"average_sources"`            // Meters shown as the last 15-min average (no live power available)
	PerBuilding             []BuildingEnergyFlowLive `json:"per_building,omitempty"`
}

type BuildingEnergyFlowLive struct {
	BuildingID              int     `json:"building_id"`
	BuildingName            string  `json:"building_name"`
	SolarPowerKw            float64 `json:"solar_power_kw"`
	ConsumptionPowerKw      float64 `json:"consumption_power_kw"`
	GridPowerKw             float64 `json:"grid_power_kw"`
	EvChargingPowerKw       float64 `json:"ev_charging_power_kw"`
	HasBattery              bool    `json:"has_battery"`
	BatteryChargePowerKw    float64 `json:"battery_charge_power_kw"`
	BatteryDischargePowerKw float64 `json:"battery_discharge_power_kw"`
	BatterySocPct           float64 `json:"battery_soc_pct"`
}

// Device is a controllable device (relay/switch) driven by live solar surplus.
// Standalone from billing. connection_config is driver-specific JSON.
type Device struct {
	ID                  int     `json:"id"`
	Name                string  `json:"name"`
	BuildingID          int     `json:"building_id"`
	Driver              string  `json:"driver"`            // shelly | loxone
	ConnectionConfig    string  `json:"connection_config"` // JSON
	ControlMode         string  `json:"control_mode"`      // auto | on | off
	ManualOverrideUntil *string `json:"manual_override_until,omitempty"`
	SwitchOnThresholdW  float64 `json:"switch_on_threshold_w"`
	SwitchOffThresholdW float64 `json:"switch_off_threshold_w"`
	MinRuntimeSeconds   int     `json:"min_runtime_seconds"`
	MinOfftimeSeconds   int     `json:"min_offtime_seconds"`
	Priority            int     `json:"priority"`
	ScheduleJSON        *string `json:"schedule_json,omitempty"`
	GuaranteeHours      float64 `json:"guarantee_hours"`
	GuaranteeBy         *string `json:"guarantee_by,omitempty"`
	LastCommand         *string `json:"last_command,omitempty"`
	LastCommandAt       *string `json:"last_command_at,omitempty"`
	LastState           *string `json:"last_state,omitempty"`
	LastStateAt         *string `json:"last_state_at,omitempty"`
	IsActive            bool    `json:"is_active"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
}

// DeviceSwitchEvent is an audit entry for a switching action.
type DeviceSwitchEvent struct {
	ID        int     `json:"id"`
	DeviceID  int     `json:"device_id"`
	Command   string  `json:"command"`
	Reason    string  `json:"reason"`
	SurplusW  float64 `json:"surplus_w"`
	Success   bool    `json:"success"`
	Error     string  `json:"error,omitempty"`
	CreatedAt string  `json:"created_at"`
}

// DefaultBillAccent is the invoice accent colour when a building has none set:
// the petrol from the app logo.
const DefaultBillAccent = "#0D6073"

// legacyBillAccent was the default until the app moved from purple to petrol.
// Layouts saved with it never chose a colour of their own, so it maps to the
// current default.
const legacyBillAccent = "#667EEA"

// NormalizeBillAccent returns the accent colour to use for a stored value.
func NormalizeBillAccent(c string) string {
	if c == "" || strings.EqualFold(c, legacyBillAccent) {
		return DefaultBillAccent
	}
	return c
}
