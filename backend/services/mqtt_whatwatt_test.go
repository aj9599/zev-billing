package services

import "testing"

func TestParseWhatWattTemplate(t *testing.T) {
	r, ok := parseWhatWattTemplate([]byte(`{"P_In": 1.234, "P_Out": 0, "E_In": 12345.678, "E_Out": 2345.5, "Meter": {"DateTime": "2026-12-16T21:00:00Z"}}`))
	if !ok || !r.HasEnergy || !r.HasPower {
		t.Fatalf("not parsed: %+v", r)
	}
	if r.EnergyIn != 12345.678 || r.EnergyOut != 2345.5 || r.PowerInW != 1234 || r.PowerOutW != 0 {
		t.Fatalf("wrong values: %+v", r)
	}
	// null right after power-up: power only
	r, ok = parseWhatWattTemplate([]byte(`{"P_In": 0.5, "P_Out": 0.0, "E_In": null, "E_Out": null}`))
	if !ok || r.HasEnergy || !r.HasPower {
		t.Fatalf("null energy: %+v", r)
	}
	// OBIS keys, nested
	r, ok = parseWhatWattTemplate([]byte(`{"Meter": {"1_8_0": 10.5, "2_8_0": 3}}`))
	if !ok || r.EnergyIn != 10.5 || r.EnergyOut != 3 {
		t.Fatalf("obis: %+v", r)
	}
	// Not a WhatWatt payload
	if _, ok := parseWhatWattTemplate([]byte(`{"energy": 12}`)); ok {
		t.Fatal("generic payload should not match")
	}
}

func TestMQTTBrokerURL(t *testing.T) {
	cases := map[string]map[string]interface{}{
		"tcp://localhost:1883":  {},
		"tcp://10.1.1.166:1883": {"mqtt_broker": "mqtt://10.1.1.166"},
		"tcp://10.1.1.166:1884": {"mqtt_broker": "10.1.1.166:1884"},
		"tcp://broker:1999":     {"mqtt_broker": "broker", "mqtt_port": float64(1999)},
	}
	for want, cfg := range cases {
		if got := mqttBrokerURL(cfg); got != want {
			t.Errorf("%v: got %s want %s", cfg, got, want)
		}
	}
}
