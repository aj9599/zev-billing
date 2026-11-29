package services

import (
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/database"
)

// TestMeterReadingsDedupeKeepsCleanBilling checks the 0027 migration against
// billing: a clean data set bills the same before and after the migration,
// duplicates (same text and same instant with another UTC offset) are moved to
// the backup table, and afterwards billing equals the clean result again.
func TestMeterReadingsDedupeKeepsCleanBilling(t *testing.T) {
	db := newTestDB(t)
	bs := NewBillingService(db)
	insertBuilding(t, db, 1, "B")
	if _, err := db.Exec(`INSERT INTO users (id, first_name, last_name, email, building_id) VALUES (10,'A','B','a@b.c',1)`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	insertZEVMeter(t, db, 1, "Apt", "apartment_meter", 1, 10)
	insertZEVMeter(t, db, 2, "Solar", "solar_meter", 1, nil)

	base := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	midday := base.Add(12 * time.Hour)
	evening := base.Add(19 * time.Hour)
	insertZEVReading(t, db, 1, midday, 1.0, 0)
	insertZEVReading(t, db, 1, evening, 2.0, 0)
	insertZEVReading(t, db, 2, midday, 0, 0.6)

	period := func() (float64, float64, float64) {
		n, s, _, tot := bs.calculateZEVConsumption(10, 1, base, base.Add(24*time.Hour))
		return n, s, tot
	}
	cleanN, cleanS, cleanT := period()

	// Re-running all migrations on clean data must not change anything.
	if err := database.RunMigrations(db); err != nil {
		t.Fatalf("rerun migrations: %v", err)
	}
	if n, s, tot := period(); !almostEqual(n, cleanN) || !almostEqual(s, cleanS) || !almostEqual(tot, cleanT) {
		t.Fatalf("clean data changed after migrations: %.3f/%.3f/%.3f vs %.3f/%.3f/%.3f", n, s, tot, cleanN, cleanS, cleanT)
	}

	// Simulate a database from before 0027: no unique index, duplicates present.
	if _, err := db.Exec(`DROP INDEX idx_meter_readings_unique_instant`); err != nil {
		t.Fatalf("drop index: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM schema_migrations WHERE version = '0027_meter_readings_unique_instant'`); err != nil {
		t.Fatal(err)
	}
	insertZEVReading(t, db, 1, evening, 2.0, 0) // exact duplicate
	zurich := time.FixedZone("CET", 3600)
	insertZEVReading(t, db, 1, midday.In(zurich), 1.0, 0) // same instant, "+01:00" text

	if _, _, tot := period(); almostEqual(tot, cleanT) {
		t.Fatalf("test setup: duplicates should inflate the total, got %.3f", tot)
	}

	if err := database.RunMigrations(db); err != nil {
		t.Fatalf("migrations with duplicates: %v", err)
	}
	n, s, tot := period()
	if !almostEqual(n, cleanN) || !almostEqual(s, cleanS) || !almostEqual(tot, cleanT) {
		t.Fatalf("after dedupe want %.3f/%.3f/%.3f, got %.3f/%.3f/%.3f", cleanN, cleanS, cleanT, n, s, tot)
	}
	var backedUp int
	db.QueryRow(`SELECT COUNT(*) FROM meter_readings_duplicates_backup`).Scan(&backedUp)
	if backedUp != 2 {
		t.Fatalf("want 2 rows in backup, got %d", backedUp)
	}

	// The first-written row is the one kept.
	var keptMin int
	db.QueryRow(`SELECT COUNT(*) FROM meter_readings_duplicates_backup b WHERE b.kept_id < b.id`).Scan(&keptMin)
	if keptMin != 2 {
		t.Fatalf("kept row must be the earliest id")
	}

	// New duplicates are now blocked; the collectors' INSERT OR IGNORE skips them.
	if _, err := db.Exec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh) VALUES (1, ?, 0)`, midday.In(zurich)); err == nil {
		t.Fatalf("plain duplicate insert should fail")
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO meter_readings (meter_id, reading_time, power_kwh) VALUES (1, ?, 0)`, evening); err != nil {
		t.Fatalf("INSERT OR IGNORE should not fail: %v", err)
	}
	if _, _, tot := period(); !almostEqual(tot, cleanT) {
		t.Fatalf("ignored duplicate changed total: %.3f", tot)
	}
}

func TestParseLocalWallClock(t *testing.T) {
	want := time.Date(2026, 11, 29, 10, 15, 0, 0, time.Local)
	for _, in := range []string{"2026-11-29 10:15:00", "2026-11-29T10:15:00Z", "2026-11-29T10:15:00"} {
		got, err := parseLocalWallClock(in)
		if err != nil || !got.Equal(want) {
			t.Errorf("parseLocalWallClock(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
}
