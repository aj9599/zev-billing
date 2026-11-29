package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/aj9599/zev-billing/backend/services/e3dc"
)

// E3DCCollector polls E3/DC Hauskraftwerk units and exposes their data to the
// rest of the system the same way the other collectors do.
//
// It serves two roles from a single poll loop:
//
//   - METERS (connection_type = "e3dc"): each meter selects one EMS "value"
//     (grid / pv / battery / home / wallbox). E3/DC reports instantaneous power
//     (Watts), not lifetime energy counters, so the collector integrates power
//     over time into a cumulative kWh value — exactly the model evcc uses. The
//     15-minute data cycle then reads that cumulative value via GetMeterReading
//     and stores it like any other meter, so interpolation and billing work
//     unchanged. Accumulators are seeded from the meter's last stored reading
//     so totals survive restarts.
//
//   - CHARGERS (connection_type = "e3dc_api"): the integrated wallbox. RSCP
//     exposes a real lifetime energy counter (Wh), so no integration is needed;
//     the collector snapshots the cumulative kWh into charger_sessions at every
//     15-minute boundary (state "3" while charging, "1" while idle), mirroring
//     the Zaptec collector. These chargers default to solar_split billing.
//
// Devices to the SAME physical E3/DC share one client/snapshot per poll (keyed
// by protocol+host+port+wallbox) to avoid opening redundant sockets.
type E3DCCollector struct {
	db       *sql.DB
	mu       sync.RWMutex
	clients  map[string]*e3dc.ClientHolder // device key -> shared client
	meters   map[int]*e3dcMeterState
	chargers map[int]*e3dcChargerState
	stopChan chan bool
	stopOnce sync.Once
	localTZ  *time.Location
}

// e3dcMeterState holds one meter's selector, config and energy integrator.
type e3dcMeterState struct {
	meterID  int
	name     string
	valueSel string // grid | pv | battery | home | wallbox
	cfg      e3dc.Config
	devKey   string

	seeded     bool
	importKwh  float64 // cumulative integrated import energy
	exportKwh  float64 // cumulative integrated export energy
	lastPoll   time.Time
	livePowerI float64 // last instantaneous import power (W)
	livePowerE float64 // last instantaneous export power (W)
	online     bool

	// device-level telemetry (same for every meter on this unit) — used for the
	// battery card: state of charge and charge/discharge direction.
	socPct        float64
	batteryPowerW float64 // + = discharging, - = charging (snapshot convention)
}

// e3dcChargerState holds one wallbox charger's config and live snapshot.
type e3dcChargerState struct {
	chargerID  int
	name       string
	cfg        e3dc.Config
	devKey     string
	totalKwh   float64
	solarKwh   float64
	sessionKwh float64 // current/last session charged energy (wallbox power meter)
	// Current/last session split from the E3/DC's own per-session counters
	// (WB_SESSION). solar = sun-charged share, grid = remainder. Retained until
	// the next session starts so a finished session can be shown as "last".
	sessionSolarKwh float64
	sessionGridKwh  float64
	powerKw         float64
	charging   bool
	connected  bool
	online     bool
	rfid       string // RFID of the card on the active session (for billing)
	lastUpdate time.Time
	lastWrite  time.Time // last 15-min boundary written

	// Device-sourced session history capture. The current session is upserted
	// into e3dc_session_history keyed by curSessionKey; once the session ends it
	// stops changing and the row is its final record. histBackfilled guards the
	// one-time reconstruction of older sessions from the 15-min rows.
	curSessionKey    string
	curSessionStart  time.Time
	lastHistTotal    float64
	lastHistCharging bool
	histBackfilled   bool

	// mode_based billing: classify each 15-min slot as solar or grid from the
	// E3/DC's own per-slot solar/total energy delta.
	billingMode  string // "solar_split" | "mode_based"
	prevTotalKwh float64
	prevSolarKwh float64
	prevSet      bool
}

func NewE3DCCollector(db *sql.DB) *E3DCCollector {
	tz, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		tz = time.UTC
	}
	return &E3DCCollector{
		db:       db,
		clients:  make(map[string]*e3dc.ClientHolder),
		meters:   make(map[int]*e3dcMeterState),
		chargers: make(map[int]*e3dcChargerState),
		stopChan: make(chan bool),
		localTZ:  tz,
	}
}

func (ec *E3DCCollector) Start() {
	log.Println("=== E3/DC Collector Starting ===")
	ec.reload()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	// Poll once immediately so live data is available without waiting 15s.
	ec.pollAll()

	for {
		select {
		case <-ticker.C:
			ec.pollAll()
		case <-ec.stopChan:
			log.Println("E3/DC Collector stopped")
			ec.closeAllClients()
			return
		}
	}
}

func (ec *E3DCCollector) Stop() {
	ec.stopOnce.Do(func() { close(ec.stopChan) })
}

func (ec *E3DCCollector) RestartConnections() {
	log.Println("Restarting E3/DC connections...")
	ec.closeAllClients()
	ec.mu.Lock()
	ec.clients = make(map[string]*e3dc.ClientHolder)
	// Keep meter accumulators? Reload reseeds from DB, so drop them cleanly.
	ec.meters = make(map[int]*e3dcMeterState)
	ec.chargers = make(map[int]*e3dcChargerState)
	ec.mu.Unlock()
	ec.reload()
}

func (ec *E3DCCollector) closeAllClients() {
	ec.mu.Lock()
	defer ec.mu.Unlock()
	for _, h := range ec.clients {
		h.Close()
	}
}

// deviceKey identifies a unique physical connection so meters/chargers on the
// same unit share one client.
func deviceKey(cfg e3dc.Config) string {
	return fmt.Sprintf("%s|%s|%d|wb%d", cfg.Protocol, cfg.Host, cfg.Port, cfg.WallboxIndex)
}

// reload reads all active e3dc meters and chargers from the DB and (re)builds
// the in-memory state maps and shared clients.
func (ec *E3DCCollector) reload() {
	// --- Meters ---
	mrows, err := ec.db.Query(`
		SELECT id, name, meter_type, connection_config
		FROM meters
		WHERE is_active = 1 AND connection_type = 'e3dc'
	`)
	if err != nil {
		log.Printf("ERROR: E3/DC reload meters: %v", err)
	} else {
		defer mrows.Close()
		for mrows.Next() {
			var id int
			var name, meterType, cfgJSON string
			if mrows.Scan(&id, &name, &meterType, &cfgJSON) != nil {
				continue
			}
			cfg, sel, perr := parseE3DCMeterConfig(cfgJSON, meterType)
			if perr != nil {
				log.Printf("ERROR: E3/DC meter '%s' config: %v", name, perr)
				continue
			}
			key := ec.ensureClient(cfg)
			st := &e3dcMeterState{meterID: id, name: name, valueSel: sel, cfg: cfg, devKey: key}
			ec.seedMeter(st)
			ec.mu.Lock()
			ec.meters[id] = st
			ec.mu.Unlock()
			log.Printf("E3/DC meter loaded: '%s' (%s via %s:%d, value=%s)", name, cfg.Protocol, cfg.Host, cfg.Port, sel)
		}
	}

	// --- Chargers ---
	crows, err := ec.db.Query(`
		SELECT id, name, connection_config, COALESCE(billing_method, 'solar_split')
		FROM chargers
		WHERE is_active = 1 AND connection_type = 'e3dc_api'
	`)
	if err != nil {
		log.Printf("ERROR: E3/DC reload chargers: %v", err)
	} else {
		defer crows.Close()
		for crows.Next() {
			var id int
			var name, cfgJSON, billingMethod string
			if crows.Scan(&id, &name, &cfgJSON, &billingMethod) != nil {
				continue
			}
			var cfg e3dc.Config
			if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
				log.Printf("ERROR: E3/DC charger '%s' config: %v", name, err)
				continue
			}
			if cfg.Protocol == "" {
				cfg.Protocol = e3dc.ProtocolRSCP
			}
			key := ec.ensureClient(cfg)
			st := &e3dcChargerState{chargerID: id, name: name, cfg: cfg, devKey: key, billingMode: billingMethod}
			ec.mu.Lock()
			ec.chargers[id] = st
			ec.mu.Unlock()
			// One-time reconstruction of older sessions from the 15-min rows (runs
			// before the first poll; no-op if device history already exists).
			ec.backfillCharger(st)
			log.Printf("E3/DC charger loaded: '%s' (wallbox %d via %s:%d)", name, cfg.WallboxIndex, cfg.Host, cfg.Port)
		}
	}
}

// ensureClient returns the device key, creating a shared client if needed.
func (ec *E3DCCollector) ensureClient(cfg e3dc.Config) string {
	key := deviceKey(cfg)
	ec.mu.Lock()
	defer ec.mu.Unlock()
	if _, ok := ec.clients[key]; !ok {
		ec.clients[key] = e3dc.NewClientHolder(cfg)
	}
	return key
}

// seedMeter primes the integrator with the meter's last stored cumulative
// reading so totals continue monotonically across restarts.
func (ec *E3DCCollector) seedMeter(st *e3dcMeterState) {
	var imp, exp sql.NullFloat64
	err := ec.db.QueryRow(`SELECT last_reading, last_reading_export FROM meters WHERE id = ?`, st.meterID).Scan(&imp, &exp)
	if err == nil {
		if imp.Valid {
			st.importKwh = imp.Float64
		}
		if exp.Valid {
			st.exportKwh = exp.Float64
		}
	}
	st.seeded = true
}

func (ec *E3DCCollector) pollAll() {
	defer logPanic("E3/DC poll")
	// Snapshot each unique device once, then fan the result out to every meter
	// and charger that references it.
	ec.mu.RLock()
	keys := make([]string, 0, len(ec.clients))
	for k := range ec.clients {
		keys = append(keys, k)
	}
	holders := make(map[string]*e3dc.ClientHolder, len(ec.clients))
	for k, h := range ec.clients {
		holders[k] = h
	}
	ec.mu.RUnlock()

	snaps := make(map[string]*e3dc.Snapshot, len(keys))
	for _, k := range keys {
		snap, err := holders[k].Read()
		if err != nil {
			log.Printf("E3/DC: read failed for device %s: %v", k, err)
			continue
		}
		snaps[k] = snap
	}

	now := time.Now()

	ec.mu.Lock()
	for _, st := range ec.meters {
		snap := snaps[st.devKey]
		ec.updateMeter(st, snap, now)
	}
	chargersToWrite := []*e3dcChargerState{}
	sessionUpserts := []*e3dcSessionUpsert{}
	for _, st := range ec.chargers {
		snap := snaps[st.devKey]
		if snap != nil {
			if up := ec.trackSession(st, snap, now); up != nil {
				sessionUpserts = append(sessionUpserts, up)
			}
		}
		if ec.updateCharger(st, snap, now) {
			chargersToWrite = append(chargersToWrite, st)
		}
	}
	ec.mu.Unlock()

	// Write 15-min charger snapshots + session-history rows outside the lock (DB I/O).
	for _, st := range chargersToWrite {
		ec.writeChargerBoundary(st)
	}
	for _, up := range sessionUpserts {
		ec.writeSessionHistory(up)
	}
}

// e3dcSessionUpsert is one completed/in-progress session to persist.
type e3dcSessionUpsert struct {
	chargerID int
	key       string
	start     time.Time
	end       time.Time
	total     float64
	solar     float64
	grid      float64
	rfid      string
}

// trackSession follows the device's current session (via WB_SESSION) and returns
// a row to upsert into e3dc_session_history when it changes. The session is keyed
// by the device session id (preferred) or its start time, so a new session yields
// a new row and the previous one is left as its final record. Caller holds ec.mu.
func (ec *E3DCCollector) trackSession(st *e3dcChargerState, snap *e3dc.Snapshot, now time.Time) *e3dcSessionUpsert {
	// A stable identity is required to dedupe; without one (older firmware) we
	// can't record device sessions and rely on the backfill instead.
	key := ""
	if snap.WallboxSessionID != 0 {
		key = fmt.Sprintf("id-%d", snap.WallboxSessionID)
	} else if !snap.WallboxSessionStartTime.IsZero() {
		key = fmt.Sprintf("st-%d", snap.WallboxSessionStartTime.Unix())
	}
	total := snap.WallboxSessionEnergyKWh
	if key == "" || total <= 0 {
		return nil
	}

	solar := snap.WallboxSessionSolarKWh
	if solar < 0 {
		solar = 0
	}
	if solar > total {
		solar = total
	}

	// New session: anchor its start (device time if present, else observed now).
	if key != st.curSessionKey {
		st.curSessionKey = key
		start := snap.WallboxSessionStartTime
		if start.IsZero() {
			start = now
		}
		st.curSessionStart = start
		st.lastHistTotal = -1 // force the first write for this session
	}

	end := snap.WallboxSessionEndTime
	if end.IsZero() || end.Before(st.curSessionStart) {
		end = now // still active (or no device end) → grows with each write
	}

	// Only write on a real change: new session, energy grew, or charging just
	// stopped (captures the final end time). Avoids rewriting an idle session.
	changed := total != st.lastHistTotal || (st.lastHistCharging && !snap.WallboxCharging)
	st.lastHistCharging = snap.WallboxCharging
	if !changed {
		return nil
	}
	st.lastHistTotal = total

	return &e3dcSessionUpsert{
		chargerID: st.chargerID,
		key:       key,
		start:     st.curSessionStart,
		end:       end,
		total:     total,
		solar:     solar,
		grid:      total - solar,
		rfid:      snap.WallboxRFID,
	}
}

// e3dcReconstructed is a charging session rebuilt from the 15-min rows.
type e3dcReconstructed struct {
	start time.Time
	end   time.Time
	total float64
	solar float64
	grid  float64
	rfid  string
}

// reconstructSessions rebuilds charging sessions for a charger from its 15-min
// charger_sessions rows: contiguous state='3' runs become sessions (broken on an
// idle slot or a change of RFID), with energy from the cumulative power_kwh delta
// and solar/grid summed from each slot's mode (only set for mode_based chargers).
// It always reads the full history so energy baselines are correct; callers
// filter by date range as needed.
func (ec *E3DCCollector) reconstructSessions(chargerID int) ([]e3dcReconstructed, error) {
	rows, err := ec.db.Query(`
		SELECT session_time, power_kwh, COALESCE(mode,''), COALESCE(state,''), COALESCE(user_id,'')
		FROM charger_sessions
		WHERE charger_id = ?
		ORDER BY session_time ASC
	`, chargerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type slot struct {
		t     time.Time
		total float64
		mode  string
		state string
		rfid  string
	}
	var slots []slot
	for rows.Next() {
		var s slot
		if rows.Scan(&s.t, &s.total, &s.mode, &s.state, &s.rfid) != nil {
			continue
		}
		slots = append(slots, s)
	}

	var out []e3dcReconstructed
	for i := 0; i < len(slots); {
		if slots[i].state != "3" {
			i++
			continue
		}
		j := i
		for j+1 < len(slots) && slots[j+1].state == "3" && slots[j+1].rfid == slots[i].rfid {
			j++
		}
		// power_kwh is cumulative; the run's energy is the delta from the slot
		// just before it started. Sum per-slot deltas into solar/grid by mode.
		base := slots[i].total
		if i > 0 {
			base = slots[i-1].total
		}
		var solar, grid float64
		prev := base
		for k := i; k <= j; k++ {
			d := slots[k].total - prev
			if d < 0 {
				d = 0
			}
			switch slots[k].mode {
			case "grid":
				grid += d
			case "solar":
				solar += d
			}
			prev = slots[k].total
		}
		total := slots[j].total - base
		if total < 0 {
			total = 0
		}
		if total > 0 {
			out = append(out, e3dcReconstructed{
				start: slots[i].t,
				end:   slots[j].t.Add(15 * time.Minute),
				total: total, solar: solar, grid: grid,
				rfid: slots[i].rfid,
			})
		}
		i = j + 1
	}
	return out, nil
}

// insertBackfillSession writes one reconstructed session (INSERT OR IGNORE, so it
// never overwrites an existing row). Returns true when a new row was inserted.
func (ec *E3DCCollector) insertBackfillSession(chargerID int, s e3dcReconstructed) bool {
	key := fmt.Sprintf("bf-%d", s.start.Unix())
	res, err := ec.db.Exec(`
		INSERT OR IGNORE INTO e3dc_session_history
			(charger_id, session_key, start_time, end_time, total_kwh, solar_kwh, grid_kwh, rfid, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'backfill')
	`, chargerID, key, s.start, s.end, s.total, s.solar, s.grid, s.rfid)
	if err != nil {
		log.Printf("E3/DC: backfill insert failed for charger %d: %v", chargerID, err)
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

// backfillCharger reconstructs past charging sessions into e3dc_session_history
// (source='backfill') once per charger. It is skipped entirely if any history
// already exists, so it never clobbers device-sourced rows. Per-session solar/
// grid is only available for mode_based chargers (which record a per-slot mode).
func (ec *E3DCCollector) backfillCharger(st *e3dcChargerState) {
	if st.histBackfilled {
		return
	}
	st.histBackfilled = true

	var existing int
	if err := ec.db.QueryRow(`SELECT COUNT(*) FROM e3dc_session_history WHERE charger_id = ?`, st.chargerID).Scan(&existing); err != nil {
		log.Printf("E3/DC: backfill check failed for charger %d: %v", st.chargerID, err)
		return
	}
	if existing > 0 {
		return
	}

	sessions, err := ec.reconstructSessions(st.chargerID)
	if err != nil {
		log.Printf("E3/DC: backfill query failed for charger %d: %v", st.chargerID, err)
		return
	}
	count := 0
	for _, s := range sessions {
		if ec.insertBackfillSession(st.chargerID, s) {
			count++
		}
	}
	if count > 0 {
		log.Printf("E3/DC: backfilled %d session(s) for charger %d from 15-min rows", count, st.chargerID)
	}
}

// RescanBackfill rebuilds the reconstructed (source='backfill') history for a
// charger within [from, to). It is deliberately conservative so it can never
// destroy good data:
//   - device-captured rows (source='device') are NEVER deleted or modified;
//   - only backfill rows whose start falls inside the window are removed, then
//     re-reconstructed from the 15-min rows;
//   - a reconstructed session overlapping any device session is skipped, so we
//     never duplicate a session the wallbox already recorded accurately.
//
// RFID is only recovered where the underlying 15-min rows actually have it;
// periods recorded before RFID reading worked stay without a card.
func (ec *E3DCCollector) RescanBackfill(chargerID int, from, to time.Time) (deleted int, inserted int, err error) {
	res, err := ec.db.Exec(`
		DELETE FROM e3dc_session_history
		WHERE charger_id = ? AND source = 'backfill' AND start_time >= ? AND start_time < ?
	`, chargerID, from, to)
	if err != nil {
		return 0, 0, err
	}
	if d, e := res.RowsAffected(); e == nil {
		deleted = int(d)
	}

	// Device sessions overlapping the window — reconstructed sessions that clash
	// with these are skipped (the device row is authoritative).
	type span struct{ start, end time.Time }
	var devSpans []span
	if drows, derr := ec.db.Query(`
		SELECT start_time, end_time FROM e3dc_session_history
		WHERE charger_id = ? AND source = 'device'
	`, chargerID); derr == nil {
		for drows.Next() {
			var sp span
			if drows.Scan(&sp.start, &sp.end) == nil {
				devSpans = append(devSpans, sp)
			}
		}
		drows.Close()
	}

	sessions, err := ec.reconstructSessions(chargerID)
	if err != nil {
		return deleted, 0, err
	}

	// Repair device rows whose start_time is implausible (a garbage wallbox
	// timestamp persisted before the plausibility guard existed): re-anchor the
	// start from the matching reconstructed run so the date shows and the
	// [start,end) assignment window is valid again. Uses end_time (which is
	// reliable) to place the row in the window; never touches energy or rfid.
	repaired := ec.repairDeviceStarts(chargerID, from, to, sessions)

	for _, s := range sessions {
		if s.start.Before(from) || !s.start.Before(to) {
			continue // outside the requested window
		}
		overlap := false
		for _, sp := range devSpans {
			if !sp.end.IsZero() && s.start.Before(sp.end) && s.end.After(sp.start) {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		if ec.insertBackfillSession(chargerID, s) {
			inserted++
		}
	}
	log.Printf("E3/DC: rescan backfill charger %d [%s..%s): deleted=%d inserted=%d repaired=%d",
		chargerID, from.Format("2006-01-02"), to.Format("2006-01-02"), deleted, inserted, repaired)
	// Repaired starts count as changes so the caller reports work was done.
	return deleted, inserted + repaired, nil
}

// parseDBTime parses a timestamp string as stored by the SQLite driver, trying
// the RFC3339 and space-separated layouts. Returns ok=false when unparseable
// (e.g. a mis-scaled epoch stored with an astronomically large year).
func parseDBTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// repairDeviceStarts fixes device-captured history rows whose start_time is
// implausible, using end_time (reliable) to select rows in [from, to) and the
// reconstructed runs to recover the real start. A row is matched to the run
// whose end is closest to it (within 30 min) and, when both have one, whose RFID
// agrees. If no run matches, start_time falls back to end_time so the date at
// least renders and the assignment window is empty rather than inverted. Returns
// the number of rows repaired.
func (ec *E3DCCollector) repairDeviceStarts(chargerID int, from, to time.Time, runs []e3dcReconstructed) int {
	rows, err := ec.db.Query(`
		SELECT id, COALESCE(start_time,''), end_time, COALESCE(rfid,'')
		FROM e3dc_session_history
		WHERE charger_id = ? AND source = 'device'
	`, chargerID)
	if err != nil {
		log.Printf("E3/DC: repair query failed for charger %d: %v", chargerID, err)
		return 0
	}
	type broken struct {
		id   int
		end  time.Time
		rfid string
	}
	var todo []broken
	for rows.Next() {
		var id int
		var startStr, rfid string
		var end time.Time
		if rows.Scan(&id, &startStr, &end, &rfid) != nil {
			continue
		}
		if end.Before(from) || !end.Before(to) {
			continue // out of window (placed by its reliable end)
		}
		start, ok := parseDBTime(startStr)
		plausible := ok && start.Year() >= 2000 && start.Before(end)
		if plausible {
			continue // start is fine
		}
		todo = append(todo, broken{id: id, end: end, rfid: rfid})
	}
	rows.Close()

	repaired := 0
	for _, b := range todo {
		best := time.Time{}
		bestDiff := 31 * time.Minute
		for _, r := range runs {
			if b.rfid != "" && r.rfid != "" && b.rfid != r.rfid {
				continue
			}
			diff := r.end.Sub(b.end)
			if diff < 0 {
				diff = -diff
			}
			if diff < bestDiff {
				bestDiff = diff
				best = r.start
			}
		}
		if best.IsZero() {
			best = b.end // fallback: at least a valid, in-window date
		}
		if _, err := ec.db.Exec(`UPDATE e3dc_session_history SET start_time = ? WHERE id = ?`, best, b.id); err != nil {
			log.Printf("E3/DC: repair update failed for session %d: %v", b.id, err)
			continue
		}
		repaired++
	}
	return repaired
}

// writeSessionHistory upserts one device session. start_time is set only on
// insert; later polls update the end/energy/rfid in place.
func (ec *E3DCCollector) writeSessionHistory(s *e3dcSessionUpsert) {
	_, err := ec.db.Exec(`
		INSERT INTO e3dc_session_history
			(charger_id, session_key, start_time, end_time, total_kwh, solar_kwh, grid_kwh, rfid, source)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'device')
		ON CONFLICT(charger_id, session_key) DO UPDATE SET
			end_time  = excluded.end_time,
			total_kwh = excluded.total_kwh,
			solar_kwh = excluded.solar_kwh,
			grid_kwh  = excluded.grid_kwh,
			rfid      = excluded.rfid
	`, s.chargerID, s.key, s.start, s.end, s.total, s.solar, s.grid, s.rfid)
	if err != nil {
		log.Printf("E3/DC: failed to write session history (charger %d, %s): %v", s.chargerID, s.key, err)
	}
}

// updateMeter integrates the selected value's instantaneous power into the
// meter's cumulative energy. Caller holds ec.mu.
func (ec *E3DCCollector) updateMeter(st *e3dcMeterState, snap *e3dc.Snapshot, now time.Time) {
	if snap == nil {
		st.online = false
		st.livePowerI, st.livePowerE = 0, 0
		st.lastPoll = now
		return
	}
	importW, exportW := selectMeterPower(st.valueSel, snap)
	st.livePowerI, st.livePowerE = importW, exportW
	st.socPct = snap.BatterySoC
	st.batteryPowerW = snap.BatteryPowerW
	st.online = true

	if !st.lastPoll.IsZero() {
		dtHours := now.Sub(st.lastPoll).Hours()
		if dtHours > 0 && dtHours < 0.25 { // ignore long gaps (restart/stall)
			st.importKwh += importW * dtHours / 1000.0
			st.exportKwh += exportW * dtHours / 1000.0
		}
	}
	st.lastPoll = now
}

// updateCharger refreshes a wallbox charger's live snapshot and reports whether
// a 15-minute boundary write is due. Caller holds ec.mu.
func (ec *E3DCCollector) updateCharger(st *e3dcChargerState, snap *e3dc.Snapshot, now time.Time) bool {
	if snap == nil {
		st.online = false
		return false
	}
	st.online = true
	st.powerKw = snap.WallboxPowerW / 1000.0
	st.charging = snap.WallboxCharging
	st.connected = snap.WallboxConnected
	if snap.WallboxEnergyValid {
		st.totalKwh = snap.WallboxEnergyKWh
		st.solarKwh = snap.WallboxEnergySolarKWh
	}
	st.rfid = snap.WallboxRFID
	st.lastUpdate = now

	// Session charged energy: the wallbox's built-in power meter reports per-phase
	// energy for the current session (Wh), which it retains until the next session
	// starts. Their sum is the session total — verified to match the wallbox
	// display to the watt-hour. (WB_ENERGY_ALL is a separate cumulative counter
	// used for billing deltas; it is not the session value.)
	if snap.WallboxPMEnergyValid {
		st.sessionKwh = (snap.WallboxPMEnergyL1 + snap.WallboxPMEnergyL2 + snap.WallboxPMEnergyL3) / 1000.0
	}

	// Session solar/grid split from the E3/DC's own WB_SESSION counters (the same
	// accounting that mode_based billing uses). Only update when a session total
	// is present so a finished session keeps its last values until the next one
	// starts. Clamp so solar never exceeds the total.
	if snap.WallboxSessionEnergyKWh > 0 {
		solar := snap.WallboxSessionSolarKWh
		if solar < 0 {
			solar = 0
		}
		if solar > snap.WallboxSessionEnergyKWh {
			solar = snap.WallboxSessionEnergyKWh
		}
		st.sessionSolarKwh = solar
		st.sessionGridKwh = snap.WallboxSessionEnergyKWh - solar
	}

	boundary := ec.alignTo15(now.In(ec.localTZ))
	if st.lastWrite.Equal(boundary) {
		return false
	}
	// Only write within 2 minutes of the boundary so we land on clean slots.
	if now.In(ec.localTZ).Sub(boundary) > 2*time.Minute {
		return false
	}
	st.lastWrite = boundary
	return true
}

func (ec *E3DCCollector) writeChargerBoundary(st *e3dcChargerState) {
	ec.mu.Lock()
	total := st.totalKwh
	solar := st.solarKwh
	charging := st.charging
	boundary := st.lastWrite
	name := st.name
	id := st.chargerID
	rfid := st.rfid

	// Mode for this slot. For solar_split billing the mode is ignored (record
	// "normal" for visibility). For mode_based billing we classify the slot from
	// the E3/DC's own solar vs total energy delta since the last write: if at
	// least half of the energy charged in this slot came from solar, it's billed
	// at the (cheaper) solar/normal rate, otherwise the (dearer) grid/priority
	// rate. Config mode_normal="solar" / mode_priority="grid" make billing match.
	mode := "normal"
	if st.billingMode == "mode_based" {
		mode = "solar"
		if st.prevSet {
			totalDelta := total - st.prevTotalKwh
			solarDelta := solar - st.prevSolarKwh
			if solarDelta < 0 {
				solarDelta = 0
			}
			if totalDelta > 0 && solarDelta < 0.5*totalDelta {
				mode = "grid"
			}
		}
		st.prevTotalKwh = total
		st.prevSolarKwh = solar
		st.prevSet = true
	}
	ec.mu.Unlock()

	state := "1" // idle / not charging
	if charging {
		state = "3"
	}

	// user_id = the RFID of the card on the active session, so billing can
	// attribute the energy to the right tenant (empty when no card / idle).
	_, err := ec.db.Exec(`
		INSERT INTO charger_sessions (charger_id, user_id, session_time, power_kwh, mode, state)
		VALUES (?, ?, ?, ?, ?, ?)
	`, id, rfid, boundary, total, mode, state)
	if err != nil {
		log.Printf("E3/DC: failed to write charger '%s' boundary: %v", name, err)
		return
	}
	log.Printf("E3/DC: [%s] ⏱ %s: Total=%.3f kWh, State=%s", name, boundary.Format("15:04"), total, state)
}

// alignTo15 rounds down to the previous 15-minute boundary in local time.
func (ec *E3DCCollector) alignTo15(t time.Time) time.Time {
	r := (t.Minute() / 15) * 15
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), r, 0, 0, t.Location())
}

// ---- Public API used by DataCollector / handlers ----

// GetMeterReading returns the cumulative integrated (import, export) energy in
// kWh for an E3/DC meter. ok=false if the meter is unknown.
func (ec *E3DCCollector) GetMeterReading(meterID int) (float64, float64, bool) {
	ec.mu.RLock()
	defer ec.mu.RUnlock()
	st, ok := ec.meters[meterID]
	if !ok {
		return 0, 0, false
	}
	return st.importKwh, st.exportKwh, true
}

// GetMeterLivePower returns the last instantaneous (import, export) power in
// Watts for an E3/DC meter.
func (ec *E3DCCollector) GetMeterLivePower(meterID int) (float64, float64, bool) {
	ec.mu.RLock()
	defer ec.mu.RUnlock()
	st, ok := ec.meters[meterID]
	if !ok || !st.online {
		return 0, 0, false
	}
	return st.livePowerI, st.livePowerE, true
}

// E3DCChargerData is the live wallbox snapshot for the UI.
type E3DCChargerData struct {
	ChargerName  string
	TotalEnergy        float64 // kWh, cumulative charged-energy counter
	SolarEnergy        float64 // kWh, solar-sourced share
	SessionEnergy      float64 // kWh, current/last session (wallbox power meter)
	SessionSolarEnergy float64 // kWh, solar share of current/last session
	SessionGridEnergy  float64 // kWh, grid share of current/last session
	Power_kW           float64
	IsOnline     bool
	IsCharging   bool
	IsConnected  bool
	RFID         string // card on the active session (to register against a tenant)
	Timestamp    time.Time
}

// GetChargerData returns the live snapshot for an E3/DC wallbox charger.
func (ec *E3DCCollector) GetChargerData(chargerID int) (*E3DCChargerData, bool) {
	ec.mu.RLock()
	defer ec.mu.RUnlock()
	st, ok := ec.chargers[chargerID]
	if !ok || st.lastUpdate.IsZero() || time.Since(st.lastUpdate) > 60*time.Second {
		return nil, false
	}
	return &E3DCChargerData{
		ChargerName:   st.name,
		TotalEnergy:        st.totalKwh,
		SolarEnergy:        st.solarKwh,
		SessionEnergy:      st.sessionKwh,
		SessionSolarEnergy: st.sessionSolarKwh,
		SessionGridEnergy:  st.sessionGridKwh,
		Power_kW:           st.powerKw,
		IsOnline:    st.online,
		IsCharging:  st.charging,
		IsConnected: st.connected,
		RFID:        st.rfid,
		Timestamp:   st.lastUpdate,
	}, true
}

func (ec *E3DCCollector) GetConnectionStatus() map[string]interface{} {
	ec.mu.RLock()
	defer ec.mu.RUnlock()
	meters := make(map[string]interface{})
	for id, st := range ec.meters {
		// battery_charging: true while charging, false while discharging, nil when
		// neither (idle) or this meter doesn't track the battery.
		var batteryCharging interface{}
		if st.valueSel == "battery" || st.valueSel == "bat" {
			if st.batteryPowerW < -10 {
				batteryCharging = true
			} else if st.batteryPowerW > 10 {
				batteryCharging = false
			}
		}
		meters[fmt.Sprintf("%d", id)] = map[string]interface{}{
			"meter_name":       st.name,
			"value":            st.valueSel,
			"protocol":         st.cfg.Protocol,
			"host":             fmt.Sprintf("%s:%d", st.cfg.Host, st.cfg.Port),
			"ip_address":       fmt.Sprintf("%s:%d", st.cfg.Host, st.cfg.Port),
			"is_online":        st.online,
			"is_connected":     st.online,
			"last_update":      st.lastPoll.Format(time.RFC3339),
			"import_kwh":       st.importKwh,
			"export_kwh":       st.exportKwh,
			"live_power_w":     st.livePowerI - st.livePowerE,
			"soc":              st.socPct,
			"battery_power_w":  st.batteryPowerW,
			"battery_charging": batteryCharging,
		}
	}
	chargers := make(map[string]interface{})
	for id, st := range ec.chargers {
		chargers[fmt.Sprintf("%d", id)] = map[string]interface{}{
			"charger_name": st.name,
			"protocol":     st.cfg.Protocol,
			"host":         fmt.Sprintf("%s:%d", st.cfg.Host, st.cfg.Port),
			"is_online":    st.online,
			"is_charging":  st.charging,
			"total_kwh":    st.totalKwh,
			"solar_kwh":    st.solarKwh,
			"power_kw":     st.powerKw,
			"rfid":         st.rfid,
		}
	}
	return map[string]interface{}{
		"e3dc_meter_connections":   meters,
		"e3dc_charger_connections": chargers,
	}
}

// ---- Config parsing helpers ----

// parseE3DCMeterConfig extracts the e3dc.Config plus the value selector from a
// meter's connection_config JSON. The selector normally lives in "e3dc_value",
// but it is now derived from the meter's billing type so the two can't
// contradict each other; the meterType argument is the fallback/source of truth
// (solar_meter→pv, battery_meter→battery, everything else→grid).
func parseE3DCMeterConfig(cfgJSON, meterType string) (e3dc.Config, string, error) {
	var cfg e3dc.Config
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
		return cfg, "", err
	}
	if cfg.Protocol == "" {
		cfg.Protocol = e3dc.ProtocolModbus
	}
	// Meter type is authoritative for the standard billing roles, so a meter
	// can never read a value that contradicts its type (and legacy rows
	// self-correct on the next poll).
	var sel string
	switch meterType {
	case "solar_meter":
		sel = "pv"
	case "battery_meter":
		sel = "battery"
	case "house_meter":
		sel = "home" // household consumption — monitoring only, never billed
	case "total_meter":
		sel = "grid"
	}
	if sel == "" {
		// Unmapped type (e.g. apartment/legacy) — fall back to the stored value.
		var extra struct {
			Value string `json:"e3dc_value"`
		}
		_ = json.Unmarshal([]byte(cfgJSON), &extra)
		sel = strings.ToLower(strings.TrimSpace(extra.Value))
		if sel == "" {
			sel = "grid"
		}
	}
	return cfg, sel, nil
}

// selectMeterPower maps a snapshot to (importW, exportW) for the chosen value.
//
//	grid     – import = power drawn from grid, export = power fed to grid
//	pv       – export = PV production (so a solar_meter reads it), import = 0
//	battery  – import = discharge (energy leaving battery), export = charge
//	home     – import = household consumption, export = 0
//	wallbox  – import = wallbox charge power, export = 0
func selectMeterPower(sel string, snap *e3dc.Snapshot) (float64, float64) {
	switch sel {
	case "pv", "solar":
		return 0, posPart(snap.PVPowerW)
	case "battery", "bat":
		// BatteryPowerW: positive = discharging, negative = charging.
		return posPart(snap.BatteryPowerW), posPart(-snap.BatteryPowerW)
	case "home", "house", "consumption":
		return posPart(snap.HomePowerW), 0
	case "wallbox", "wb", "charger":
		return posPart(snap.WallboxPowerW), 0
	case "grid":
		fallthrough
	default:
		// GridPowerW: positive = import, negative = export.
		return posPart(snap.GridPowerW), posPart(-snap.GridPowerW)
	}
}

func posPart(v float64) float64 {
	if v > 0 {
		return v
	}
	return 0
}
