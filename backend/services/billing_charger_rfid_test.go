package services

import (
	"testing"
	"time"
)

// TestChargerModeBillsOnlyRecipientRFID covers the reported bug: billing
// "only one charger" (e.g. a company car to the company) billed every session
// on that charger instead of only the recipient's RFID card.
//
// Shared counter on one charger: company card "FIRMA" charges 0->10 kWh, the
// private card "PRIVAT" 10->30, FIRMA again 30->45. FIRMA must get 25 kWh.
func TestChargerModeBillsOnlyRecipientRFID(t *testing.T) {
	for _, method := range []string{"mode_based", "solar_split", "pvision_mode"} {
		t.Run(method, func(t *testing.T) {
			db := newTestDB(t)
			defer db.Close()
			bs := NewBillingService(db)

			if _, err := db.Exec(`INSERT INTO buildings (id, name) VALUES (1, 'Sonnenhalde')`); err != nil {
				t.Fatalf("insert building: %v", err)
			}
			if _, err := db.Exec(`INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config, billing_method)
				VALUES (1, 'Ladestation', 'zaptec', 'zaptec', 1, 'zaptec_api', '{"mode_normal":"1","mode_priority":"2","state_idle":"50"}', ?)`, method); err != nil {
				t.Fatalf("insert charger: %v", err)
			}

			at := func(min int) time.Time {
				return time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
			}
			rows := []struct {
				min      int
				kwh      float64
				user, st string
			}{
				{0, 0, "FIRMA", "67"}, {15, 6, "FIRMA", "67"}, {30, 10, "", "50"},
				{45, 20, "PRIVAT", "67"}, {60, 30, "PRIVAT", "67"}, {75, 30, "", "50"},
				{90, 40, "FIRMA", "67"}, {105, 45, "FIRMA", "67"}, {120, 45, "", "50"},
			}
			for _, r := range rows {
				if _, err := db.Exec(`INSERT INTO charger_sessions (charger_id, user_id, session_time, power_kwh, mode, state)
					VALUES (1, ?, ?, ?, '1', ?)`, r.user, at(r.min), r.kwh, r.st); err != nil {
					t.Fatalf("insert session: %v", err)
				}
			}

			start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
			end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			segs := []PriceSegment{{Start: start, End: end}}
			total := func(rfids string) float64 {
				cs, _, _ := bs.computeCharging(1, BillingModeCharger, rfids, 1, segs, start, end)
				var sum float64
				for _, c := range cs {
					sum += c.modeNormal + c.modePriority + c.splitSolar + c.splitBattery + c.splitGrid + c.pvSolar + c.pvBattery + c.pvPriority
				}
				return sum
			}

			// pvision_mode has no idle state, so a card-less tail row stays
			// unassigned (same as tenant billing on such chargers): FIRMA 6 + 15.
			wantFirma, wantPrivat := 25.0, 20.0
			if method == "pvision_mode" {
				wantFirma, wantPrivat = 21.0, 20.0
			}
			if got := total("FIRMA"); !approx(got, wantFirma) {
				t.Fatalf("FIRMA card = %.3f kWh, want %.1f (only its own sessions)", got, wantFirma)
			}
			if got := total(" PRIVAT , "); !approx(got, wantPrivat) {
				t.Fatalf("PRIVAT card = %.3f kWh, want %.1f", got, wantPrivat)
			}
			// Recipient without RFID card: whole charger, as before.
			if got := total(""); !approx(got, 45) {
				t.Fatalf("no card = %.3f kWh, want 45 (whole charger)", got)
			}
		})
	}
}

// TestTenantSolarSplitSharedChargerBillsOnlyOwnCard: two tenants share one
// solar_split charger. Each tenant's bill (apartment flow, by RFID) must contain
// only their own runs — before, reading only the tenant's rows bridged the
// counter across the other tenant's session (MIETER_A was billed 45 kWh).
func TestTenantSolarSplitSharedChargerBillsOnlyOwnCard(t *testing.T) {
	db := newTestDB(t)
	defer db.Close()
	bs := NewBillingService(db)

	if _, err := db.Exec(`INSERT INTO buildings (id, name) VALUES (1, 'Sonnenhalde')`); err != nil {
		t.Fatalf("insert building: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config, billing_method)
		VALUES (1, 'Ladestation', 'zaptec', 'zaptec', 1, 'zaptec_api', '{"state_idle":"50"}', 'solar_split')`); err != nil {
		t.Fatalf("insert charger: %v", err)
	}
	at := func(min int) time.Time {
		return time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
	}
	rows := []struct {
		min      int
		kwh      float64
		user, st string
	}{
		{0, 0, "A", "67"}, {15, 6, "A", "67"}, {30, 10, "", "50"},
		{45, 20, "B", "67"}, {60, 30, "B", "67"}, {75, 30, "", "50"},
		{90, 40, "A", "67"}, {105, 45, "A", "67"}, {120, 45, "", "50"},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO charger_sessions (charger_id, user_id, session_time, power_kwh, mode, state)
			VALUES (1, ?, ?, ?, '1', ?)`, r.user, at(r.min), r.kwh, r.st); err != nil {
			t.Fatalf("insert session: %v", err)
		}
	}

	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	segs := []PriceSegment{{Start: start, End: end}}
	split := func(rfids string) float64 {
		cs, _, _ := bs.computeCharging(1, BillingModeApartments, rfids, 0, segs, start, end)
		return cs[0].splitSolar + cs[0].splitBattery + cs[0].splitGrid
	}
	a, b := split("A"), split("B")
	if !approx(a, 25) || !approx(b, 20) {
		t.Fatalf("tenant A = %.3f, B = %.3f kWh, want 25 and 20", a, b)
	}
	// Together they never exceed the counter's rise.
	if !approx(a+b, 45) {
		t.Fatalf("A+B = %.3f, want 45", a+b)
	}
}
