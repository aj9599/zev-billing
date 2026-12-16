package services

import (
	"encoding/json"
	"strings"
)

// WhatWattTemplateReading is what a WhatWatt Go publishes with a payload
// template such as
//
//	{ "P_In": ${1_7_0}, "P_Out": ${2_7_0}, "E_In": ${1_8_0}, "E_Out": ${2_8_0} }
//
// Per the WhatWatt documentation 1_7_0/2_7_0 are kW and 1_8_0/2_8_0 kWh.
type WhatWattTemplateReading struct {
	EnergyIn, EnergyOut float64 // kWh, cumulative
	PowerInW, PowerOutW float64 // W, instantaneous
	HasEnergy, HasPower bool
}

var (
	wwEnergyInKeys  = []string{"e_in", "1_8_0", "1.8.0", "energy_in", "import_kwh"}
	wwEnergyOutKeys = []string{"e_out", "2_8_0", "2.8.0", "energy_out", "export_kwh"}
	wwPowerInKeys   = []string{"p_in", "1_7_0", "1.7.0", "power_in"}
	wwPowerOutKeys  = []string{"p_out", "2_7_0", "2.7.0", "power_out"}
)

// parseWhatWattTemplate reads the WhatWatt Go template fields (case-insensitive,
// also nested one level deep, e.g. {"Meter": {...}}). ok is false when none of
// the energy or power keys is present, so other parsers can try the payload.
// Values that are still null shortly after the WhatWatt powers up are ignored.
func parseWhatWattTemplate(payload []byte) (WhatWattTemplateReading, bool) {
	var raw map[string]interface{}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return WhatWattTemplateReading{}, false
	}
	flat := map[string]float64{}
	var walk func(m map[string]interface{}, depth int)
	walk = func(m map[string]interface{}, depth int) {
		for k, v := range m {
			switch val := v.(type) {
			case float64:
				flat[strings.ToLower(k)] = val
			case map[string]interface{}:
				if depth < 2 {
					walk(val, depth+1)
				}
			}
		}
	}
	walk(raw, 0)

	pick := func(keys []string) (float64, bool) {
		for _, k := range keys {
			if v, ok := flat[k]; ok {
				return v, true
			}
		}
		return 0, false
	}
	var r WhatWattTemplateReading
	ein, okIn := pick(wwEnergyInKeys)
	eout, okOut := pick(wwEnergyOutKeys)
	pin, okPin := pick(wwPowerInKeys)
	pout, okPout := pick(wwPowerOutKeys)
	if okIn && ein > 0 {
		r.EnergyIn, r.EnergyOut, r.HasEnergy = ein, eout, true
	} else if okOut && eout > 0 && !okIn {
		r.EnergyOut, r.HasEnergy = eout, true
	}
	if okPin || okPout {
		// kW -> W
		r.PowerInW, r.PowerOutW, r.HasPower = pin*1000, pout*1000, true
		if r.PowerInW < 0 { // some templates send signed net power in P_In
			r.PowerOutW, r.PowerInW = -r.PowerInW, 0
		}
	}
	return r, r.HasEnergy || r.HasPower
}
