package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aj9599/zev-billing/backend/models"
)

const (
	deviceControlInterval = 15 * time.Second
	deviceSwitchDebounce  = 10 * time.Second // a desired change must persist into the next tick
)

// deviceRuntime is the in-memory control state for one device. Guarded by
// DeviceController.mu.
type deviceRuntime struct {
	lastKnownOn      bool
	lastSwitchAt     time.Time
	candidateDesired bool
	candidateSince   time.Time

	// commandedOn is the last on/off state the controller itself drove the device
	// to. baselineSet becomes true once we have a trustworthy reference (first
	// known read or first command). Together they let us tell an externally-made
	// change (Loxone UI, Shelly app, physical switch) apart from our own, so a
	// manual switch-on isn't immediately undone by solar control.
	commandedOn bool
	baselineSet bool

	// accumulated ON time today, for the runtime guarantee (#2)
	onSecondsToday float64
	accrualDay     string
	lastAccrual    time.Time

	// snapshot for the live status API
	online           bool
	buildingSurplusW float64
	hasSignal        bool
	surplusLive      bool
	mode             string
	desiredOn        bool // what the controller wants this device to be (auto: ON/OFF)
	reason           string
	updatedAt        time.Time
	lastError        string

	// live power metering (PM devices only)
	powerW     float64
	energyWh   float64
	powerKnown bool

	// staged multi-relay devices
	currentLevel int // active stage (0 = all off, 1..N = stage index)
	stageCount   int // number of configured stages (0 = not a staged device)

	// dynamic (PV-following) chargers: last current sent, to avoid resending
	// the same value every tick.
	lastTargetA int
	targetSet   bool
}

// DeviceController periodically drives controllable devices from live solar
// surplus. Standalone from billing — it only reads GetLiveMeterReadings.
type DeviceController struct {
	db      *sql.DB
	dc      *DataCollector
	sampler *LiveSampler
	stopCh  chan struct{}
	stopMu  sync.Once

	mu      sync.Mutex
	runtime map[int]*deviceRuntime
}

func NewDeviceController(db *sql.DB, dc *DataCollector) *DeviceController {
	return &DeviceController{
		db:      db,
		dc:      dc,
		sampler: NewLiveSampler(db, dc),
		stopCh:  make(chan struct{}),
		runtime: make(map[int]*deviceRuntime),
	}
}

func (c *DeviceController) Start() {
	log.Println("Starting Device Controller (solar-driven device control)...")
	go c.sampler.Start()
	ticker := time.NewTicker(deviceControlInterval)
	defer ticker.Stop()

	// Run one pass shortly after boot so status is populated quickly.
	c.tick()
	for {
		select {
		case <-c.stopCh:
			log.Println("Device Controller stopped.")
			return
		case <-ticker.C:
			c.tick()
		}
	}
}

func (c *DeviceController) Stop() {
	c.stopMu.Do(func() {
		close(c.stopCh)
		c.sampler.Stop()
	})
}

// runtimeFor returns (creating if needed) the runtime for a device id.
// Caller must hold c.mu.
func (c *DeviceController) runtimeFor(id int) *deviceRuntime {
	rt := c.runtime[id]
	if rt == nil {
		rt = &deviceRuntime{}
		c.runtime[id] = rt
	}
	return rt
}

// tick evaluates every active device once.
func (c *DeviceController) tick() {
	defer logPanic("device controller")
	devices, err := c.loadDevices(0)
	if err != nil {
		log.Printf("DeviceController: failed to load devices: %v", err)
		return
	}

	// Group by building so surplus is computed once per building.
	byBuilding := map[int][]models.Device{}
	for _, d := range devices {
		if !d.IsActive {
			continue
		}
		byBuilding[d.BuildingID] = append(byBuilding[d.BuildingID], d)
	}

	now := time.Now()
	for buildingID, list := range byBuilding {
		surplus, hasSignal, live := c.sampler.BuildingInfo(buildingID)
		avail := surplus

		// Higher priority (lower number) gets first claim on the surplus.
		sort.SliceStable(list, func(i, j int) bool { return list[i].Priority < list[j].Priority })

		for _, d := range list {
			c.accrueRuntime(d.ID, now)
			// Dynamic (PV-following) chargers modulate their current instead of
			// switching on/off — handle them before the binary paths.
			if drv, derr := driverFor(d); derr == nil {
				if dyn, ok := drv.(DynamicCharger); ok && dyn.DynamicEnabled() {
					avail -= c.applyDynamicCharger(d, drv, dyn, avail, hasSignal, live, now)
					continue
				}
			}
			if isStagedDevice(d) {
				avail -= c.applyStaged(d, avail, hasSignal, surplus, live, now)
				continue
			}
			desired, forced, reason := c.resolveDesired(d, avail, hasSignal, now)
			if desired {
				avail -= d.SwitchOnThresholdW
			}
			c.apply(d, desired, forced, reason, surplus, hasSignal, live, now)
		}
	}
}

// accrueRuntime adds the elapsed time since the last tick to the device's
// accumulated ON-time for today (used by the runtime guarantee), resetting at
// midnight. Best-effort and in-memory: a restart resets the counter, which can
// only cause the guarantee to run a bit more — never less.
func (c *DeviceController) accrueRuntime(id int, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rt := c.runtimeFor(id)
	day := now.Format("2006-01-02")
	if rt.accrualDay != day {
		rt.accrualDay = day
		rt.onSecondsToday = 0
		rt.lastAccrual = now
		return
	}
	if !rt.lastAccrual.IsZero() && rt.lastKnownOn {
		rt.onSecondsToday += now.Sub(rt.lastAccrual).Seconds()
	}
	rt.lastAccrual = now
}

// resolveDesired computes the target on/off state for a device this tick.
// forced=true means the decision overrides solar (manual / schedule window /
// runtime guarantee) and bypasses the debounce + min-runtime/cooldown timers so
// it takes effect promptly.
//
// Priority: manual override → schedule force-on window → runtime guarantee → solar.
func (c *DeviceController) resolveDesired(d models.Device, avail float64, hasSignal bool, now time.Time) (desired bool, forced bool, reason string) {
	// 1. Manual override. nil manual_override_until = permanent (until the user
	// picks Auto); a set time = timed override.
	if d.ControlMode == "on" || d.ControlMode == "off" {
		if d.ManualOverrideUntil == nil {
			return d.ControlMode == "on", true, "manual override"
		}
		if until, err := parseDeviceTime(*d.ManualOverrideUntil); err == nil && until.After(now) {
			return d.ControlMode == "on", true, "manual override"
		}
		c.clearOverride(d.ID) // timed override expired → back to auto
	}

	c.mu.Lock()
	rt := c.runtimeFor(d.ID)
	on := rt.lastKnownOn
	onToday := rt.onSecondsToday
	c.mu.Unlock()

	// 2. Schedule window → force ON during the configured time (a timer that
	// works independently of solar, e.g. keep the boiler warm 18:00–23:00).
	if c.inScheduleWindow(d, now) {
		return true, true, "schedule window"
	}

	// 3. Runtime guarantee → force ON late enough to still reach the required
	// hours by the deadline (e.g. boiler ≥3h by 18:00 even without sun).
	if must, why := guaranteeRequiresOn(d, onToday, now); must {
		return true, true, why
	}

	// 4. Solar surplus control (with hysteresis).
	if !hasSignal {
		return false, false, "no grid signal — holding off"
	}
	if on {
		if avail >= d.SwitchOffThresholdW {
			return true, false, fmt.Sprintf("surplus %.0fW ≥ off-threshold %.0fW", avail, d.SwitchOffThresholdW)
		}
		return false, false, fmt.Sprintf("surplus %.0fW < off-threshold %.0fW", avail, d.SwitchOffThresholdW)
	}
	if avail >= d.SwitchOnThresholdW {
		return true, false, fmt.Sprintf("surplus %.0fW ≥ on-threshold %.0fW", avail, d.SwitchOnThresholdW)
	}
	return false, false, fmt.Sprintf("surplus %.0fW < on-threshold %.0fW", avail, d.SwitchOnThresholdW)
}

// guaranteeRequiresOn reports whether the device must run now to still reach its
// guaranteed runtime by the deadline today (latest-start logic). Solar runtime
// earlier in the day counts toward onSecondsToday, so this only kicks in if the
// remaining time until the deadline is just enough for the remaining need.
func guaranteeRequiresOn(d models.Device, onSecondsToday float64, now time.Time) (bool, string) {
	if d.GuaranteeHours <= 0 || d.GuaranteeBy == nil {
		return false, ""
	}
	deadlineMin, ok := parseHHMM(*d.GuaranteeBy)
	if !ok {
		return false, ""
	}
	nowMin := now.Hour()*60 + now.Minute()
	if nowMin >= deadlineMin {
		return false, "" // deadline already passed today
	}
	remainingNeeded := d.GuaranteeHours*3600 - onSecondsToday
	if remainingNeeded <= 0 {
		return false, "" // guarantee already met today
	}
	secsUntilDeadline := float64((deadlineMin - nowMin) * 60)
	if secsUntilDeadline <= remainingNeeded {
		return true, fmt.Sprintf("runtime guarantee: need %.1fh by %s", d.GuaranteeHours, *d.GuaranteeBy)
	}
	return false, ""
}

// apply reconciles a device toward the desired state, honouring debounce and
// min-runtime/cooldown timers (skipped when forced = manual/schedule/guarantee).
// It also refreshes the live-status snapshot.
func (c *DeviceController) apply(d models.Device, desired, forced bool, reason string, surplus float64, hasSignal, live bool, now time.Time) {
	driver, derr := driverFor(d)

	c.mu.Lock()
	rt := c.runtimeFor(d.ID)
	rt.mode = d.ControlMode
	rt.desiredOn = desired
	rt.buildingSurplusW = surplus
	rt.hasSignal = hasSignal
	rt.surplusLive = live
	rt.reason = reason
	rt.updatedAt = now
	c.mu.Unlock()

	if derr != nil {
		c.mu.Lock()
		rt.online = false
		rt.lastError = derr.Error()
		c.mu.Unlock()
		return
	}

	// Best-effort actual-state read (also gives us "online"). For drivers that
	// can't report a trustworthy state (e.g. Loxone over HTTP) known=false, so we
	// keep the controller's own commanded state rather than clobbering it.
	readKnown := false
	if actual, known, rerr := driver.ReadState(); rerr == nil {
		// Best-effort live power for PM devices (display only).
		var pw, ew float64
		var pk bool
		if pr, ok := driver.(PowerReader); ok {
			if p, e, kn, perr := pr.ReadPower(); perr == nil && kn {
				pw, ew, pk = p, e, true
			}
		}
		c.mu.Lock()
		rt.online = true
		rt.lastError = ""
		if known {
			readKnown = true
			rt.lastKnownOn = actual
			// First trustworthy observation establishes the reference state, so a
			// device already running at boot isn't mistaken for an external change.
			if !rt.baselineSet {
				rt.baselineSet = true
				rt.commandedOn = actual
			}
		}
		if pk {
			rt.powerW = pw
			rt.energyWh = ew
			rt.powerKnown = true
		}
		c.mu.Unlock()
	} else {
		c.mu.Lock()
		rt.online = false
		rt.lastError = rerr.Error()
		c.mu.Unlock()
	}

	c.mu.Lock()
	current := rt.lastKnownOn
	commandedOn := rt.commandedOn
	c.mu.Unlock()

	if desired == current {
		c.mu.Lock()
		rt.candidateSince = time.Time{} // clear pending change
		c.mu.Unlock()
		return
	}

	// Respect a manual switch-on. In auto mode, if the device is physically ON but
	// solar control wants it OFF and the controller never commanded it on, a human
	// turned it on (Loxone UI, Shelly app, physical switch) — hold it on instead of
	// fighting them. When they switch it back off, current==desired again and solar
	// control resumes automatically. Only possible for drivers that report state.
	if !desired && current && readKnown && d.ControlMode == "auto" && !commandedOn {
		c.mu.Lock()
		rt.reason = "manual switch-on respected (off-threshold not met)"
		rt.desiredOn = true
		rt.candidateSince = time.Time{}
		c.mu.Unlock()
		return
	}

	if !forced {
		// Debounce: the change must have been pending since a previous tick.
		c.mu.Lock()
		if rt.candidateSince.IsZero() || rt.candidateDesired != desired {
			rt.candidateDesired = desired
			rt.candidateSince = now
			c.mu.Unlock()
			return
		}
		pendingFor := now.Sub(rt.candidateSince)
		lastSwitch := rt.lastSwitchAt
		c.mu.Unlock()
		if pendingFor < deviceSwitchDebounce {
			return
		}
		// Min runtime / cooldown timers.
		if !desired && d.MinRuntimeSeconds > 0 && !lastSwitch.IsZero() {
			if now.Sub(lastSwitch) < time.Duration(d.MinRuntimeSeconds)*time.Second {
				return
			}
		}
		if desired && d.MinOfftimeSeconds > 0 && !lastSwitch.IsZero() {
			if now.Sub(lastSwitch) < time.Duration(d.MinOfftimeSeconds)*time.Second {
				return
			}
		}
	}

	c.switchDevice(d, driver, desired, reason, surplus, now)
}

// applyDynamicCharger modulates a PV-following charger's current to the
// available surplus and returns the power (W) it claimed from the building
// budget. Unlike binary devices it adjusts current continuously rather than
// switching on/off, mirroring evcc's PV mode.
//
// Available power for the charger = building surplus + what the wallbox is
// already drawing (so we use all the PV the wallbox is currently masking).
// Below the minimum current the wallbox is stopped; manual on/off overrides
// force max current / off.
func (c *DeviceController) applyDynamicCharger(d models.Device, driver DeviceDriver, dyn DynamicCharger, avail float64, hasSignal, live bool, now time.Time) float64 {
	const voltage = 230.0
	phases, minA, maxA := dyn.ChargeBounds()

	// Live wallbox power (for display + available-power calculation).
	var curW, curWh float64
	var pk bool
	if pr, ok := driver.(PowerReader); ok {
		if p, e, kn, perr := pr.ReadPower(); perr == nil && kn {
			curW, curWh, pk = p, e, true
		}
	}

	// Resolve the target current.
	mode := d.ControlMode
	forcedManual := false
	if mode == "on" || mode == "off" {
		if d.ManualOverrideUntil == nil {
			forcedManual = true
		} else if until, err := parseDeviceTime(*d.ManualOverrideUntil); err == nil && until.After(now) {
			forcedManual = true
		} else {
			c.clearOverride(d.ID)
			mode = "auto"
		}
	}

	var targetA int
	var reason string
	switch {
	case forcedManual && mode == "on":
		targetA, reason = maxA, fmt.Sprintf("manual override: max %dA", maxA)
	case forcedManual && mode == "off":
		targetA, reason = 0, "manual override: off"
	case !hasSignal:
		targetA, reason = 0, "no grid signal — holding off"
	default:
		availW := avail + curW
		targetA = int(availW / (float64(phases) * voltage))
		if targetA > maxA {
			targetA = maxA
		}
		if targetA < minA {
			targetA = 0
			reason = fmt.Sprintf("surplus %.0fW below %dA minimum — paused", availW, minA)
		} else {
			reason = fmt.Sprintf("solar follow: %dA (%.1f kW, %dp)", targetA, float64(targetA)*float64(phases)*voltage/1000.0, phases)
		}
	}

	// Apply only when the target changed (avoid resending every tick).
	c.mu.Lock()
	rt := c.runtimeFor(d.ID)
	changed := !rt.targetSet || rt.lastTargetA != targetA
	wasOn := rt.lastTargetA > 0
	c.mu.Unlock()

	var err error
	if changed {
		if targetA == 0 {
			err = driver.Switch(false)
		} else {
			if e := driver.Switch(true); e != nil {
				err = e
			}
			if e := dyn.SetChargeCurrent(targetA); e != nil && err == nil {
				err = e
			}
		}
		// Record only on/off transitions to keep the event log readable.
		if (targetA > 0) != wasOn {
			cmd := "off"
			if targetA > 0 {
				cmd = "on"
			}
			c.recordEvent(d.ID, cmd, reason, avail, err)
		}
		if err == nil {
			log.Printf("DeviceController: dynamic charger %d (%s) -> %dA (%s)", d.ID, d.Name, targetA, reason)
		} else {
			log.Printf("DeviceController: dynamic charger %d (%s) -> %dA failed: %v", d.ID, d.Name, targetA, err)
		}
	}

	c.mu.Lock()
	rt = c.runtimeFor(d.ID)
	rt.mode = mode
	rt.desiredOn = targetA > 0
	rt.buildingSurplusW = avail
	rt.hasSignal = hasSignal
	rt.surplusLive = live
	rt.reason = reason
	rt.updatedAt = now
	if err == nil {
		rt.online = true
		rt.lastError = ""
		rt.lastKnownOn = targetA > 0
		rt.lastTargetA = targetA
		rt.targetSet = true
	} else {
		rt.online = false
		rt.lastError = err.Error()
	}
	if pk {
		rt.powerW = curW
		rt.energyWh = curWh
		rt.powerKnown = true
	}
	c.mu.Unlock()

	if err != nil {
		return 0
	}
	return float64(targetA) * float64(phases) * voltage
}

// switchDevice issues the command, records the event, and updates runtime + DB.
func (c *DeviceController) switchDevice(d models.Device, driver DeviceDriver, on bool, reason string, surplus float64, now time.Time) {
	cmd := "off"
	if on {
		cmd = "on"
	}
	err := driver.Switch(on)

	c.mu.Lock()
	rt := c.runtimeFor(d.ID)
	if err == nil {
		rt.lastKnownOn = on
		rt.commandedOn = on // this state is controller-driven, not external
		rt.baselineSet = true
		rt.lastSwitchAt = now
		rt.candidateSince = time.Time{}
		rt.lastError = ""
	} else {
		rt.lastError = err.Error()
	}
	c.mu.Unlock()

	c.recordEvent(d.ID, cmd, reason, surplus, err)

	if err != nil {
		log.Printf("DeviceController: device %d (%s) switch %s failed: %v", d.ID, d.Name, cmd, err)
		return
	}
	log.Printf("DeviceController: device %d (%s) -> %s (%s)", d.ID, d.Name, cmd, reason)

	// Persist last command + read-back state.
	nowStr := now.Format("2006-01-02 15:04:05")
	state := cmd
	if actual, known, rerr := driver.ReadState(); rerr == nil && known {
		if actual {
			state = "on"
		} else {
			state = "off"
		}
	}
	_, _ = c.db.Exec(`UPDATE controllable_devices
		SET last_command = ?, last_command_at = ?, last_state = ?, last_state_at = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`, cmd, nowStr, state, nowStr, d.ID)
}

func (c *DeviceController) recordEvent(deviceID int, cmd, reason string, surplus float64, err error) {
	success := 1
	errStr := ""
	if err != nil {
		success = 0
		errStr = err.Error()
	}
	_, _ = c.db.Exec(`INSERT INTO device_switch_events (device_id, command, reason, surplus_w, success, error)
		VALUES (?, ?, ?, ?, ?, ?)`, deviceID, cmd, reason, surplus, success, errStr)
}

// inScheduleWindow reports whether now falls inside one of the device's
// configured time windows. No schedule => not in a window (solar control runs).
func (c *DeviceController) inScheduleWindow(d models.Device, now time.Time) bool {
	if d.ScheduleJSON == nil || strings.TrimSpace(*d.ScheduleJSON) == "" {
		return false
	}
	type window struct {
		Days []int  `json:"days"` // ISO weekday 1..7 (Mon..Sun); empty = every day
		From string `json:"from"` // "HH:MM"
		To   string `json:"to"`   // "HH:MM"
	}
	var windows []window
	if err := json.Unmarshal([]byte(*d.ScheduleJSON), &windows); err != nil || len(windows) == 0 {
		return false
	}
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7 // Sunday -> 7
	}
	minutes := now.Hour()*60 + now.Minute()
	for _, w := range windows {
		if len(w.Days) > 0 && !containsInt(w.Days, weekday) {
			continue
		}
		from, ok1 := parseHHMM(w.From)
		to, ok2 := parseHHMM(w.To)
		if !ok1 || !ok2 {
			continue
		}
		if from <= minutes && minutes < to {
			return true
		}
	}
	return false
}

// ControlDevice applies a manual override (mode = on|off|auto). For on/off it
// switches immediately for snappy UX; auto hands control back to the loop.
func (c *DeviceController) ControlDevice(id int, mode string, durationSeconds int) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "on" && mode != "off" && mode != "auto" {
		return fmt.Errorf("invalid mode %q", mode)
	}

	if mode == "auto" {
		_, err := c.db.Exec(`UPDATE controllable_devices
			SET control_mode = 'auto', manual_override_until = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
		return err
	}

	// durationSeconds <= 0 → permanent manual mode (NULL until); >0 → timed override.
	var until interface{}
	if durationSeconds > 0 {
		until = time.Now().Add(time.Duration(durationSeconds) * time.Second).Format("2006-01-02 15:04:05")
	}
	if _, err := c.db.Exec(`UPDATE controllable_devices
		SET control_mode = ?, manual_override_until = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, mode, until, id); err != nil {
		return err
	}

	d, err := c.getDevice(id)
	if err != nil {
		return err
	}
	// Staged devices are driven by the control loop (applyStaged); a single
	// binary switch here would only toggle one channel. The manual override is
	// already stored above, so the next tick (≤15s) applies the right stage.
	if isStagedDevice(d) {
		return nil
	}
	driver, err := driverFor(d)
	if err != nil {
		return err
	}
	on := mode == "on"
	c.switchDevice(d, driver, on, "manual override", 0, time.Now())
	return nil
}

func (c *DeviceController) clearOverride(id int) {
	_, _ = c.db.Exec(`UPDATE controllable_devices
		SET control_mode = 'auto', manual_override_until = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, id)
}

// DeviceLiveStatus is the per-device runtime snapshot for the UI.
type DeviceLiveStatus struct {
	DeviceID         int     `json:"device_id"`
	Online           bool    `json:"online"`
	State            string   `json:"state"` // on | off | unknown
	Mode             string   `json:"mode"`
	DesiredOn        bool     `json:"desired_on"` // what the controller wants (auto: ON/OFF)
	HasSignal        bool     `json:"has_signal"`
	SurplusLive      bool     `json:"surplus_live"` // true = instantaneous, false = estimated
	BuildingSurplusW float64  `json:"building_surplus_w"`
	RuntimeTodayMin  int      `json:"runtime_today_min"`  // accumulated ON minutes today
	PowerW           *float64 `json:"power_w,omitempty"`  // live power (PM devices)
	EnergyWh         *float64 `json:"energy_wh,omitempty"` // lifetime energy counter (PM devices)
	StageLevel       *int     `json:"stage_level,omitempty"` // active stage (staged devices)
	StageCount       *int     `json:"stage_count,omitempty"` // total stages (staged devices)
	Reason           string   `json:"reason,omitempty"`   // why the device is in its current state
	LastError        string   `json:"last_error,omitempty"`
	UpdatedAt        string   `json:"updated_at,omitempty"`
}

// LiveStatus returns runtime snapshots for devices (optionally one building).
func (c *DeviceController) LiveStatus(buildingID int) ([]DeviceLiveStatus, error) {
	devices, err := c.loadDevices(buildingID)
	if err != nil {
		return nil, err
	}
	out := make([]DeviceLiveStatus, 0, len(devices))
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for _, d := range devices {
		// Mode comes from the device row (source of truth) so a manual switch
		// shows immediately, not on the next 30s tick. Downgrade to "auto" when
		// a manual override has already expired.
		mode := d.ControlMode
		if mode == "on" || mode == "off" {
			// nil override = permanent manual mode; a set time can expire back to auto.
			if d.ManualOverrideUntil != nil {
				if until, err := parseDeviceTime(*d.ManualOverrideUntil); err != nil || !until.After(now) {
					mode = "auto"
				}
			}
		}
		st := DeviceLiveStatus{DeviceID: d.ID, State: "unknown", Mode: mode}
		if rt := c.runtime[d.ID]; rt != nil {
			st.Online = rt.online
			st.DesiredOn = rt.desiredOn
			st.HasSignal = rt.hasSignal
			st.SurplusLive = rt.surplusLive
			st.BuildingSurplusW = rt.buildingSurplusW
			st.RuntimeTodayMin = int(rt.onSecondsToday / 60)
			if rt.powerKnown {
				pw := rt.powerW
				ew := rt.energyWh
				st.PowerW = &pw
				st.EnergyWh = &ew
			}
			if rt.stageCount > 0 {
				sl := rt.currentLevel
				sc := rt.stageCount
				st.StageLevel = &sl
				st.StageCount = &sc
			}
			st.Reason = rt.reason
			st.LastError = rt.lastError
			if !rt.updatedAt.IsZero() {
				st.UpdatedAt = rt.updatedAt.Format(time.RFC3339)
			}
			if rt.online {
				if rt.lastKnownOn {
					st.State = "on"
				} else {
					st.State = "off"
				}
			} else {
				st.State = "offline"
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// ListDevices returns all devices (optionally for one building). Exported for handlers.
func (c *DeviceController) ListDevices(buildingID int) ([]models.Device, error) {
	return c.loadDevices(buildingID)
}

// GetDevice returns one device by id. Exported for handlers.
func (c *DeviceController) GetDevice(id int) (models.Device, error) {
	return c.getDevice(id)
}

// TestDevice instantiates the driver and reads its state, reporting reachability.
func (c *DeviceController) TestDevice(d models.Device) (online bool, state string, err error) {
	driver, derr := driverFor(d)
	if derr != nil {
		return false, "unknown", derr
	}
	on, known, rerr := driver.ReadState()
	if rerr != nil {
		return false, "offline", rerr
	}
	if !known {
		return true, "unknown", nil
	}
	if on {
		return true, "on", nil
	}
	return true, "off", nil
}

// ---- DB helpers ----

const deviceColumns = `id, name, building_id, driver, connection_config, control_mode,
	manual_override_until, switch_on_threshold_w, switch_off_threshold_w,
	min_runtime_seconds, min_offtime_seconds, priority, schedule_json,
	guarantee_hours, guarantee_by,
	last_command, last_command_at, last_state, last_state_at, is_active, created_at, updated_at`

func scanDevice(rows interface{ Scan(...interface{}) error }) (models.Device, error) {
	var d models.Device
	var override, schedule, guaranteeBy, lastCmd, lastCmdAt, lastState, lastStateAt sql.NullString
	var active sql.NullBool
	err := rows.Scan(
		&d.ID, &d.Name, &d.BuildingID, &d.Driver, &d.ConnectionConfig, &d.ControlMode,
		&override, &d.SwitchOnThresholdW, &d.SwitchOffThresholdW,
		&d.MinRuntimeSeconds, &d.MinOfftimeSeconds, &d.Priority, &schedule,
		&d.GuaranteeHours, &guaranteeBy,
		&lastCmd, &lastCmdAt, &lastState, &lastStateAt, &active, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return d, err
	}
	d.IsActive = !active.Valid || active.Bool
	d.ManualOverrideUntil = nullStrPtr(override)
	d.ScheduleJSON = nullStrPtr(schedule)
	d.GuaranteeBy = nullStrPtr(guaranteeBy)
	d.LastCommand = nullStrPtr(lastCmd)
	d.LastCommandAt = nullStrPtr(lastCmdAt)
	d.LastState = nullStrPtr(lastState)
	d.LastStateAt = nullStrPtr(lastStateAt)
	return d, nil
}

func (c *DeviceController) loadDevices(buildingID int) ([]models.Device, error) {
	q := `SELECT ` + deviceColumns + ` FROM controllable_devices`
	args := []interface{}{}
	if buildingID > 0 {
		q += ` WHERE building_id = ?`
		args = append(args, buildingID)
	}
	q += ` ORDER BY priority ASC, id ASC`
	rows, err := c.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var devices []models.Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			log.Printf("DeviceController: skipping unreadable device row: %v", err)
			continue
		}
		devices = append(devices, d)
	}
	return devices, nil
}

func (c *DeviceController) getDevice(id int) (models.Device, error) {
	row := c.db.QueryRow(`SELECT `+deviceColumns+` FROM controllable_devices WHERE id = ?`, id)
	return scanDevice(row)
}

// ---- small utilities ----

func nullStrPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func parseDeviceTime(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unparseable time %q", s)
}

func parseHHMM(s string) (int, bool) {
	s = strings.TrimSpace(s)
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
