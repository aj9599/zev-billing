package models

import "testing"

func TestNormalizeBillAccent(t *testing.T) {
	cases := map[string]string{
		"":        DefaultBillAccent,
		"#667EEA": DefaultBillAccent,
		"#667eea": DefaultBillAccent,
		"#ff0000": "#ff0000",
	}
	for in, want := range cases {
		if got := NormalizeBillAccent(in); got != want {
			t.Errorf("NormalizeBillAccent(%q) = %q, want %q", in, got, want)
		}
	}
}
