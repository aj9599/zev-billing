package handlers

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAnnualPeaks(t *testing.T) {
	db := annualTestDB(t)
	loc := time.Local
	mustExec := func(q string, args ...interface{}) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO buildings (id, name) VALUES (1, 'Haus')`)
	mustExec(`INSERT INTO meters (id, name, meter_type, building_id, connection_type, connection_config) VALUES (2, 'Netz A', 'total_meter', 1, 'mqtt', '{}')`)
	mustExec(`INSERT INTO meters (id, name, meter_type, building_id, connection_type, connection_config) VALUES (3, 'Netz B', 'total_meter', 1, 'mqtt', '{}')`)
	// One day in March, 15-min rows: 0.5 kWh import each; at 12:00 meter 2
	// imports 2 kWh and meter 3 1 kWh in the same interval → 3 kWh × 4 = 12 kW.
	day := time.Date(2026, 3, 10, 0, 0, 0, 0, loc)
	for i := 0; i <= 96; i++ {
		ts := day.Add(time.Duration(i) * 15 * time.Minute)
		imp2, imp3, exp2 := 0.5, 0.25, 0.0
		if ts.Hour() == 12 && ts.Minute() == 0 {
			imp2, imp3 = 2, 1
		}
		if ts.Hour() == 13 && ts.Minute() == 0 {
			exp2 = 1.5 // 6 kW feed-in
		}
		mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh, consumption_export) VALUES (2, ?, 0, ?, ?)`, ts, imp2, exp2)
		mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh, consumption_export) VALUES (3, ?, 0, ?, 0)`, ts, imp3)
	}
	// A catch-up row after a 3-hour gap must not count as a peak.
	mustExec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh, consumption_export) VALUES (2, ?, 0, 50, 0)`, day.Add(28*time.Hour))

	r, err := computeAnnualReport(db, context.Background(), 1, 2026, time.Date(2026, 6, 1, 0, 0, 0, 0, loc))
	if err != nil {
		t.Fatal(err)
	}
	if !r.HasPeaks {
		t.Fatal("expected peaks")
	}
	mar := r.Peaks[2]
	if !near(mar.ImportKw, 12) || !near(mar.ExportKw, 6) {
		t.Fatalf("march peak %+v, want 12 / 6 kW", mar)
	}
	at, _ := time.Parse(time.RFC3339, mar.ImportAt)
	if at.Hour() != 11 || at.Minute() != 45 {
		t.Fatalf("peak interval start %s, want 11:45", mar.ImportAt)
	}
	if r.Peaks[3].ImportKw != 0 {
		t.Fatalf("april should be empty: %+v", r.Peaks[3])
	}
	html := renderAnnualReportHTML(r, "de")
	if !strings.Contains(html, "Spitzenleistung pro Monat") {
		t.Fatal("PDF misses peak box")
	}
}

