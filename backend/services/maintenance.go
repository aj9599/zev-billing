package services

import (
	"database/sql"
	"log"
	"time"
)

// Retention for log-style tables that otherwise grow forever. Billing data
// (meter_readings, charger_sessions, invoices, …) is never touched here.
var retentionRules = []struct {
	table, column, keep string
}{
	{"admin_logs", "created_at", "-12 months"},
	{"device_switch_events", "created_at", "-12 months"},
	// Wallbox Lcl events are an audit trail for checking charging sessions,
	// so they are kept longer than ordinary logs.
	{"charger_lcl_events", "created_at", "-24 months"},
}

// StartMaintenance runs housekeeping once a day: old log rows are removed and
// SQLite's query planner statistics are refreshed (PRAGMA optimize). The first
// run is 10 minutes after start so it never competes with booting collectors.
func StartMaintenance(db *sql.DB) {
	go func() {
		time.Sleep(10 * time.Minute)
		for {
			runMaintenance(db)
			time.Sleep(24 * time.Hour)
		}
	}()
}

func runMaintenance(db *sql.DB) {
	defer logPanic("daily maintenance")
	for _, r := range retentionRules {
		res, err := db.Exec(`DELETE FROM `+r.table+` WHERE `+r.column+` < datetime('now', ?)`, r.keep)
		if err != nil {
			log.Printf("Maintenance: cleanup of %s failed: %v", r.table, err)
			continue
		}
		if n, _ := res.RowsAffected(); n > 0 {
			log.Printf("Maintenance: removed %d rows older than %s from %s", n, r.keep[1:], r.table)
		}
	}
	if _, err := db.Exec(`PRAGMA optimize`); err != nil {
		log.Printf("Maintenance: PRAGMA optimize failed: %v", err)
	}
}
