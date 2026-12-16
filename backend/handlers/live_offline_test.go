package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/database"
)

// Meters that stopped reporting must not keep their last 15-min value in the
// live energy flow (Arno saw 1.8 kW solar at night with all meters offline),
// and the health cards must list them instead of «Alle 0 Zähler aktuell».
func TestLiveFlowAndHealthWithOfflineMeters(t *testing.T) {
	db, err := database.InitDB(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	mustExec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO buildings (id, name) VALUES (1, 'Erlehuus')`)
	mustExec(`INSERT INTO meters (id, name, meter_type, building_id, connection_type, connection_config, is_active) VALUES
		(1, 'Solar', 'solar_meter', 1, 'udp', '{}', 1),
		(2, 'Netz', 'total_meter', 1, 'udp', '{}', 1)`)
	now := time.Now()
	old := now.Add(-9 * time.Hour).Truncate(15 * time.Minute)
	fresh := now.Add(-10 * time.Minute)
	// Solar offline since 9 h (last interval 0.45 kWh = 1.8 kW), grid current.
	mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, power_kwh_export, consumption_kwh, consumption_export) VALUES (1, ?, 0, 100, 0, 0.45)`, old)
	mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, power_kwh_export, consumption_kwh, consumption_export) VALUES (2, ?, 500, 0, 0.25, 0)`, fresh)

	h := NewDashboardHandler(db, nil)

	rec := httptest.NewRecorder()
	h.GetEnergyFlowLive(rec, httptest.NewRequest("GET", "/api/dashboard/energy-flow/live?building_id=1", nil))
	var flow struct {
		Solar   float64 `json:"solar_power_kw"`
		Grid    float64 `json:"grid_power_kw"`
		Avg     int     `json:"average_sources"`
		Offline int     `json:"offline_sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &flow); err != nil {
		t.Fatalf("decode flow: %v (%s)", err, rec.Body.String())
	}
	if flow.Solar != 0 {
		t.Errorf("solar = %.2f kW, want 0 for an offline meter", flow.Solar)
	}
	if flow.Grid < 0.99 || flow.Grid > 1.01 {
		t.Errorf("grid = %.2f kW, want 1.0 from the current interval", flow.Grid)
	}
	if flow.Offline != 1 || flow.Avg != 1 {
		t.Errorf("offline/avg sources = %d/%d, want 1/1", flow.Offline, flow.Avg)
	}

	rec = httptest.NewRecorder()
	h.GetDataHealth(rec, httptest.NewRequest("GET", "/api/dashboard/data-health", nil))
	var dh struct {
		Total int `json:"total_meters"`
		Stale int `json:"stale_count"`
	}
	json.Unmarshal(rec.Body.Bytes(), &dh)
	if dh.Total != 2 || dh.Stale != 1 {
		t.Errorf("data health total/stale = %d/%d, want 2/1 (%s)", dh.Total, dh.Stale, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.GetSystemHealth(rec, httptest.NewRequest("GET", "/api/dashboard/system-health", nil))
	var sh struct {
		Online  int `json:"online_count"`
		Offline int `json:"offline_count"`
	}
	json.Unmarshal(rec.Body.Bytes(), &sh)
	if sh.Online != 1 || sh.Offline != 1 {
		t.Errorf("system health online/offline = %d/%d, want 1/1 (%s)", sh.Online, sh.Offline, rec.Body.String())
	}
}
