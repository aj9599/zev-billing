package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goburrow/modbus"
)

// ChargerPollCollector reads chargers that are connected via plain HTTP or
// Modbus TCP. Both work like the UDP/MQTT chargers: the charger exposes four
// values and the 15-minute collection writes them to charger_sessions.
//
//   - power   cumulative energy counter in kWh (like a meter reading)
//   - state   numeric state, interpreted with state_* mappings (e.g. 67 = charging)
//   - user_id RFID/user id of the car currently charging (may be empty)
//   - mode    charge mode, interpreted with mode_normal / mode_priority
//
// HTTP: each value comes from its own URL (GET). Accepted answers:
//   - a plain value:                       12.345
//   - a JSON value or {"value": ...}:      {"value": 12.345}
//   - a Loxone virtual output (JSON/XML):  {"LL":{"value":"12.345",...}} / <LL value="12.345" .../>
//
// Modbus TCP: power from power_register (data type power_data_type, default
// float32 = 2 registers, multiplied by power_scale), state, user id and mode
// from one 16-bit register each. function_code 3 (holding, default) or 4 (input).
//
// The chargers are polled every chargerPollInterval. A value older than
// chargerPollMaxAge is not used for billing, so a charger that went offline
// never gets an old counter value written as if it were current.
type ChargerPollCollector struct {
	db         *sql.DB
	httpClient *http.Client

	mu   sync.RWMutex
	data map[int]ChargerPollData

	wake     chan struct{}
	stopChan chan struct{}
	stopOnce sync.Once
}

// ChargerPollData is the latest complete reading of an HTTP/Modbus charger.
type ChargerPollData struct {
	Name           string
	ConnectionType string
	Power          float64 // cumulative kWh
	State          string
	UserID         string
	Mode           string
	LastUpdate     time.Time
	LastError      string
	LastErrorTime  time.Time
}

const (
	chargerPollInterval = 30 * time.Second
	chargerPollMaxAge   = 3 * time.Minute
	chargerHTTPTimeout  = 10 * time.Second
	chargerHTTPMaxBody  = 64 * 1024
)

type chargerPollConfig struct {
	ID             int
	Name           string
	ConnectionType string
	Config         map[string]interface{}
}

func NewChargerPollCollector(db *sql.DB) *ChargerPollCollector {
	return &ChargerPollCollector{
		db:         db,
		httpClient: &http.Client{Timeout: chargerHTTPTimeout},
		data:       make(map[int]ChargerPollData),
		wake:       make(chan struct{}, 1),
		stopChan:   make(chan struct{}),
	}
}

func (pc *ChargerPollCollector) Start() {
	defer logPanic("ChargerPollCollector")
	log.Println("=== HTTP/Modbus Charger Collector Starting ===")
	ticker := time.NewTicker(chargerPollInterval)
	defer ticker.Stop()

	pc.pollAll()
	for {
		select {
		case <-pc.stopChan:
			return
		case <-ticker.C:
			pc.pollAll()
		case <-pc.wake:
			pc.pollAll()
		}
	}
}

func (pc *ChargerPollCollector) Stop() {
	pc.stopOnce.Do(func() { close(pc.stopChan) })
}

// RestartConnections is called after a charger was added, changed or removed.
// The charger list is read from the database on every poll, so it is enough to
// forget old values and poll right away.
func (pc *ChargerPollCollector) RestartConnections() {
	pc.mu.Lock()
	pc.data = make(map[int]ChargerPollData)
	pc.mu.Unlock()
	select {
	case pc.wake <- struct{}{}:
	default:
	}
}

// GetChargerData returns the latest complete reading if it is recent enough.
func (pc *ChargerPollCollector) GetChargerData(chargerID int) (ChargerPollData, bool) {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	d, ok := pc.data[chargerID]
	if !ok || d.LastUpdate.IsZero() || time.Since(d.LastUpdate) > chargerPollMaxAge {
		return d, false
	}
	return d, true
}

func (pc *ChargerPollCollector) loadConfigs() ([]chargerPollConfig, error) {
	rows, err := pc.db.Query(`
		SELECT id, name, connection_type, COALESCE(connection_config, '{}')
		FROM chargers
		WHERE is_active = 1 AND connection_type IN ('http', 'modbus_tcp')
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []chargerPollConfig
	for rows.Next() {
		var c chargerPollConfig
		var raw string
		if err := rows.Scan(&c.ID, &c.Name, &c.ConnectionType, &raw); err != nil {
			continue
		}
		if err := json.Unmarshal([]byte(raw), &c.Config); err != nil {
			log.Printf("ERROR: Charger '%s': invalid connection config: %v", c.Name, err)
			continue
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (pc *ChargerPollCollector) pollAll() {
	configs, err := pc.loadConfigs()
	if err != nil {
		log.Printf("ERROR: Failed to load HTTP/Modbus chargers: %v", err)
		return
	}
	if len(configs) == 0 {
		return
	}

	var wg sync.WaitGroup
	for _, c := range configs {
		wg.Add(1)
		go func(c chargerPollConfig) {
			defer wg.Done()
			defer logPanic("ChargerPollCollector " + c.Name)
			pc.pollOne(c)
		}(c)
	}
	wg.Wait()
}

func (pc *ChargerPollCollector) pollOne(c chargerPollConfig) {
	var r ChargerPollData
	var err error
	switch c.ConnectionType {
	case "http":
		r, err = pc.readHTTP(c.Config)
	case "modbus_tcp":
		r, err = readChargerModbus(c.Config)
	default:
		return
	}

	pc.mu.Lock()
	defer pc.mu.Unlock()
	prev := pc.data[c.ID]
	if err != nil {
		prev.Name = c.Name
		prev.ConnectionType = c.ConnectionType
		if prev.LastError != err.Error() {
			log.Printf("WARNING: Charger '%s' (%s) could not be read: %v", c.Name, c.ConnectionType, err)
		}
		prev.LastError = err.Error()
		prev.LastErrorTime = time.Now()
		pc.data[c.ID] = prev
		return
	}
	if prev.LastError != "" {
		log.Printf("Charger '%s' (%s) is reachable again", c.Name, c.ConnectionType)
	}
	r.Name = c.Name
	r.ConnectionType = c.ConnectionType
	r.LastUpdate = time.Now()
	pc.data[c.ID] = r
	debugf("Charger '%s' (%s): %.3f kWh, state %s, user %q, mode %s",
		c.Name, c.ConnectionType, r.Power, r.State, r.UserID, r.Mode)
}

// ---------- HTTP ----------

func (pc *ChargerPollCollector) readHTTP(cfg map[string]interface{}) (ChargerPollData, error) {
	var r ChargerPollData
	get := func(key string, required bool) (string, error) {
		url := strings.TrimSpace(getConfigString(cfg, key, ""))
		if url == "" {
			if required {
				return "", fmt.Errorf("%s is not configured", key)
			}
			return "", nil
		}
		return pc.fetchHTTPValue(url)
	}

	powerStr, err := get("power_endpoint", true)
	if err != nil {
		return r, fmt.Errorf("energy: %w", err)
	}
	power, err := parseEnergyValue(powerStr)
	if err != nil {
		return r, fmt.Errorf("energy: %w", err)
	}
	state, err := get("state_endpoint", true)
	if err != nil {
		return r, fmt.Errorf("state: %w", err)
	}
	mode, err := get("mode_endpoint", true)
	if err != nil {
		return r, fmt.Errorf("mode: %w", err)
	}
	user, err := get("user_id_endpoint", false)
	if err != nil {
		return r, fmt.Errorf("user id: %w", err)
	}

	r.Power = power
	r.State = normalizeChargerCode(state)
	r.Mode = normalizeChargerCode(mode)
	r.UserID = normalizeChargerCode(user)
	if r.State == "" {
		return r, fmt.Errorf("state: empty answer")
	}
	if r.Mode == "" {
		return r, fmt.Errorf("mode: empty answer")
	}
	return r, nil
}

func (pc *ChargerPollCollector) fetchHTTPValue(url string) (string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", fmt.Errorf("URL must start with http:// or https://")
	}
	ctx, cancel := context.WithTimeout(context.Background(), chargerHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := pc.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, chargerHTTPMaxBody))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return extractHTTPValue(body)
}

var xmlValueAttr = regexp.MustCompile(`\bvalue\s*=\s*"([^"]*)"`)

// extractHTTPValue pulls a single value out of an HTTP answer: plain text,
// JSON (scalar, {"value": x}, Loxone {"LL":{"value": x}}, or an object with
// exactly one field) or Loxone XML (<LL value="x"/>).
func extractHTTPValue(body []byte) (string, error) {
	s := strings.TrimSpace(string(body))
	if s == "" {
		return "", fmt.Errorf("empty answer")
	}
	switch s[0] {
	case '{', '[', '"':
		var v interface{}
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			return "", fmt.Errorf("invalid JSON: %v", err)
		}
		return valueFromJSON(v, 0)
	case '<':
		m := xmlValueAttr.FindStringSubmatch(s)
		if m == nil {
			return "", fmt.Errorf("no value=\"…\" in XML answer")
		}
		return strings.TrimSpace(m[1]), nil
	}
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s, nil
}

func valueFromJSON(v interface{}, depth int) (string, error) {
	if depth > 4 {
		return "", fmt.Errorf("JSON nested too deep")
	}
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return strings.TrimSpace(t), nil
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	case bool:
		if t {
			return "1", nil
		}
		return "0", nil
	case map[string]interface{}:
		for _, k := range []string{"value", "Value", "LL"} {
			if inner, ok := t[k]; ok {
				return valueFromJSON(inner, depth+1)
			}
		}
		if len(t) == 1 {
			for _, inner := range t {
				return valueFromJSON(inner, depth+1)
			}
		}
		return "", fmt.Errorf("JSON object has no \"value\" field")
	case []interface{}:
		if len(t) == 1 {
			return valueFromJSON(t[0], depth+1)
		}
		return "", fmt.Errorf("JSON list must contain exactly one value")
	}
	return "", fmt.Errorf("unsupported JSON value")
}

var leadingNumber = regexp.MustCompile(`^[-+]?\d+(?:[.,]\d+)?`)

// parseEnergyValue reads a kWh counter. Units after the number ("12.3 kWh")
// are ignored; a decimal comma is accepted.
func parseEnergyValue(s string) (float64, error) {
	s = strings.TrimSpace(s)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		m := leadingNumber.FindString(s)
		if m == "" {
			return 0, fmt.Errorf("%q is not a number", s)
		}
		f, err = strconv.ParseFloat(strings.Replace(m, ",", ".", 1), 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a number", s)
		}
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return 0, fmt.Errorf("invalid energy value %v", f)
	}
	return f, nil
}

// normalizeChargerCode makes "67", "67.0" and 67 the same state/mode code,
// matching how the UDP collector formats numbers.
func normalizeChargerCode(s string) string {
	s = strings.TrimSpace(s)
	if f, err := strconv.ParseFloat(s, 64); err == nil && f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return s
}

// ---------- Modbus TCP ----------

type chargerModbusConfig struct {
	IP           string
	Port         int
	UnitID       int
	FunctionCode int
	PowerReg     int
	StateReg     int
	UserReg      int
	ModeReg      int
	HasUserReg   bool
	DataType     string
	Scale        float64
}

func parseChargerModbusConfig(cfg map[string]interface{}) (chargerModbusConfig, error) {
	c := chargerModbusConfig{
		Port:         502,
		UnitID:       1,
		FunctionCode: 3,
		DataType:     "float32",
		Scale:        1,
	}
	c.IP = strings.TrimSpace(getConfigString(cfg, "ip_address", ""))
	if c.IP == "" {
		return c, fmt.Errorf("ip_address is not configured")
	}
	num := func(key string) (int, bool) {
		switch v := cfg[key].(type) {
		case float64:
			return int(v), true
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				return n, true
			}
		}
		return 0, false
	}
	if v, ok := num("port"); ok && v > 0 {
		c.Port = v
	}
	if v, ok := num("unit_id"); ok && v >= 0 && v <= 255 {
		c.UnitID = v
	}
	if v, ok := num("function_code"); ok && (v == 3 || v == 4) {
		c.FunctionCode = v
	}
	var ok bool
	if c.PowerReg, ok = num("power_register"); !ok {
		return c, fmt.Errorf("power_register is not configured")
	}
	if c.StateReg, ok = num("state_register"); !ok {
		return c, fmt.Errorf("state_register is not configured")
	}
	if c.ModeReg, ok = num("mode_register"); !ok {
		return c, fmt.Errorf("mode_register is not configured")
	}
	c.UserReg, c.HasUserReg = num("user_id_register")
	for _, r := range []int{c.PowerReg, c.StateReg, c.ModeReg} {
		if r < 0 || r > 65535 {
			return c, fmt.Errorf("register %d out of range", r)
		}
	}
	if c.HasUserReg && (c.UserReg < 0 || c.UserReg > 65535) {
		c.HasUserReg = false
	}
	if dt := strings.TrimSpace(getConfigString(cfg, "power_data_type", "")); dt != "" {
		if modbusRegisterCount(dt) == 0 {
			return c, fmt.Errorf("unknown power_data_type %q", dt)
		}
		c.DataType = dt
	}
	if s, ok := cfg["power_scale"].(float64); ok && s > 0 {
		c.Scale = s
	}
	return c, nil
}

// modbusRegisterCount returns how many 16-bit registers a data type uses, 0 if unknown.
func modbusRegisterCount(dataType string) uint16 {
	switch dataType {
	case "int16", "uint16":
		return 1
	case "float32", "float32s", "int32", "uint32":
		return 2
	case "float64":
		return 4
	}
	return 0
}

func readChargerModbus(cfg map[string]interface{}) (ChargerPollData, error) {
	var r ChargerPollData
	c, err := parseChargerModbusConfig(cfg)
	if err != nil {
		return r, err
	}

	handler := modbus.NewTCPClientHandler(fmt.Sprintf("%s:%d", c.IP, c.Port))
	handler.Timeout = 5 * time.Second
	handler.SlaveId = byte(c.UnitID)
	if err := handler.Connect(); err != nil {
		return r, err
	}
	// One short connection per poll: many wallboxes accept only one Modbus
	// client, so we do not keep the slot occupied between polls.
	defer handler.Close()
	client := modbus.NewClient(handler)

	read := func(addr int, count uint16) ([]byte, error) {
		if c.FunctionCode == 4 {
			return client.ReadInputRegisters(uint16(addr), count)
		}
		return client.ReadHoldingRegisters(uint16(addr), count)
	}
	readCode := func(addr int) (string, error) {
		b, err := read(addr, 1)
		if err != nil {
			return "", err
		}
		v, err := decodeModbusValue("uint16", b)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(int(v)), nil
	}

	raw, err := read(c.PowerReg, modbusRegisterCount(c.DataType))
	if err != nil {
		return r, fmt.Errorf("energy register %d: %w", c.PowerReg, err)
	}
	power, err := decodeModbusValue(c.DataType, raw)
	if err != nil {
		return r, fmt.Errorf("energy register %d: %w", c.PowerReg, err)
	}
	power *= c.Scale
	if math.IsNaN(power) || math.IsInf(power, 0) || power < 0 {
		return r, fmt.Errorf("energy register %d: invalid value %v", c.PowerReg, power)
	}
	if r.State, err = readCode(c.StateReg); err != nil {
		return r, fmt.Errorf("state register %d: %w", c.StateReg, err)
	}
	if r.Mode, err = readCode(c.ModeReg); err != nil {
		return r, fmt.Errorf("mode register %d: %w", c.ModeReg, err)
	}
	if c.HasUserReg {
		user, err := readCode(c.UserReg)
		if err != nil {
			return r, fmt.Errorf("user register %d: %w", c.UserReg, err)
		}
		// 0 means "no card" on most devices.
		if user != "0" {
			r.UserID = user
		}
	}
	r.Power = power
	return r, nil
}

// GetConnectionStatus reports the HTTP/Modbus chargers for the debug page.
func (pc *ChargerPollCollector) GetConnectionStatus() map[string]interface{} {
	pc.mu.RLock()
	defer pc.mu.RUnlock()
	status := make(map[string]interface{})
	for id, d := range pc.data {
		entry := map[string]interface{}{
			"charger_name":    d.Name,
			"connection_type": d.ConnectionType,
			"is_connected":    !d.LastUpdate.IsZero() && time.Since(d.LastUpdate) <= chargerPollMaxAge,
			"power_kwh":       d.Power,
			"state":           d.State,
			"mode":            d.Mode,
			"user_id":         d.UserID,
			"last_error":      d.LastError,
		}
		if !d.LastUpdate.IsZero() {
			entry["last_update"] = d.LastUpdate.Format(time.RFC3339)
		}
		status[fmt.Sprintf("%d", id)] = entry
	}
	return map[string]interface{}{"polled_charger_connections": status}
}
