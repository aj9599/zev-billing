package services

import (
	"context"
	"testing"
	"time"
)

func TestListOfflineMeters(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	insertBuilding(t, db, 1, "Sonnenhalde")
	for _, m := range []struct {
		id     int
		name   string
		active int
	}{{1, "Fresh", 1}, {2, "Stale", 1}, {3, "Never", 1}, {4, "Inactive", 0}} {
		if _, err := db.Exec(`INSERT INTO meters (id, name, meter_type, building_id, connection_type, connection_config, is_active)
			VALUES (?, ?, 'apartment_meter', 1, 'http', '{}', ?)`, m.id, m.name, m.active); err != nil {
			t.Fatalf("insert meter: %v", err)
		}
	}
	now := time.Now()
	read := func(id int, at time.Time) {
		if _, err := db.Exec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh) VALUES (?, ?, 1)`, id, at); err != nil {
			t.Fatalf("insert reading: %v", err)
		}
	}
	read(1, now.Add(-20*time.Minute))
	read(2, now.Add(-3*time.Hour))
	read(4, now.Add(-3*time.Hour))

	if got := MeterOfflineThreshold(ctx, db); got != time.Hour {
		t.Fatalf("default threshold = %v, want 1h", got)
	}
	list, err := ListOfflineMeters(ctx, db, time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "Stale" || list[1].Name != "Never" {
		t.Fatalf("offline = %+v, want Stale and Never", list)
	}
	if list[0].Building != "Sonnenhalde" || list[0].Last.IsZero() || !list[1].Last.IsZero() {
		t.Fatalf("details wrong: %+v", list)
	}

	if _, err := db.Exec(`UPDATE email_alert_settings SET meter_offline_minutes = 240 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	th := MeterOfflineThreshold(ctx, db)
	if th != 4*time.Hour {
		t.Fatalf("threshold = %v, want 4h", th)
	}
	list, _ = ListOfflineMeters(ctx, db, th, now)
	if len(list) != 1 || list[0].Name != "Never" {
		t.Fatalf("with 4h: %+v", list)
	}
}

func TestClampMeterOfflineMinutes(t *testing.T) {
	for in, want := range map[int]int{0: 60, -5: 60, 5: 15, 90: 90, 5000: 1440} {
		if got := ClampMeterOfflineMinutes(in); got != want {
			t.Errorf("Clamp(%d) = %d, want %d", in, got, want)
		}
	}
}
