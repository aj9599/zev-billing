package services

import (
	"strings"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/aj9599/zev-billing/backend/services/zaptec"
)

// ZaptecCollector handles Zaptec charger data collection via their API
// 
// Architecture:
// - Polls charger state every 10 seconds for LIVE UI DISPLAY
// - Writes idle readings every 15 minutes for gap filling
// - After session ends, fetches charge history with SignedSession (OCMF)
// - Parses OCMF data for verified meter readings and user identification
// - Batch-writes all session meter readings to charger_sessions table
// - Has fallback detection to catch missed sessions on restart
// - All timestamps are converted from UTC to local timezone (Europe/Zurich)
type ZaptecCollector struct {
	db               *sql.DB
	client           *http.Client
	mu               sync.RWMutex
	
	// Live data for UI display (always available)
	liveChargerData  map[int]*zaptec.LiveData
	
	// Authentication
	accessTokens     map[int]string
	tokenExpiries    map[int]time.Time
	
	// Session tracking for detecting session end
	activeSessionIDs map[int]string    // charger_id -> session_id
	previousStates   map[int]int       // charger_id -> operating_mode
	
	// Track processed sessions to avoid duplicates
	processedSessions map[string]bool  // session_id -> processed

	// Sessions currently being written by processCompletedSession, so the
	// end-of-session path and the fallback scan don't process one twice.
	sessionsInFlight map[string]bool

	// Charge history fetched while idle, reused for zaptecHistoryInterval so
	// the 10-second poll doesn't call the history API every time.
	historyCache map[int]cachedChargeHistory
	
	// Track last idle write time for gap filling
	lastIdleWrite    map[int]time.Time // charger_id -> last idle write time

	// Live cumulative tracking. Zaptec's SignedMeterValueKwh is the signed
	// meter reading and only refreshes at OCMF events (~hourly), so polling
	// it 24× per hour gives the same number until the next checkpoint. To
	// produce real 15-min cumulative readings we capture the signed value
	// each time it leaps ("re-anchor") and combine it with delta signals:
	//   - StateId 553 SessionEnergy_kWh: cumulative session energy reported
	//     by the charger. Updates near-real-time. We subtract its value at
	//     the last re-anchor (sessionEnergyAtAnchorKwh) to get the delta
	//     since the anchor.
	//   - Power × dt integrator: a local fallback for installations where
	//     553 is also throttled.
	// The reported live total is
	//   max(signed,
	//       sessionBaseline + (sessionEnergy − sessionEnergyAtAnchor),
	//       sessionBaseline + integratedSessionKwh)
	// so a fresh signed reading always wins, but in between we still see
	// the meter creep up at the real charging rate.
	sessionBaselineKwh        map[int]float64   // signed meter at last re-anchor
	sessionEnergyAtAnchorKwh  map[int]float64   // StateId 553 value at last re-anchor
	integratedSessionKwh      map[int]float64   // power × time accumulator since last re-anchor
	lastPollTime              map[int]time.Time // last poll timestamp for dt computation
	
	stopChan         chan bool
	apiBaseURL       string
	
	// Timezone for converting UTC timestamps to local time
	localTimezone    *time.Location
	
	// Helper components
	authHandler      *zaptec.AuthHandler
	apiClient        *zaptec.APIClient
	sessionProcessor *zaptec.SessionProcessor
	dbHandler        *zaptec.DatabaseHandler
}

func NewZaptecCollector(db *sql.DB) *ZaptecCollector {
	// Load local timezone (Europe/Zurich = UTC+1 / UTC+2 in summer)
	localTZ, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		log.Printf("WARNING: Could not load Europe/Zurich timezone, using UTC: %v", err)
		localTZ = time.UTC
	}
	
	client := &http.Client{Timeout: 30 * time.Second}
	apiBaseURL := "https://api.zaptec.com"
	
	zc := &ZaptecCollector{
		db:                db,
		client:            client,
		liveChargerData:   make(map[int]*zaptec.LiveData),
		accessTokens:      make(map[int]string),
		tokenExpiries:     make(map[int]time.Time),
		activeSessionIDs:  make(map[int]string),
		previousStates:    make(map[int]int),
		processedSessions:        make(map[string]bool),
		sessionsInFlight:         make(map[string]bool),
		historyCache:             make(map[int]cachedChargeHistory),
		lastIdleWrite:            make(map[int]time.Time),
		sessionBaselineKwh:       make(map[int]float64),
		sessionEnergyAtAnchorKwh: make(map[int]float64),
		integratedSessionKwh:     make(map[int]float64),
		lastPollTime:             make(map[int]time.Time),
		stopChan:          make(chan bool),
		apiBaseURL:        apiBaseURL,
		localTimezone:     localTZ,
	}
	
	// Initialize helper components
	zc.authHandler = zaptec.NewAuthHandler(client, apiBaseURL, &zc.mu, zc.accessTokens, zc.tokenExpiries)
	zc.apiClient = zaptec.NewAPIClient(client, apiBaseURL)
	zc.sessionProcessor = zaptec.NewSessionProcessor(localTZ)
	zc.dbHandler = zaptec.NewDatabaseHandler(db, localTZ)
	
	return zc
}

func (zc *ZaptecCollector) logToDatabase(action, details string) {
	_, err := zc.db.Exec(`
		INSERT INTO admin_logs (action, details, ip_address)
		VALUES (?, ?, 'zaptec-system')
	`, action, details)
	if err != nil {
		log.Printf("[ZAPTEC] Failed to write admin log: %v", err)
	}
}

func (zc *ZaptecCollector) Start() {
	log.Println("Starting Zaptec Collector (Optimized OCMF + Gap Filling)...")
	log.Printf("  - Timezone: %s", zc.localTimezone.String())
	log.Println("  - Live polling every 10 seconds for UI display")
	log.Println("  - OCMF meter readings written to charger_sessions after session completion")
	log.Println("  - Idle readings written at 15-minute intervals for gap filling")
	log.Println("  - Fallback detection for missed sessions on restart")

	zc.logToDatabase("Zaptec Collector Started", "OCMF + Gap Filling mode")

	zc.loadChargers()

	// Load already processed sessions from database to avoid duplicates on restart
	zc.loadProcessedSessions()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			zc.pollAllChargers()
		case <-zc.stopChan:
			log.Println("Zaptec Collector stopped")
			zc.logToDatabase("Zaptec Collector Stopped", "")
			return
		}
	}
}

func (zc *ZaptecCollector) Stop() {
	log.Println("Stopping Zaptec Collector...")
	close(zc.stopChan)
}

func (zc *ZaptecCollector) RestartConnections() {
	log.Println("Restarting Zaptec connections...")
	zc.mu.Lock()
	zc.liveChargerData = make(map[int]*zaptec.LiveData)
	zc.accessTokens = make(map[int]string)
	zc.tokenExpiries = make(map[int]time.Time)
	zc.activeSessionIDs = make(map[int]string)
	zc.previousStates = make(map[int]int)
	zc.lastIdleWrite = make(map[int]time.Time)
	zc.sessionBaselineKwh = make(map[int]float64)
	zc.sessionEnergyAtAnchorKwh = make(map[int]float64)
	zc.integratedSessionKwh = make(map[int]float64)
	zc.lastPollTime = make(map[int]time.Time)
	// Don't clear processedSessions - we need to remember what we've already written
	zc.mu.Unlock()
	
	zc.loadChargers()
}

func (zc *ZaptecCollector) loadChargers() {
	rows, err := zc.db.Query(`
		SELECT id, name, connection_config
		FROM chargers 
		WHERE is_active = 1 AND connection_type = 'zaptec_api'
	`)
	if err != nil {
		log.Printf("ERROR: Failed to query Zaptec chargers: %v", err)
		return
	}
	defer rows.Close()
	
	count := 0
	for rows.Next() {
		var id int
		var name, configJSON string
		
		if err := rows.Scan(&id, &name, &configJSON); err != nil {
			continue
		}
		
		var config zaptec.ConnectionConfig
		if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
			log.Printf("ERROR: Invalid Zaptec config for charger %s: %v", name, err)
			continue
		}
		
		if config.Username == "" || config.Password == "" || config.ChargerID == "" {
			log.Printf("WARNING: Incomplete Zaptec config for charger %s", name)
			continue
		}
		
		count++
		log.Printf("Loaded Zaptec charger: %s (ID: %d, Charger ID: %s)", name, id, config.ChargerID)
	}
	
	log.Printf("Zaptec Collector: Loaded %d active chargers", count)
}

func (zc *ZaptecCollector) loadProcessedSessions() {
	count := zc.dbHandler.LoadProcessedSessions()
	log.Printf("Zaptec Collector: Loaded %d recent sessions from last 30 days", count)
}

func (zc *ZaptecCollector) pollAllChargers() {
	rows, err := zc.db.Query(`
		SELECT id, name, connection_config
		FROM chargers 
		WHERE is_active = 1 AND connection_type = 'zaptec_api'
	`)
	if err != nil {
		log.Printf("ERROR: Failed to query Zaptec chargers: %v", err)
		return
	}
	defer rows.Close()
	
	var wg sync.WaitGroup
	
	for rows.Next() {
		var id int
		var name, configJSON string
		
		if err := rows.Scan(&id, &name, &configJSON); err != nil {
			continue
		}
		
		wg.Add(1)
		go func(chargerID int, chargerName, config string) {
			defer wg.Done()
			zc.pollCharger(chargerID, chargerName, config)
		}(id, name, configJSON)
	}
	
	wg.Wait()
}

func (zc *ZaptecCollector) pollCharger(chargerID int, chargerName, configJSON string) {
	defer logPanic("Zaptec poll " + chargerName)
	var config zaptec.ConnectionConfig
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		log.Printf("ERROR: Invalid Zaptec config for charger %s: %v", chargerName, err)
		return
	}
	
	token, err := zc.authHandler.GetAccessToken(chargerID, config)
	if err != nil {
		log.Printf("ERROR: Failed to get Zaptec token for charger %s: %v", chargerName, err)
		zc.logToDatabase("Zaptec Auth Error", fmt.Sprintf("Charger '%s': %v", chargerName, err))
		return
	}
	
	// Get charger details
	chargerDetails, err := zc.apiClient.GetChargerDetails(token, config.ChargerID)
	if err != nil {
		log.Printf("ERROR: Failed to get charger details for %s: %v", chargerName, err)
		return
	}
	
	// Get previous state for transition detection
	zc.mu.RLock()
	previousState := zc.previousStates[chargerID]
	previousSessionID := zc.activeSessionIDs[chargerID]
	zc.mu.RUnlock()
	
	currentState := chargerDetails.OperatingMode

	// Release gate (Loxone decides who charges: private / business)
	zc.applyReleaseGate(chargerID, chargerName, config, token, chargerDetails)
	
	// Get state values for additional info
	stateData, _ := zc.apiClient.GetChargerStateValues(token, config.ChargerID)
	if stateData == nil {
		stateData = make(map[int]string)
	}
	
	// Build live data for UI display (ALWAYS AVAILABLE)
	liveData := zc.buildLiveData(chargerDetails, stateData)

	// Compute the live cumulative meter value (real-time, every poll). Zaptec's
	// SignedMeterValueKwh only refreshes at OCMF events (~hourly), so we layer
	// two faster signals on top of the session-start signed baseline:
	//   - StateId 553: SessionEnergy_kWh — energy delivered in the current
	//     session, reported by the charger (typically near-real-time).
	//   - Power × dt — our own integrator using StateId 513 power, used as
	//     a fallback for installations where 553 is also throttled.
	// We pick the max of the three candidates so the freshest signal wins
	// and the meter never goes backwards. A new signed reading at the next
	// hour mark re-anchors the integrator.
	liveCumulative := zc.computeLiveCumulative(chargerID, chargerDetails, currentState, previousState, liveData.CurrentPower_kW, liveData.SessionEnergy_kWh)
	liveData.TotalEnergy_kWh = liveCumulative
	liveData.TotalEnergy = liveCumulative

	// ========== CHARGING STATE (OperatingMode == 3) ==========
	if currentState == 3 {
		zc.handleChargingState(chargerID, chargerName, liveData, stateData)
		// Persist a 15-min snapshot of the *live* cumulative value so the
		// dashboard line chart and CSV export advance every quarter-hour
		// rather than jumping once per hour.
		zc.writeIdleReadingIfNeeded(chargerID, chargerName, liveData.TotalEnergy_kWh, liveData.State)
	} else {
		// ========== NOT CHARGING - Check for session end ==========
		zc.handleNonChargingState(chargerID, chargerName, config, token, previousState, previousSessionID, liveData, stateData)
	}
	
	// Update state tracking
	zc.mu.Lock()
	zc.previousStates[chargerID] = currentState
	zc.liveChargerData[chargerID] = liveData
	zc.mu.Unlock()
	
	debugf("Zaptec: [%s] State=%s (%s), Total=%.3f kWh, Power=%.2f kW", 
		chargerName, liveData.State, liveData.StateDescription,
		liveData.TotalEnergy_kWh, liveData.CurrentPower_kW)
}

func (zc *ZaptecCollector) buildLiveData(chargerDetails *zaptec.ChargerDetails, stateData map[int]string) *zaptec.LiveData {
	liveData := &zaptec.LiveData{
		ChargerName:      chargerDetails.Name,
		DeviceName:       chargerDetails.DeviceName,
		IsOnline:         chargerDetails.IsOnline,
		OperatingMode:    chargerDetails.OperatingMode,
		State:            zaptec.MapOperatingModeToState(chargerDetails.OperatingMode, chargerDetails.IsOnline),
		StateDescription: zaptec.GetStateDescription(chargerDetails.OperatingMode),
		TotalEnergy_kWh:  chargerDetails.SignedMeterValueKwh,
		TotalEnergy:      chargerDetails.SignedMeterValueKwh,
		CurrentPower_kW:  chargerDetails.TotalChargePower / 1000.0,
		Power_kW:         chargerDetails.TotalChargePower / 1000.0,
		Voltage:          chargerDetails.Voltage,
		Current:          chargerDetails.Current,
		Mode:             "1",
		Timestamp:        time.Now(),
	}
	
	// Get power from StateId 513 if available (more accurate, in Watts).
	if powerStr, ok := stateData[513]; ok {
		if powerVal, err := zaptec.ParseStateValue(powerStr); err == nil {
			liveData.CurrentPower_kW = powerVal / 1000.0
			liveData.Power_kW = powerVal / 1000.0
		}
	}

	// Get the active-session energy from StateId 553 (already in kWh). On
	// most installations this updates in near-real-time, so it's the best
	// signal for live cumulative kWh during a charging session. We populate
	// it here unconditionally so computeLiveCumulative can read it before
	// handleChargingState would otherwise set it.
	if sessionEnergyStr, ok := stateData[553]; ok {
		if energyVal, err := zaptec.ParseStateValue(sessionEnergyStr); err == nil {
			liveData.SessionEnergy_kWh = energyVal
			liveData.SessionEnergy = energyVal
		}
	}

	return liveData
}

func (zc *ZaptecCollector) handleChargingState(chargerID int, chargerName string, liveData *zaptec.LiveData, stateData map[int]string) {
	// Get session ID from StateId 721
	if sessionID, ok := stateData[721]; ok && sessionID != "" {
		liveData.SessionID = sessionID
		liveData.CurrentSession = sessionID
		
		zc.mu.Lock()
		zc.activeSessionIDs[chargerID] = sessionID
		zc.mu.Unlock()
	}
	
	// Get session energy from StateId 553 (value is already in kWh)
	if sessionEnergyStr, ok := stateData[553]; ok {
		if energyVal, err := zaptec.ParseStateValue(sessionEnergyStr); err == nil {
			liveData.SessionEnergy_kWh = energyVal
			liveData.SessionEnergy = energyVal
		}
	}
	
	// Get user ID from StateId 722
	if userID, ok := stateData[722]; ok && userID != "" {
		liveData.UserID = userID
	} else {
		liveData.UserID = "charging..."
	}
	
	// Get session start time from StateId 710
	if startTimeStr, ok := stateData[710]; ok {
		liveData.SessionStart = zaptec.ParseZaptecTime(startTimeStr, zc.localTimezone)
	}
	
	debugf("Zaptec: [%s] CHARGING: Session=%s, Energy=%.3f kWh, Power=%.2f kW", 
		chargerName, liveData.SessionID, liveData.SessionEnergy_kWh, liveData.CurrentPower_kW)
}

func (zc *ZaptecCollector) handleNonChargingState(chargerID int, chargerName string, config zaptec.ConnectionConfig, token string, previousState int, previousSessionID string, liveData *zaptec.LiveData, stateData map[int]string) {
	// Detect transition from charging to finished
	if previousState == 3 && previousSessionID != "" {
		log.Printf("Zaptec: [%s] Session ended (state %d -> %d), processing session %s", 
			chargerName, previousState, liveData.OperatingMode, previousSessionID)
		
		go zc.processCompletedSession(chargerID, chargerName, config, token, previousSessionID)
		
		zc.mu.Lock()
		delete(zc.activeSessionIDs, chargerID)
		zc.mu.Unlock()
	}
	
	// Gap filling
	zc.writeIdleReadingIfNeeded(chargerID, chargerName, liveData.TotalEnergy_kWh, liveData.State)
	
	// Fallback detection (history cached for zaptecHistoryInterval)
	history, err := zc.recentHistoryCached(chargerID, token, config.ChargerID)
	if err == nil && len(history) > 0 {
		// Update UI with last session info — unless a car is still plugged in
		// with an open session (paused, waiting for solar or a release, or full).
		// Then the charger's own session values (StateId 721/553/722/710) are
		// the current session, and the history only holds the previous one.
		lastSession := history[0]
		if openID, open := openSessionWhileConnected(liveData.OperatingMode, stateData); open {
			liveData.SessionID = openID
			liveData.CurrentSession = openID
			liveData.SessionOpen = true
			if userID, ok := stateData[722]; ok && userID != "" {
				liveData.UserID = userID
			}
			if startStr, ok := stateData[710]; ok {
				liveData.SessionStart = zaptec.ParseZaptecTime(startStr, zc.localTimezone)
			}
			if lastSession.ID == openID {
				liveData.UserName = lastSession.UserFullName
			}
		} else {
			liveData.SessionID = lastSession.ID
			liveData.CurrentSession = lastSession.ID
			liveData.SessionEnergy_kWh = lastSession.Energy
			liveData.SessionEnergy = lastSession.Energy
			liveData.UserID = lastSession.UserID
			liveData.UserName = lastSession.UserFullName
			liveData.SessionStart = zaptec.ParseZaptecTime(lastSession.StartDateTime, zc.localTimezone)
		}
		
		// Check for unprocessed sessions
		for _, session := range history {
			zc.mu.RLock()
			alreadyProcessed := zc.processedSessions[session.ID]
			zc.mu.RUnlock()
			
			if !alreadyProcessed && session.Energy > 0 {
				endTime := zaptec.ParseZaptecTime(session.EndDateTime, zc.localTimezone)
				if !endTime.IsZero() && time.Since(endTime) > 30*time.Second {
					log.Printf("Zaptec: [%s] FALLBACK: Found unprocessed session %s (%.3f kWh), processing now...", 
						chargerName, session.ID, session.Energy)
					go zc.processCompletedSession(chargerID, chargerName, config, token, session.ID)
				}
			}
		}
	}
}

func (zc *ZaptecCollector) processCompletedSession(chargerID int, chargerName string, config zaptec.ConnectionConfig, token, sessionID string) {
	defer logPanic("Zaptec session " + sessionID)
	// Check if already processed or already being processed
	zc.mu.Lock()
	if zc.processedSessions[sessionID] {
		zc.mu.Unlock()
		log.Printf("Zaptec: [%s] Session %s already processed, skipping", chargerName, sessionID)
		return
	}
	if zc.sessionsInFlight[sessionID] {
		zc.mu.Unlock()
		return
	}
	zc.sessionsInFlight[sessionID] = true
	zc.mu.Unlock()
	defer func() {
		zc.mu.Lock()
		delete(zc.sessionsInFlight, sessionID)
		delete(zc.historyCache, chargerID) // show the finished session promptly
		zc.mu.Unlock()
	}()
	
	time.Sleep(5 * time.Second)
	
	history, err := zc.apiClient.GetRecentChargeHistory(token, config.ChargerID, 5)
	if err != nil {
		log.Printf("ERROR: [%s] Failed to get charge history: %v", chargerName, err)
		return
	}
	
	var targetSession *zaptec.ChargeHistory
	for i := range history {
		if history[i].ID == sessionID {
			targetSession = &history[i]
			break
		}
	}
	
	if targetSession == nil && len(history) > 0 {
		targetSession = &history[0]
		log.Printf("Zaptec: [%s] Session %s not found in history, using most recent: %s", 
			chargerName, sessionID, targetSession.ID)
	}
	
	if targetSession == nil {
		log.Printf("ERROR: [%s] No session found in charge history", chargerName)
		return
	}
	
	zc.mu.RLock()
	if zc.processedSessions[targetSession.ID] {
		zc.mu.RUnlock()
		log.Printf("Zaptec: [%s] Session %s already processed, skipping", chargerName, targetSession.ID)
		return
	}
	zc.mu.RUnlock()
	
	completedSession, err := zc.sessionProcessor.ParseSignedSession(targetSession, chargerID, chargerName)
	if err != nil {
		log.Printf("ERROR: [%s] Failed to parse SignedSession: %v", chargerName, err)
		zc.writeSessionFallback(targetSession, chargerID, chargerName)
		return
	}
	
	// Live flow: 15-min slots are already populated by the polling snapshots,
	// so OCMF only contributes the precise B (start) and E (end) markers.
	// Historical sync uses WriteSessionToDatabase (interpolated buckets) since
	// it has no live snapshots to lean on.
	if err := zc.dbHandler.WriteSessionBoundaries(completedSession); err != nil {
		log.Printf("ERROR: [%s] Failed to write session boundaries: %v", chargerName, err)
		return
	}
	
	zc.mu.Lock()
	zc.processedSessions[completedSession.SessionID] = true
	zc.mu.Unlock()
	
	log.Printf("Zaptec: [%s] SESSION WRITTEN: ID=%s, User=%s, Energy=%.3f kWh, OCMF Readings=%d",
		chargerName, completedSession.SessionID, completedSession.UserID,
		completedSession.TotalEnergy_kWh, len(completedSession.MeterReadings))

	zc.logToDatabase("Zaptec Session Collected",
		fmt.Sprintf("Charger '%s': Session %s, User=%s, %.3f kWh, %d OCMF readings",
			chargerName, completedSession.SessionID, completedSession.UserID,
			completedSession.TotalEnergy_kWh, len(completedSession.MeterReadings)))
}

func (zc *ZaptecCollector) writeSessionFallback(history *zaptec.ChargeHistory, chargerID int, chargerName string) {
	err := zc.dbHandler.WriteSessionFallback(history, chargerID, chargerName)
	if err != nil {
		log.Printf("ERROR: [%s] Failed to write fallback session: %v", chargerName, err)
		return
	}
	
	zc.mu.Lock()
	zc.processedSessions[history.ID] = true
	zc.mu.Unlock()
}

// computeLiveCumulative returns the best estimate of the cumulative kWh meter
// value at the current poll instant. Zaptec's SignedMeterValueKwh only updates
// at OCMF events (~hourly), so we maintain a per-charger integrator over the
// instantaneous power reading and combine it with the latest signed value.
//
// Rules:
//   - Session start (previousState != 3 && currentState == 3): seed the
//     baseline from the current SignedMeterValueKwh, reset the integrator.
//   - During charging: add TotalChargePower × dt to the integrator.
//   - Session end: clear the integrator state so the next session starts clean.
//   - Always: return max(SignedMeterValueKwh, baseline + integrated). The
//     `max` keeps us monotonic and lets fresh signed readings re-anchor the
//     running estimate (preventing drift across long sessions).
func (zc *ZaptecCollector) computeLiveCumulative(chargerID int, details *zaptec.ChargerDetails, currentState, previousState int, livePowerKw, sessionEnergyKwh float64) float64 {
	now := time.Now()
	signed := details.SignedMeterValueKwh
	// Prefer the live power kW already computed from StateId 513, falling
	// back to chargerDetails.TotalChargePower (Watts) when it's missing.
	powerKw := livePowerKw
	if powerKw <= 0 {
		powerKw = details.TotalChargePower / 1000.0
	}

	zc.mu.Lock()
	defer zc.mu.Unlock()

	// True session boundary = transition involving state 1 (disconnected).
	// Zaptec's OperatingMode 5 is "finished/paused" — the cable is still
	// plugged in and a small trickle charge can still flow, so we *don't*
	// reset trackers on a 3→5 (or 3→2) transition. Only when the cable is
	// physically pulled (state→1) do we clear and start fresh.
	if currentState != 1 && previousState == 1 {
		zc.sessionBaselineKwh[chargerID] = signed
		zc.sessionEnergyAtAnchorKwh[chargerID] = sessionEnergyKwh
		zc.integratedSessionKwh[chargerID] = 0
		zc.lastPollTime[chargerID] = now
		return signed
	}
	if currentState == 1 && previousState != 1 {
		delete(zc.sessionBaselineKwh, chargerID)
		delete(zc.sessionEnergyAtAnchorKwh, chargerID)
		delete(zc.integratedSessionKwh, chargerID)
		zc.lastPollTime[chargerID] = now
		return signed
	}

	// Disconnected (no cable, no session): the signed value is authoritative.
	if currentState == 1 {
		zc.lastPollTime[chargerID] = now
		return signed
	}

	// Plugged in (state 2, 3, or 5). Keep tracking continuously across
	// 3↔5↔2 transitions so any trickle delivery during a paused window
	// gets captured by the SessionEnergy / power-integration signals.
	last, hasLast := zc.lastPollTime[chargerID]
	zc.lastPollTime[chargerID] = now

	baseline, hasBaseline := zc.sessionBaselineKwh[chargerID]
	if !hasBaseline {
		// Mid-session restart with no baseline (e.g., service started
		// while the cable was already plugged in). Anchor to current.
		zc.sessionBaselineKwh[chargerID] = signed
		zc.sessionEnergyAtAnchorKwh[chargerID] = sessionEnergyKwh
		zc.integratedSessionKwh[chargerID] = 0
		baseline = signed
	}

	if hasLast {
		dtHours := now.Sub(last).Hours()
		if dtHours > 0 && dtHours < 1 { // ignore absurdly large gaps (restart)
			zc.integratedSessionKwh[chargerID] += powerKw * dtHours
		}
	}
	integrated := zc.integratedSessionKwh[chargerID]

	// SessionEnergy_kWh (StateId 553) is cumulative since session start —
	// not since our last re-anchor. Subtract the value captured at the
	// anchor so we add only the delta since then.
	sessionDelta := sessionEnergyKwh - zc.sessionEnergyAtAnchorKwh[chargerID]
	if sessionDelta < 0 {
		sessionDelta = 0
	}

	// Three candidates for the live cumulative — pick the highest so we
	// never go backwards and the freshest signal wins.
	estimate := signed
	if v := baseline + sessionDelta; v > estimate {
		estimate = v
	}
	if v := baseline + integrated; v > estimate {
		estimate = v
	}

	// If the signed reading just leapt ahead of our estimates (typically
	// because a new OCMF T arrived at the hour), re-anchor: keep the gap
	// and restart the local trackers from this signed point. We snapshot
	// the current sessionEnergy so future polls add only the delta from
	// the anchor — never double-counting energy already in `signed`.
	if signed >= estimate {
		zc.sessionBaselineKwh[chargerID] = signed
		zc.sessionEnergyAtAnchorKwh[chargerID] = sessionEnergyKwh
		zc.integratedSessionKwh[chargerID] = 0
		return signed
	}
	return estimate
}

func (zc *ZaptecCollector) writeIdleReadingIfNeeded(chargerID int, chargerName string, totalEnergy float64, state string) {
	shouldWrite, interval := zc.shouldWriteIdleReading(chargerID)
	if !shouldWrite {
		return
	}

	zc.mu.RLock()
	activeSessionID := zc.activeSessionIDs[chargerID]
	zc.mu.RUnlock()

	gapUserID := zc.dbHandler.GetGapUserID(chargerID, activeSessionID)

	if activeSessionID != "" {
		log.Printf("Zaptec: [%s] Gap during active session %s, using user_id: %s",
			chargerName, activeSessionID, gapUserID)
	} else {
		log.Printf("Zaptec: [%s] Gap after session end, charger available (no user)", chargerName)
	}

	// State is whatever Zaptec's OperatingMode reports at the polling instant
	// ("1"=disconnected, "2"=waiting, "3"=charging, "5"=finished). The
	// cumulative meter value is the truth — the state column only annotates
	// what the charger thinks it's doing right now, so we trust the live API.
	written := zc.dbHandler.WriteIdleReading(chargerID, gapUserID, interval, totalEnergy, state)
	
	if written {
		zc.mu.Lock()
		zc.lastIdleWrite[chargerID] = interval
		zc.mu.Unlock()

		timestamp := interval.Format("2006-01-02 15:04:05-07:00")
		label := "IDLE READING"
		if state == "3" {
			label = "CHARGING SNAPSHOT"
		}
		log.Printf("Zaptec: [%s] ⏱ %s: Time=%s, Energy=%.3f kWh, State=%s",
			chargerName, label, timestamp, totalEnergy, state)
	}
}

func (zc *ZaptecCollector) shouldWriteIdleReading(chargerID int) (bool, time.Time) {
	now := time.Now().In(zc.localTimezone)
	
	minutes := now.Minute()
	var roundedMinutes int
	if minutes < 15 {
		roundedMinutes = 0
	} else if minutes < 30 {
		roundedMinutes = 15
	} else if minutes < 45 {
		roundedMinutes = 30
	} else {
		roundedMinutes = 45
	}
	currentInterval := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), roundedMinutes, 0, 0, zc.localTimezone)
	
	zc.mu.RLock()
	lastWrite, hasLastWrite := zc.lastIdleWrite[chargerID]
	zc.mu.RUnlock()
	
	if hasLastWrite && !lastWrite.Before(currentInterval) {
		return false, time.Time{}
	}
	
	timeSinceInterval := now.Sub(currentInterval)
	if timeSinceInterval > 2*time.Minute {
		return false, time.Time{}
	}
	
	return true, currentInterval
}

// ========== PUBLIC API FOR UI ==========

func (zc *ZaptecCollector) GetChargerData(chargerID int) (*zaptec.LiveData, bool) {
	zc.mu.RLock()
	defer zc.mu.RUnlock()
	
	data, exists := zc.liveChargerData[chargerID]
	if !exists || time.Since(data.Timestamp) > 30*time.Second {
		return nil, false
	}
	
	return data, true
}

func (zc *ZaptecCollector) GetLiveSession(chargerID int) (*zaptec.SessionData, bool) {
	zc.mu.RLock()
	defer zc.mu.RUnlock()
	
	data, exists := zc.liveChargerData[chargerID]
	if !exists || time.Since(data.Timestamp) > 30*time.Second {
		return nil, false
	}
	
	if data.OperatingMode != 3 {
		return nil, false
	}
	
	return &zaptec.SessionData{
		SessionID: data.SessionID,
		Energy:    data.SessionEnergy_kWh,
		StartTime: data.SessionStart,
		UserID:    data.UserID,
		UserName:  data.UserName,
		IsActive:  true,
		Power_kW:  data.CurrentPower_kW,
		Timestamp: data.Timestamp,
	}, true
}

func (zc *ZaptecCollector) GetConnectionStatus() map[string]interface{} {
	zc.mu.RLock()
	defer zc.mu.RUnlock()
	
	chargerStatuses := make(map[int]map[string]interface{})
	
	rows, err := zc.db.Query(`
		SELECT id, name, connection_config
		FROM chargers 
		WHERE is_active = 1 AND connection_type = 'zaptec_api'
	`)
	if err != nil {
		return map[string]interface{}{"zaptec_charger_connections": chargerStatuses}
	}
	defer rows.Close()
	
	for rows.Next() {
		var id int
		var name, configJSON string
		
		if err := rows.Scan(&id, &name, &configJSON); err != nil {
			continue
		}
		
		var config zaptec.ConnectionConfig
		json.Unmarshal([]byte(configJSON), &config)
		
		data, exists := zc.liveChargerData[id]
		isConnected := exists && time.Since(data.Timestamp) < 30*time.Second
		
		status := map[string]interface{}{
			"charger_name":    name,
			"charger_id":      config.ChargerID,
			"is_connected":    isConnected,
			"last_update":     "",
			"is_online":       false,
			"collection_mode": "OCMF + Gap Filling",
		}
		
		if exists {
			status["last_update"] = data.Timestamp.Format("2006-01-02 15:04:05")
			status["is_online"] = data.IsOnline
			status["current_power_kw"] = data.CurrentPower_kW
			status["total_energy_kwh"] = data.TotalEnergy_kWh
			status["state_description"] = data.StateDescription
			status["operating_mode"] = data.OperatingMode
			status["session_open"] = data.SessionOpen
			
			if data.OperatingMode == 3 {
				status["live_session"] = map[string]interface{}{
					"session_id":     data.SessionID,
					"energy_kwh":     data.SessionEnergy_kWh,
					"start_time":     data.SessionStart.Format(time.RFC3339),
					"duration":       zaptec.FormatDuration(time.Since(data.SessionStart)),
					"user_id":        data.UserID,
					"power_kw":       data.CurrentPower_kW,
					"is_active":      true,
					"note":           "Live session - OCMF data written after completion",
				}
			} else if data.SessionID != "" {
				status["last_session"] = map[string]interface{}{
					"session_id": data.SessionID,
					"energy_kwh": data.SessionEnergy_kWh,
					"user_id":    data.UserID,
					"user_name":  data.UserName,
				}
			}
		}
		
		// Release gate (Loxone Privat/Geschäftlich): who is charging / waiting.
		if rel, err := zaptec.LoadReleaseState(zc.db, id); err == nil && (config.ReleaseRequired || rel.Token != "") {
			info := map[string]interface{}{
				"enabled":   config.ReleaseRequired,
				"connected": rel.Connected == 1,
				"waiting":   rel.Waiting == 1,
				"released":  rel.Released == 1,
				"user":      rel.User,
				"token":     rel.Token,
			}
			if rel.Token != "" {
				var userName string
				zc.db.QueryRow(`
					SELECT TRIM(COALESCE(first_name,'') || ' ' || COALESCE(last_name,''))
					FROM users
					WHERE ',' || REPLACE(COALESCE(charger_ids,''), ' ', '') || ',' LIKE '%,' || ? || ',%'
					LIMIT 1
				`, rel.Token).Scan(&userName)
				info["user_name"] = userName
			}
			status["release"] = info
		}

		if _, hasToken := zc.accessTokens[id]; hasToken {
			status["token_expires"] = zc.tokenExpiries[id].Format("2006-01-02 15:04:05")
		}
		
		chargerStatuses[id] = status
	}
	
	return map[string]interface{}{
		"zaptec_charger_connections": chargerStatuses,
		"collection_mode":            "Optimized: OCMF SignedSession + 15-min Gap Filling + Fallback Detection",
	}
}

func (zc *ZaptecCollector) GetAllAvailableChargers() ([]map[string]interface{}, error) {
	var configJSON string
	err := zc.db.QueryRow(`
		SELECT connection_config
		FROM chargers 
		WHERE is_active = 1 AND connection_type = 'zaptec_api'
		LIMIT 1
	`).Scan(&configJSON)
	
	if err != nil {
		return nil, err
	}
	
	var config zaptec.ConnectionConfig
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return nil, err
	}
	
	token, err := zc.authHandler.GetAccessToken(0, config)
	if err != nil {
		return nil, err
	}
	
	return zc.apiClient.GetAllAvailableChargers(token)
}

// SyncResult summarises a chargehistory backfill for one charger.
type SyncResult struct {
	ChargerID    int    `json:"charger_id"`
	ChargerName  string `json:"charger_name"`
	From         string `json:"from"`
	To           string `json:"to"`
	Fetched      int    `json:"fetched"`        // sessions returned by Zaptec
	OCMFParsed   int    `json:"ocmf_parsed"`    // sessions with usable SignedSession
	Fallback     int    `json:"fallback"`       // sessions written via fallback (no OCMF)
	Skipped      int    `json:"skipped"`        // already-processed sessions
	Errors       int    `json:"errors"`         // sessions that failed to write
	ErrorMessage string `json:"error,omitempty"`
}

// SyncChargeHistoryRange pulls every session from Zaptec's chargehistory API
// between `from` and `to` for the given charger and writes it to the local
// charger_sessions table. The unique index on (charger_id, session_time)
// combined with INSERT OR REPLACE in the OCMF writer means re-running this
// for an overlapping range is safe — existing rows are kept or upgraded to
// the signed reading, never duplicated.
func (zc *ZaptecCollector) SyncChargeHistoryRange(chargerID int, from, to time.Time) (*SyncResult, error) {
	result := &SyncResult{
		ChargerID: chargerID,
		From:      from.Format(time.RFC3339),
		To:        to.Format(time.RFC3339),
	}

	if !to.After(from) {
		return result, fmt.Errorf("'to' must be after 'from'")
	}

	// Look up the local charger row to recover its Zaptec config + display name.
	var name, configJSON string
	err := zc.db.QueryRow(`
		SELECT name, connection_config
		FROM chargers
		WHERE id = ? AND is_active = 1 AND connection_type = 'zaptec_api'
	`, chargerID).Scan(&name, &configJSON)
	if err != nil {
		return result, fmt.Errorf("charger %d is not a Zaptec API charger: %v", chargerID, err)
	}
	result.ChargerName = name

	var config zaptec.ConnectionConfig
	if err := json.Unmarshal([]byte(configJSON), &config); err != nil {
		return result, fmt.Errorf("invalid Zaptec config: %v", err)
	}

	token, err := zc.authHandler.GetAccessToken(chargerID, config)
	if err != nil {
		return result, fmt.Errorf("zaptec auth: %v", err)
	}

	sessions, err := zc.apiClient.GetChargeHistoryRange(token, config.ChargerID, from, to)
	if err != nil {
		return result, fmt.Errorf("zaptec chargehistory: %v", err)
	}
	result.Fetched = len(sessions)

	// Determine the latest completed-session end timestamp returned by the
	// API. Anything after that is owned by the live polling snapshots — we
	// must not wipe or idle-fill past that boundary, otherwise an active
	// charging session that the API hasn't surfaced yet (or is in progress
	// right now) gets erased and the dashboard goes back to 0.
	var lastSessionEnd time.Time
	for i := range sessions {
		end := zaptec.ParseZaptecTime(sessions[i].EndDateTime, zc.localTimezone)
		if end.After(lastSessionEnd) {
			lastSessionEnd = end
		}
	}

	// Effective wipe + idle-fill end: cap the user's requested `to` at
	//   - the bucket immediately after the last completed session ends, so
	//     we cleanly re-import the OCMF data for that session and one final
	//     idle row but never reach into "now" territory, AND
	//   - the wall-clock now, so we never write rows in the future.
	// If the API returned no sessions in this range, leave both DB and live
	// snapshots untouched — there's nothing to clean up.
	if len(sessions) == 0 {
		log.Printf("[ZAPTEC-SYNC] [%s] no sessions in [%s, %s); leaving existing rows untouched",
			name, from.Format(time.RFC3339), to.Format(time.RFC3339))
		zc.logToDatabase("Zaptec History Sync",
			fmt.Sprintf("Charger '%s' (%s → %s): no sessions returned, no changes",
				name, result.From, result.To))
		return result, nil
	}
	effectiveTo := to
	if !lastSessionEnd.IsZero() {
		boundary := zc.alignTo15Min(lastSessionEnd).Add(15 * time.Minute)
		if boundary.Before(effectiveTo) {
			effectiveTo = boundary
		}
	}
	now := time.Now()
	if effectiveTo.After(now) {
		effectiveTo = now
	}
	if !effectiveTo.After(from) {
		effectiveTo = from // nothing to wipe; loops below become no-ops
	}

	// Clean reimport: wipe any rows we already have in [from, effectiveTo)
	// for this charger so legacy non-15-min-aligned timestamps and partial
	// OCMF rows from earlier code paths don't survive. INSERT OR REPLACE
	// alone can't fix those because they live at *different* session_time
	// values than the buckets we now write.
	delFrom := from.In(zc.localTimezone).Format("2006-01-02 15:04:05-07:00")
	delTo := effectiveTo.In(zc.localTimezone).Format("2006-01-02 15:04:05-07:00")
	if res, err := zc.db.Exec(`
		DELETE FROM charger_sessions
		WHERE charger_id = ? AND session_time >= ? AND session_time < ?
	`, chargerID, delFrom, delTo); err != nil {
		log.Printf("[ZAPTEC-SYNC] [%s] failed to wipe existing rows in range: %v", name, err)
	} else if removed, _ := res.RowsAffected(); removed > 0 {
		log.Printf("[ZAPTEC-SYNC] [%s] wiped %d existing rows in [%s, %s) before reimport",
			name, removed, delFrom, delTo)
	}

	// Track each successfully written session's bucket range and energy so
	// we can fill the gaps between sessions with idle (state="1") rows.
	var ranges []sessionRangeForFill

	for i := range sessions {
		s := &sessions[i]

		// We just wiped the on-disk rows for this range, so don't let the
		// in-memory processed-set cause us to skip a session we now want to
		// write again. Always reprocess.
		// Try the signed OCMF path first. Falls back to start/end-only when
		// the signed payload isn't available (e.g., very old sessions).
		completed, parseErr := zc.sessionProcessor.ParseSignedSession(s, chargerID, name)
		if parseErr != nil || completed == nil {
			if writeErr := zc.dbHandler.WriteSessionFallback(s, chargerID, name); writeErr != nil {
				log.Printf("[ZAPTEC-SYNC] [%s] fallback write failed for session %s: %v", name, s.ID, writeErr)
				result.Errors++
				continue
			}
			result.Fallback++
		} else {
			dense, writeErr := zc.dbHandler.WriteSessionToDatabase(completed)
			if writeErr != nil {
				log.Printf("[ZAPTEC-SYNC] [%s] OCMF write failed for session %s: %v", name, s.ID, writeErr)
				result.Errors++
				continue
			}
			result.OCMFParsed++
			if len(dense) > 0 {
				ranges = append(ranges, sessionRangeForFill{
					startBucket: dense[0].Timestamp,
					endBucket:   dense[len(dense)-1].Timestamp,
					startEnergy: dense[0].Energy_kWh,
					endEnergy:   dense[len(dense)-1].Energy_kWh,
				})
			}
		}

		zc.mu.Lock()
		zc.processedSessions[s.ID] = true
		zc.mu.Unlock()
	}

	// Fill the idle gaps inside [from, effectiveTo). Cumulative meter values
	// stay flat between sessions (no charging means no energy delta), so we
	// carry the last known value forward at every 15-min boundary.
	// State="1" marks these rows as disconnected/idle so they're visually
	// distinct from charging state="3". Capping at effectiveTo keeps live
	// polling rows (anything after the last completed session) untouched.
	idleWritten := zc.fillIdleGaps(chargerID, from, effectiveTo, ranges)
	if idleWritten > 0 {
		log.Printf("[ZAPTEC-SYNC] [%s] wrote %d idle gap rows", name, idleWritten)
	}

	zc.logToDatabase("Zaptec History Sync",
		fmt.Sprintf("Charger '%s' (%s → %s): fetched=%d, ocmf=%d, fallback=%d, idle_gaps=%d, errors=%d",
			name, result.From, result.To, result.Fetched, result.OCMFParsed,
			result.Fallback, idleWritten, result.Errors))

	return result, nil
}

// fillIdleGaps writes flat-energy idle rows (state="1") at every 15-min
// boundary in [from, to) that isn't already covered by a session bucket.
// `ranges` must contain the (start, end, energy) of each session that was
// successfully written. Sessions are sorted by start time before walking.
func (zc *ZaptecCollector) fillIdleGaps(chargerID int, from, to time.Time, ranges []sessionRangeForFill) int {
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].startBucket.Before(ranges[j].startBucket) })

	fromBucket := zc.alignTo15Min(from)
	toBucket := zc.alignTo15Min(to)
	if !toBucket.After(fromBucket) {
		return 0
	}

	written := 0
	cursor := fromBucket
	// Carry-forward energy for the first gap: use the first session's start
	// energy (cumulative was that value before charging started); fall back
	// to 0 if there are no sessions at all.
	var carryEnergy float64
	if len(ranges) > 0 {
		carryEnergy = ranges[0].startEnergy
	}

	for _, r := range ranges {
		// Skip sessions outside the requested range.
		if !r.endBucket.After(fromBucket) || !r.startBucket.Before(toBucket) {
			continue
		}
		gapEnd := r.startBucket
		if gapEnd.After(toBucket) {
			gapEnd = toBucket
		}
		if gapEnd.After(cursor) {
			n, _ := zc.dbHandler.WriteIdleRun(chargerID, "", cursor, gapEnd, carryEnergy)
			written += n
		}
		// Advance cursor to the bucket *after* this session ends.
		next := r.endBucket.Add(15 * time.Minute)
		if next.After(cursor) {
			cursor = next
		}
		carryEnergy = r.endEnergy
	}

	if cursor.Before(toBucket) {
		n, _ := zc.dbHandler.WriteIdleRun(chargerID, "", cursor, toBucket, carryEnergy)
		written += n
	}

	return written
}

// alignTo15Min rounds DOWN to the previous 15-min boundary in the local TZ.
// Used to align the requested [from, to) range to bucket edges.
func (zc *ZaptecCollector) alignTo15Min(t time.Time) time.Time {
	local := t.In(zc.localTimezone)
	rounded := (local.Minute() / 15) * 15
	return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), rounded, 0, 0, zc.localTimezone)
}

// sessionRangeForFill mirrors the inline struct used by SyncChargeHistoryRange
// so it can be passed to fillIdleGaps. Kept package-private — only the
// sync flow needs it.
type sessionRangeForFill struct {
	startBucket time.Time
	endBucket   time.Time
	startEnergy float64
	endEnergy   float64
}

// Legacy compatibility methods
func (zc *ZaptecCollector) GetCompletedSession(chargerID int) (*zaptec.CompletedSession, bool) {
	return nil, false
}

func (zc *ZaptecCollector) MarkSessionProcessed(sessionID string) {
	// No-op - sessions are automatically marked as processed
}

// openSessionWhileConnected reports whether the charger still has an open
// session although it is not charging right now: the car is connected and
// charging has finished or paused (operating mode 5) and the charger reports a
// session id. Its session energy (StateId 553) then belongs to that open
// session, not to the last completed one.
func openSessionWhileConnected(operatingMode int, stateData map[int]string) (string, bool) {
	if operatingMode != 5 {
		return "", false
	}
	id := strings.TrimSpace(stateData[721])
	if id == "" || id == "null" || id == "00000000-0000-0000-0000-000000000000" {
		return "", false
	}
	if _, ok := stateData[553]; !ok {
		return "", false
	}
	return id, true
}

// zaptecHistoryInterval is how long an idle charger's charge history is reused
// before the API is asked again. Session ends are still processed right away
// (processCompletedSession fetches fresh history); this only throttles the
// idle fallback scan, which used to call the API every 10 seconds.
const zaptecHistoryInterval = 2 * time.Minute

type cachedChargeHistory struct {
	fetchedAt time.Time
	items     []zaptec.ChargeHistory
}

func (zc *ZaptecCollector) recentHistoryCached(chargerID int, token, zaptecChargerID string) ([]zaptec.ChargeHistory, error) {
	zc.mu.RLock()
	c, ok := zc.historyCache[chargerID]
	zc.mu.RUnlock()
	if ok && time.Since(c.fetchedAt) < zaptecHistoryInterval {
		return c.items, nil
	}
	items, err := zc.apiClient.GetRecentChargeHistory(token, zaptecChargerID, 5)
	if err != nil {
		return nil, err
	}
	zc.mu.Lock()
	zc.historyCache[chargerID] = cachedChargeHistory{fetchedAt: time.Now(), items: items}
	zc.mu.Unlock()
	return items, nil
}
