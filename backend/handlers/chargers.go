package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/aj9599/zev-billing/backend/models"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

type ChargerHandler struct {
	db            *sql.DB
	dataCollector *services.DataCollector
}

func NewChargerHandler(db *sql.DB, dataCollector *services.DataCollector) *ChargerHandler {
	return &ChargerHandler{
		db:            db,
		dataCollector: dataCollector,
	}
}

func (h *ChargerHandler) List(w http.ResponseWriter, r *http.Request) {
	buildingID := r.URL.Query().Get("building_id")

	query := `
		SELECT id, name, brand, preset, building_id, connection_type,
		       connection_config, supports_priority, billing_method, notes, is_active,
		       sort_order, created_at, updated_at
		FROM chargers
	`

	var rows *sql.Rows
	var err error

	if buildingID != "" {
		query += " WHERE building_id = ? ORDER BY sort_order ASC, id ASC"
		rows, err = h.db.Query(query, buildingID)
	} else {
		query += " ORDER BY sort_order ASC, id ASC"
		rows, err = h.db.Query(query)
	}

	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	chargers := []models.Charger{}
	for rows.Next() {
		var c models.Charger
		err := rows.Scan(
			&c.ID, &c.Name, &c.Brand, &c.Preset, &c.BuildingID, &c.ConnectionType,
			&c.ConnectionConfig, &c.SupportsPriority, &c.BillingMethod, &c.Notes, &c.IsActive,
			&c.SortOrder, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			continue
		}
		chargers = append(chargers, c)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(chargers)
}

// Reorder persists a new display order for chargers. The client sends the ids in
// the order they should appear; each row's sort_order is set to its position.
func (h *ChargerHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	var req ReorderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.IDs) == 0 {
		respondWithError(w, http.StatusBadRequest, "ids is required")
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare("UPDATE chargers SET sort_order = ? WHERE id = ?")
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Database error")
		return
	}
	defer stmt.Close()

	for i, id := range req.IDs {
		if _, err := stmt.Exec(i, id); err != nil {
			respondWithError(w, http.StatusInternalServerError, "Failed to update order")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to save order")
		return
	}

	respondWithJSON(w, http.StatusOK, map[string]interface{}{"success": true})
}

func (h *ChargerHandler) Get(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	var c models.Charger
	err = h.db.QueryRow(`
		SELECT id, name, brand, preset, building_id, connection_type,
		       connection_config, supports_priority, billing_method, notes, is_active,
		       created_at, updated_at
		FROM chargers WHERE id = ?
	`, id).Scan(
		&c.ID, &c.Name, &c.Brand, &c.Preset, &c.BuildingID, &c.ConnectionType,
		&c.ConnectionConfig, &c.SupportsPriority, &c.BillingMethod, &c.Notes, &c.IsActive,
		&c.CreatedAt, &c.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		http.Error(w, "Charger not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c)
}

func (h *ChargerHandler) Create(w http.ResponseWriter, r *http.Request) {
	var c models.Charger
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Default the billing method when the client doesn't specify one: Zaptec cloud
	// chargers have no usable charge mode, so they bill best with a proportional
	// solar split; everything else keeps the classic mode-based billing.
	if c.BillingMethod == "" {
		if c.ConnectionType == "zaptec_api" || c.ConnectionType == "e3dc_api" {
			c.BillingMethod = "solar_split"
		} else {
			c.BillingMethod = "mode_based"
		}
	}

	// Connection preset: copy host/user/password from the referenced preset.
	if cfg, perr := services.ApplyProfileToConfig(h.db, "charger", c.ConnectionType, c.ConnectionConfig); perr == nil {
		c.ConnectionConfig = cfg
	}

	result, err := h.db.Exec(`
		INSERT INTO chargers (
			name, brand, preset, building_id, connection_type,
			connection_config, supports_priority, billing_method, notes, is_active
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, c.Name, c.Brand, c.Preset, c.BuildingID, c.ConnectionType,
		c.ConnectionConfig, c.SupportsPriority, c.BillingMethod, c.Notes, c.IsActive)

	if err != nil {
		http.Error(w, "Failed to create charger", http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	c.ID = int(id)

	// Append new charger at the end of the custom display order.
	if _, err := h.db.Exec(`UPDATE chargers SET sort_order = (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM chargers c2 WHERE c2.id != ?) WHERE id = ?`, id, id); err != nil {
		log.Printf("Warning: failed to set sort_order for new charger %d: %v", id, err)
	}

	// If it's a UDP charger, restart UDP listeners
	if c.ConnectionType == "udp" {
		log.Printf("New UDP charger created, restarting UDP listeners...")
		go h.dataCollector.RestartUDPListeners()
	}

	// If it's a Loxone API charger, restart Loxone connections
	if c.ConnectionType == "loxone_api" {
		log.Printf("New Loxone API charger created, restarting Loxone connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts Loxone connections
	}

	// If it's a Zaptec API charger, restart Zaptec connections
	if c.ConnectionType == "zaptec_api" {
		log.Printf("New Zaptec API charger created, restarting Zaptec connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts Zaptec connections
	}

	// HTTP and Modbus TCP chargers are polled by the charger poll collector
	if c.ConnectionType == "http" || c.ConnectionType == "modbus_tcp" {
		log.Printf("HTTP/Modbus charger created, reloading charger polling...")
		go h.dataCollector.RestartUDPListeners()
	}

	// If it's an E3/DC wallbox charger, restart E3/DC connections
	if c.ConnectionType == "e3dc_api" {
		log.Printf("New E3/DC charger created, restarting E3/DC connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts E3/DC connections
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(c)
}

func (h *ChargerHandler) Update(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	var c models.Charger
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	if c.BillingMethod == "" {
		if c.ConnectionType == "zaptec_api" || c.ConnectionType == "e3dc_api" {
			c.BillingMethod = "solar_split"
		} else {
			c.BillingMethod = "mode_based"
		}
	}

	// Connection preset: copy host/user/password from the referenced preset.
	if cfg, perr := services.ApplyProfileToConfig(h.db, "charger", c.ConnectionType, c.ConnectionConfig); perr == nil {
		c.ConnectionConfig = cfg
	}

	_, err = h.db.Exec(`
		UPDATE chargers SET
			name = ?, brand = ?, preset = ?, building_id = ?,
			connection_type = ?, connection_config = ?,
			supports_priority = ?, billing_method = ?, notes = ?, is_active = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, c.Name, c.Brand, c.Preset, c.BuildingID, c.ConnectionType,
		c.ConnectionConfig, c.SupportsPriority, c.BillingMethod, c.Notes, c.IsActive, id)

	if err != nil {
		http.Error(w, "Failed to update charger", http.StatusInternalServerError)
		return
	}

	c.ID = id

	// If it's a UDP charger, restart UDP listeners
	if c.ConnectionType == "udp" {
		log.Printf("UDP charger updated, restarting UDP listeners...")
		go h.dataCollector.RestartUDPListeners()
	}

	// If it's a Loxone API charger, restart Loxone connections
	if c.ConnectionType == "loxone_api" {
		log.Printf("Loxone API charger updated, restarting Loxone connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts Loxone connections
	}

	// If it's a Zaptec API charger, restart Zaptec connections
	if c.ConnectionType == "zaptec_api" {
		log.Printf("Zaptec API charger updated, restarting Zaptec connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts Zaptec connections
	}

	// HTTP and Modbus TCP chargers are polled by the charger poll collector
	if c.ConnectionType == "http" || c.ConnectionType == "modbus_tcp" {
		log.Printf("HTTP/Modbus charger updated, reloading charger polling...")
		go h.dataCollector.RestartUDPListeners()
	}

	// If it's an E3/DC wallbox charger, restart E3/DC connections
	if c.ConnectionType == "e3dc_api" {
		log.Printf("E3/DC charger updated, restarting E3/DC connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts E3/DC connections
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c)
}

// GetDeletionImpact returns information about what will be deleted
func (h *ChargerHandler) GetDeletionImpact(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	// Get charger info
	var chargerName string
	err = h.db.QueryRow("SELECT name FROM chargers WHERE id = ?", id).Scan(&chargerName)
	if err == sql.ErrNoRows {
		http.Error(w, "Charger not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	// Count charger sessions
	var sessionsCount int
	err = h.db.QueryRow("SELECT COUNT(*) FROM charger_sessions WHERE charger_id = ?", id).Scan(&sessionsCount)
	if err != nil {
		sessionsCount = 0
	}

	// Get date range of sessions
	var oldestSession, newestSession sql.NullString
	h.db.QueryRow(`
		SELECT MIN(session_time), MAX(session_time) 
		FROM charger_sessions 
		WHERE charger_id = ?
	`, id).Scan(&oldestSession, &newestSession)

	impact := map[string]interface{}{
		"charger_id":     id,
		"charger_name":   chargerName,
		"sessions_count": sessionsCount,
		"oldest_session": oldestSession.String,
		"newest_session": newestSession.String,
		"has_data":       sessionsCount > 0,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(impact)
}

func (h *ChargerHandler) Delete(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	// Check if it's a UDP, Loxone API, or Zaptec API charger before deletion
	var connectionType, chargerName string
	err = h.db.QueryRow("SELECT connection_type, name FROM chargers WHERE id = ?", id).Scan(&connectionType, &chargerName)
	if err == sql.ErrNoRows {
		http.Error(w, "Charger not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	// Start a transaction for cascade deletion
	tx, err := h.db.Begin()
	if err != nil {
		log.Printf("Failed to start transaction: %v", err)
		http.Error(w, "Failed to start deletion", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	// Delete all charger sessions first
	result, err := tx.Exec("DELETE FROM charger_sessions WHERE charger_id = ?", id)
	if err != nil {
		log.Printf("Failed to delete charger sessions: %v", err)
		http.Error(w, "Failed to delete charger sessions", http.StatusInternalServerError)
		return
	}
	rowsAffected, _ := result.RowsAffected()
	log.Printf("Deleted %d charger sessions for charger %d (%s)", rowsAffected, id, chargerName)

	// Delete the charger
	_, err = tx.Exec("DELETE FROM chargers WHERE id = ?", id)
	if err != nil {
		log.Printf("Failed to delete charger: %v", err)
		http.Error(w, "Failed to delete charger", http.StatusInternalServerError)
		return
	}

	// Commit the transaction
	if err := tx.Commit(); err != nil {
		log.Printf("Failed to commit transaction: %v", err)
		http.Error(w, "Failed to commit deletion", http.StatusInternalServerError)
		return
	}

	log.Printf("Successfully deleted charger %d (%s) and %d sessions", id, chargerName, rowsAffected)

	// If it was a UDP charger, restart UDP listeners
	if connectionType == "udp" {
		log.Printf("UDP charger deleted, restarting UDP listeners...")
		go h.dataCollector.RestartUDPListeners()
	}

	// If it was a Loxone API charger, restart Loxone connections
	if connectionType == "loxone_api" {
		log.Printf("Loxone API charger deleted, restarting Loxone connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts Loxone connections
	}

	// If it was a Zaptec API charger, restart Zaptec connections
	if connectionType == "zaptec_api" {
		log.Printf("Zaptec API charger deleted, restarting Zaptec connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts Zaptec connections
	}

	// HTTP and Modbus TCP chargers are polled by the charger poll collector
	if connectionType == "http" || connectionType == "modbus_tcp" {
		log.Printf("HTTP/Modbus charger deleted, reloading charger polling...")
		go h.dataCollector.RestartUDPListeners()
	}

	// If it was an E3/DC wallbox charger, restart E3/DC connections
	if connectionType == "e3dc_api" {
		log.Printf("E3/DC charger deleted, restarting E3/DC connections...")
		go h.dataCollector.RestartUDPListeners() // This also restarts E3/DC connections
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ChargerHandler) GetLatestSessions(w http.ResponseWriter, r *http.Request) {
	// Query to get the latest session for each charger
	query := `
		SELECT 
			cs.charger_id,
			cs.power_kwh,
			cs.state,
			cs.mode,
			cs.session_time
		FROM charger_sessions cs
		INNER JOIN (
			SELECT charger_id, MAX(session_time) as max_time
			FROM charger_sessions
			WHERE session_time >= datetime('now', '-1 hour')
			GROUP BY charger_id
		) latest ON cs.charger_id = latest.charger_id AND cs.session_time = latest.max_time
		WHERE EXISTS (
			SELECT 1 FROM chargers c 
			WHERE c.id = cs.charger_id AND c.is_active = 1
		)
	`

	rows, err := h.db.Query(query)
	if err != nil {
		log.Printf("Error querying latest charger sessions: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type LatestSession struct {
		ChargerID   int     `json:"charger_id"`
		PowerKWh    float64 `json:"power_kwh"`
		State       string  `json:"state"`
		Mode        string  `json:"mode"`
		SessionTime string  `json:"session_time"`
	}

	sessions := []LatestSession{}
	for rows.Next() {
		var s LatestSession
		err := rows.Scan(
			&s.ChargerID,
			&s.PowerKWh,
			&s.State,
			&s.Mode,
			&s.SessionTime,
		)
		if err != nil {
			log.Printf("Error scanning charger session: %v", err)
			continue
		}
		sessions = append(sessions, s)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sessions)
}

// GetLiveData returns enhanced real-time data
func (h *ChargerHandler) GetLiveData(w http.ResponseWriter, r *http.Request) {
	type LiveSessionData struct {
		SessionID string  `json:"session_id"`
		Energy    float64 `json:"energy"`
		StartTime string  `json:"start_time"`
		Duration  string  `json:"duration"`
		UserName  string  `json:"user_name"`
		IsActive  bool    `json:"is_active"`
		PowerKW   float64 `json:"power_kw"`
	}

	type LiveChargerData struct {
		ChargerID        int              `json:"charger_id"`
		ChargerName      string           `json:"charger_name"`
		ConnectionType   string           `json:"connection_type"`
		PowerKWh         float64          `json:"power_kwh"`
		State            string           `json:"state"`
		StateDescription string           `json:"state_description,omitempty"`
		Mode             string           `json:"mode"`
		LastUpdate       string           `json:"last_update"`
		TotalEnergy      float64          `json:"total_energy,omitempty"`
		SessionEnergy    float64          `json:"session_energy,omitempty"`
		SessionSolar     float64          `json:"session_solar_kwh,omitempty"`
		SessionGrid      float64          `json:"session_grid_kwh,omitempty"`
		IsOnline         bool             `json:"is_online,omitempty"`
		CurrentPowerKW   float64          `json:"current_power_kw,omitempty"`
		Voltage          float64          `json:"voltage,omitempty"`
		Current          float64          `json:"current,omitempty"`
		RFID             string           `json:"rfid,omitempty"`
		LiveSession      *LiveSessionData `json:"live_session,omitempty"`
		SessionOpen      bool             `json:"session_open,omitempty"`

		// Enhanced Loxone statistics
		LastSessionEnergy   float64 `json:"last_session_energy,omitempty"`
		LastSessionDuration float64 `json:"last_session_duration_sec,omitempty"`
		WeeklyEnergy        float64 `json:"weekly_energy,omitempty"`
		MonthlyEnergy       float64 `json:"monthly_energy,omitempty"`
		LastMonthEnergy     float64 `json:"last_month_energy,omitempty"`
		YearlyEnergy        float64 `json:"yearly_energy,omitempty"`
		LastYearEnergy      float64 `json:"last_year_energy,omitempty"`
	}

	// Get all active chargers - NO ID parameter validation needed
	rows, err := h.db.Query(`
		SELECT id, name, connection_type
		FROM chargers
		WHERE is_active = 1
	`)
	if err != nil {
		log.Printf("Error querying chargers: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	liveData := []LiveChargerData{}

	for rows.Next() {
		var chargerID int
		var chargerName, connectionType string

		if err := rows.Scan(&chargerID, &chargerName, &connectionType); err != nil {
			continue
		}

		data := LiveChargerData{
			ChargerID:      chargerID,
			ChargerName:    chargerName,
			ConnectionType: connectionType,
			State:          "0", // Default to unknown
			Mode:           "1", // Default to normal mode
		}

		// Get data from latest session (works for all charger types)
		// Use sql.NullFloat64 and sql.NullString for nullable fields
		var powerKWh sql.NullFloat64
		var state, mode, sessionTime sql.NullString

		err := h.db.QueryRow(`
			SELECT power_kwh, state, mode, session_time
			FROM charger_sessions
			WHERE charger_id = ?
			ORDER BY session_time DESC
			LIMIT 1
		`, chargerID).Scan(&powerKWh, &state, &mode, &sessionTime)

		if err == nil {
			// Only set values if they're valid (not NULL)
			if powerKWh.Valid {
				data.PowerKWh = powerKWh.Float64
				data.TotalEnergy = powerKWh.Float64
			}
			if state.Valid {
				data.State = state.String
			}
			if mode.Valid {
				data.Mode = mode.String
			}
			if sessionTime.Valid {
				data.LastUpdate = sessionTime.String
			}
		} else if err != sql.ErrNoRows {
			// Log errors other than "no rows"
			log.Printf("Error querying session for charger %d: %v", chargerID, err)
		}

		// HTTP / Modbus TCP chargers: current values from the poll collector
		if connectionType == "http" || connectionType == "modbus_tcp" {
			if polled, ok := h.dataCollector.GetPolledChargerData(chargerID); ok {
				data.PowerKWh = polled.Power
				data.TotalEnergy = polled.Power
				data.State = polled.State
				data.Mode = polled.Mode
				data.IsOnline = true
				data.LastUpdate = polled.LastUpdate.Format("2006-01-02 15:04:05")
			}
		}

		// For Zaptec chargers, get additional data from collector
		if connectionType == "zaptec_api" {
			if zaptecData, exists := h.dataCollector.GetZaptecChargerData(chargerID); exists {
				data.TotalEnergy = zaptecData.TotalEnergy
				data.SessionEnergy = zaptecData.SessionEnergy
				data.IsOnline = zaptecData.IsOnline
				data.CurrentPowerKW = zaptecData.Power_kW
				data.Voltage = zaptecData.Voltage
				data.Current = zaptecData.Current
				data.State = zaptecData.State
				data.Mode = zaptecData.Mode
				data.LastUpdate = zaptecData.Timestamp.Format("2006-01-02 15:04:05")
				data.SessionOpen = zaptecData.SessionOpen

				log.Printf("GetLiveData: Zaptec charger %s - State: %s, Power: %.2f kW, Total: %.3f kWh, Session: %.3f kWh, Online: %t",
					chargerName, data.State, data.CurrentPowerKW, data.TotalEnergy, data.SessionEnergy, data.IsOnline)

				// Get live session if available
				if liveSession, hasSession := h.dataCollector.GetZaptecLiveSession(chargerID); hasSession {
					// Validate the start time - don't send invalid timestamps
					if !liveSession.StartTime.IsZero() {
						duration := time.Since(liveSession.StartTime)
						data.LiveSession = &LiveSessionData{
							SessionID: liveSession.SessionID,
							Energy:    liveSession.Energy,
							StartTime: liveSession.StartTime.Format(time.RFC3339),
							Duration:  formatDuration(duration),
							UserName:  liveSession.UserName,
							IsActive:  liveSession.IsActive,
							PowerKW:   liveSession.Power_kW,
						}
						log.Printf("GetLiveData: Zaptec charger %s - Live session: %s, Energy: %.3f kWh, Duration: %s, StartTime: %s",
							chargerName, liveSession.SessionID, liveSession.Energy, formatDuration(duration), liveSession.StartTime.Format(time.RFC3339))
					} else {
						log.Printf("GetLiveData: Zaptec charger %s - Live session has zero/invalid start time, skipping", chargerName)
					}
				}
			} else {
				log.Printf("GetLiveData: No Zaptec data available for charger %s", chargerName)
			}
		}

		// For E3/DC wallbox chargers, enrich with live collector data
		if connectionType == "e3dc_api" {
			if e3dcData, exists := h.dataCollector.GetE3DCChargerData(chargerID); exists {
				data.TotalEnergy = e3dcData.TotalEnergy
				data.SessionEnergy = e3dcData.SessionEnergy
				data.SessionSolar = e3dcData.SessionSolarEnergy
				data.SessionGrid = e3dcData.SessionGridEnergy
				data.IsOnline = e3dcData.IsOnline
				data.CurrentPowerKW = e3dcData.Power_kW
				data.PowerKWh = e3dcData.TotalEnergy
				data.RFID = e3dcData.RFID
				if e3dcData.IsCharging {
					data.State = "3"
				} else if e3dcData.IsConnected {
					data.State = "2"
				} else {
					data.State = "1"
				}
				data.LastUpdate = e3dcData.Timestamp.Format("2006-01-02 15:04:05")
				log.Printf("GetLiveData: E3/DC charger %s - Charging: %t, Power: %.2f kW, Total: %.3f kWh",
					chargerName, e3dcData.IsCharging, data.CurrentPowerKW, data.TotalEnergy)
			}
		}

		// For Loxone chargers, get enhanced data from collector
		if connectionType == "loxone_api" {
			if loxoneData, exists := h.dataCollector.GetLoxoneChargerLiveData(chargerID); exists {
				// Core live data
				data.TotalEnergy = loxoneData.TotalEnergy_kWh
				data.SessionEnergy = loxoneData.SessionEnergy_kWh
				data.IsOnline = loxoneData.IsOnline
				data.CurrentPowerKW = loxoneData.CurrentPower_kW
				data.PowerKWh = loxoneData.TotalEnergy_kWh // Set PowerKWh for backward compatibility
				data.State = loxoneData.State
				data.StateDescription = loxoneData.StateDescription // Add state description
				data.Mode = loxoneData.Mode
				data.LastUpdate = loxoneData.Timestamp.Format("2006-01-02 15:04:05")

				// Enhanced statistics - ALWAYS populate if available
				data.LastSessionEnergy = loxoneData.LastSessionEnergy_kWh
				data.LastSessionDuration = loxoneData.LastSessionDuration_sec
				data.WeeklyEnergy = loxoneData.WeeklyEnergy_kWh
				data.MonthlyEnergy = loxoneData.MonthlyEnergy_kWh
				data.LastMonthEnergy = loxoneData.LastMonthEnergy_kWh
				data.YearlyEnergy = loxoneData.YearlyEnergy_kWh
				data.LastYearEnergy = loxoneData.LastYearEnergy_kWh

				log.Printf("GetLiveData: Loxone charger %s - State: %s (%s), Power: %.2f kW, Total: %.3f kWh, Session: %.3f kWh, Online: %t",
					chargerName, data.State, data.StateDescription, data.CurrentPowerKW, data.TotalEnergy, data.SessionEnergy, data.IsOnline)
				log.Printf("  Enhanced stats - Weekly: %.2f, Monthly: %.2f, Yearly: %.2f kWh",
					data.WeeklyEnergy, data.MonthlyEnergy, data.YearlyEnergy)

				// Get live session if available
				if activeSession, hasSession := h.dataCollector.GetLoxoneChargerActiveSession(chargerID); hasSession {
					// Validate the start time - don't send invalid timestamps
					if !activeSession.StartTime.IsZero() {
						duration := time.Since(activeSession.StartTime)
						data.LiveSession = &LiveSessionData{
							SessionID: fmt.Sprintf("loxone-%d-%s", chargerID, activeSession.StartTime.Format("20060102150405")),
							Energy:    data.SessionEnergy,
							StartTime: activeSession.StartTime.Format(time.RFC3339),
							Duration:  formatDuration(duration),
							UserName:  activeSession.UserID,
							IsActive:  loxoneData.ChargingActive,
							PowerKW:   data.CurrentPowerKW,
						}
						log.Printf("GetLiveData: Loxone charger %s - Active session, Energy: %.3f kWh, Duration: %s",
							chargerName, data.SessionEnergy, formatDuration(duration))
					} else {
						log.Printf("GetLiveData: Loxone charger %s - Active session has zero/invalid start time, skipping", chargerName)
					}
				}
			} else {
				log.Printf("GetLiveData: No Loxone data available for charger %s", chargerName)
			}
		}

		liveData = append(liveData, data)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(liveData)
}

// SyncZaptecHistory backfills charger_sessions from the Zaptec chargehistory
// API for a date range. The frontend posts {"from": "YYYY-MM-DD",
// "to": "YYYY-MM-DD"}; both bounds are inclusive in local time. The unique
// index on (charger_id, session_time) keeps re-runs idempotent.
func (h *ChargerHandler) SyncZaptecHistory(w http.ResponseWriter, r *http.Request) {
	chargerID, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid charger id", http.StatusBadRequest)
		return
	}

	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.From == "" || req.To == "" {
		http.Error(w, "Both 'from' and 'to' (YYYY-MM-DD) are required", http.StatusBadRequest)
		return
	}

	from, err := time.ParseInLocation("2006-01-02", req.From, time.Local)
	if err != nil {
		http.Error(w, "Invalid 'from' date (YYYY-MM-DD)", http.StatusBadRequest)
		return
	}
	to, err := time.ParseInLocation("2006-01-02", req.To, time.Local)
	if err != nil {
		http.Error(w, "Invalid 'to' date (YYYY-MM-DD)", http.StatusBadRequest)
		return
	}
	// Make `to` inclusive of the whole day.
	to = to.Add(24 * time.Hour)
	if !to.After(from) {
		http.Error(w, "'to' must be after 'from'", http.StatusBadRequest)
		return
	}

	if h.dataCollector == nil {
		http.Error(w, "Data collector not available", http.StatusServiceUnavailable)
		return
	}

	result, err := h.dataCollector.SyncZaptecChargeHistoryRange(chargerID, from, to)
	if err != nil {
		log.Printf("ERROR: Zaptec sync failed for charger %d: %v", chargerID, err)
		// Return the partial result alongside the error so the UI can show a
		// useful message even when the API call fails partway.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		if result == nil {
			result = &services.SyncResult{ChargerID: chargerID}
		}
		result.ErrorMessage = err.Error()
		json.NewEncoder(w).Encode(result)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// formatDuration formats a duration in a human-readable way
func formatDuration(d time.Duration) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	} else if minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}
