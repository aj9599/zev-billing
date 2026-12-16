package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Connection profiles ("Verbindungs-Presets"): one place for host, user and
// password of a Loxone Miniserver, an MQTT broker, a Modbus gateway, ...
// Meters and chargers reference a profile with "profile_id" in their
// connection_config. The profile's fields are copied into every referencing
// device config whenever the profile or the device is saved (write-through),
// so the collectors keep reading plain device configs and work unchanged.

// ProfileSpec describes which config keys a profile type owns.
type ProfileSpec struct {
	Type         string   `json:"type"`
	Fields       []string `json:"fields"`
	Secrets      []string `json:"secrets"`
	MeterTypes   []string `json:"meter_types"`
	ChargerTypes []string `json:"charger_types"`
}

var ProfileSpecs = map[string]ProfileSpec{
	"loxone": {
		Type:         "loxone",
		Fields:       []string{"loxone_host", "loxone_mac_address", "loxone_connection_mode", "loxone_username", "loxone_password"},
		Secrets:      []string{"loxone_password"},
		MeterTypes:   []string{"loxone_api"},
		ChargerTypes: []string{"loxone_api"},
	},
	"mqtt": {
		Type:         "mqtt",
		Fields:       []string{"mqtt_broker", "mqtt_port", "mqtt_username", "mqtt_password"},
		Secrets:      []string{"mqtt_password"},
		MeterTypes:   []string{"mqtt"},
		ChargerTypes: []string{"mqtt"},
	},
	"modbus_tcp": {
		Type:         "modbus_tcp",
		Fields:       []string{"ip_address", "port"},
		MeterTypes:   []string{"modbus_tcp", "kostal"},
		ChargerTypes: []string{"modbus_tcp"},
	},
	"smartme": {
		Type:       "smartme",
		Fields:     []string{"auth_type", "username", "password", "api_key", "client_id", "client_secret"},
		Secrets:    []string{"password", "api_key", "client_secret"},
		MeterTypes: []string{"smartme"},
	},
	"e3dc": {
		Type:         "e3dc",
		Fields:       []string{"e3dc_host", "e3dc_user", "e3dc_password", "e3dc_rscp_key"},
		Secrets:      []string{"e3dc_password", "e3dc_rscp_key"},
		MeterTypes:   []string{"e3dc"},
		ChargerTypes: []string{"e3dc_api"},
	},
	"zaptec": {
		Type:         "zaptec",
		Fields:       []string{"zaptec_username", "zaptec_password"},
		Secrets:      []string{"zaptec_password"},
		ChargerTypes: []string{"zaptec_api"},
	},
}

// PresetSecretPlaceholder is what the meter/charger form sends in a secret
// field while a preset is linked.
const PresetSecretPlaceholder = "__preset__"

// ConnectionProfile as returned to the UI: secrets are never included, only
// which of them are set.
type ConnectionProfile struct {
	ID         int                    `json:"id"`
	Name       string                 `json:"name"`
	Type       string                 `json:"type"`
	Config     map[string]interface{} `json:"config"`
	SecretsSet []string               `json:"secrets_set"`
	Notes      string                 `json:"notes"`
	Meters     []DeviceRef            `json:"meters"`
	Chargers   []DeviceRef            `json:"chargers"`
	UpdatedAt  string                 `json:"updated_at"`
}

type DeviceRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// EnsureConnectionTables creates the profile and settings tables (idempotent,
// cheap: two CREATE TABLE IF NOT EXISTS).
func EnsureConnectionTables(db *sql.DB) error {
	var err error
	func() {
		_, err = db.Exec(`CREATE TABLE IF NOT EXISTS connection_profiles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			config TEXT NOT NULL DEFAULT '{}',
			notes TEXT NOT NULL DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`)
		if err != nil {
			return
		}
		_, err = db.Exec(`CREATE TABLE IF NOT EXISTS connection_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`)
	}()
	return err
}

// GetConnSetting reads a JSON setting into out. Missing key leaves out unchanged.
func GetConnSetting(db *sql.DB, key string, out interface{}) error {
	if err := EnsureConnectionTables(db); err != nil {
		return err
	}
	var raw string
	err := db.QueryRow(`SELECT value FROM connection_settings WHERE key = ?`, key).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), out)
}

func SetConnSetting(db *sql.DB, key string, v interface{}) error {
	if err := EnsureConnectionTables(db); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO connection_settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, string(b))
	return err
}

// AllMediaTypes lists the connection types that can be switched off in the UI.
var AllMediaTypes = []string{"loxone_api", "smartme", "mqtt", "udp", "modbus_tcp", "kostal", "e3dc", "http", "zaptec", "virtual"}

// GetDisabledMedia returns the connection types hidden from the type dropdowns.
// Existing meters/chargers of a hidden type keep working.
func GetDisabledMedia(db *sql.DB) []string {
	out := []string{}
	_ = GetConnSetting(db, "disabled_media", &out)
	return out
}

func SetDisabledMedia(db *sql.DB, disabled []string) error {
	valid := map[string]bool{}
	for _, t := range AllMediaTypes {
		valid[t] = true
	}
	clean := []string{}
	seen := map[string]bool{}
	for _, t := range disabled {
		if valid[t] && !seen[t] {
			clean = append(clean, t)
			seen[t] = true
		}
	}
	sort.Strings(clean)
	return SetConnSetting(db, "disabled_media", clean)
}

func profileIDOf(cfg map[string]interface{}) int {
	switch v := cfg["profile_id"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		var n int
		fmt.Sscanf(v, "%d", &n)
		return n
	}
	return 0
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func loadProfileRaw(db *sql.DB, id int) (string, map[string]interface{}, error) {
	var typ, cfgJSON string
	if err := db.QueryRow(`SELECT type, config FROM connection_profiles WHERE id = ?`, id).Scan(&typ, &cfgJSON); err != nil {
		return "", nil, err
	}
	cfg := map[string]interface{}{}
	_ = json.Unmarshal([]byte(cfgJSON), &cfg)
	return typ, cfg, nil
}

// ApplyProfileToConfig fills a device config from its referenced profile.
// deviceKind is "meter" or "charger". Configs without profile_id, or whose
// connection type does not match the profile type, are returned unchanged
// (a mismatching profile_id is dropped).
func ApplyProfileToConfig(db *sql.DB, deviceKind, connectionType, configJSON string) (string, error) {
	cfg := map[string]interface{}{}
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return configJSON, nil
	}
	pid := profileIDOf(cfg)
	if pid == 0 {
		return configJSON, nil
	}
	if err := EnsureConnectionTables(db); err != nil {
		return configJSON, err
	}
	typ, pcfg, err := loadProfileRaw(db, pid)
	spec, ok := ProfileSpecs[typ]
	allowed := spec.MeterTypes
	if deviceKind == "charger" {
		allowed = spec.ChargerTypes
	}
	if err != nil || !ok || !contains(allowed, connectionType) {
		delete(cfg, "profile_id")
	} else {
		for _, f := range spec.Fields {
			if v, has := pcfg[f]; has {
				cfg[f] = v
			}
		}
		cfg["profile_id"] = pid
	}
	// The browser never sees preset secrets; it sends this placeholder instead.
	for k, v := range cfg {
		if s, ok := v.(string); ok && s == PresetSecretPlaceholder {
			delete(cfg, k)
		}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return configJSON, err
	}
	return string(b), nil
}

// propagateProfile rewrites the config of every meter and charger that uses
// the profile. Returns how many devices were updated.
func propagateProfile(db *sql.DB, id int) (int, error) {
	n := 0
	for _, kind := range []string{"meter", "charger"} {
		table := "meters"
		if kind == "charger" {
			table = "chargers"
		}
		refs, err := devicesUsingProfile(db, table, id)
		if err != nil {
			return n, err
		}
		for _, ref := range refs {
			var connType, cfgJSON string
			if err := db.QueryRow(fmt.Sprintf(`SELECT connection_type, connection_config FROM %s WHERE id = ?`, table), ref.ID).Scan(&connType, &cfgJSON); err != nil {
				continue
			}
			newCfg, err := ApplyProfileToConfig(db, kind, connType, cfgJSON)
			if err != nil || newCfg == cfgJSON {
				continue
			}
			if _, err := db.Exec(fmt.Sprintf(`UPDATE %s SET connection_config = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, table), newCfg, ref.ID); err == nil {
				n++
			}
		}
	}
	return n, nil
}

func devicesUsingProfile(db *sql.DB, table string, id int) ([]DeviceRef, error) {
	rows, err := db.Query(fmt.Sprintf(`SELECT id, name, connection_config FROM %s WHERE connection_config LIKE '%%profile_id%%'`, table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DeviceRef{}
	for rows.Next() {
		var ref DeviceRef
		var cfgJSON string
		if rows.Scan(&ref.ID, &ref.Name, &cfgJSON) != nil {
			continue
		}
		cfg := map[string]interface{}{}
		if json.Unmarshal([]byte(cfgJSON), &cfg) != nil {
			continue
		}
		if profileIDOf(cfg) == id {
			out = append(out, ref)
		}
	}
	return out, rows.Err()
}

func maskProfile(id int, name, typ, cfgJSON, notes, updated string) ConnectionProfile {
	cfg := map[string]interface{}{}
	_ = json.Unmarshal([]byte(cfgJSON), &cfg)
	spec := ProfileSpecs[typ]
	p := ConnectionProfile{ID: id, Name: name, Type: typ, Config: map[string]interface{}{}, SecretsSet: []string{}, Notes: notes, UpdatedAt: updated}
	for _, f := range spec.Fields {
		v, ok := cfg[f]
		if !ok {
			continue
		}
		if contains(spec.Secrets, f) {
			if s, _ := v.(string); s != "" {
				p.SecretsSet = append(p.SecretsSet, f)
			}
			continue
		}
		p.Config[f] = v
	}
	return p
}

// ListProfiles returns all profiles with secrets removed and their users.
func ListProfiles(db *sql.DB) ([]ConnectionProfile, error) {
	if err := EnsureConnectionTables(db); err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT id, name, type, config, notes, COALESCE(updated_at, '') FROM connection_profiles ORDER BY type, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	type rec struct {
		id                                int
		name, typ, cfg, notes, updatedAt string
	}
	recs := []rec{}
	for rows.Next() {
		var r rec
		if rows.Scan(&r.id, &r.name, &r.typ, &r.cfg, &r.notes, &r.updatedAt) == nil {
			recs = append(recs, r)
		}
	}
	rows.Close()
	out := []ConnectionProfile{}
	for _, r := range recs {
		p := maskProfile(r.id, r.name, r.typ, r.cfg, r.notes, r.updatedAt)
		p.Meters, _ = devicesUsingProfile(db, "meters", r.id)
		p.Chargers, _ = devicesUsingProfile(db, "chargers", r.id)
		out = append(out, p)
	}
	return out, nil
}

// ProfileInput is what the UI sends. An empty or missing secret keeps the
// stored one; ClearSecrets lists secrets to remove explicitly.
type ProfileInput struct {
	Name         string                 `json:"name"`
	Type         string                 `json:"type"`
	Config       map[string]interface{} `json:"config"`
	Notes        string                 `json:"notes"`
	ClearSecrets []string               `json:"clear_secrets"`
}

// SaveProfile creates (id == 0) or updates a profile and copies its fields
// into all devices that use it. Returns the profile id and the number of
// devices updated.
func SaveProfile(db *sql.DB, id int, in ProfileInput) (int, int, error) {
	if err := EnsureConnectionTables(db); err != nil {
		return 0, 0, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return 0, 0, fmt.Errorf("Name fehlt")
	}
	stored := map[string]interface{}{}
	if id > 0 {
		typ, cfg, err := loadProfileRaw(db, id)
		if err != nil {
			return 0, 0, fmt.Errorf("Preset nicht gefunden")
		}
		in.Type = typ // type is fixed after creation
		stored = cfg
	}
	spec, ok := ProfileSpecs[in.Type]
	if !ok {
		return 0, 0, fmt.Errorf("unbekannter Typ %q", in.Type)
	}
	cfg := map[string]interface{}{}
	for _, f := range spec.Fields {
		v, has := in.Config[f]
		if contains(spec.Secrets, f) {
			s, _ := v.(string)
			if !has || s == "" {
				if old, ok := stored[f]; ok && !contains(in.ClearSecrets, f) {
					cfg[f] = old
				}
				continue
			}
		}
		if has && v != nil {
			if s, isStr := v.(string); isStr {
				v = strings.TrimSpace(s)
			}
			cfg[f] = v
		}
	}
	b, _ := json.Marshal(cfg)
	now := time.Now().Format("2006-01-02 15:04:05")
	if id == 0 {
		res, err := db.Exec(`INSERT INTO connection_profiles (name, type, config, notes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			in.Name, in.Type, string(b), in.Notes, now, now)
		if err != nil {
			return 0, 0, err
		}
		nid, _ := res.LastInsertId()
		return int(nid), 0, nil
	}
	if _, err := db.Exec(`UPDATE connection_profiles SET name = ?, config = ?, notes = ?, updated_at = ? WHERE id = ?`,
		in.Name, string(b), in.Notes, now, id); err != nil {
		return 0, 0, err
	}
	n, err := propagateProfile(db, id)
	return id, n, err
}

// DeleteProfile removes a profile. Devices that used it keep their current
// values; only the link (profile_id) is removed.
func DeleteProfile(db *sql.DB, id int) error {
	if err := EnsureConnectionTables(db); err != nil {
		return err
	}
	for _, table := range []string{"meters", "chargers"} {
		refs, _ := devicesUsingProfile(db, table, id)
		for _, ref := range refs {
			var cfgJSON string
			if db.QueryRow(fmt.Sprintf(`SELECT connection_config FROM %s WHERE id = ?`, table), ref.ID).Scan(&cfgJSON) != nil {
				continue
			}
			cfg := map[string]interface{}{}
			if json.Unmarshal([]byte(cfgJSON), &cfg) != nil {
				continue
			}
			delete(cfg, "profile_id")
			b, _ := json.Marshal(cfg)
			db.Exec(fmt.Sprintf(`UPDATE %s SET connection_config = ? WHERE id = ?`, table), string(b), ref.ID)
		}
	}
	_, err := db.Exec(`DELETE FROM connection_profiles WHERE id = ?`, id)
	return err
}
