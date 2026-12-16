package services

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func TestConnectionProfilesWriteThrough(t *testing.T) {
	db := newTestDB(t)
	if _, err := db.Exec(`INSERT INTO buildings (id, name) VALUES (1, 'Haus1')`); err != nil {
		t.Fatal(err)
	}
	id, _, err := SaveProfile(db, 0, ProfileInput{Name: "Loxone Haus1", Type: "loxone", Config: map[string]interface{}{
		"loxone_host": "10.0.0.5", "loxone_username": "admin", "loxone_password": "geheim", "bogus": "x"}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`{"profile_id": %d, "loxone_device_id": "abc", "loxone_host": "old"}`, id)
	newCfg, err := ApplyProfileToConfig(db, "meter", "loxone_api", cfg)
	if err != nil || !strings.Contains(newCfg, `"loxone_host":"10.0.0.5"`) || !strings.Contains(newCfg, `"loxone_password":"geheim"`) || !strings.Contains(newCfg, `"loxone_device_id":"abc"`) {
		t.Fatalf("apply: %v %s", err, newCfg)
	}
	if _, err := db.Exec(`INSERT INTO meters (name, meter_type, building_id, connection_type, connection_config) VALUES ('Z1', 'apartment_meter', 1, 'loxone_api', ?)`, newCfg); err != nil {
		t.Fatal(err)
	}
	// Wrong type: link dropped
	other, _ := ApplyProfileToConfig(db, "meter", "mqtt", cfg)
	if strings.Contains(other, "profile_id") {
		t.Fatalf("mismatched type kept profile: %s", other)
	}

	// List masks secrets
	list, err := ListProfiles(db)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	b, _ := json.Marshal(list)
	if strings.Contains(string(b), "geheim") || strings.Contains(string(b), "bogus") {
		t.Fatalf("secret leaked: %s", b)
	}
	if len(list[0].SecretsSet) != 1 || len(list[0].Meters) != 1 {
		t.Fatalf("list content: %+v", list[0])
	}

	// Update host without password: password kept, meter updated
	_, n, err := SaveProfile(db, id, ProfileInput{Name: "Loxone Haus1", Config: map[string]interface{}{"loxone_host": "10.0.0.9", "loxone_username": "admin", "loxone_password": ""}})
	if err != nil || n != 1 {
		t.Fatalf("update: %v n=%d", err, n)
	}
	var stored string
	db.QueryRow(`SELECT connection_config FROM meters WHERE name = 'Z1'`).Scan(&stored)
	if !strings.Contains(stored, "10.0.0.9") || !strings.Contains(stored, "geheim") {
		t.Fatalf("not propagated: %s", stored)
	}

	// Delete: meter keeps values, link removed
	if err := DeleteProfile(db, id); err != nil {
		t.Fatal(err)
	}
	db.QueryRow(`SELECT connection_config FROM meters WHERE name = 'Z1'`).Scan(&stored)
	if strings.Contains(stored, "profile_id") || !strings.Contains(stored, "10.0.0.9") {
		t.Fatalf("delete: %s", stored)
	}

	// Media
	if err := SetDisabledMedia(db, []string{"e3dc", "nonsense", "e3dc"}); err != nil {
		t.Fatal(err)
	}
	if got := GetDisabledMedia(db); len(got) != 1 || got[0] != "e3dc" {
		t.Fatalf("media: %v", got)
	}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestBuiltinBrokerAndMonitor(t *testing.T) {
	db := newTestDB(t)
	port := freePort(t)
	b := NewMQTTBroker(db)
	if err := b.UpdateSettings(true, port, false); err != nil {
		t.Fatal(err)
	}
	defer b.Stop()
	if st := b.Status(); !st.Running {
		t.Fatalf("broker not running: %+v", st)
	}
	if err := b.SetUser("zev-billing", "secret123"); err != nil {
		t.Fatal(err)
	}
	if b.checkLogin("10.1.1.50:5000", "zev-billing", "wrong") || !b.checkLogin("10.1.1.50:5000", "zev-billing", "secret123") || b.checkLogin("10.1.1.50:5000", "", "") {
		t.Fatal("auth check wrong")
	}
	if !b.checkLogin("127.0.0.1:5000", "", "") {
		t.Fatal("localhost should be allowed")
	}

	mon := NewMQTTMonitor(db, b)
	mon.Start()
	defer mon.Stop()

	opts := mqtt.NewClientOptions().AddBroker(fmt.Sprintf("tcp://127.0.0.1:%d", port)).SetClientID("test-ww").SetUsername("zev-billing").SetPassword("secret123")
	c := mqtt.NewClient(opts)
	if tok := c.Connect(); !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("connect: %v", tok.Error())
	}
	defer c.Disconnect(100)
	c.Publish("meters/whatwatt/bilanz", 0, false, `{"P_In": 1.2, "E_In": 100.5}`).WaitTimeout(2 * time.Second)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s := mon.Snapshot(0)
		if len(s.Topics) == 1 && s.Topics[0].Topic == "meters/whatwatt/bilanz" && strings.Contains(s.Messages[0].Payload, "E_In") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("monitor saw nothing: %+v", mon.Snapshot(0))
}
