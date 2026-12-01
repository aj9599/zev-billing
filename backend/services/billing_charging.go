package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/models"
)

// chargerSessionFilter selects charger sessions by RFID (user_id) match, by charger_id
// list, or by both:
//   - useChargerIDs=false: every charger, only the listed RFID cards;
//   - useChargerIDs=true, rfidCards empty: the listed chargers, every card;
//   - useChargerIDs=true, rfidCards set: only the listed cards on the listed chargers
//     (single-charger billing for one recipient, e.g. a company car).
type chargerSessionFilter struct {
	useChargerIDs bool
	rfidCards     []string
	chargerIDs    []int
}

// calculateChargingForBuilding bills every active charger in the building, regardless of RFID assignment.
// Used by the "building" billing mode (single-family-home / no apartment management).
func (bs *BillingService) calculateChargingForBuilding(buildingID int, start, end time.Time) (normal, priority float64, firstSession, lastSession time.Time) {
	rows, err := bs.db.Query(`SELECT id FROM chargers WHERE building_id = ? AND is_active = 1`, buildingID)
	if err != nil {
		log.Printf("  [CHARGING-BLD] ERROR querying chargers for building %d: %v", buildingID, err)
		return 0, 0, time.Time{}, time.Time{}
	}
	defer rows.Close()

	chargerIDs := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			chargerIDs = append(chargerIDs, id)
		}
	}
	if len(chargerIDs) == 0 {
		log.Printf("  [CHARGING-BLD] No active chargers in building %d", buildingID)
		return 0, 0, time.Time{}, time.Time{}
	}
	log.Printf("  [CHARGING-BLD] Building %d has %d active chargers: %v", buildingID, len(chargerIDs), chargerIDs)
	return bs.calculateChargingForChargers(buildingID, chargerIDs, start, end)
}

// calculateChargingForChargers bills exactly the listed chargers (matched by charger_id).
// Used by both building-mode (all chargers) and charger-mode (one charger).
func (bs *BillingService) calculateChargingForChargers(buildingID int, chargerIDs []int, start, end time.Time) (normal, priority float64, firstSession, lastSession time.Time) {
	if len(chargerIDs) == 0 {
		return 0, 0, time.Time{}, time.Time{}
	}
	return bs.calculateChargingFiltered(buildingID, chargerSessionFilter{
		useChargerIDs: true,
		chargerIDs:    chargerIDs,
	}, start, end)
}

// Charging calculation using data at fixed 15-minute intervals
// chargeReading is one 15-minute snapshot of a charger's cumulative energy counter.
// UserID is the RFID card active in that interval (empty when idle / no card); it
// is only used by billableChargeByUser to split a shared counter between tenants.
type chargeReading struct {
	SessionTime time.Time
	PowerKwh    float64
	Mode        string
	State       string
	UserID      string
}

// billableCharge sums a single charger's cumulative-counter readings into normal/priority
// kWh over a billing period. Readings in the idle state are skipped.
//
// The stored counter is noisy: it briefly dips (transient glitches, e.g. an API returning a
// stale value) and occasionally reports a physically-impossible spike that later reverts. A
// naive delta sum double-counts those excursions, so we bill only the genuine rise ABOVE each
// pre-dip high:
//   - a downward step opens a "dip" and remembers the value we dropped from (preDipHigh);
//   - readings below preDipHigh are treated as the device re-counting energy it already had
//     (phantom) and are NOT billed;
//   - when the counter climbs back to (or above) preDipHigh, only the excess above it is billed;
//   - if the counter never returns to preDipHigh before the period ends, that is a genuine
//     reset (counter restarted low and stayed low), so the real post-reset climb (last − dip
//     low) is billed.
//
// For reverting glitches this yields exactly the net counter rise (last − first); for genuine
// resets it bills each segment's real climb. This replaces the earlier "re-baseline and keep
// billing the climb" approach, which discarded the real charging interval that followed even a
// tiny noise dip (the counter briefly reads 0.01 kWh low, then the next real interval is thrown
// away as a phantom recovery) — losing genuine energy across a month of jittery data.
func billableCharge(readings []chargeReading, idleState, modeNormal, modePriority string) (normal, priority float64, first, last time.Time, billable, skipped int) {
	addBill := func(delta float64, mode string) {
		if delta <= 0 {
			return
		}
		if !modeMatches(mode, modePriority) && modeMatches(mode, modeNormal) {
			normal += delta
		} else if modeMatches(mode, modePriority) {
			priority += delta
		} else {
			normal += delta // unknown/unset mode → normal
		}
		billable++
	}

	var prevPower, preDipHigh, dipLow, lastPower float64
	var lastMode string
	var hasPrev, inDip bool

	for _, r := range readings {
		if r.State == idleState {
			skipped++
			continue
		}
		if first.IsZero() || r.SessionTime.Before(first) {
			first = r.SessionTime
		}
		if r.SessionTime.After(last) {
			last = r.SessionTime
		}
		lastMode = r.Mode
		lastPower = r.PowerKwh

		if !hasPrev {
			prevPower = r.PowerKwh
			hasPrev = true
			continue
		}

		if !inDip {
			if r.PowerKwh < prevPower {
				// Counter dropped — open a dip, remember the high we fell from.
				inDip = true
				preDipHigh = prevPower
				dipLow = r.PowerKwh
				continue
			}
			addBill(r.PowerKwh-prevPower, r.Mode)
			prevPower = r.PowerKwh
			continue
		}

		// Inside a dip.
		if r.PowerKwh >= preDipHigh-0.001 {
			// Recovered to the pre-dip track: only the rise above it is genuinely new.
			addBill(r.PowerKwh-preDipHigh, r.Mode)
			inDip = false
			prevPower = r.PowerKwh
			continue
		}
		// Still below the pre-dip high — phantom re-counting or post-reset climb; defer.
		if r.PowerKwh < dipLow {
			dipLow = r.PowerKwh
		}
	}

	if inDip {
		// Never recovered → genuine reset; the real post-reset climb is (last − dip low).
		addBill(lastPower-dipLow, lastMode)
	}
	return normal, priority, first, last, billable, skipped
}

// cardCharge is one RFID card's share of a charger's counter over a period.
type cardCharge struct {
	normal, priority float64
	first, last      time.Time
	// intervals is the card's billed energy per 15-minute interval (floored
	// reading time), used by the solar split for single-charger RFID billing.
	intervals map[time.Time]float64
}

// billableChargeByUser splits ONE charger's shared cumulative counter across the
// RFID cards that charged on it. Unlike billableCharge (which assumes the whole
// counter belongs to a single tenant), it walks the charger's FULL reading
// sequence — every card's rows, in time order — and attributes each interval's
// energy to the card active in that interval.
//
// This is required when several tenants share one physical counter (e.g. an E3/DC
// wallbox read by RFID). Billing a tenant from only their own rows bridges the
// counter across the gaps where OTHER tenants charged, so each tenant is billed
// the charger's entire rise for the period — the reported bug where two tenants on
// one wallbox were each charged the full monthly energy.
//
// The counter is shared, so glitch handling (dips/spikes/resets) runs once on the
// global counter, exactly like billableCharge. Energy in a non-charging (idle)
// interval is the tail of the run that just finished, so it is attributed to the
// last charging card. Intervals with no card (unassigned charging) advance the
// counter but are billed to no one, matching the manual-assignment model.
func billableChargeByUser(readings []chargeReading, idleState, modeNormal, modePriority string) map[string]*cardCharge {
	out := map[string]*cardCharge{}
	cc := func(card string) *cardCharge {
		if out[card] == nil {
			out[card] = &cardCharge{}
		}
		return out[card]
	}
	walkSharedCounter(readings, idleState, func(i int, owner, mode string, delta float64) {
		if i >= 0 {
			r := readings[i]
			if r.State != idleState && r.UserID != "" {
				c := cc(r.UserID)
				if c.first.IsZero() || r.SessionTime.Before(c.first) {
					c.first = r.SessionTime
				}
				if r.SessionTime.After(c.last) {
					c.last = r.SessionTime
				}
			}
		}
		if delta <= 0 || owner == "" {
			return
		}
		at := readings[len(readings)-1].SessionTime
		if i >= 0 {
			at = readings[i].SessionTime
		}
		c := cc(owner)
		if modeMatches(mode, modePriority) {
			c.priority += delta
		} else {
			c.normal += delta // normal, or unknown/unset mode
		}
		if c.intervals == nil {
			c.intervals = map[time.Time]float64{}
		}
		c.intervals[floorTo15min(at)] += delta
	})
	return out
}

// walkSharedCounter walks ONE charger's full reading sequence (all cards, time
// order) and attributes each interval's counter rise to the card that owns it.
// It is the shared core of billableChargeByUser (billing) and the tenant
// portal's per-session list, so both always agree on who charged what.
//
// visit is called once per reading, in order, with the reading index, the
// interval's owner/mode and the billable energy (0 when nothing is billable,
// e.g. the first reading or inside a counter dip). The owner of an interval is
// the card charging in it; an idle interval carries the tail energy of the run
// that just finished, so it belongs to the last charging card. Glitch handling
// (dips/spikes/resets) runs once on the shared counter. If the sequence ends
// inside a dip (genuine reset), visit is called one extra time with index -1 for
// the post-reset climb, owned by the last charging card.
func walkSharedCounter(readings []chargeReading, idleState string, visit func(i int, owner, mode string, delta float64)) {
	var prevPower, preDipHigh, dipLow, lastPower float64
	var hasPrev, inDip bool
	var lastOwner, lastMode string // last charging card + its mode (owns idle tails)

	for i, r := range readings {
		owner, mode := lastOwner, lastMode
		if r.State != idleState {
			owner, mode = r.UserID, r.Mode
			lastOwner, lastMode = r.UserID, r.Mode
		}
		lastPower = r.PowerKwh

		if !hasPrev {
			prevPower = r.PowerKwh
			hasPrev = true
			visit(i, owner, mode, 0)
			continue
		}
		if !inDip {
			if r.PowerKwh < prevPower {
				inDip = true
				preDipHigh = prevPower
				dipLow = r.PowerKwh
				visit(i, owner, mode, 0)
				continue
			}
			visit(i, owner, mode, r.PowerKwh-prevPower)
			prevPower = r.PowerKwh
			continue
		}
		// Inside a dip (shared counter glitch or reset).
		if r.PowerKwh >= preDipHigh-0.001 {
			visit(i, owner, mode, r.PowerKwh-preDipHigh)
			inDip = false
			prevPower = r.PowerKwh
			continue
		}
		if r.PowerKwh < dipLow {
			dipLow = r.PowerKwh
		}
		visit(i, owner, mode, 0)
	}
	if inDip {
		visit(-1, lastOwner, lastMode, lastPower-dipLow) // genuine reset → post-reset climb
	}
}

func (bs *BillingService) calculateChargingConsumption(buildingID int, rfidCards string, start, end time.Time) (normal, priority float64, firstSession, lastSession time.Time) {
	return bs.calculateChargingConsumptionScoped(buildingID, rfidCards, 0, start, end)
}

// calculateChargingConsumptionScoped is calculateChargingConsumption limited to one
// charger when onlyChargerID > 0: only the given RFID cards' share of that charger is
// billed, other cards charging on it are not.
func (bs *BillingService) calculateChargingConsumptionScoped(buildingID int, rfidCards string, onlyChargerID int, start, end time.Time) (normal, priority float64, firstSession, lastSession time.Time) {
	log.Printf("  [CHARGING] ========================================")
	log.Printf("  [CHARGING] Starting calculation")
	log.Printf("  [CHARGING] Building ID: %d", buildingID)
	log.Printf("  [CHARGING] RFID cards raw: '%s'", rfidCards)
	log.Printf("  [CHARGING] Period: %s to %s", start.Format("2006-01-02 15:04"), end.Format("2006-01-02 15:04"))

	rfidList := strings.Split(strings.TrimSpace(rfidCards), ",")
	if len(rfidList) == 0 || (len(rfidList) == 1 && rfidList[0] == "") {
		log.Printf("  [CHARGING] ERROR: No RFID cards provided")
		return 0, 0, time.Time{}, time.Time{}
	}

	cleanedRfids := []string{}
	for _, rfid := range rfidList {
		cleaned := strings.TrimSpace(rfid)
		if cleaned != "" {
			cleanedRfids = append(cleanedRfids, cleaned)
		}
	}

	if len(cleanedRfids) == 0 {
		log.Printf("  [CHARGING] ERROR: No valid RFID cards after cleanup")
		return 0, 0, time.Time{}, time.Time{}
	}

	log.Printf("  [CHARGING] Cleaned RFID cards: %v", cleanedRfids)

	// Solar-split chargers are billed separately (proportional solar share), so the
	// classic mode-based RFID path must ignore them to avoid double-counting.
	chargerRows, err := bs.db.Query(`
		SELECT id, name, COALESCE(connection_type, ''), connection_config FROM chargers
		WHERE building_id = ? AND is_active = 1 AND COALESCE(billing_method, 'mode_based') NOT IN ('solar_split', 'pvision_mode')
		AND (? = 0 OR id = ?)
	`, buildingID, onlyChargerID, onlyChargerID)

	if err != nil {
		log.Printf("  [CHARGING] ERROR: Could not query chargers: %v", err)
		return 0, 0, time.Time{}, time.Time{}
	}
	defer chargerRows.Close()

	type ChargerConfig struct {
		ChargerID        int
		ChargerName      string
		ConnectionType   string
		StateCableLocked string
		StateWaitingAuth string
		StateCharging    string
		StateIdle        string
		ModeNormal       string
		ModePriority     string
	}

	chargerConfigs := []ChargerConfig{}
	chargerCount := 0

	for chargerRows.Next() {
		var chargerID int
		var chargerName, connectionType string
		var connConfigJSON string

		if err := chargerRows.Scan(&chargerID, &chargerName, &connectionType, &connConfigJSON); err != nil {
			log.Printf("  [CHARGING] ERROR: Failed to scan charger row: %v", err)
			continue
		}

		chargerCount++
		log.Printf("  [CHARGING] Found charger: ID=%d, Name='%s', type='%s'", chargerID, chargerName, connectionType)

		var connConfig map[string]interface{}
		if err := json.Unmarshal([]byte(connConfigJSON), &connConfig); err != nil {
			log.Printf("  [CHARGING] ERROR: Could not parse config for charger %d: %v", chargerID, err)
			continue
		}

		modeNormal, modePriority := resolveModeMapping(connectionType, connConfig)
		config := ChargerConfig{
			ChargerID:        chargerID,
			ChargerName:      chargerName,
			ConnectionType:   connectionType,
			StateCableLocked: getConfigString(connConfig, "state_cable_locked", "65"),
			StateWaitingAuth: getConfigString(connConfig, "state_waiting_auth", "66"),
			StateCharging:    getConfigString(connConfig, "state_charging", "67"),
			StateIdle:        getConfigString(connConfig, "state_idle", "50"),
			ModeNormal:       modeNormal,
			ModePriority:     modePriority,
		}

		log.Printf("  [CHARGING] Charger %d config: States[locked=%s, auth=%s, charging=%s, idle=%s], Modes[normal=%s, priority=%s]",
			chargerID, config.StateCableLocked, config.StateWaitingAuth, config.StateCharging,
			config.StateIdle, config.ModeNormal, config.ModePriority)

		chargerConfigs = append(chargerConfigs, config)
	}

	if chargerCount == 0 {
		log.Printf("  [CHARGING] ERROR: No chargers found in building %d", buildingID)
		return 0, 0, time.Time{}, time.Time{}
	}

	log.Printf("  [CHARGING] Loaded %d active chargers in building", len(chargerConfigs))

	targetCards := map[string]bool{}
	for _, c := range cleanedRfids {
		targetCards[c] = true
	}

	// Partition chargers by how their solar/grid split is obtained:
	//   - E3/DC wallboxes → the device's OWN per-session solar/grid counters
	//     (e3dc_session_history). The 15-min "mode" is an all-or-nothing ≥50%-solar
	//     tag per slot, which erases the minor grid share inside mostly-solar slots
	//     (grid collapsed to ~0); the wallbox's session counters carry the true split.
	//   - everything else → split the shared 15-min counter with billableChargeByUser.
	var e3dcConfigs, meterConfigs []ChargerConfig
	for _, cfg := range chargerConfigs {
		if cfg.ConnectionType == "e3dc_api" {
			e3dcConfigs = append(e3dcConfigs, cfg)
		} else {
			meterConfigs = append(meterConfigs, cfg)
		}
	}

	normalTotal := 0.0
	priorityTotal := 0.0
	updateSpan := func(f, l time.Time) {
		if !f.IsZero() && (firstSession.IsZero() || f.Before(firstSession)) {
			firstSession = f
		}
		if l.After(lastSession) {
			lastSession = l
		}
	}

	// --- E3/DC: bill from the wallbox's real per-session solar/grid split ---
	for _, cfg := range e3dcConfigs {
		n, p, f, l := bs.e3dcSessionChargeForCards(cfg.ChargerID, targetCards, start, end)
		if n > 0 || p > 0 {
			log.Printf("  [CHARGING] E3/DC charger %d (%s): device split %.3f kWh solar (normal), %.3f kWh grid (priority)",
				cfg.ChargerID, cfg.ChargerName, n, p)
		}
		normalTotal += n
		priorityTotal += p
		updateSpan(f, l)
	}

	// --- Other mode-based chargers: split the shared 15-min counter per card ---
	if len(meterConfigs) > 0 {
		cfgByID := map[int]ChargerConfig{}
		placeholders := make([]string, len(meterConfigs))
		args := []interface{}{}
		for i, cfg := range meterConfigs {
			cfgByID[cfg.ChargerID] = cfg
			placeholders[i] = "?"
			args = append(args, cfg.ChargerID)
		}
		args = append(args, start, end)

		query := fmt.Sprintf(`
			SELECT charger_id, COALESCE(user_id,''), session_time, power_kwh, mode, state
			FROM charger_sessions
			WHERE charger_id IN (%s)
			AND session_time >= ? AND session_time <= ?
			ORDER BY charger_id, session_time ASC
		`, strings.Join(placeholders, ","))

		rows, err := bs.db.Query(query, args...)
		if err != nil {
			log.Printf("  [CHARGING] ERROR querying sessions: %v", err)
			return normalTotal, priorityTotal, firstSession, lastSession
		}
		defer rows.Close()

		perCharger := make(map[int][]chargeReading)
		for rows.Next() {
			var chargerID int
			var uid string
			var sessionTime time.Time
			var power float64
			var mode, state string
			if err := rows.Scan(&chargerID, &uid, &sessionTime, &power, &mode, &state); err != nil {
				log.Printf("  [CHARGING] ERROR scanning session row: %v", err)
				continue
			}
			perCharger[chargerID] = append(perCharger[chargerID], chargeReading{
				SessionTime: sessionTime, PowerKwh: power, Mode: mode, State: state, UserID: uid,
			})
		}

		for chargerID, readings := range perCharger {
			config := cfgByID[chargerID]
			// Split this charger's shared counter across all cards, then take this
			// tenant's share.
			byCard := billableChargeByUser(readings, config.StateIdle, config.ModeNormal, config.ModePriority)
			var cNormal, cPriority float64
			for card, cc := range byCard {
				if !targetCards[card] {
					continue
				}
				cNormal += cc.normal
				cPriority += cc.priority
				updateSpan(cc.first, cc.last)
			}
			log.Printf("  [CHARGING] Charger %d (%s): tenant share %.3f kWh normal, %.3f kWh priority",
				chargerID, config.ChargerName, cNormal, cPriority)
			normalTotal += cNormal
			priorityTotal += cPriority
		}
	}

	log.Printf("  [CHARGING] ========================================")
	log.Printf("  [CHARGING] FINAL: normal=%.3f kWh, priority=%.3f kWh, total=%.3f kWh",
		normalTotal, priorityTotal, normalTotal+priorityTotal)
	if !firstSession.IsZero() {
		log.Printf("  [CHARGING] First session: %s, Last session: %s",
			firstSession.Format("2006-01-02 15:04"), lastSession.Format("2006-01-02 15:04"))
	}
	log.Printf("  [CHARGING] ========================================")

	return normalTotal, priorityTotal, firstSession, lastSession
}

// e3dcSessionChargeForCards sums an E3/DC wallbox's per-session solar/grid energy
// for the given RFID cards over [start, end), from e3dc_session_history — the
// device's OWN split, which matches the charger's session-history cards. Solar
// bills at the normal (Solarmodus) rate, grid at the priority (Prioritätsmodus)
// rate. Sessions are placed by start_time; a session is attributed wholly to the
// segment containing its start (price segments are rare and sessions are short).
func (bs *BillingService) e3dcSessionChargeForCards(chargerID int, cards map[string]bool, start, end time.Time) (normal, priority float64, first, last time.Time) {
	if len(cards) == 0 {
		return
	}
	ph := make([]string, 0, len(cards))
	args := []interface{}{chargerID}
	for c := range cards {
		ph = append(ph, "?")
		args = append(args, c)
	}
	args = append(args, start, end)

	// Scan start_time/end_time as bare columns (they keep their DATETIME affinity
	// so the driver hands back time.Time). Do NOT wrap end_time in COALESCE here —
	// an expression loses the type and the driver returns a string, which fails the
	// time.Time scan and silently drops every row (→ zero E3/DC energy). end_time is
	// nullable, so read it via NullTime and fall back to start_time.
	q := fmt.Sprintf(`
		SELECT COALESCE(solar_kwh,0), COALESCE(grid_kwh,0), start_time, end_time
		FROM e3dc_session_history
		WHERE charger_id = ? AND COALESCE(rfid,'') IN (%s)
		AND start_time >= ? AND start_time < ?
	`, strings.Join(ph, ","))

	rows, err := bs.db.Query(q, args...)
	if err != nil {
		log.Printf("  [CHARGING] ERROR querying e3dc_session_history for charger %d: %v", chargerID, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var solar, grid float64
		var st time.Time
		var et sql.NullTime
		if err := rows.Scan(&solar, &grid, &st, &et); err != nil {
			log.Printf("  [CHARGING] WARN: skipping e3dc session row (charger %d): %v", chargerID, err)
			continue
		}
		normal += solar
		priority += grid
		if first.IsZero() || st.Before(first) {
			first = st
		}
		end := st
		if et.Valid {
			end = et.Time
		}
		if end.After(last) {
			last = end
		}
	}
	return
}

// calculateChargingFiltered runs the same accounting logic as calculateChargingConsumption,
// but selects charger_sessions by charger_id IN (...) rather than by RFID/user_id.
// It is used for building-mode and charger-mode billing where chargers may have no RFIDs assigned.
func (bs *BillingService) calculateChargingFiltered(buildingID int, filter chargerSessionFilter, start, end time.Time) (normal, priority float64, firstSession, lastSession time.Time) {
	if !filter.useChargerIDs || len(filter.chargerIDs) == 0 {
		log.Printf("  [CHARGING-CID] ERROR: filter must specify chargerIDs")
		return 0, 0, time.Time{}, time.Time{}
	}

	log.Printf("  [CHARGING-CID] ========================================")
	log.Printf("  [CHARGING-CID] Building ID: %d, charger IDs: %v", buildingID, filter.chargerIDs)
	log.Printf("  [CHARGING-CID] Period: %s to %s", start.Format("2006-01-02 15:04"), end.Format("2006-01-02 15:04"))

	chargerPlaceholders := make([]string, len(filter.chargerIDs))
	chargerArgs := []interface{}{}
	for i, id := range filter.chargerIDs {
		chargerPlaceholders[i] = "?"
		chargerArgs = append(chargerArgs, id)
	}
	chargerIn := strings.Join(chargerPlaceholders, ",")

	chargerRows, err := bs.db.Query(fmt.Sprintf(`
		SELECT id, name, COALESCE(connection_type, ''), connection_config FROM chargers
		WHERE building_id = ? AND id IN (%s) AND is_active = 1
	`, chargerIn), append([]interface{}{buildingID}, chargerArgs...)...)
	if err != nil {
		log.Printf("  [CHARGING-CID] ERROR: Could not query chargers: %v", err)
		return 0, 0, time.Time{}, time.Time{}
	}
	defer chargerRows.Close()

	type chargerCfg struct {
		ChargerID    int
		ChargerName  string
		StateIdle    string
		ModeNormal   string
		ModePriority string
	}

	configs := []chargerCfg{}
	for chargerRows.Next() {
		var id int
		var name, connType, connConfigJSON string
		if err := chargerRows.Scan(&id, &name, &connType, &connConfigJSON); err != nil {
			continue
		}
		var connConfig map[string]interface{}
		if err := json.Unmarshal([]byte(connConfigJSON), &connConfig); err != nil {
			log.Printf("  [CHARGING-CID] WARN: bad config for charger %d: %v", id, err)
			continue
		}
		modeNormal, modePriority := resolveModeMapping(connType, connConfig)
		configs = append(configs, chargerCfg{
			ChargerID:    id,
			ChargerName:  name,
			StateIdle:    getConfigString(connConfig, "state_idle", "50"),
			ModeNormal:   modeNormal,
			ModePriority: modePriority,
		})
	}
	if len(configs) == 0 {
		log.Printf("  [CHARGING-CID] No active chargers matched in building %d", buildingID)
		return 0, 0, time.Time{}, time.Time{}
	}

	sessionArgs := append([]interface{}{}, chargerArgs...)
	sessionArgs = append(sessionArgs, start, end)
	rows, err := bs.db.Query(fmt.Sprintf(`
		SELECT charger_id, session_time, power_kwh, mode, state
		FROM charger_sessions
		WHERE charger_id IN (%s)
		AND session_time >= ? AND session_time <= ?
		ORDER BY charger_id, session_time ASC
	`, chargerIn), sessionArgs...)
	if err != nil {
		log.Printf("  [CHARGING-CID] ERROR querying sessions: %v", err)
		return 0, 0, time.Time{}, time.Time{}
	}
	defer rows.Close()

	type sessionData struct {
		SessionTime time.Time
		PowerKwh    float64
		Mode        string
		State       string
	}
	bySession := make(map[int][]sessionData)
	totalSessions := 0
	for rows.Next() {
		var chargerID int
		var t time.Time
		var power float64
		var mode, state string
		if err := rows.Scan(&chargerID, &t, &power, &mode, &state); err != nil {
			continue
		}
		bySession[chargerID] = append(bySession[chargerID], sessionData{t, power, mode, state})
		totalSessions++
	}
	log.Printf("  [CHARGING-CID] Found %d sessions across %d chargers", totalSessions, len(bySession))

	for _, cfg := range configs {
		sessions := bySession[cfg.ChargerID]
		if len(sessions) == 0 {
			continue
		}

		readings := make([]chargeReading, len(sessions))
		for i, s := range sessions {
			readings[i] = chargeReading{SessionTime: s.SessionTime, PowerKwh: s.PowerKwh, Mode: s.Mode, State: s.State}
		}
		chargerNormal, chargerPriority, cFirst, cLast, _, _ :=
			billableCharge(readings, cfg.StateIdle, cfg.ModeNormal, cfg.ModePriority)
		if !cFirst.IsZero() {
			if firstSession.IsZero() || cFirst.Before(firstSession) {
				firstSession = cFirst
			}
			if cLast.After(lastSession) {
				lastSession = cLast
			}
		}

		normal += chargerNormal
		priority += chargerPriority
		log.Printf("  [CHARGING-CID] Charger %d (%s): %d sessions processed (normal=%.3f, priority=%.3f)",
			cfg.ChargerID, cfg.ChargerName, len(sessions), chargerNormal, chargerPriority)
	}

	log.Printf("  [CHARGING-CID] FINAL — Normal: %.3f kWh, Priority: %.3f kWh", normal, priority)
	log.Printf("  [CHARGING-CID] ========================================")
	return normal, priority, firstSession, lastSession
}

// floorTo15min snaps a timestamp down to the fixed 15-minute grid (Swiss metering
// standard) so meter readings and charger sessions share the same interval keys.
func floorTo15min(t time.Time) time.Time {
	return t.Truncate(15 * time.Minute)
}

// activeChargerIDsForBuilding returns the IDs of all active chargers in the building.
func (bs *BillingService) activeChargerIDsForBuilding(buildingID int) []int {
	rows, err := bs.db.Query(`SELECT id FROM chargers WHERE building_id = ? AND is_active = 1`, buildingID)
	if err != nil {
		log.Printf("  [CHARGING] ERROR querying chargers for building %d: %v", buildingID, err)
		return nil
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// solarSplitChargerIDsForBuilding returns the IDs of active chargers in the building
// whose billing_method is "solar_split".
func (bs *BillingService) solarSplitChargerIDsForBuilding(buildingID int) []int {
	rows, err := bs.db.Query(`
		SELECT id FROM chargers
		WHERE building_id = ? AND is_active = 1 AND COALESCE(billing_method, 'mode_based') = 'solar_split'
	`, buildingID)
	if err != nil {
		log.Printf("  [SOLAR-SPLIT] ERROR querying solar-split chargers for building %d: %v", buildingID, err)
		return nil
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// chargerIntervalKwh returns per-15-minute-interval consumption (keyed by the floored
// session time) summed across the selected chargers, plus the first/last billable
// session time. It applies the same cumulative-counter delta logic as the mode-based
// path (idle sessions skipped, genuine resets / spurious drops handled, per-charger
// sanity cap), but buckets the energy by interval instead of by charge mode.
//
// Selection mirrors chargerSessionFilter: by charger_id list, or by RFID/user_id.
// When onlySolarSplit is true, only chargers with billing_method="solar_split" count.
func (bs *BillingService) chargerIntervalKwh(buildingID int, filter chargerSessionFilter, start, end time.Time, onlySolarSplit bool) (map[time.Time]float64, time.Time, time.Time) {
	result := make(map[time.Time]float64)
	var firstSession, lastSession time.Time

	if filter.useChargerIDs && len(filter.rfidCards) > 0 {
		return bs.chargerIntervalKwhForCards(buildingID, filter.chargerIDs, filter.rfidCards, start, end, onlySolarSplit)
	}
	if !filter.useChargerIDs {
		// RFID only (tenant billing): split each charger's shared counter per card.
		// Reading only the tenant's own rows would bridge the counter across other
		// tenants' sessions on the same charger and bill their energy too.
		if len(filter.rfidCards) == 0 {
			return result, firstSession, lastSession
		}
		var ids []int
		if onlySolarSplit {
			ids = bs.solarSplitChargerIDsForBuilding(buildingID)
		} else {
			ids = bs.activeChargerIDsForBuilding(buildingID)
		}
		return bs.chargerIntervalKwhForCards(buildingID, ids, filter.rfidCards, start, end, onlySolarSplit)
	}

	// From here on: whole chargers (every card) selected by charger_id.
	if len(filter.chargerIDs) == 0 {
		return result, firstSession, lastSession
	}
	var args []interface{}
	ph := make([]string, len(filter.chargerIDs))
	for i, id := range filter.chargerIDs {
		ph[i] = "?"
		args = append(args, id)
	}
	where := "cs.charger_id IN (" + strings.Join(ph, ",") + ")"

	splitClause := ""
	if onlySolarSplit {
		splitClause = "AND COALESCE(c.billing_method, 'mode_based') = 'solar_split'"
	}

	query := fmt.Sprintf(`
		SELECT cs.charger_id, cs.session_time, cs.power_kwh, cs.state, c.connection_config
		FROM charger_sessions cs
		JOIN chargers c ON cs.charger_id = c.id
		WHERE c.building_id = ? AND c.is_active = 1 %s AND %s
		AND cs.session_time >= ? AND cs.session_time <= ?
		ORDER BY cs.charger_id, cs.session_time ASC
	`, splitClause, where)

	qArgs := append([]interface{}{buildingID}, args...)
	qArgs = append(qArgs, start, end)

	rows, err := bs.db.Query(query, qArgs...)
	if err != nil {
		log.Printf("  [SOLAR-SPLIT] ERROR querying charger intervals: %v", err)
		return result, firstSession, lastSession
	}
	defer rows.Close()

	type sess struct {
		t     time.Time
		power float64
		state string
	}
	byCharger := make(map[int][]sess)
	idleByCharger := make(map[int]string)
	for rows.Next() {
		var id int
		var t time.Time
		var power float64
		var state, connConfigJSON string
		if err := rows.Scan(&id, &t, &power, &state, &connConfigJSON); err != nil {
			continue
		}
		if _, ok := idleByCharger[id]; !ok {
			idleByCharger[id] = "50"
			var cc map[string]interface{}
			if json.Unmarshal([]byte(connConfigJSON), &cc) == nil {
				idleByCharger[id] = getConfigString(cc, "state_idle", "50")
			}
		}
		byCharger[id] = append(byCharger[id], sess{t, power, state})
	}

	for id, sessions := range byCharger {
		stateIdle := idleByCharger[id]
		var prevPower, firstBillable, lastBillable float64
		var hasPrev, genuineReset, inDip bool
		var preDipHigh float64
		perInterval := make(map[time.Time]float64)

		for _, s := range sessions {
			if s.state == stateIdle {
				continue
			}
			if firstSession.IsZero() || s.t.Before(firstSession) {
				firstSession = s.t
			}
			if s.t.After(lastSession) {
				lastSession = s.t
			}
			if !hasPrev {
				prevPower = s.power
				firstBillable = s.power
				lastBillable = s.power
				hasPrev = true
				continue
			}
			lastBillable = s.power
			delta := s.power - prevPower
			if delta < 0 {
				// Counter dropped (reset/glitch). Re-baseline at the low value and keep
				// crediting the climb to its real intervals; remember the pre-dip high.
				if !inDip {
					preDipHigh = prevPower
					inDip = true
				}
				genuineReset = true
				prevPower = s.power
				continue
			}
			// Recovery to the pre-dip track — phantom catch-up, not real energy.
			if inDip && s.power >= preDipHigh-0.001 {
				inDip = false
				prevPower = s.power
				continue
			}
			if delta > 0 {
				perInterval[floorTo15min(s.t)] += delta
			}
			prevPower = s.power
		}

		// Per-charger sanity cap: total cannot exceed (last − first) reading.
		// Skipped on a mid-period reset (negative bound), where that ceiling is
		// invalid — trust the per-interval delta sum instead of scaling to zero.
		if hasPrev && !genuineReset {
			var sum float64
			for _, v := range perInterval {
				sum += v
			}
			bound := lastBillable - firstBillable
			if bound >= 0 && sum > bound+0.001 && sum > 0 {
				factor := bound / sum
				for ts := range perInterval {
					perInterval[ts] *= factor
				}
			}
		}

		for ts, v := range perInterval {
			result[ts] += v
		}
	}

	return result, firstSession, lastSession
}

// chargerIntervalKwhForCards is chargerIntervalKwh for only some RFID cards on the
// listed chargers. Each charger's FULL reading sequence is walked (every card) so
// the shared counter is split per interval to the card charging in it; reading
// only the target card's rows would bridge the counter across other cards' runs
// and bill their energy too.
func (bs *BillingService) chargerIntervalKwhForCards(buildingID int, chargerIDs []int, cards []string, start, end time.Time, onlySolarSplit bool) (map[time.Time]float64, time.Time, time.Time) {
	result := make(map[time.Time]float64)
	var firstSession, lastSession time.Time
	if len(chargerIDs) == 0 || len(cards) == 0 {
		return result, firstSession, lastSession
	}
	target := map[string]bool{}
	for _, c := range cards {
		target[c] = true
	}

	ph := make([]string, len(chargerIDs))
	args := []interface{}{buildingID}
	for i, id := range chargerIDs {
		ph[i] = "?"
		args = append(args, id)
	}
	args = append(args, start, end)
	splitClause := ""
	if onlySolarSplit {
		splitClause = "AND COALESCE(c.billing_method, 'mode_based') = 'solar_split'"
	}
	rows, err := bs.db.Query(fmt.Sprintf(`
		SELECT cs.charger_id, COALESCE(cs.user_id,''), cs.session_time, cs.power_kwh,
		       COALESCE(cs.mode,''), COALESCE(cs.state,''), c.connection_config
		FROM charger_sessions cs
		JOIN chargers c ON cs.charger_id = c.id
		WHERE c.building_id = ? AND c.is_active = 1 %s AND cs.charger_id IN (%s)
		AND cs.session_time >= ? AND cs.session_time <= ?
		ORDER BY cs.charger_id, cs.session_time ASC
	`, splitClause, strings.Join(ph, ",")), args...)
	if err != nil {
		log.Printf("  [SOLAR-SPLIT] ERROR querying charger intervals for cards: %v", err)
		return result, firstSession, lastSession
	}
	defer rows.Close()

	per := map[int][]chargeReading{}
	idle := map[int]string{}
	for rows.Next() {
		var cid int
		var rd chargeReading
		var connConfigJSON string
		if err := rows.Scan(&cid, &rd.UserID, &rd.SessionTime, &rd.PowerKwh, &rd.Mode, &rd.State, &connConfigJSON); err != nil {
			continue
		}
		if _, ok := idle[cid]; !ok {
			idle[cid] = "50"
			var cc map[string]interface{}
			if json.Unmarshal([]byte(connConfigJSON), &cc) == nil {
				idle[cid] = getConfigString(cc, "state_idle", "50")
			}
		}
		per[cid] = append(per[cid], rd)
	}

	for cid, readings := range per {
		// Mode labels don't matter here: only the per-interval energy is used.
		for card, cc := range billableChargeByUser(readings, idle[cid], "", "") {
			if !target[card] {
				continue
			}
			for ts, v := range cc.intervals {
				result[ts] += v
			}
			if !cc.first.IsZero() && (firstSession.IsZero() || cc.first.Before(firstSession)) {
				firstSession = cc.first
			}
			if cc.last.After(lastSession) {
				lastSession = cc.last
			}
		}
	}
	return result, firstSession, lastSession
}

// buildingMeterIntervals returns, per 15-minute interval, the building's total
// apartment consumption and solar production (export energy). Used as the base for
// the charger solar split.
func (bs *BillingService) buildingMeterIntervals(buildingID int, start, end time.Time) (apt, solar, batCharge, batDischarge map[time.Time]float64) {
	apt = make(map[time.Time]float64)
	solar = make(map[time.Time]float64)
	batCharge = make(map[time.Time]float64)
	batDischarge = make(map[time.Time]float64)

	mainRegSolar := bs.mainRegisterSolarMeters(buildingID)

	rows, err := bs.db.Query(`
		SELECT m.id, m.meter_type, mr.reading_time, mr.consumption_kwh, mr.consumption_export
		FROM meter_readings mr
		JOIN meters m ON mr.meter_id = m.id
		WHERE m.building_id = ?
		AND m.meter_type IN ('apartment_meter', 'solar_meter', 'battery_meter')
		AND mr.reading_time >= ? AND mr.reading_time <= ?
	`, buildingID, start, end)
	if err != nil {
		log.Printf("  [SOLAR-SPLIT] ERROR querying building meter intervals: %v", err)
		return apt, solar, batCharge, batDischarge
	}
	defer rows.Close()

	for rows.Next() {
		var mid int
		var mtype string
		var t time.Time
		var cons, exportE float64
		if err := rows.Scan(&mid, &mtype, &t, &cons, &exportE); err != nil {
			continue
		}
		ts := floorTo15min(t)
		switch mtype {
		case "apartment_meter":
			apt[ts] += cons
		case "solar_meter":
			// Production is normally in export, but some meters use the main register.
			if mainRegSolar[mid] {
				solar[ts] += cons
			} else {
				solar[ts] += exportE
			}
		case "battery_meter":
			// import column = discharge, export column = charge.
			batDischarge[ts] += cons
			batCharge[ts] += exportE
		}
	}
	return apt, solar, batCharge, batDischarge
}

// calculateChargingSolarSplit bills the selected solar-split chargers by giving them a
// proportional share of the building's solar production, exactly like apartment meters.
// Per interval the consumption pool is (apartment consumption + ALL solar-split chargers
// in the building); the selected chargers receive solar in proportion to their share of
// that pool, and the remainder is grid energy. The pool here matches the one
// calculateZEVConsumption uses to dilute apartments, so solar is conserved.
//
// Returns the selected chargers' solar and grid kWh plus the first/last session time.
func (bs *BillingService) calculateChargingSolarSplit(buildingID int, target chargerSessionFilter, start, end time.Time) (solar, battery, grid float64, firstSession, lastSession time.Time) {
	targetIntervals, fS, lS := bs.chargerIntervalKwh(buildingID, target, start, end, true)
	firstSession, lastSession = fS, lS
	if len(targetIntervals) == 0 {
		return 0, 0, 0, firstSession, lastSession
	}

	aptIntervals, solarIntervals, batChargeIntervals, batDischargeIntervals := bs.buildingMeterIntervals(buildingID, start, end)
	var poolCharger map[time.Time]float64
	if allSplit := bs.solarSplitChargerIDsForBuilding(buildingID); len(allSplit) > 0 {
		poolCharger, _, _ = bs.chargerIntervalKwh(buildingID, chargerSessionFilter{
			useChargerIDs: true,
			chargerIDs:    allSplit,
		}, start, end, true)
	}

	// "total" solar-split mode uses the building's true total consumption as the
	// pool denominator instead of (apartments + chargers).
	var totalIntervals map[time.Time]float64
	if bs.solarSplitMode(buildingID) == "total" {
		totalIntervals = bs.buildingTotalConsumptionIntervals(buildingID, start, end)
	}

	for ts, tKwh := range targetIntervals {
		if tKwh <= 0 {
			continue
		}
		poolCh := poolCharger[ts]
		// A target subset (RFID-filtered) must never exceed the pool's charger total
		// for the same interval (delta baselines can differ slightly).
		if tKwh > poolCh {
			poolCh = tKwh
		}
		pool := aptIntervals[ts] + poolCh
		// In total mode, raise the denominator to true building consumption (never
		// below the metered pool, and never below this charger's own draw).
		if tot, ok := totalIntervals[ts]; ok && tot > pool {
			pool = tot
		}
		if pool < tKwh {
			pool = tKwh
		}

		// Same three-tier split as apartments: solar → battery → grid, with the
		// charger's consumption competing in the building pool. Reuses the shared
		// helper so the convention is identical everywhere.
		s, b, g := SplitSolarBatteryGrid(tKwh, pool, solarIntervals[ts], batChargeIntervals[ts], batDischargeIntervals[ts])
		solar += s
		battery += b
		grid += g
	}

	log.Printf("  [SOLAR-SPLIT] Building %d: target solar=%.3f kWh, battery=%.3f kWh, grid=%.3f kWh", buildingID, solar, battery, grid)
	return solar, battery, grid, firstSession, lastSession
}

// modeBasedChargerIDsForBuilding returns active chargers in the building that are NOT
// billed via the solar split (i.e. classic charge-mode billing).
func (bs *BillingService) modeBasedChargerIDsForBuilding(buildingID int) []int {
	rows, err := bs.db.Query(`
		SELECT id FROM chargers
		WHERE building_id = ? AND is_active = 1 AND COALESCE(billing_method, 'mode_based') NOT IN ('solar_split', 'pvision_mode')
	`, buildingID)
	if err != nil {
		log.Printf("  [CHARGING] ERROR querying mode-based chargers for building %d: %v", buildingID, err)
		return nil
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// chargerBillingMethod returns the billing_method for a single charger ("mode_based"
// or "solar_split"), defaulting to "mode_based".
func (bs *BillingService) chargerBillingMethod(chargerID int) string {
	var method sql.NullString
	if err := bs.db.QueryRow(`SELECT billing_method FROM chargers WHERE id = ?`, chargerID).Scan(&method); err != nil {
		return "mode_based"
	}
	if method.Valid && (method.String == "solar_split" || method.String == BillingMethodPVisionMode) {
		return method.String
	}
	return "mode_based"
}

// cleanRfidList splits and trims a comma-separated RFID string.
func cleanRfidList(rfidCards string) []string {
	var out []string
	for _, r := range strings.Split(rfidCards, ",") {
		if c := strings.TrimSpace(r); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// chargingSeg holds per-price-segment charging energy split across both billing methods.
type chargingSeg struct {
	seg              PriceSegment
	segStart, segEnd time.Time
	modeNormal       float64 // mode-based "solar mode" kWh  (CarChargingNormalPrice)
	modePriority     float64 // mode-based "priority mode" kWh (CarChargingPriorityPrice)
	splitSolar       float64 // solar-split solar kWh          (CarChargingNormalPrice)
	splitBattery     float64 // solar-split battery kWh        (BatteryChargingPrice)
	splitGrid        float64 // solar-split grid kWh           (CarChargingPriorityPrice)
	pvSolar          float64 // pvision_mode "Nur Sonne" kWh   (CarChargingNormalPrice)
	pvBattery        float64 // pvision_mode "Sonne + Akku" kWh (BatteryChargingPrice)
	pvPriority       float64 // pvision_mode "Jetzt laden" kWh (CarChargingPriorityPrice)
}

// chargingCounterResetDetected reports whether any charger counter relevant to this
// invoice went backwards within the period (a reset/glitch). Billing holds through
// such dips rather than re-baselining, which is correct for the common transient-glitch
// case but can under-count a genuine reset — so the invoice is flagged for a fairness
// review instead of trusting the number silently. Selection mirrors computeCharging:
// by charger_id for building/charger scope, by RFID otherwise.
func (bs *BillingService) chargingCounterResetDetected(buildingID int, scope BillingScope, rfids string, start, end time.Time) bool {
	var where string
	var args []interface{}
	switch {
	case scope.Mode == BillingModeCharger && scope.ChargerID != nil:
		where = "cs.charger_id = ?"
		args = append(args, *scope.ChargerID)
	case scope.Mode == BillingModeBuilding:
		where = "c.building_id = ?"
		args = append(args, buildingID)
	default:
		rfidList := cleanRfidList(rfids)
		if len(rfidList) == 0 {
			return false
		}
		ph := make([]string, len(rfidList))
		for i, r := range rfidList {
			ph[i] = "?"
			args = append(args, r)
		}
		where = "cs.user_id IN (" + strings.Join(ph, ",") + ")"
	}
	args = append(args, start, end)

	rows, err := bs.db.Query(fmt.Sprintf(`
		SELECT cs.charger_id, cs.session_time, cs.power_kwh, cs.state, c.connection_config
		FROM charger_sessions cs
		JOIN chargers c ON c.id = cs.charger_id
		WHERE %s AND cs.session_time >= ? AND cs.session_time <= ?
		ORDER BY cs.charger_id, cs.session_time
	`, where), args...)
	if err != nil {
		log.Printf("  [CHARGING] reset-detector query failed: %v", err)
		return false
	}
	defer rows.Close()

	// Mirror chargerIntervalKwh: skip idle sessions and tolerate transient dips
	// that recover (sensor glitches → phantom catch-up, no energy lost). Only a
	// drop that NEVER climbs back to the pre-dip high under-counts billing and is
	// worth a human review, so that's the only case we flag. This avoids false
	// alarms from idle/zero snapshots and one-off glitches.
	type sess struct {
		power float64
		state string
	}
	byCharger := make(map[int][]sess)
	idleByCharger := make(map[int]string)
	for rows.Next() {
		var cid int
		var t time.Time
		var p float64
		var state, connConfigJSON string
		if err := rows.Scan(&cid, &t, &p, &state, &connConfigJSON); err != nil {
			continue
		}
		if _, ok := idleByCharger[cid]; !ok {
			idleByCharger[cid] = "50"
			var cc map[string]interface{}
			if json.Unmarshal([]byte(connConfigJSON), &cc) == nil {
				idleByCharger[cid] = getConfigString(cc, "state_idle", "50")
			}
		}
		byCharger[cid] = append(byCharger[cid], sess{p, state})
	}

	for cid, sessions := range byCharger {
		stateIdle := idleByCharger[cid]
		var prevPower, preDipHigh float64
		var hasPrev, inDip bool
		for _, s := range sessions {
			if s.state == stateIdle {
				continue
			}
			if !hasPrev {
				prevPower = s.power
				hasPrev = true
				continue
			}
			if s.power < prevPower-0.5 {
				if !inDip {
					preDipHigh = prevPower
					inDip = true
				}
			} else if inDip && s.power >= preDipHigh-0.001 {
				inDip = false // recovered to the pre-dip track — transient glitch
			}
			prevPower = s.power
		}
		if inDip {
			return true // counter dropped and never recovered → genuine reset
		}
	}
	return false
}

// computeCharging gathers charging energy per price segment for the given selection,
// keeping mode-based and solar-split chargers separate so each is priced correctly.
// scopeMode is "" / BillingModeApartments (RFID), BillingModeBuilding (all chargers),
// or BillingModeCharger (the single singleChargerID).
func (bs *BillingService) computeCharging(buildingID int, scopeMode, rfids string, singleChargerID int, segments []PriceSegment, start, end time.Time) ([]chargingSeg, time.Time, time.Time) {
	var segs []chargingSeg
	var firstOverall, lastOverall time.Time
	merge := func(fS, lS time.Time) {
		if !fS.IsZero() && (firstOverall.IsZero() || fS.Before(firstOverall)) {
			firstOverall = fS
		}
		if !lS.IsZero() && (lastOverall.IsZero() || lS.After(lastOverall)) {
			lastOverall = lS
		}
	}

	for _, seg := range segments {
		segStart, segEnd, ok := clipToSegment(seg, start, end)
		if !ok {
			continue
		}
		cs := chargingSeg{seg: seg, segStart: segStart, segEnd: segEnd}

		switch scopeMode {
		case BillingModeBuilding:
			if modeIDs := bs.modeBasedChargerIDsForBuilding(buildingID); len(modeIDs) > 0 {
				nC, pC, fS, lS := bs.calculateChargingForChargers(buildingID, modeIDs, segStart, segEnd)
				cs.modeNormal, cs.modePriority = nC, pC
				merge(fS, lS)
			}
			if splitIDs := bs.solarSplitChargerIDsForBuilding(buildingID); len(splitIDs) > 0 {
				sol, bat, grd, fS, lS := bs.calculateChargingSolarSplit(buildingID, chargerSessionFilter{useChargerIDs: true, chargerIDs: splitIDs}, segStart, segEnd)
				cs.splitSolar, cs.splitBattery, cs.splitGrid = sol, bat, grd
				merge(fS, lS)
			}
			if pvIDs := bs.pvisionModeChargerIDsForBuilding(buildingID); len(pvIDs) > 0 {
				sol, bat, pri, fS, lS := bs.calculateChargingPVisionMode(buildingID, chargerSessionFilter{useChargerIDs: true, chargerIDs: pvIDs}, segStart, segEnd)
				cs.pvSolar, cs.pvBattery, cs.pvPriority = sol, bat, pri
				merge(fS, lS)
			}

		case BillingModeCharger:
			// When the recipient has RFID cards, bill only their sessions on this
			// charger (e.g. the company car's card), not everyone who charged there.
			// Without cards the whole charger is billed, as before.
			cards := cleanRfidList(rfids)
			filter := chargerSessionFilter{useChargerIDs: true, chargerIDs: []int{singleChargerID}, rfidCards: cards}
			if bs.chargerBillingMethod(singleChargerID) == BillingMethodPVisionMode {
				sol, bat, pri, fS, lS := bs.calculateChargingPVisionMode(buildingID, filter, segStart, segEnd)
				cs.pvSolar, cs.pvBattery, cs.pvPriority = sol, bat, pri
				merge(fS, lS)
			} else if bs.chargerBillingMethod(singleChargerID) == "solar_split" {
				sol, bat, grd, fS, lS := bs.calculateChargingSolarSplit(buildingID, filter, segStart, segEnd)
				cs.splitSolar, cs.splitBattery, cs.splitGrid = sol, bat, grd
				merge(fS, lS)
			} else if len(cards) > 0 {
				nC, pC, fS, lS := bs.calculateChargingConsumptionScoped(buildingID, rfids, singleChargerID, segStart, segEnd)
				cs.modeNormal, cs.modePriority = nC, pC
				merge(fS, lS)
			} else {
				nC, pC, fS, lS := bs.calculateChargingForChargers(buildingID, []int{singleChargerID}, segStart, segEnd)
				cs.modeNormal, cs.modePriority = nC, pC
				merge(fS, lS)
			}

		default: // apartment / RFID flow
			// Mode-based path (already excludes solar-split chargers internally).
			nC, pC, fS, lS := bs.calculateChargingConsumption(buildingID, rfids, segStart, segEnd)
			cs.modeNormal, cs.modePriority = nC, pC
			merge(fS, lS)
			// Solar-split chargers attributed to this user's RFID cards.
			if rfidList := cleanRfidList(rfids); len(rfidList) > 0 {
				sol, bat, grd, fS2, lS2 := bs.calculateChargingSolarSplit(buildingID, chargerSessionFilter{rfidCards: rfidList}, segStart, segEnd)
				cs.splitSolar, cs.splitBattery, cs.splitGrid = sol, bat, grd
				merge(fS2, lS2)
				psol, pbat, ppri, fS3, lS3 := bs.calculateChargingPVisionMode(buildingID, chargerSessionFilter{rfidCards: rfidList}, segStart, segEnd)
				cs.pvSolar, cs.pvBattery, cs.pvPriority = psol, pbat, ppri
				merge(fS3, lS3)
			}
		}

		segs = append(segs, cs)
	}
	return segs, firstOverall, lastOverall
}

// appendChargingItems renders the car-charging invoice section (header, session-period
// line, and per-segment line items for both billing methods) into items, returning the
// added cost. Mode-based: SolarMode @ normal price, PriorityMode @ priority price.
// Solar-split: SolarCharging @ normal price, GridCharging @ priority price.
func appendChargingItems(items *[]models.InvoiceItem, segs []chargingSeg, firstSession, lastSession time.Time, multiSeg bool, tr InvoiceTranslations, header string) float64 {
	var grand float64
	for _, cs := range segs {
		grand += cs.modeNormal + cs.modePriority + cs.splitSolar + cs.splitBattery + cs.splitGrid + cs.pvSolar + cs.pvBattery + cs.pvPriority
	}
	if grand <= 0 {
		return 0
	}

	*items = append(*items, models.InvoiceItem{ItemType: "separator"})
	*items = append(*items, models.InvoiceItem{Description: header, ItemType: "charging_header"})
	if !firstSession.IsZero() && !lastSession.IsZero() {
		*items = append(*items, models.InvoiceItem{
			Description: fmt.Sprintf("%s: %s - %s | %s: %.3f kWh",
				tr.Period, firstSession.Format("02.01 15:04"), lastSession.Format("02.01 15:04"), tr.Total, grand),
			Quantity: grand,
			ItemType: "charging_session_compact",
		})
		*items = append(*items, models.InvoiceItem{ItemType: "separator"})
	}

	var cost float64
	add := func(label, suffix string, kwh, price float64, currency, itemType string) {
		c := kwh * price
		cost += c
		*items = append(*items, models.InvoiceItem{
			Description: fmt.Sprintf("%s%s: %.3f kWh × %.3f %s/kWh", label, suffix, kwh, price, currency),
			Quantity:    kwh,
			UnitPrice:   price,
			TotalPrice:  c,
			ItemType:    itemType,
		})
	}

	for _, cs := range segs {
		suffix := segmentSuffix(PriceSegment{Start: cs.segStart, End: cs.segEnd}, multiSeg)
		s := cs.seg.Settings
		if cs.modeNormal > 0 {
			add(tr.SolarMode, suffix, cs.modeNormal, s.CarChargingNormalPrice, s.Currency, "car_charging_normal")
		}
		if cs.modePriority > 0 {
			add(tr.PriorityMode, suffix, cs.modePriority, s.CarChargingPriorityPrice, s.Currency, "car_charging_priority")
		}
		if cs.splitSolar > 0 {
			add(tr.SolarCharging, suffix, cs.splitSolar, s.CarChargingNormalPrice, s.Currency, "car_charging_normal")
		}
		if cs.splitBattery > 0 {
			add(tr.BatteryCharging, suffix, cs.splitBattery, s.BatteryChargingPrice, s.Currency, "car_charging_battery")
		}
		if cs.splitGrid > 0 {
			add(tr.GridCharging, suffix, cs.splitGrid, s.CarChargingPriorityPrice, s.Currency, "car_charging_priority")
		}
		if cs.pvSolar > 0 {
			add(tr.SolarMode, suffix, cs.pvSolar, s.CarChargingNormalPrice, s.Currency, "car_charging_normal")
		}
		if cs.pvBattery > 0 {
			add(tr.BatteryCharging, suffix, cs.pvBattery, s.BatteryChargingPrice, s.Currency, "car_charging_battery")
		}
		if cs.pvPriority > 0 {
			add(tr.PriorityMode, suffix, cs.pvPriority, s.CarChargingPriorityPrice, s.Currency, "car_charging_priority")
		}
	}
	return cost
}

// generateChargerOnlyInvoice produces an invoice that contains ONLY the consumption of the specified charger,
// optionally including selected custom items. Used by BillingModeCharger.
func (bs *BillingService) generateChargerOnlyInvoice(userPeriod UserPeriod, buildingID, chargerID int, fullStart, fullEnd time.Time, segments []PriceSegment, customItemIDs []int) (*models.Invoice, error) {
	if len(segments) == 0 {
		return nil, fmt.Errorf("no price segments supplied")
	}
	primary := segments[0].Settings
	multiSeg := len(segments) > 1

	tr := GetTranslations(userPeriod.Language)

	var chargerName string
	var chargerBuildingID int
	err := bs.db.QueryRow(`SELECT name, building_id FROM chargers WHERE id = ? AND is_active = 1`, chargerID).Scan(&chargerName, &chargerBuildingID)
	if err != nil {
		return nil, fmt.Errorf("charger %d not found or inactive: %v", chargerID, err)
	}
	if chargerBuildingID != buildingID {
		return nil, fmt.Errorf("charger %d does not belong to building %d", chargerID, buildingID)
	}

	invoiceYear := fullStart.Year()
	// Stored period_end is the inclusive last billed day (for display). Billing math uses the exclusive [fullStart, fullEnd) window.
	displayEnd := fullEnd.AddDate(0, 0, -1)
	timestamp := time.Now().Format("20060102150405")
	invoiceNumber := fmt.Sprintf("INV-%d-%d-%d-CH%d-%s", invoiceYear, buildingID, userPeriod.UserID, chargerID, timestamp)

	totalAmount := 0.0
	items := []models.InvoiceItem{}

	start := userPeriod.BillingStart
	end := userPeriod.BillingEnd

	if userPeriod.ProrationFactor < 1.0 {
		items = append(items, models.InvoiceItem{
			Description: fmt.Sprintf("⚠️ %s: %s to %s (%.1f%% of billing period)",
				tr.PartialPeriod,
				start.Format("02.01.2006"),
				end.Format("02.01.2006"),
				userPeriod.ProrationFactor*100),
			ItemType: "proration_notice",
		})
		items = append(items, models.InvoiceItem{ItemType: "separator"})
	}

	// Compute charging per price segment (clipped to the user's billing period) so a
	// bill that spans a price change is priced correctly. Routes to the solar split
	// or mode-based billing based on this charger's billing_method.
	chargerID2 := chargerID
	// The recipient's RFID cards limit the bill to their own sessions on this charger.
	rfidCards := strings.Join(cleanRfidList(userPeriod.ChargerIDs), ",")
	if rfidCards != "" {
		log.Printf("  [CHARGER-ONLY] Charger %d: billing only RFID card(s) %s of %s %s", chargerID, rfidCards, userPeriod.FirstName, userPeriod.LastName)
	} else {
		log.Printf("  [CHARGER-ONLY] Charger %d: recipient has no RFID card, billing every session", chargerID)
	}
	chargingSegs, firstSessionOverall, lastSessionOverall := bs.computeCharging(buildingID, BillingModeCharger, rfidCards, chargerID, segments, start, end)
	log.Printf("  [CHARGER-ONLY] Charger %d (%s): %d segment(s)", chargerID, chargerName, len(chargingSegs))
	totalAmount += appendChargingItems(&items, chargingSegs, firstSessionOverall, lastSessionOverall, multiSeg, tr, fmt.Sprintf("%s: %s", tr.CarCharging, chargerName))
	if bs.chargingCounterResetDetected(buildingID, BillingScope{Mode: BillingModeCharger, ChargerID: &chargerID2}, "", start, end) {
		items = append(items, models.InvoiceItem{Description: tr.ChargerCounterResetWarning, ItemType: "charging_warning"})
	}

	if len(customItemIDs) > 0 {
		customItems, customCost, err := bs.getCustomLineItemsWithTranslations(buildingID, tr, userPeriod.ProrationFactor, fullStart, fullEnd, customItemIDs, totalAmount, primary.Currency)
		if err != nil {
			log.Printf("  [CHARGER-ONLY] WARN: custom items lookup failed: %v", err)
		} else if len(customItems) > 0 {
			items = append(items, customItems...)
			totalAmount += customCost
		}
	}

	// Resolve VAT (MwSt.) from the primary segment; gross becomes the stored total.
	netAmount, vatAmount, grossAmount := vatBreakdown(totalAmount, primary)
	totalAmount = grossAmount

	// SAFETY: never persist a 0.00 charger invoice (see generateUserInvoiceForPeriodWithOptionsAndScope).
	if grossAmount <= zeroBillEpsilon {
		if rfidCards != "" {
			return nil, fmt.Errorf("%s 0.00 invoice not created for %s %s: no charging sessions with RFID card(s) %s found for this charger in the period",
				primary.Currency, userPeriod.FirstName, userPeriod.LastName, rfidCards)
		}
		return nil, fmt.Errorf("%s 0.00 invoice not created for %s %s: no charging sessions found for this charger in the period",
			primary.Currency, userPeriod.FirstName, userPeriod.LastName)
	}

	invoiceID, err := bs.insertInvoiceWithItems(
		invoiceNumber, userPeriod.UserID, buildingID,
		fullStart.Format("2006-01-02"), displayEnd.Format("2006-01-02"),
		totalAmount, netAmount, vatAmount, primary.VATRate, primary.VATIncluded, primary.Currency,
		false, items,
	)
	if err != nil {
		return nil, err
	}

	return &models.Invoice{
		ID:            int(invoiceID),
		InvoiceNumber: invoiceNumber,
		UserID:        userPeriod.UserID,
		BuildingID:    buildingID,
		PeriodStart:   fullStart.Format("2006-01-02"),
		PeriodEnd:     displayEnd.Format("2006-01-02"),
		TotalAmount:   totalAmount,
		NetAmount:     netAmount,
		VATAmount:     vatAmount,
		VATRate:       primary.VATRate,
		VATIncluded:   primary.VATIncluded,
		Currency:      primary.Currency,
		Status:        "issued",
		Items:         items,
		GeneratedAt:   time.Now(),
	}, nil
}
