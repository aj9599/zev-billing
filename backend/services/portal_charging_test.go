package services

import (
	"math"
	"testing"
	"time"
)

func pcr(min int, kwh float64, state, card, mode string) chargeReading {
	base := time.Date(2026, 11, 3, 18, 0, 0, 0, time.Local)
	return chargeReading{SessionTime: base.Add(time.Duration(min) * time.Minute), PowerKwh: kwh, State: state, UserID: card, Mode: mode}
}

// Two tenants on one shared counter, a pause (idle) between two sessions of
// card A, an unassigned run and a counter glitch: the sessions must add up to
// exactly what the invoice bills per card.
func TestGroupChargeSessionsMatchesBilling(t *testing.T) {
	const idle = "50"
	r := []chargeReading{
		pcr(0, 100, idle, "", ""),
		pcr(15, 102, "67", "A", "1"), // A starts
		pcr(30, 104, "67", "A", "2"), // A switches to priority
		pcr(45, 105, idle, "", ""),   // tail of A
		pcr(60, 105, idle, "", ""),
		pcr(75, 106.5, "67", "B", "1"), // B
		pcr(90, 106.4, "67", "B", "1"), // glitch dip
		pcr(105, 108, "67", "B", "1"),  // recovered
		pcr(120, 108, idle, "", ""),
		pcr(135, 109, "67", "", "1"),      // unassigned charging → nobody
		pcr(150, 109.023, "67", "A", "1"), // tiny real session of A
		pcr(165, 109.023, idle, "", ""),
	}
	target := map[string]bool{"A": true, "B": true}
	sessions := groupChargeSessions(r, idle, "1", "2", target)
	if len(sessions) != 3 {
		t.Fatalf("want 3 sessions (A, B, A), got %d: %+v", len(sessions), sessions)
	}
	billed := billableChargeByUser(r, idle, "1", "2")
	sum := map[string]float64{}
	for _, s := range sessions {
		sum[s.Card] += s.TotalKWh
		if math.Abs(s.NormalKWh+s.PriorityKWh-s.TotalKWh) > 1e-9 {
			t.Errorf("mode split does not add up: %+v", s)
		}
	}
	for card, cc := range billed {
		if math.Abs(sum[card]-(cc.normal+cc.priority)) > 1e-9 {
			t.Errorf("card %s: sessions %.3f kWh, invoice %.3f kWh", card, sum[card], cc.normal+cc.priority)
		}
	}
	a1 := sessions[0]
	if a1.Card != "A" || math.Abs(a1.TotalKWh-5) > 1e-9 || math.Abs(a1.NormalKWh-2) > 1e-9 || math.Abs(a1.PriorityKWh-3) > 1e-9 {
		t.Errorf("first A session wrong: %+v", a1)
	}
	if !a1.Start.Equal(r[0].SessionTime) || !a1.End.Equal(r[3].SessionTime) {
		t.Errorf("first A session times wrong: %s – %s", a1.Start, a1.End)
	}
	if b := sessions[1]; b.Card != "B" || math.Abs(b.TotalKWh-3) > 1e-9 {
		t.Errorf("B session wrong (dip must be handled like on the invoice): %+v", b)
	}
	if a2 := sessions[2]; a2.Card != "A" || math.Abs(a2.TotalKWh-0.023) > 1e-9 {
		t.Errorf("small real session must be kept: %+v", a2)
	}

	// Only the requested card is returned.
	if got := groupChargeSessions(r, idle, "1", "2", map[string]bool{"B": true}); len(got) != 1 || got[0].Card != "B" {
		t.Errorf("want only B, got %+v", got)
	}
}

// A long gap without readings splits a card's charging into two sessions.
func TestGroupChargeSessionsSplitsOnGap(t *testing.T) {
	r := []chargeReading{
		pcr(0, 10, "67", "A", "1"),
		pcr(15, 11, "67", "A", "1"),
		pcr(300, 12, "67", "A", "1"),
		pcr(315, 13, "67", "A", "1"),
	}
	got := groupChargeSessions(r, "50", "1", "2", map[string]bool{"A": true})
	if len(got) != 2 {
		t.Fatalf("want 2 sessions, got %+v", got)
	}
}
