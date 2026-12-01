package services

import (
	"database/sql"
	"testing"
	"time"
)

func dcHas(res *DataCheckResult, code, subject string) *DataCheckIssue {
	for i := range res.Issues {
		if res.Issues[i].Code == code && (subject == "" || res.Issues[i].Subject == subject) {
			return &res.Issues[i]
		}
	}
	return nil
}

func dcExec(t *testing.T, db *sql.DB, q string, args ...interface{}) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// seedDataCheck builds one house for 1.–2. Nov 2026 (period end 3.11. 00:00):
//   - Wohnung 1 (Anna): clean except a 3 h gap and one 30 kWh jump in 15 min
//   - Wohnung 2 (Beat): meter exists but has no readings
//   - Carla: tenant without any meter
//   - Solar: data stops on 2.11. 12:00
//   - Ladestation (Loxone): 4 kWh without card, 3 kWh by unknown card X9, 5 kWh by Anna's card
func seedDataCheck(t *testing.T, db *sql.DB) {
	dcExec(t, db, `INSERT INTO buildings (id, name, has_apartments) VALUES (1, 'Sonnenhalde', 1)`)
	dcExec(t, db, `INSERT INTO users (id, first_name, last_name, email, building_id, charger_ids, is_active) VALUES
		(1, 'Anna', 'Muster', 'a@x', 1, 'A1', 1),
		(2, 'Beat', 'Muster', 'b@x', 1, '', 1),
		(3, 'Carla', 'Muster', 'c@x', 1, '', 1)`)
	dcExec(t, db, `INSERT INTO meters (id, name, meter_type, building_id, user_id, connection_type, connection_config) VALUES
		(1, 'Wohnung 1', 'apartment_meter', 1, 1, 'loxone_api', '{}'),
		(2, 'Wohnung 2', 'apartment_meter', 1, 2, 'loxone_api', '{}'),
		(3, 'Solar', 'solar_meter', 1, NULL, 'loxone_api', '{}')`)
	dcExec(t, db, `INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config) VALUES
		(1, 'Ladestation', 'weidmueller', 'weidmueller', 1, 'loxone_api', '{"mode_normal":"1","mode_priority":"2","state_idle":"50"}')`)

	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(48 * time.Hour)
	gapFrom := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	gapTo := time.Date(2026, 11, 1, 13, 0, 0, 0, time.UTC)
	spikeAt := time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)
	solarEnd := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

	power := 1000.0
	for ts := start; !ts.After(end); ts = ts.Add(15 * time.Minute) {
		if ts.After(gapFrom) && ts.Before(gapTo) {
			continue
		}
		cons := 0.1
		if ts.Equal(spikeAt) {
			cons = 30
		}
		power += cons
		dcExec(t, db, `INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh) VALUES (1, ?, ?, ?)`, ts, power, cons)
		if !ts.After(solarEnd) {
			dcExec(t, db, `INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh) VALUES (3, ?, 0, 0)`, ts)
		}
	}

	at := func(h, m int) time.Time { return time.Date(2026, 11, 2, h, m, 0, 0, time.UTC) }
	rows := []struct {
		t        time.Time
		kwh      float64
		user, st string
	}{
		{at(0, 0), 100, "", "50"},
		{at(1, 0), 102, "", "67"}, {at(1, 15), 104, "", "67"}, // 4 kWh no card
		{at(2, 0), 104, "X9", "67"}, {at(2, 15), 107, "X9", "67"}, // 3 kWh unknown card
		{at(3, 0), 107, "A1", "67"}, {at(3, 15), 112, "A1", "67"}, // 5 kWh Anna
		{at(23, 45), 112, "", "50"},
	}
	for _, r := range rows {
		dcExec(t, db, `INSERT INTO charger_sessions (charger_id, user_id, session_time, power_kwh, mode, state) VALUES (1, ?, ?, ?, '1', ?)`, r.user, r.t, r.kwh, r.st)
	}
}

func TestCheckBillingDataFindsProblems(t *testing.T) {
	db := newTestDB(t)
	seedDataCheck(t, db)
	bs := NewBillingService(db)

	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	res, err := bs.CheckBillingData([]int{1}, []int{1, 2, 3}, "2026-11-01", "2026-11-02", false, BillingScope{}, now)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, is := range res.Issues {
		t.Logf("%s %s [%s] %s", is.Severity, is.Code, is.Subject, is.Message)
	}

	if dcHas(res, DCPeriodIncomplete, "") != nil {
		t.Error("period is over, must not be reported as incomplete")
	}
	if is := dcHas(res, DCMeterGaps, "Wohnung 1"); is == nil || is.Params["count"] != "1" || is.Params["hours"] != "3" {
		t.Errorf("gap on Wohnung 1 not reported correctly: %+v", is)
	}
	if is := dcHas(res, DCMeterSpike, "Wohnung 1"); is == nil || is.Params["kwh"] != "30.0" {
		t.Errorf("spike on Wohnung 1 not reported: %+v", is)
	}
	if dcHas(res, DCMeterNoData, "Wohnung 2") == nil {
		t.Error("Wohnung 2 without data not reported")
	}
	if dcHas(res, DCMeterEarlyEnd, "Solar") == nil {
		t.Error("solar data ending early not reported")
	}
	if dcHas(res, DCMeterEarlyEnd, "Wohnung 1") != nil || dcHas(res, DCMeterLateStart, "Wohnung 1") != nil {
		t.Error("Wohnung 1 covers the whole period")
	}
	if dcHas(res, DCTenantNoMeter, "Carla Muster") == nil {
		t.Error("tenant without meter not reported")
	}
	if dcHas(res, DCTenantNoMeter, "Anna Muster") != nil {
		t.Error("Anna has a meter")
	}
	if is := dcHas(res, DCChargerUnassigned, "Ladestation"); is == nil || is.Params["kwh"] != "4.0" {
		t.Errorf("charging without card not reported correctly: %+v", is)
	}
	if is := dcHas(res, DCChargerUnknownRFID, "Ladestation"); is == nil || is.Params["card"] != "X9" || is.Params["kwh"] != "3.0" {
		t.Errorf("unknown card not reported correctly: %+v", is)
	}
	if len(res.Issues) > 0 && res.Issues[0].Severity != DataCheckWarning {
		t.Error("warnings must come first")
	}
	if res.CheckedMeters != 3 || res.CheckedChargers != 1 {
		t.Errorf("checked %d meters / %d chargers, want 3 / 1", res.CheckedMeters, res.CheckedChargers)
	}
	if len(res.DataCheckSummary()) != res.Warnings {
		t.Error("summary must list every warning")
	}
}

func TestCheckBillingDataScopes(t *testing.T) {
	db := newTestDB(t)
	seedDataCheck(t, db)
	bs := NewBillingService(db)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	// Meters only: no charger findings.
	res, err := bs.CheckBillingData([]int{1}, []int{1}, "2026-11-01", "2026-11-02", false, BillingScope{Content: BillContentMeters}, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.CheckedChargers != 0 || dcHas(res, DCChargerUnassigned, "") != nil {
		t.Error("meters-only run must not check chargers")
	}
	// Only Anna selected: Carla's missing meter is not this run's business.
	if dcHas(res, DCTenantNoMeter, "") != nil {
		t.Error("only selected tenants are checked for a meter")
	}

	// Chargers only in building mode: every kWh is billed by charger, so no card findings.
	res, err = bs.CheckBillingData([]int{1}, []int{1}, "2026-11-01", "2026-11-02", false, BillingScope{Mode: BillingModeBuilding, Content: BillContentChargers}, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.CheckedMeters != 0 {
		t.Error("chargers-only run must not check meters")
	}
	if dcHas(res, DCChargerUnassigned, "") != nil || dcHas(res, DCChargerUnknownRFID, "") != nil {
		t.Error("building mode bills by charger, card findings make no sense there")
	}
}

func TestCheckBillingDataPeriodNotOver(t *testing.T) {
	db := newTestDB(t)
	seedDataCheck(t, db)
	bs := NewBillingService(db)

	now := time.Date(2026, 11, 2, 12, 5, 0, 0, time.UTC)
	res, err := bs.CheckBillingData([]int{1}, []int{1}, "2026-11-01", "2026-11-02", false, BillingScope{}, now)
	if err != nil {
		t.Fatal(err)
	}
	is := dcHas(res, DCPeriodIncomplete, "")
	if is == nil || is.Params["until"] != "02.11.2026 12:05" {
		t.Fatalf("running period not reported: %+v", is)
	}
	// Data up to "now" is complete, so the solar meter (until 12:00) is fine.
	if dcHas(res, DCMeterEarlyEnd, "Solar") != nil {
		t.Error("data cannot exist after now; solar must not be flagged")
	}
}

func TestCheckBillingDataMeterReplacement(t *testing.T) {
	db := newTestDB(t)
	bs := NewBillingService(db)
	dcExec(t, db, `INSERT INTO buildings (id, name) VALUES (1, 'Haus')`)
	dcExec(t, db, `INSERT INTO users (id, first_name, last_name, email, building_id) VALUES (1, 'Anna', 'Muster', 'a@x', 1)`)
	swap := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	dcExec(t, db, `INSERT INTO meters (id, name, meter_type, building_id, user_id, connection_type, connection_config)
		VALUES (1, 'Alt', 'apartment_meter', 1, 1, 'x', '{}'), (2, 'Neu', 'apartment_meter', 1, 1, 'x', '{}')`)
	dcExec(t, db, `UPDATE meters SET is_active = 0, is_archived = 1, replaced_by_meter_id = 2, replacement_date = ? WHERE id = 1`, swap)
	dcExec(t, db, `UPDATE meters SET replaces_meter_id = 1 WHERE id = 2`)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for ts := start; !ts.After(start.Add(24 * time.Hour)); ts = ts.Add(15 * time.Minute) {
		id, base := 1, 5000.0
		if !ts.Before(swap) {
			id, base = 2, 0
		}
		if ts.Equal(swap) {
			dcExec(t, db, `INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh) VALUES (1, ?, 5000, 0.1)`, ts)
		}
		dcExec(t, db, `INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh) VALUES (?, ?, ?, 0.1)`, id, ts, base)
	}
	res, err := bs.CheckBillingData([]int{1}, nil, "2026-11-01", "2026-11-01", false, BillingScope{}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, is := range res.Issues {
		t.Errorf("unexpected finding after a clean meter swap: %s [%s] %s", is.Code, is.Subject, is.Message)
	}
	if res.CheckedMeters != 2 {
		t.Errorf("checked %d meters, want 2", res.CheckedMeters)
	}
}
