package services

import (
	"context"
	"database/sql"
	"time"
)

// DefaultMeterOfflineMinutes is how long a meter may stay silent before it
// counts as offline, unless email_alert_settings.meter_offline_minutes says
// otherwise. Meters report every 15 minutes, so one hour means four missed
// readings in a row.
const DefaultMeterOfflineMinutes = 60

// Bounds for the meter offline threshold that can be set in the app.
const (
	MinMeterOfflineMinutes = 15
	MaxMeterOfflineMinutes = 24 * 60
)

// ClampMeterOfflineMinutes turns a stored or submitted value into a valid
// threshold (0 or missing means the default).
func ClampMeterOfflineMinutes(m int) int {
	switch {
	case m <= 0:
		return DefaultMeterOfflineMinutes
	case m < MinMeterOfflineMinutes:
		return MinMeterOfflineMinutes
	case m > MaxMeterOfflineMinutes:
		return MaxMeterOfflineMinutes
	}
	return m
}

// MeterOfflineThreshold reads the threshold set in the app.
func MeterOfflineThreshold(ctx context.Context, db *sql.DB) time.Duration {
	var m sql.NullInt64
	_ = db.QueryRowContext(ctx, `SELECT meter_offline_minutes FROM email_alert_settings WHERE id = 1`).Scan(&m)
	return time.Duration(ClampMeterOfflineMinutes(int(m.Int64))) * time.Minute
}

// OfflineMeter is an active meter without a reading for longer than the
// threshold.
type OfflineMeter struct {
	ID       int
	Name     string
	Building string
	Last     time.Time // zero: never reported
}

// ListOfflineMeters returns the active, not archived meters whose newest
// reading is older than threshold (or that never reported).
func ListOfflineMeters(ctx context.Context, db *sql.DB, threshold time.Duration, now time.Time) ([]OfflineMeter, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT m.id, m.name, COALESCE(b.name, ''),
		       (SELECT reading_time FROM meter_readings WHERE meter_id = m.id
		        ORDER BY reading_time DESC LIMIT 1)
		FROM meters m
		LEFT JOIN buildings b ON m.building_id = b.id
		WHERE COALESCE(m.is_active, 1) = 1 AND COALESCE(m.is_archived, 0) = 0
		ORDER BY m.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OfflineMeter
	for rows.Next() {
		var m OfflineMeter
		// The subquery comes back as TEXT in mattn/go-sqlite3; scanning it into
		// a time fails, so parse it.
		var last sql.NullString
		if err := rows.Scan(&m.ID, &m.Name, &m.Building, &last); err != nil {
			continue
		}
		if t, ok := parseDBTime(last.String); last.Valid && ok {
			m.Last = t
		}
		if !m.Last.IsZero() && now.Sub(m.Last) <= threshold {
			continue
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
