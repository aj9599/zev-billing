package services

import (
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/services/loxone"
)

// TestLoxoneActiveSessionSurvivesRestart: a running charging session saved to
// active_charger_sessions must come back after RestartConnections clears the
// in-memory map (previously it was dropped, and loading from the DB failed on
// the driver's RFC3339 time format).
func TestLoxoneActiveSessionSurvivesRestart(t *testing.T) {
	db := newTestDB(t)
	insertBuilding(t, db, 1, "B")
	if _, err := db.Exec(`INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config)
		VALUES (5, 'Wallbox', 'loxone', 'loxone', 1, 'loxone_api', '{}')`); err != nil {
		t.Fatalf("insert charger: %v", err)
	}
	lc := NewLoxoneCollector(db)
	start := RoundToQuarterHourForTest(time.Now().Add(-45 * time.Minute))
	s := &loxone.ActiveChargerSession{
		ChargerID: 5, ChargerName: "Wallbox", StartTime: start, StartEnergy_kWh: 1234.5,
		Readings: []loxone.ChargerSessionReading{{Timestamp: start, Energy_kWh: 1234.5}},
	}
	if err := lc.SaveActiveSessionToDatabase(s); err != nil {
		t.Fatalf("save: %v", err)
	}

	// What RestartConnections does to the session state.
	lc.chargerMu.Lock()
	lc.activeSessions = map[int]*loxone.ActiveChargerSession{}
	lc.chargerMu.Unlock()
	lc.loadActiveSessionsFromDatabase()

	got, ok := lc.GetActiveSession(5)
	if !ok || got == nil {
		t.Fatalf("session not restored")
	}
	if !got.StartTime.Equal(start) || got.StartEnergy_kWh != 1234.5 || len(got.Readings) != 1 {
		t.Fatalf("restored session differs: %+v", got)
	}
}

func RoundToQuarterHourForTest(t time.Time) time.Time {
	t = t.Truncate(time.Second)
	return t.Truncate(15 * time.Minute)
}
