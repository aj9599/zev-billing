package handlers

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/database"
	_ "github.com/mattn/go-sqlite3"
)

func annualTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "test.db")+"?_foreign_keys=ON")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.RunMigrations(db); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	return db
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// Seeds a building with a solar meter and a bidirectional main meter. Every
// day at noon: +10 kWh solar, +8 kWh grid import, +3 kWh feed-in.
func seedAnnual(t *testing.T, db *sql.DB, from, to time.Time) {
	t.Helper()
	mustExec := func(q string, args ...interface{}) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO buildings (id, name) VALUES (1, 'Haus <Sonnenweg>')`)
	mustExec(`INSERT INTO meters (id, name, meter_type, building_id, connection_type, connection_config) VALUES (1, 'Solar', 'solar_meter', 1, 'manual', '{}')`)
	mustExec(`INSERT INTO meters (id, name, meter_type, building_id, connection_type, connection_config) VALUES (2, 'Netz', 'total_meter', 1, 'manual', '{}')`)
	mustExec(`INSERT INTO billing_settings (building_id, is_complex, normal_power_price, solar_power_price,
		car_charging_normal_price, car_charging_priority_price, vzev_export_price, vat_included, vat_rate, currency, valid_from, is_active)
		VALUES (1, 0, 0.30, 0.10, 0.30, 0.40, 0.08, 0, 8.1, 'CHF', '2024-01-01', 1)`)
	var solar, imp, exp float64
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		solar += 10
		imp += 8
		exp += 3
		ts := d.Add(12 * time.Hour)
		mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, power_kwh_export, consumption_kwh, consumption_export) VALUES (1, ?, 0, ?, 0, 10)`, ts, solar)
		mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, power_kwh_export, consumption_kwh, consumption_export) VALUES (2, ?, ?, ?, 8, 3)`, ts, imp, exp)
	}
}

func TestAnnualReportMatchesEnergyFlow(t *testing.T) {
	db := annualTestDB(t)
	loc := time.Local
	seedAnnual(t, db, time.Date(2025, 1, 1, 0, 0, 0, 0, loc), time.Date(2026, 3, 15, 0, 0, 0, 0, loc))
	now := time.Date(2026, 3, 15, 10, 0, 0, 0, loc)
	ctx := context.Background()

	r, err := computeAnnualReport(db, ctx, 1, 2026, now)
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if !r.IsRunningYear || r.PeriodEnd != "2026-03-15" {
		t.Fatalf("running year / period end wrong: %v %s", r.IsRunningYear, r.PeriodEnd)
	}
	wantSolar := []float64{310, 280, 140}
	for i, w := range wantSolar {
		m := r.Months[i]
		if !near(m.SolarKwh, w) {
			t.Errorf("month %d solar %.2f, want %.2f", i+1, m.SolarKwh, w)
		}
		days := w / 10
		if !near(m.ConsumptionKwh, 15*days) || !near(m.SelfConsumedKwh, 7*days) {
			t.Errorf("month %d consumption/self %.2f/%.2f, want %.2f/%.2f", i+1, m.ConsumptionKwh, m.SelfConsumedKwh, 15*days, 7*days)
		}
		if m.Savings == nil || !near(*m.Savings, 7*days*0.20) {
			t.Errorf("month %d savings %v, want %.2f", i+1, m.Savings, 7*days*0.20)
		}
	}
	for i := 3; i < 12; i++ {
		if r.Months[i].HasData {
			t.Errorf("month %d should have no data", i+1)
		}
	}

	// Sum of months == the energy flow numbers for the whole period.
	e := loadBuildingMeterSet(db, ctx, 1).energyBetween(db, ctx,
		time.Date(2026, 1, 1, 0, 0, 0, 0, loc), time.Date(2026, 3, 16, 0, 0, 0, 0, loc))
	cons, self := e.consumption()
	if !near(r.Totals.SolarKwh, e.Solar) || !near(r.Totals.ConsumptionKwh, cons) || !near(r.Totals.SelfConsumedKwh, self) ||
		!near(r.Totals.GridImportKwh, e.GridImport) || !near(r.Totals.GridExportKwh, e.GridExport) {
		t.Errorf("totals %+v differ from energy flow solar=%.2f cons=%.2f self=%.2f", r.Totals, e.Solar, cons, self)
	}
	if !near(r.Totals.SelfConsumptionPct, 70) {
		t.Errorf("self-consumption %.1f %%, want 70", r.Totals.SelfConsumptionPct)
	}
	if !near(r.Totals.AutarkyPct, 46.7) { // (15-8)/15
		t.Errorf("autarky %.1f %%, want 46.7", r.Totals.AutarkyPct)
	}

	// Previous year compares the same dates: 1.1.–15.3.2025. January 2025 has
	// no reading before it, so it counts from its first reading (30 days).
	if !r.Previous.HasData {
		t.Fatal("previous year should have data")
	}
	if !near(r.Previous.Totals.SolarKwh, 300+280+150) {
		t.Errorf("previous same-period solar %.2f, want 730", r.Previous.Totals.SolarKwh)
	}
	if !near(r.Previous.Months[11].SolarKwh, 310) {
		t.Errorf("previous December %.2f, want 310", r.Previous.Months[11].SolarKwh)
	}

	html := renderAnnualReportHTML(r, "de")
	if !strings.Contains(html, "Haus &lt;Sonnenweg&gt;") || strings.Contains(html, "<Sonnenweg>") {
		t.Error("building name must be HTML-escaped in the PDF")
	}
	if !strings.Contains(html, "730") && !strings.Contains(html, "<svg") {
		t.Error("PDF HTML misses chart")
	}
}

func TestAnnualReportRejectsGroupsAndFuture(t *testing.T) {
	db := annualTestDB(t)
	if _, err := db.Exec(`INSERT INTO buildings (id, name, is_group) VALUES (5, 'Komplex', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := computeAnnualReport(db, context.Background(), 5, 2026, time.Now()); err == nil || err.Error() != "group" {
		t.Errorf("group: got %v", err)
	}
	if _, err := db.Exec(`INSERT INTO buildings (id, name) VALUES (6, 'Haus')`); err != nil {
		t.Fatal(err)
	}
	if _, err := computeAnnualReport(db, context.Background(), 6, time.Now().Year()+1, time.Now()); err == nil || err.Error() != "future" {
		t.Errorf("future: got %v", err)
	}
}

func TestFmtNumSwiss(t *testing.T) {
	for in, want := range map[float64]string{0: "0", 999: "999", 1234: "1’234", 1234567.4: "1’234’567", -2500: "−2’500"} {
		if got := fmtNum(in, 0); got != want {
			t.Errorf("fmtNum(%v) = %q, want %q", in, got, want)
		}
	}
}
