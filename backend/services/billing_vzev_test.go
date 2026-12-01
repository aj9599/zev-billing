package services

import (
	"database/sql"
	"testing"
	"time"
)

// newVZEVComplex seeds complex 100 = building 1 ("Haus A") + building 2
// ("Haus B"), tenant 10 in A and tenant 20 in B, each with an apartment meter
// (ids 1 and 2), and pricing on the complex.
func newVZEVComplex(t *testing.T) (*sql.DB, *BillingService) {
	t.Helper()
	db := newTestDB(t)
	bs := NewBillingService(db)
	insertBuilding(t, db, 1, "Haus A")
	insertBuilding(t, db, 2, "Haus B")
	mustExec(t, db, `INSERT INTO buildings (id, name, is_group, group_buildings) VALUES (100, 'Komplex', 1, '[1,2]')`)
	mustExec(t, db, `INSERT INTO users (id, first_name, last_name, email, building_id) VALUES
		(10, 'Anna', 'A', 'a@example.ch', 1), (20, 'Beat', 'B', 'b@example.ch', 2)`)
	insertZEVMeter(t, db, 1, "Wohnung A", "apartment_meter", 1, 10)
	insertZEVMeter(t, db, 2, "Wohnung B", "apartment_meter", 2, 20)
	insertPricing(t, db, 100, "2025-01-01", "", 0.30)
	return db, bs
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...interface{}) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

// Solar that goes into a battery must not be handed to other buildings, and
// what the battery later supplies is battery power, not grid power.
func TestVZEVBatteryIsNotSharedAsSolar(t *testing.T) {
	db, bs := newVZEVComplex(t)
	insertZEVMeter(t, db, 3, "PV", "solar_meter", 1, nil)
	insertZEVMeter(t, db, 4, "Batterie", "battery_meter", 1, nil)

	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	noon, evening := day.Add(12*time.Hour), day.Add(19*time.Hour)
	insertZEVReading(t, db, 1, noon, 1, 0)    // A uses 1
	insertZEVReading(t, db, 2, noon, 2, 0)    // B uses 2
	insertZEVReading(t, db, 3, noon, 0, 6)    // PV makes 6
	insertZEVReading(t, db, 4, noon, 0, 4)    // 4 go into the battery
	insertZEVReading(t, db, 1, evening, 2, 0) // A uses 2
	insertZEVReading(t, db, 4, evening, 2, 0) // battery supplies 2

	a, _ := bs.calculateVZEVEnergyForUser(10, 1, []int{1, 2}, day, day.Add(24*time.Hour))
	b, _ := bs.calculateVZEVEnergyForUser(20, 2, []int{1, 2}, day, day.Add(24*time.Hour))

	// Noon: 6 − 4 = 2 usable → A 1 own solar, B 1 virtual + 1 grid.
	// Evening: A 2 from the battery.
	if !approx(a.SelfConsumedSolar, 1) || !approx(a.Battery, 2) || !approx(a.GridEnergy, 0) || !approx(a.VirtualPV, 0) {
		t.Errorf("A: solar %.3f battery %.3f virtual %.3f grid %.3f; want 1/2/0/0", a.SelfConsumedSolar, a.Battery, a.VirtualPV, a.GridEnergy)
	}
	if !approx(b.VirtualPV, 1) || !approx(b.GridEnergy, 1) || !approx(b.SelfConsumedSolar, 0) {
		t.Errorf("B: own %.3f virtual %.3f grid %.3f; want 0/1/1", b.SelfConsumedSolar, b.VirtualPV, b.GridEnergy)
	}
	for _, r := range []*VZEVEnergyResult{a, b} {
		if sum := r.SelfConsumedSolar + r.Battery + r.VirtualPV + r.GridEnergy; !approx(sum, r.TotalConsumption) {
			t.Errorf("parts %.3f != consumption %.3f", sum, r.TotalConsumption)
		}
	}
}

// Solar handed out (own + virtual) never exceeds production, and the surplus
// is shared in proportion to each tenant's remaining need.
func TestVZEVVirtualShareIsProportional(t *testing.T) {
	db, bs := newVZEVComplex(t)
	insertZEVMeter(t, db, 3, "PV", "solar_meter", 1, nil)
	mustExec(t, db, `INSERT INTO users (id, first_name, last_name, email, building_id) VALUES (21, 'Cleo', 'C', 'c@example.ch', 2)`)
	insertZEVMeter(t, db, 5, "Wohnung C", "apartment_meter", 2, 21)

	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	noon := day.Add(12 * time.Hour)
	insertZEVReading(t, db, 1, noon, 1, 0) // A 1
	insertZEVReading(t, db, 2, noon, 3, 0) // B 3
	insertZEVReading(t, db, 5, noon, 1, 0) // C 1
	insertZEVReading(t, db, 3, noon, 0, 3) // PV 3 → A 1, surplus 2 for B+C (need 4)

	end := day.Add(24 * time.Hour)
	a, _ := bs.calculateVZEVEnergyForUser(10, 1, []int{1, 2}, day, end)
	b, _ := bs.calculateVZEVEnergyForUser(20, 2, []int{1, 2}, day, end)
	c, _ := bs.calculateVZEVEnergyForUser(21, 2, []int{1, 2}, day, end)
	if !approx(a.SelfConsumedSolar, 1) || !approx(b.VirtualPV, 1.5) || !approx(c.VirtualPV, 0.5) {
		t.Fatalf("A own %.3f, B virtual %.3f, C virtual %.3f; want 1, 1.5, 0.5", a.SelfConsumedSolar, b.VirtualPV, c.VirtualPV)
	}
	if solar := a.SelfConsumedSolar + b.VirtualPV + c.VirtualPV; solar > 3+1e-9 {
		t.Fatalf("handed out %.3f kWh solar, only 3 produced", solar)
	}
}

// A solar-split charger draws from the same sun as the apartments (like in a
// ZEV), and a tenant's RFID charging on a charger in ANOTHER building of the
// complex (shared garage) is billed.
func TestVZEVChargerSharesSolarAndGarageIsBilled(t *testing.T) {
	db, bs := newVZEVComplex(t)
	insertZEVMeter(t, db, 3, "PV", "solar_meter", 1, nil)
	mustExec(t, db, `UPDATE users SET charger_ids = 'KARTE-B' WHERE id = 20`)
	mustExec(t, db, `INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config, billing_method)
		VALUES (1, 'Garage', 'zaptec', 'zaptec', 1, 'zaptec_api', '{"state_idle":"50"}', 'solar_split')`)

	day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	// Charging 0 → 4 kWh from 10:00 to 11:00, then idle (no energy on the idle row).
	for i := 0; i <= 5; i++ {
		ts := day.Add(10*time.Hour + time.Duration(i)*15*time.Minute)
		insertZEVReading(t, db, 1, ts, 1, 0) // A 1 per quarter
		insertZEVReading(t, db, 3, ts, 0, 1) // PV 1 per quarter
		kwh, state := float64(i), "67"
		if i == 5 {
			kwh, state = 4, "50"
		}
		mustExec(t, db, `INSERT INTO charger_sessions (charger_id, user_id, session_time, power_kwh, mode, state)
			VALUES (1, 'KARTE-B', ?, ?, '1', ?)`, ts, kwh, state)
	}

	start, end := day, day.Add(24*time.Hour)
	a, _ := bs.calculateVZEVEnergyForUser(10, 1, []int{1, 2}, start, end)
	segs := []PriceSegment{{Start: start, End: end}}
	cs, _, _ := bs.computeCharging(1, BillingModeApartments, "KARTE-B", 0, segs, start, end)
	chargerSolar := cs[0].splitSolar
	if a.SelfConsumedSolar+chargerSolar > 6+1e-6 {
		t.Fatalf("apartment %.3f + charger %.3f kWh solar > 6 kWh produced", a.SelfConsumedSolar, chargerSolar)
	}

	invoices, skipped, err := bs.GenerateBillsWithOptions([]int{100}, []int{20}, "2026-06-01", "2026-06-01", true, nil, BillingScope{})
	if err != nil || len(invoices) != 1 {
		t.Fatalf("invoices %d, skipped %v, err %v", len(invoices), skipped, err)
	}
	charged := 0.0
	for _, it := range invoices[0].Items {
		if it.ItemType == "charging_session_compact" {
			charged += it.Quantity
		}
	}
	if !approx(charged, 4) {
		t.Fatalf("tenant B charged %.3f kWh in the garage of house A, want 4", charged)
	}
}
