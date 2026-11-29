package handlers

import "testing"

func TestLiveSolarProduction(t *testing.T) {
	cases := []struct {
		name     string
		imp, exp float64
		usesMain bool
		want     float64
	}{
		// Loxone solar meter counting production on Mrc (main register):
		// Pf still arrives as export power. Before the fix this read as 0 W.
		{"loxone main-register meter", 0, 1.01, true, 1.01},
		{"bidirectional meter", 0.002, 1.5, false, 1.5},
		{"main-register meter reporting on import", 0.8, 0, true, 0.8},
		{"inverter standby draw is not production", 0.005, 0, false, 0},
	}
	for _, c := range cases {
		if got := liveSolarProduction(c.imp, c.exp, c.usesMain); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
