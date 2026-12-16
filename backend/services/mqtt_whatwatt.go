package services

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

// WhatWattTemplateReading is what a WhatWatt Go publishes with a payload
// template such as
//
//	{ "P_In": ${1_7_0}, "P_Out": ${2_7_0}, "E_In": ${1_8_0}, "E_Out": ${2_8_0} }
//
// Per the WhatWatt documentation 1_7_0/2_7_0 are kW and 1_8_0/2_8_0 kWh.
// Optional reactive values (3_7_0/4_7_0 kvar, 3_8_0/4_8_0 kvarh) are read
// for display only; they are never used for billing.
type WhatWattTemplateReading struct {
	EnergyIn, EnergyOut float64 // kWh, cumulative
	PowerInW, PowerOutW float64 // W, instantaneous
	HasEnergy, HasPower bool
	Reactive            ReactiveValues
}

// MQTTFieldMap tells the parser which JSON key holds which value. An empty
// key means "use the default names" (E_In, 1_8_0, … see below). Keys are
// case-insensitive and may be a dotted path into nested objects
// ("Meter.E_In"). PowerUnit is "kW" (default) or "W", EnergyUnit "kWh"
// (default) or "Wh"; reactive values use the same units (kvar/var, kvarh/varh).
type MQTTFieldMap struct {
	EnergyIn          string `json:"e_in,omitempty"`
	EnergyOut         string `json:"e_out,omitempty"`
	PowerIn           string `json:"p_in,omitempty"`
	PowerOut          string `json:"p_out,omitempty"`
	ReactivePowerIn   string `json:"rp_in,omitempty"`
	ReactivePowerOut  string `json:"rp_out,omitempty"`
	ReactiveEnergyIn  string `json:"re_in,omitempty"`
	ReactiveEnergyOut string `json:"re_out,omitempty"`
	PowerUnit         string `json:"power_unit,omitempty"`
	EnergyUnit        string `json:"energy_unit,omitempty"`
}

// IsEmpty reports whether nothing was customised.
func (f MQTTFieldMap) IsEmpty() bool { return f == MQTTFieldMap{} }

// mqttFieldMapFromConfig reads "mqtt_fields" from a meter's connection_config.
func mqttFieldMapFromConfig(config map[string]interface{}) MQTTFieldMap {
	var fm MQTTFieldMap
	raw, ok := config["mqtt_fields"]
	if !ok || raw == nil {
		return fm
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return fm
	}
	_ = json.Unmarshal(b, &fm)
	return fm
}

var (
	wwEnergyInKeys   = []string{"e_in", "1_8_0", "1.8.0", "energy_in", "import_kwh"}
	wwEnergyOutKeys  = []string{"e_out", "2_8_0", "2.8.0", "energy_out", "export_kwh"}
	wwPowerInKeys    = []string{"p_in", "1_7_0", "1.7.0", "power_in"}
	wwPowerOutKeys   = []string{"p_out", "2_7_0", "2.7.0", "power_out"}
	wwRPowerInKeys   = []string{"rp_in", "3_7_0", "3.7.0"}
	wwRPowerOutKeys  = []string{"rp_out", "4_7_0", "4.7.0"}
	wwREnergyInKeys  = []string{"re_in", "3_8_0", "3.8.0"}
	wwREnergyOutKeys = []string{"re_out", "4_8_0", "4.8.0"}
)

// parseWhatWattTemplate reads the WhatWatt Go template fields with the
// default names. See parseMQTTFields.
func parseWhatWattTemplate(payload []byte) (WhatWattTemplateReading, bool) {
	return parseMQTTFields(payload, MQTTFieldMap{})
}

// parseMQTTFields reads energy/power (and optional reactive) values from a
// JSON payload (case-insensitive, also nested up to two levels, e.g.
// {"Meter": {...}}). A field set in fm is looked up only under that key;
// empty fields fall back to the WhatWatt default names. ok is false when no
// energy or power value is present, so other parsers can try the payload.
// Values that are still null shortly after the device powers up are ignored.
func parseMQTTFields(payload []byte, fm MQTTFieldMap) (WhatWattTemplateReading, bool) {
	var raw map[string]interface{}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return WhatWattTemplateReading{}, false
	}
	// flat holds every number under its own key and under its dotted path.
	flat := map[string]float64{}
	var walk func(m map[string]interface{}, prefix string, depth int)
	walk = func(m map[string]interface{}, prefix string, depth int) {
		for k, v := range m {
			lk := strings.ToLower(k)
			path := lk
			if prefix != "" {
				path = prefix + "." + lk
			}
			switch val := v.(type) {
			case float64:
				if _, taken := flat[lk]; !taken || prefix == "" {
					flat[lk] = val
				}
				flat[path] = val
			case string:
				// Some devices send numbers as strings ("12.5").
				if f, ok := parseNumberString(val); ok {
					if _, taken := flat[lk]; !taken || prefix == "" {
						flat[lk] = f
					}
					flat[path] = f
				}
			case map[string]interface{}:
				if depth < 2 {
					walk(val, path, depth+1)
				}
			}
		}
	}
	walk(raw, "", 0)

	pick := func(custom string, defaults []string) (float64, bool) {
		if c := strings.ToLower(strings.TrimSpace(custom)); c != "" {
			v, ok := flat[c]
			return v, ok
		}
		for _, k := range defaults {
			if v, ok := flat[k]; ok {
				return v, true
			}
		}
		return 0, false
	}

	powerToW := 1000.0 // kW -> W
	if strings.EqualFold(fm.PowerUnit, "W") {
		powerToW = 1
	}
	energyToKWh := 1.0
	if strings.EqualFold(fm.EnergyUnit, "Wh") {
		energyToKWh = 0.001
	}

	var r WhatWattTemplateReading
	ein, okIn := pick(fm.EnergyIn, wwEnergyInKeys)
	eout, okOut := pick(fm.EnergyOut, wwEnergyOutKeys)
	pin, okPin := pick(fm.PowerIn, wwPowerInKeys)
	pout, okPout := pick(fm.PowerOut, wwPowerOutKeys)
	ein, eout = ein*energyToKWh, eout*energyToKWh
	if okIn && ein > 0 {
		r.EnergyIn, r.EnergyOut, r.HasEnergy = ein, eout, true
	} else if okOut && eout > 0 && !okIn {
		r.EnergyOut, r.HasEnergy = eout, true
	}
	if okPin || okPout {
		r.PowerInW, r.PowerOutW, r.HasPower = pin*powerToW, pout*powerToW, true
		if r.PowerInW < 0 { // some templates send signed net power in P_In
			r.PowerOutW, r.PowerInW = -r.PowerInW, 0
		}
	}

	// Reactive values (display only).
	qin, okQin := pick(fm.ReactivePowerIn, wwRPowerInKeys)
	qout, okQout := pick(fm.ReactivePowerOut, wwRPowerOutKeys)
	rein, okRein := pick(fm.ReactiveEnergyIn, wwREnergyInKeys)
	reout, okReout := pick(fm.ReactiveEnergyOut, wwREnergyOutKeys)
	if okQin || okQout {
		r.Reactive.QInVar, r.Reactive.QOutVar, r.Reactive.HasPower = qin*powerToW, qout*powerToW, true
	}
	if okRein || okReout {
		r.Reactive.EInKvarh, r.Reactive.EOutKvarh, r.Reactive.HasEnergy = rein*energyToKWh, reout*energyToKWh, true
	}
	if r.Reactive.HasPower || r.Reactive.HasEnergy {
		r.Reactive.At = time.Now()
	}
	return r, r.HasEnergy || r.HasPower
}

func parseNumberString(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal([]byte(s), &f); err != nil {
		return 0, false
	}
	return f, true
}

// ReactiveValues are reactive power (var) and reactive energy (kvarh) of a
// meter, shown for information only (not used for billing).
type ReactiveValues struct {
	QInVar, QOutVar     float64 // reactive power, var (3.7.0 / 4.7.0)
	EInKvarh, EOutKvarh float64 // reactive energy, kvarh (3.8.0 / 4.8.0)
	HasPower, HasEnergy bool
	At                  time.Time
}

// StatusMap returns the values for the status API, or nil when there is
// nothing newer than maxAge. pInW/pOutW (active power) are used for the power factor.
func (r ReactiveValues) StatusMap(pInW, pOutW float64, havePower bool, maxAge time.Duration) map[string]interface{} {
	if (!r.HasPower && !r.HasEnergy) || r.At.IsZero() || time.Since(r.At) > maxAge {
		return nil
	}
	m := map[string]interface{}{"updated": r.At.Format(time.RFC3339)}
	if r.HasPower {
		m["q_in_kvar"] = r.QInVar / 1000
		m["q_out_kvar"] = r.QOutVar / 1000
		if havePower {
			if pf, ok := powerFactor(pInW-pOutW, r.QInVar-r.QOutVar); ok {
				m["cos_phi"] = pf
			}
		}
	}
	if r.HasEnergy {
		m["e_in_kvarh"] = r.EInKvarh
		m["e_out_kvarh"] = r.EOutKvarh
	}
	return m
}

// powerFactor = |P| / sqrt(P² + Q²). Not meaningful when (almost) no active
// power flows (it would read 0.00 although nothing is wrong), so below 100 W
// ok is false.
func powerFactor(pW, qVar float64) (float64, bool) {
	s := math.Hypot(pW, qVar)
	if math.Abs(pW) < 100 || s < 20 {
		return 0, false
	}
	return math.Round(math.Abs(pW)/s*1000) / 1000, true
}

// MQTTFieldPreview is what the meter form shows when testing a field mapping.
type MQTTFieldPreview struct {
	OK               bool     `json:"ok"`
	Error            string   `json:"error,omitempty"`
	EnergyInKWh      *float64 `json:"energy_in_kwh,omitempty"`
	EnergyOutKWh     *float64 `json:"energy_out_kwh,omitempty"`
	PowerInW         *float64 `json:"power_in_w,omitempty"`
	PowerOutW        *float64 `json:"power_out_w,omitempty"`
	ReactiveInKvar   *float64 `json:"reactive_in_kvar,omitempty"`
	ReactiveOutKvar  *float64 `json:"reactive_out_kvar,omitempty"`
	ReactiveInKvarh  *float64 `json:"reactive_energy_in_kvarh,omitempty"`
	ReactiveOutKvarh *float64 `json:"reactive_energy_out_kvarh,omitempty"`
	CosPhi           *float64 `json:"cos_phi,omitempty"`
	Keys             []string `json:"keys"` // all numeric keys found (dotted paths)
}

// PreviewMQTTFields parses a sample payload with a field mapping, for the form.
func PreviewMQTTFields(payload string, fm MQTTFieldMap) MQTTFieldPreview {
	out := MQTTFieldPreview{Keys: []string{}}
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		out.Error = "Kein gültiges JSON"
		return out
	}
	var collect func(m map[string]interface{}, prefix string, depth int)
	collect = func(m map[string]interface{}, prefix string, depth int) {
		for k, v := range m {
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			switch val := v.(type) {
			case float64:
				out.Keys = append(out.Keys, path)
			case string:
				if _, ok := parseNumberString(val); ok {
					out.Keys = append(out.Keys, path)
				}
			case map[string]interface{}:
				if depth < 2 {
					collect(val, path, depth+1)
				}
			}
		}
	}
	collect(raw, "", 0)
	sortStrings(out.Keys)

	r, ok := parseMQTTFields([]byte(payload), fm)
	out.OK = ok && r.HasEnergy
	if !r.HasEnergy {
		out.Error = "Kein Zählerstand (Bezug) gefunden"
	}
	f := func(v float64) *float64 { return &v }
	if r.HasEnergy {
		out.EnergyInKWh, out.EnergyOutKWh = f(r.EnergyIn), f(r.EnergyOut)
	}
	if r.HasPower {
		out.PowerInW, out.PowerOutW = f(r.PowerInW), f(r.PowerOutW)
	}
	if r.Reactive.HasPower {
		out.ReactiveInKvar, out.ReactiveOutKvar = f(r.Reactive.QInVar/1000), f(r.Reactive.QOutVar/1000)
		if r.HasPower {
			if pf, ok := powerFactor(r.PowerInW-r.PowerOutW, r.Reactive.QInVar-r.Reactive.QOutVar); ok {
				out.CosPhi = f(pf)
			}
		}
	}
	if r.Reactive.HasEnergy {
		out.ReactiveInKvarh, out.ReactiveOutKvarh = f(r.Reactive.EInKvarh), f(r.Reactive.EOutKvarh)
	}
	return out
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
