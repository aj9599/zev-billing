//go:build perf

// Timing harness for the read-only API endpoints on a realistically sized
// database. Run with:
//
//	ZEV_PERF_DB=/tmp/perf.db go test -tags perf -run TestPerfEndpoints -v ./handlers
//
// The database is generated once (two years of 15-min readings) and reused.
package handlers

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/database"
	"github.com/aj9599/zev-billing/backend/services"
)

func perfDB(t *testing.T) *sql.DB {
	path := os.Getenv("ZEV_PERF_DB")
	if path == "" {
		path = t.TempDir() + "/perf.db"
	}
	_, statErr := os.Stat(path)
	db, err := database.InitDB(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	if statErr == nil {
		return db
	}
	seedPerfDB(t, db)
	return db
}

func seedPerfDB(t *testing.T, db *sql.DB) {
	start := time.Now()
	loc := time.Local
	must := func(_ sql.Result, err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Exec(`INSERT INTO buildings (id, name, has_apartments) VALUES (1, 'Haus A', 1), (2, 'Haus B', 0)`))
	must(db.Exec(`INSERT INTO billing_settings (building_id, normal_power_price, solar_power_price, car_charging_normal_price, car_charging_priority_price, vzev_export_price, currency, valid_from, valid_to, is_active)
		VALUES (1, 0.30, 0.20, 0.35, 0.45, 0.10, 'CHF', '2024-01-01', '2030-12-31', 1), (2, 0.30, 0.20, 0.35, 0.45, 0.10, 'CHF', '2024-01-01', '2030-12-31', 1)`))

	type m struct {
		id       int
		typ      string
		building int
		user     interface{}
		perQ     float64 // kWh per quarter hour average
		export   bool
	}
	meters := []m{{1, "total_meter", 1, nil, 2.0, true}, {2, "solar_meter", 1, nil, 1.5, false}}
	uid := 1
	for i := 0; i < 8; i++ {
		must(db.Exec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, charger_ids, is_active, rent_start_date) VALUES (?, 'Mieter', ?, 'x@y.ch', 1, ?, ?, 1, '2024-01-01')`,
			uid, fmt.Sprintf("%d", uid), fmt.Sprintf("W%d", i+1), fmt.Sprintf("%d", uid)))
		meters = append(meters, m{3 + i, "apartment_meter", 1, uid, 0.12, false})
		uid++
	}
	meters = append(meters, m{11, "heating_meter", 1, nil, 0.3, false})
	meters = append(meters, m{12, "total_meter", 2, nil, 0.5, true}, m{13, "apartment_meter", 2, 9, 0.4, false})
	// main-register solar meter (production in power_kwh, export stays 0) and a battery
	meters = append(meters, m{14, "solar_meter", 2, nil, 0.6, false}, m{15, "battery_meter", 1, nil, 0.2, true})
	must(db.Exec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, is_active, rent_start_date) VALUES (9, 'Mieter', '9', 'x@y.ch', 2, 'B1', 1, '2024-01-01')`))
	for _, mm := range meters {
		must(db.Exec(`INSERT INTO meters (id, name, meter_type, building_id, user_id, connection_type, connection_config, is_active) VALUES (?, ?, ?, ?, ?, 'loxone_api', '{}', 1)`,
			mm.id, fmt.Sprintf("Zähler %d", mm.id), mm.typ, mm.building, mm.user))
	}
	must(db.Exec(`INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config, is_active) VALUES (1, 'Lader 1', 'weidmuller', 'weidmuller', 1, 'loxone_api', '{}', 1), (2, 'Lader 2', 'zaptec', 'zaptec', 1, 'zaptec_api', '{}', 1)`))

	from := time.Date(2024, 11, 1, 0, 0, 0, 0, loc)
	to := time.Now().Truncate(15 * time.Minute)
	tx, _ := db.Begin()
	ins, _ := tx.Prepare(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, power_kwh_export, consumption_kwh, consumption_export) VALUES (?, ?, ?, ?, ?, ?)`)
	cins, _ := tx.Prepare(`INSERT INTO charger_sessions (charger_id, user_id, session_time, power_kwh, mode, state) VALUES (?, ?, ?, ?, ?, ?)`)
	totals := map[int]float64{}
	exps := map[int]float64{}
	ctot := map[int]float64{}
	n := 0
	for ts := from; !ts.After(to); ts = ts.Add(15 * time.Minute) {
		hour := float64(ts.Hour()) + float64(ts.Minute())/60
		sun := math.Max(0, math.Sin((hour-6)/12*math.Pi))
		for _, mm := range meters {
			c := mm.perQ * (0.5 + float64((n*7+mm.id*13)%10)/10)
			e := 0.0
			if mm.typ == "solar_meter" {
				if mm.id == 14 {
					c = mm.perQ * 2 * sun
				} else {
					c, e = 0, mm.perQ*2*sun
				}
			}
			if mm.export && mm.typ == "total_meter" {
				e = 1.2 * sun
			}
			if mm.typ == "battery_meter" {
				c, e = 0.1*(1-sun), 0.15*sun
			}
			totals[mm.id] += c
			exps[mm.id] += e
			if _, err := ins.Exec(mm.id, ts, totals[mm.id], exps[mm.id], c, e); err != nil {
				t.Fatal(err)
			}
		}
		for ch := 1; ch <= 2; ch++ {
			state, user, add := "1", "", 0.0
			if ts.Hour() >= 18 && ts.Hour() < 22 {
				state, user, add = "3", fmt.Sprintf("%d", ch), 2.5
			}
			ctot[ch] += add
			if _, err := cins.Exec(ch, user, ts, ctot[ch], "normal", state); err != nil {
				t.Fatal(err)
			}
		}
		n++
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	must(db.Exec(`ANALYZE`))
	t.Logf("seeded %d slots x %d meters in %s", n, len(meters), time.Since(start))
}

func TestPerfEndpoints(t *testing.T) {
	db := perfDB(t)
	defer db.Close()
	dc := services.NewDataCollector(db)
	dh := NewDashboardHandler(db, dc)
	mh := NewMeterHandler(db, dc)
	ch := NewChargerHandler(db, dc)
	uh := NewUserHandler(db)
	bh := NewBuildingHandler(db)
	bill := NewBillingHandler(db, services.NewBillingService(db), services.NewPDFGenerator(db))

	cases := []struct {
		name string
		h    http.HandlerFunc
		url  string
	}{
		{"stats", dh.GetStats, "/api/dashboard/stats"},
		{"consumption-by-building 24h", dh.GetConsumptionByBuilding, "/api/dashboard/consumption-by-building?period=24h"},
		{"consumption-by-building 7d", dh.GetConsumptionByBuilding, "/api/dashboard/consumption-by-building?period=7d"},
		{"consumption-by-building 30d", dh.GetConsumptionByBuilding, "/api/dashboard/consumption-by-building?period=30d"},
		{"consumption 24h", dh.GetConsumption, "/api/dashboard/consumption?period=24h"},
		{"self-consumption", dh.GetSelfConsumption, "/api/dashboard/self-consumption"},
		{"system-health", dh.GetSystemHealth, "/api/dashboard/system-health"},
		{"data-health", dh.GetDataHealth, "/api/dashboard/data-health"},
		{"cost-overview", dh.GetCostOverview, "/api/dashboard/cost-overview"},
		{"energy-flow today", dh.GetEnergyFlow, "/api/dashboard/energy-flow?period=today&building_id=1"},
		{"energy-flow month", dh.GetEnergyFlow, "/api/dashboard/energy-flow?period=month&building_id=1"},
		{"energy-flow year", dh.GetEnergyFlow, "/api/dashboard/energy-flow?period=year&building_id=1"},
		{"energy-flow-live", dh.GetEnergyFlowLive, "/api/dashboard/energy-flow-live?building_id=1"},
		{"cost-preview month", dh.GetCostPreview, "/api/dashboard/cost-preview?building_id=1&period=month"},
		{"cost-preview today", dh.GetCostPreview, "/api/dashboard/cost-preview?building_id=1&period=today"},
		{"logs", dh.GetLogs, "/api/dashboard/logs?limit=50"},
		{"meters", mh.List, "/api/meters"},
		{"chargers", ch.List, "/api/chargers"},
		{"chargers latest", ch.GetLatestSessions, "/api/chargers/sessions/latest"},
		{"users", uh.List, "/api/users"},
		{"buildings", bh.List, "/api/buildings"},
		{"invoices", bill.ListInvoices, "/api/billing/invoices"},
	}
	type res struct {
		name string
		d    time.Duration
		warm time.Duration
		code int
		size int
	}
	var out []res
	only := os.Getenv("ZEV_PERF_ONLY")
	for _, c := range cases {
		if only != "" && c.name != only {
			continue
		}
		// warm once, then measure best of 3
		best := time.Duration(math.MaxInt64)
		var code, size int
		var cold time.Duration
		for i := 0; i < 3; i++ {
			req := httptest.NewRequest("GET", c.url, nil)
			rec := httptest.NewRecorder()
			s := time.Now()
			c.h(rec, req)
			d := time.Since(s)
			if i == 0 {
				cold = d
			}
			if d < best {
				best = d
			}
			code, size = rec.Code, rec.Body.Len()
			if dir := os.Getenv("ZEV_PERF_DUMP"); dir != "" && i == 0 {
				os.WriteFile(dir+"/"+c.name+".json", rec.Body.Bytes(), 0o644)
			}
		}
		out = append(out, res{c.name, cold, best, code, size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].d > out[j].d })
	for _, r := range out {
		t.Logf("%-32s cold %8.1f ms  warm %8.1f ms  status=%d  %7d bytes", r.name, float64(r.d.Microseconds())/1000, float64(r.warm.Microseconds())/1000, r.code, r.size)
	}
}

// The export and tariff queries add an index-friendly range next to the old
// substr() date filter. Both must select exactly the same rows.
func TestPerfDateRangeEquivalence(t *testing.T) {
	db := perfDB(t)
	defer db.Close()
	for _, r := range [][2]string{{"2025-03-30", "2025-03-30"}, {"2025-10-26", "2025-11-02"}, {"2024-01-01", "2030-01-01"}, {"2026-02-01", "2026-02-28"}} {
		var a, b, c int
		db.QueryRow(`SELECT COUNT(*) FROM meter_readings WHERE substr(reading_time, 1, 10) BETWEEN ? AND ?`, r[0], r[1]).Scan(&a)
		db.QueryRow(`SELECT COUNT(*) FROM meter_readings WHERE reading_time >= ?1 AND reading_time < ?2 || '~' AND substr(reading_time, 1, 10) BETWEEN ?1 AND ?2`, r[0], r[1]).Scan(&b)
		db.QueryRow(`SELECT COUNT(*) FROM meter_readings WHERE meter_id >= ? AND reading_time >= ?2 AND reading_time < ?3 || '~' AND substr(reading_time, 1, 10) BETWEEN ?2 AND ?3 AND meter_id IN (?, ?)`, 0, r[0], r[1], 3, 4).Scan(&c)
		var d int
		db.QueryRow(`SELECT COUNT(*) FROM meter_readings WHERE substr(reading_time, 1, 10) BETWEEN ? AND ? AND meter_id IN (3, 4)`, r[0], r[1]).Scan(&d)
		t.Logf("%v: old=%d new=%d  ids: old=%d new=%d", r, a, b, d, c)
		if a != b || c != d || a == 0 {
			t.Errorf("mismatch for %v", r)
		}
	}
}
