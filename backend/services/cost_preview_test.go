package services

import (
	"testing"
	"time"
)

// TestEstimateBuildingCosts checks that the running estimate uses the billing
// engine's per-interval solar split and the valid prices: two tenants share one
// sunny interval proportionally, and the night interval is pure grid.
func TestEstimateBuildingCosts(t *testing.T) {
	db := newTestDB(t)
	bs := NewBillingService(db)
	insertBuilding(t, db, 1, "Haus")
	insertPricing(t, db, 1, "2026-01-01", "", 0.30) // grid 0.30, solar 0.10
	for _, u := range []struct {
		id  int
		apt string
	}{{10, "EG"}, {11, "OG"}} {
		if _, err := db.Exec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, is_active) VALUES (?,'T','N','t@n.ch',1,?,1)`, u.id, u.apt); err != nil {
			t.Fatalf("insert user: %v", err)
		}
	}
	insertZEVMeter(t, db, 1, "EG", "apartment_meter", 1, 10)
	insertZEVMeter(t, db, 2, "OG", "apartment_meter", 1, 11)
	insertZEVMeter(t, db, 3, "Solar", "solar_meter", 1, nil)

	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	noon, night := day.Add(12*time.Hour), day.Add(22*time.Hour)
	insertZEVReading(t, db, 1, noon, 1.0, 0)
	insertZEVReading(t, db, 2, noon, 3.0, 0)
	insertZEVReading(t, db, 3, noon, 0, 2.0) // 2 kWh solar for 4 kWh demand → 50 % each
	insertZEVReading(t, db, 1, night, 1.0, 0)

	res := bs.estimateBuildingCosts(1, day, day.Add(24*time.Hour))
	if res.Error != "" {
		t.Fatalf("unexpected error %q", res.Error)
	}
	if len(res.Users) != 2 {
		t.Fatalf("want 2 users, got %d", len(res.Users))
	}
	by := map[int]UserCostPreview{}
	for _, u := range res.Users {
		by[u.UserID] = u
	}
	eg, og := by[10], by[11]
	// EG: noon 0.5 solar + 0.5 grid, night 1.0 grid.
	if !almostEqual(eg.SolarKwh, 0.5) || !almostEqual(eg.GridKwh, 1.5) {
		t.Errorf("EG solar/grid = %.3f/%.3f, want 0.5/1.5", eg.SolarKwh, eg.GridKwh)
	}
	if !almostEqual(eg.TotalCost, 0.5*0.10+1.5*0.30) {
		t.Errorf("EG cost = %.3f", eg.TotalCost)
	}
	// OG: noon 1.5 solar + 1.5 grid.
	if !almostEqual(og.SolarKwh, 1.5) || !almostEqual(og.GridKwh, 1.5) {
		t.Errorf("OG solar/grid = %.3f/%.3f, want 1.5/1.5", og.SolarKwh, og.GridKwh)
	}
	if eg.Apartment != "EG" {
		t.Errorf("apartment label = %q", eg.Apartment)
	}
	// Distributed solar never exceeds production.
	if eg.SolarKwh+og.SolarKwh > 2.0+1e-9 {
		t.Errorf("solar handed out %.3f > produced 2.0", eg.SolarKwh+og.SolarKwh)
	}
	if !almostEqual(res.SolarSavings, 2.0*(0.30-0.10)) {
		t.Errorf("savings = %.3f, want 0.40", res.SolarSavings)
	}
	if res.Users[0].UserID != 11 {
		t.Errorf("users must be sorted by cost, highest first")
	}
}

func TestEstimateBuildingCostsNoPricing(t *testing.T) {
	db := newTestDB(t)
	bs := NewBillingService(db)
	insertBuilding(t, db, 1, "Ohne Preise")
	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if res := bs.estimateBuildingCosts(1, day, day.Add(24*time.Hour)); res.Error != "no_pricing" {
		t.Fatalf("want no_pricing, got %q", res.Error)
	}
}
