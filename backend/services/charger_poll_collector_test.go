package services

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtractHTTPValue(t *testing.T) {
	cases := []struct {
		body, want string
	}{
		{"12.345", "12.345"},
		{"  67\n", "67"},
		{`42.5`, "42.5"},
		{`{"value": 12.5}`, "12.5"},
		{`{"value": "67"}`, "67"},
		{`{"LL":{"control":"jdev/sps/io/Wallbox_kWh","value":"1234.56","Code":"200"}}`, "1234.56"},
		{`<LL control="dev/sps/io/Wallbox_kWh" value="1234.56" Code="200"/>`, "1234.56"},
		{`{"energy_kwh": 7.25}`, "7.25"},
		{`[3]`, "3"},
		{`"A1B2"`, "A1B2"},
		{`{"value": null}`, ""},
	}
	for _, c := range cases {
		got, err := extractHTTPValue([]byte(c.body))
		if err != nil {
			t.Errorf("extractHTTPValue(%q): %v", c.body, err)
			continue
		}
		if got != c.want {
			t.Errorf("extractHTTPValue(%q) = %q, want %q", c.body, got, c.want)
		}
	}
	for _, bad := range []string{"", `{"a":1,"b":2}`, `{broken`, `<LL Code="200"/>`} {
		if _, err := extractHTTPValue([]byte(bad)); err == nil {
			t.Errorf("extractHTTPValue(%q): expected error", bad)
		}
	}
}

func TestParseEnergyValue(t *testing.T) {
	ok := map[string]float64{"12.5": 12.5, "12,5 kWh": 12.5, "0": 0, "1234.567kWh": 1234.567}
	for in, want := range ok {
		got, err := parseEnergyValue(in)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Errorf("parseEnergyValue(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "-3", "NaN"} {
		if _, err := parseEnergyValue(bad); err == nil {
			t.Errorf("parseEnergyValue(%q): expected error", bad)
		}
	}
}

func TestNormalizeChargerCode(t *testing.T) {
	for in, want := range map[string]string{"67": "67", "67.0": "67", " 3 ": "3", "solar": "solar", "": "", "1.5": "1.5"} {
		if got := normalizeChargerCode(in); got != want {
			t.Errorf("normalizeChargerCode(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestHTTPChargerEndToEnd polls a fake HTTP charger and checks that the
// 15-minute collection writes its values to charger_sessions like UDP/MQTT.
func TestHTTPChargerEndToEnd(t *testing.T) {
	values := map[string]string{
		"/energy": `{"LL":{"value":"152.75"}}`,
		"/state":  "67",
		"/user":   `{"value":"RFID-7"}`,
		"/mode":   "2.0",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, ok := values[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, v)
	}))
	defer srv.Close()

	db := newTestDB(t)
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO buildings (id, name) VALUES (1, 'Haus')`); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`{"power_endpoint":"%[1]s/energy","state_endpoint":"%[1]s/state","user_id_endpoint":"%[1]s/user","mode_endpoint":"%[1]s/mode","state_idle":"50","mode_normal":"2,3","mode_priority":"1,99"}`, srv.URL)
	if _, err := db.Exec(`INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config, is_active)
		VALUES (1, 'Wallbox HTTP', 'weidmuller', 'weidmuller', 1, 'http', ?, 1)`, cfg); err != nil {
		t.Fatal(err)
	}

	pc := NewChargerPollCollector(db)
	pc.pollAll()
	d, ok := pc.GetChargerData(1)
	if !ok {
		t.Fatalf("no data after poll: %+v", d)
	}
	if d.Power != 152.75 || d.State != "67" || d.UserID != "RFID-7" || d.Mode != "2" {
		t.Fatalf("unexpected data %+v", d)
	}

	dc := &DataCollector{db: db, pollCollector: pc}
	dc.collectAndSaveChargers()

	var power float64
	var user, mode, state string
	if err := db.QueryRow(`SELECT power_kwh, user_id, mode, state FROM charger_sessions WHERE charger_id = 1`).Scan(&power, &user, &mode, &state); err != nil {
		t.Fatalf("no charger_sessions row: %v", err)
	}
	if power != 152.75 || user != "RFID-7" || mode != "2" || state != "67" {
		t.Fatalf("saved %v %q %q %q", power, user, mode, state)
	}

	// Charger goes offline: the error is recorded and stale data is not used.
	srv.Close()
	pc.mu.Lock()
	d = pc.data[1]
	d.LastUpdate = time.Now().Add(-chargerPollMaxAge - time.Second)
	pc.data[1] = d
	pc.mu.Unlock()
	pc.pollAll()
	if d, ok := pc.GetChargerData(1); ok || d.LastError == "" {
		t.Fatalf("offline charger still reported as current: %+v", d)
	}
}

func TestHTTPChargerMissingEndpoint(t *testing.T) {
	pc := NewChargerPollCollector(nil)
	if _, err := pc.readHTTP(map[string]interface{}{"power_endpoint": "http://127.0.0.1:1/x"}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := pc.readHTTP(map[string]interface{}{}); err == nil || !strings.Contains(err.Error(), "power_endpoint") {
		t.Fatalf("expected power_endpoint error, got %v", err)
	}
}

// fakeModbusServer answers FC 3/4 requests from a register map.
func fakeModbusServer(t *testing.T, regs map[uint16]uint16) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				for {
					hdr := make([]byte, 7)
					if _, err := io.ReadFull(c, hdr); err != nil {
						return
					}
					n := int(binary.BigEndian.Uint16(hdr[4:6])) - 1
					pdu := make([]byte, n)
					if _, err := io.ReadFull(c, pdu); err != nil {
						return
					}
					fc := pdu[0]
					addr := binary.BigEndian.Uint16(pdu[1:3])
					qty := binary.BigEndian.Uint16(pdu[3:5])
					data := make([]byte, 0, 2*qty)
					for i := uint16(0); i < qty; i++ {
						data = binary.BigEndian.AppendUint16(data, regs[addr+i])
					}
					resp := make([]byte, 7, 9+len(data))
					copy(resp, hdr[:4])
					binary.BigEndian.PutUint16(resp[4:6], uint16(3+len(data)))
					resp[6] = hdr[6]
					resp = append(resp, fc, byte(len(data)))
					resp = append(resp, data...)
					if _, err := c.Write(resp); err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), func() { ln.Close() }
}

func TestModbusChargerRead(t *testing.T) {
	bits := math.Float32bits(1234.5)
	regs := map[uint16]uint16{
		100: uint16(bits >> 16), 101: uint16(bits),
		110: 67,                  // state
		111: 0,                   // no card
		112: 3,                   // mode
		200: 0x0001, 201: 0x86A0, // uint32 100000 Wh
	}
	addr, stop := fakeModbusServer(t, regs)
	defer stop()
	host, portStr, _ := net.SplitHostPort(addr)
	var port float64
	fmt.Sscan(portStr, &port)

	cfg := map[string]interface{}{
		"ip_address": host, "port": port, "unit_id": 1.0,
		"power_register": 100.0, "state_register": 110.0, "user_id_register": 111.0, "mode_register": 112.0,
	}
	r, err := readChargerModbus(cfg)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if r.Power != 1234.5 || r.State != "67" || r.UserID != "" || r.Mode != "3" {
		t.Fatalf("unexpected %+v", r)
	}

	// uint32 Wh with scale 0.001, no user register.
	cfg["power_register"] = 200.0
	cfg["power_data_type"] = "uint32"
	cfg["power_scale"] = 0.001
	delete(cfg, "user_id_register")
	regs[111] = 42 // would be read if user register were configured
	r, err = readChargerModbus(cfg)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if math.Abs(r.Power-100) > 1e-9 || r.UserID != "" {
		t.Fatalf("unexpected %+v", r)
	}

	if _, err := readChargerModbus(map[string]interface{}{"ip_address": host}); err == nil {
		t.Fatal("expected error for missing registers")
	}
	cfg["power_data_type"] = "bogus"
	if _, err := readChargerModbus(cfg); err == nil {
		t.Fatal("expected error for unknown data type")
	}
}
