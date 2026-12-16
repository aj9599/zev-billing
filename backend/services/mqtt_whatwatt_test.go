package services

import (
	"testing"
	"time"
)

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

func TestParseMQTTFieldsReactiveAndMapping(t *testing.T) {
	// Arno's extended template (corrected OBIS mapping).
	p := []byte(`{"P_In": 2.0, "P_Out": 0, "E_In": 100, "E_Out": 5, "rP_In": 0.5, "rP_Out": 0, "rE_In": 40, "rE_Out": 2, "Meter": {"DateTime": "x"}, "Sys": {"Id": "abc"}}`)
	r, ok := parseWhatWattTemplate(p)
	if !ok || r.EnergyIn != 100 || r.PowerInW != 2000 {
		t.Fatalf("base: %+v", r)
	}
	if !r.Reactive.HasPower || r.Reactive.QInVar != 500 || !r.Reactive.HasEnergy || r.Reactive.EInKvarh != 40 {
		t.Fatalf("reactive: %+v", r.Reactive)
	}
	m := r.Reactive.StatusMap(r.PowerInW, r.PowerOutW, true, time.Minute)
	if pf, _ := m["cos_phi"].(float64); pf < 0.96 || pf > 0.98 {
		t.Fatalf("cos phi: %v", m)
	}
	// Custom names, nested path, W / Wh units.
	fm := MQTTFieldMap{EnergyIn: "data.import", EnergyOut: "data.export", PowerIn: "pwr", PowerUnit: "W", EnergyUnit: "Wh"}
	r, ok = parseMQTTFields([]byte(`{"pwr": 1500, "data": {"import": 123456, "export": "7000"}}`), fm)
	if !ok || r.EnergyIn != 123.456 || r.EnergyOut != 7 || r.PowerInW != 1500 {
		t.Fatalf("custom: %+v", r)
	}
	// Custom key set but missing: no fallback to default names.
	if r, _ := parseMQTTFields([]byte(`{"E_In": 5}`), MQTTFieldMap{EnergyIn: "zaehler"}); r.HasEnergy {
		t.Fatalf("should not fall back: %+v", r)
	}
	prev := PreviewMQTTFields(`{"a": {"b": 1}, "E_In": 3}`, MQTTFieldMap{})
	if !prev.OK || len(prev.Keys) != 2 || prev.Keys[0] != "E_In" {
		t.Fatalf("preview: %+v", prev)
	}
}
