package services

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

// TenantChargeSession is one charging session of a tenant's RFID card on a
// charger that reports 15-minute counter readings (Zaptec, Loxone, HTTP,
// Modbus TCP, UDP, MQTT …). E3/DC wallboxes keep their own session history
// and are not covered here.
type TenantChargeSession struct {
	ChargerID   int
	ChargerName string
	Card        string
	Start       time.Time
	End         time.Time
	TotalKWh    float64
	NormalKWh   float64 // energy charged in the charger's normal (solar) mode
	PriorityKWh float64 // energy charged in the charger's priority mode
	// ModeSplit is true when the charger is billed by charge mode, so the
	// normal/priority split is what ends up on the invoice. Chargers billed
	// with the proportional solar split only report the total here.
	ModeSplit bool
}

// sessionGap: a new session starts when the same card shows up again after an
// idle reading or after this long without readings.
const sessionGap = 60 * time.Minute

// TenantChargingSessions lists the charging sessions of the given RFID cards in
// [from, to) on all chargers except E3/DC. Energy is attributed with exactly the
// same shared-counter walk the invoice uses (walkSharedCounter), so the sum of
// a month's sessions matches the charging kWh on the tenant's bill.
func (bs *BillingService) TenantChargingSessions(cards []string, from, to time.Time) ([]TenantChargeSession, error) {
	target := map[string]bool{}
	for _, c := range cards {
		if c = strings.TrimSpace(c); c != "" {
			target[c] = true
		}
	}
	if len(target) == 0 || !to.After(from) {
		return nil, nil
	}

	// Only chargers on which one of the cards actually charged in the window.
	ph := make([]string, 0, len(target))
	args := []interface{}{}
	for c := range target {
		ph = append(ph, "?")
		args = append(args, c)
	}
	args = append(args, from, to)
	rows, err := bs.db.Query(fmt.Sprintf(`
		SELECT c.id, c.name, COALESCE(c.connection_type, ''), COALESCE(c.connection_config, '{}'),
		       COALESCE(c.billing_method, 'mode_based')
		FROM chargers c
		WHERE COALESCE(c.connection_type, '') != 'e3dc_api'
		AND EXISTS (
			SELECT 1 FROM charger_sessions s
			WHERE s.charger_id = c.id AND s.user_id IN (%s)
			AND s.session_time >= ? AND s.session_time < ?
		)
	`, strings.Join(ph, ",")), args...)
	if err != nil {
		return nil, err
	}
	type chg struct {
		id                     int
		name, connType, method string
		idle, normal, priority string
	}
	var chargers []chg
	for rows.Next() {
		var c chg
		var cfgJSON string
		if err := rows.Scan(&c.id, &c.name, &c.connType, &cfgJSON, &c.method); err != nil {
			continue
		}
		var cfg map[string]interface{}
		if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
			cfg = map[string]interface{}{}
		}
		c.normal, c.priority = resolveModeMapping(c.connType, cfg)
		c.idle = getConfigString(cfg, "state_idle", "50")
		chargers = append(chargers, c)
	}
	rows.Close()

	var out []TenantChargeSession
	for _, c := range chargers {
		// Read one interval before the window so the first interval's energy
		// has a baseline, like the billing query.
		srows, err := bs.db.Query(`
			SELECT COALESCE(user_id, ''), session_time, power_kwh, COALESCE(mode, ''), COALESCE(state, '')
			FROM charger_sessions
			WHERE charger_id = ? AND session_time >= ? AND session_time < ?
			ORDER BY session_time ASC
		`, c.id, from.Add(-15*time.Minute), to)
		if err != nil {
			log.Printf("[PORTAL] charging sessions for charger %d: %v", c.id, err)
			continue
		}
		var readings []chargeReading
		for srows.Next() {
			var r chargeReading
			if err := srows.Scan(&r.UserID, &r.SessionTime, &r.PowerKwh, &r.Mode, &r.State); err != nil {
				continue
			}
			readings = append(readings, r)
		}
		srows.Close()

		modeSplit := c.method != "solar_split" && c.method != BillingMethodPVisionMode
		for _, s := range groupChargeSessions(readings, c.idle, c.normal, c.priority, target) {
			if s.Start.Before(from) {
				continue
			}
			s.ChargerID = c.id
			s.ChargerName = c.name
			s.ModeSplit = modeSplit
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out, nil
}

// groupChargeSessions turns one charger's reading sequence into sessions of the
// target cards. A session is a run of charging readings of one card; the idle
// reading right after it still carries its tail energy. A different card, an
// unassigned charging reading, an idle reading followed by charging again, or a
// gap of more than sessionGap start a new session. Sessions without energy are
// dropped (a plugged-in car that never drew power), however small real values
// are kept.
func groupChargeSessions(readings []chargeReading, idleState, modeNormal, modePriority string, target map[string]bool) []TenantChargeSession {
	var out []TenantChargeSession
	var cur *TenantChargeSession
	var sawIdle bool
	var lastCharging time.Time

	closeCur := func() {
		if cur != nil && cur.TotalKWh > 0 && target[cur.Card] {
			out = append(out, *cur)
		}
		cur = nil
	}

	walkSharedCounter(readings, idleState, func(i int, owner, mode string, delta float64) {
		if i >= 0 {
			r := readings[i]
			if r.State != idleState {
				if r.UserID == "" {
					closeCur() // unassigned charging belongs to no tenant
				} else if cur == nil || cur.Card != r.UserID || sawIdle || r.SessionTime.Sub(lastCharging) > sessionGap {
					closeCur()
					start := r.SessionTime
					// The first reading's energy was charged since the previous
					// reading, so the session really began there.
					if i > 0 && r.SessionTime.Sub(readings[i-1].SessionTime) <= 30*time.Minute {
						start = readings[i-1].SessionTime
					}
					cur = &TenantChargeSession{Card: r.UserID, Start: start, End: r.SessionTime}
				}
				sawIdle = false
				lastCharging = r.SessionTime
				if cur != nil && r.SessionTime.After(cur.End) {
					cur.End = r.SessionTime
				}
			} else {
				sawIdle = true
			}
		}
		if delta <= 0 || cur == nil || owner != cur.Card {
			return
		}
		cur.TotalKWh += delta
		if modeMatches(mode, modePriority) {
			cur.PriorityKWh += delta
		} else {
			cur.NormalKWh += delta // normal, or unknown/unset mode (as on the invoice)
		}
		if i >= 0 && readings[i].SessionTime.After(cur.End) {
			cur.End = readings[i].SessionTime
		}
	})
	closeCur()
	return out
}
