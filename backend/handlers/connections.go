package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"sync"

	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

// ConnectionsHandler serves Settings › Verbindungen: media on/off, connection
// presets, the built-in MQTT broker and the MQTT live view. All routes sit in
// the admin-only /api subrouter. Passwords are write-only: they are never sent
// back to the browser.
type ConnectionsHandler struct {
	db            *sql.DB
	dataCollector *services.DataCollector
	broker        *services.MQTTBroker
	monitor       *services.MQTTMonitor
	restartMu     sync.Mutex
}

func NewConnectionsHandler(db *sql.DB, dc *services.DataCollector, broker *services.MQTTBroker, monitor *services.MQTTMonitor) *ConnectionsHandler {
	if err := services.EnsureConnectionTables(db); err != nil {
		log.Printf("WARNING: connection tables: %v", err)
	}
	return &ConnectionsHandler{db: db, dataCollector: dc, broker: broker, monitor: monitor}
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *ConnectionsHandler) restartCollectors(reason string) {
	go func() {
		h.restartMu.Lock()
		defer h.restartMu.Unlock()
		log.Printf("%s, restarting collectors...", reason)
		h.dataCollector.RestartUDPListeners()
	}()
}

type mediaInfo struct {
	Type     string `json:"type"`
	Enabled  bool   `json:"enabled"`
	Meters   int    `json:"meters"`
	Chargers int    `json:"chargers"`
}

// Overview: GET /api/connections
func (h *ConnectionsHandler) Overview(w http.ResponseWriter, r *http.Request) {
	disabled := services.GetDisabledMedia(h.db)
	off := map[string]bool{}
	for _, t := range disabled {
		off[t] = true
	}
	meterCounts := map[string]int{}
	chargerCounts := map[string]int{}
	count := func(q string, into map[string]int) {
		rows, err := h.db.Query(q)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var t string
			var n int
			if rows.Scan(&t, &n) == nil {
				into[t] = n
			}
		}
	}
	count(`SELECT connection_type, COUNT(*) FROM meters WHERE COALESCE(is_archived,0) = 0 GROUP BY connection_type`, meterCounts)
	count(`SELECT connection_type, COUNT(*) FROM chargers GROUP BY connection_type`, chargerCounts)

	media := []mediaInfo{}
	for _, t := range services.AllMediaTypes {
		mi := mediaInfo{Type: t, Enabled: !off[t], Meters: meterCounts[t]}
		switch t {
		case "zaptec":
			mi.Chargers = chargerCounts["zaptec_api"]
		case "e3dc":
			mi.Chargers = chargerCounts["e3dc_api"]
		default:
			mi.Chargers = chargerCounts[t]
		}
		media = append(media, mi)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"media":          media,
		"disabled_media": disabled,
		"profile_specs":  services.ProfileSpecs,
	})
}

// Media: GET /api/connections/media (light, for the meter/charger forms)
func (h *ConnectionsHandler) GetMedia(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"disabled_media": services.GetDisabledMedia(h.db)})
}

// PUT /api/connections/media {disabled: [...]}
func (h *ConnectionsHandler) UpdateMedia(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Disabled []string `json:"disabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	if err := services.SetDisabledMedia(h.db, req.Disabled); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"disabled_media": services.GetDisabledMedia(h.db)})
}

// GET /api/connections/profiles
func (h *ConnectionsHandler) ListProfiles(w http.ResponseWriter, r *http.Request) {
	list, err := services.ListProfiles(h.db)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// POST /api/connections/profiles, PUT /api/connections/profiles/{id}
func (h *ConnectionsHandler) SaveProfile(w http.ResponseWriter, r *http.Request) {
	id := 0
	if v, ok := mux.Vars(r)["id"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			jsonError(w, http.StatusBadRequest, "Ungültige ID")
			return
		}
		id = n
	}
	var in services.ProfileInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		jsonError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	pid, updated, err := services.SaveProfile(h.db, id, in)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	if updated > 0 {
		h.restartCollectors("Connection preset changed")
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"id": pid, "devices_updated": updated})
}

// DELETE /api/connections/profiles/{id}
func (h *ConnectionsHandler) DeleteProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		jsonError(w, http.StatusBadRequest, "Ungültige ID")
		return
	}
	if err := services.DeleteProfile(h.db, id); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/connections/mqtt/broker
func (h *ConnectionsHandler) BrokerStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.broker.Status())
}

// PUT /api/connections/mqtt/broker {enabled, port, allow_anonymous}
func (h *ConnectionsHandler) UpdateBroker(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled        bool `json:"enabled"`
		Port           int  `json:"port"`
		AllowAnonymous bool `json:"allow_anonymous"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	if err := h.broker.UpdateSettings(req.Enabled, req.Port, req.AllowAnonymous); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	// MQTT meters may point at this broker: reconnect them.
	h.restartCollectors("MQTT broker settings changed")
	writeJSON(w, http.StatusOK, h.broker.Status())
}

// POST /api/connections/mqtt/broker/users {username, password}
func (h *ConnectionsHandler) SetBrokerUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	if err := h.broker.SetUser(req.Username, req.Password); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, h.broker.Status())
}

// DELETE /api/connections/mqtt/broker/users/{name}
func (h *ConnectionsHandler) DeleteBrokerUser(w http.ResponseWriter, r *http.Request) {
	if err := h.broker.DeleteUser(mux.Vars(r)["name"]); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, h.broker.Status())
}

// GET /api/connections/mqtt/monitor/target
func (h *ConnectionsHandler) GetMonitorTarget(w http.ResponseWriter, r *http.Request) {
	t, hasPw := h.monitor.GetTarget()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"source": t.Source, "host": t.Host, "port": t.Port, "username": t.Username, "password_set": hasPw,
	})
}

// PUT /api/connections/mqtt/monitor/target
func (h *ConnectionsHandler) SetMonitorTarget(w http.ResponseWriter, r *http.Request) {
	var t services.MonitorTarget
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		jsonError(w, http.StatusBadRequest, "Ungültige Anfrage")
		return
	}
	if err := h.monitor.SetTarget(t); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.GetMonitorTarget(w, r)
}

// POST /api/connections/mqtt/monitor/start
func (h *ConnectionsHandler) StartMonitor(w http.ResponseWriter, r *http.Request) {
	h.monitor.Start()
	writeJSON(w, http.StatusOK, h.monitor.Snapshot(0))
}

// POST /api/connections/mqtt/monitor/stop
func (h *ConnectionsHandler) StopMonitor(w http.ResponseWriter, r *http.Request) {
	h.monitor.Stop()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /api/connections/mqtt/monitor?since=N
func (h *ConnectionsHandler) MonitorSnapshot(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	writeJSON(w, http.StatusOK, h.monitor.Snapshot(since))
}

// MQTTFieldPreview parses a sample message with a field mapping
// (POST /api/connections/mqtt/preview {payload?, meter_id?, fields}). Without
// payload the last message received for meter_id is used.
func (h *ConnectionsHandler) MQTTFieldPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Payload string                `json:"payload"`
		MeterID int                   `json:"meter_id"`
		Fields  services.MQTTFieldMap `json:"fields"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid request")
		return
	}
	source := "pasted"
	var received string
	if strings.TrimSpace(req.Payload) == "" && req.MeterID > 0 && h.dataCollector != nil {
		p, at, ok := h.dataCollector.LastMQTTPayload(req.MeterID)
		if !ok {
			writeJSON(w, http.StatusOK, map[string]interface{}{"preview": services.MQTTFieldPreview{Error: "Noch keine Nachricht für diesen Zähler empfangen", Keys: []string{}}, "source": "none"})
			return
		}
		req.Payload, source, received = p, "last", at.Format(time.RFC3339)
	}
	prev := services.PreviewMQTTFields(req.Payload, req.Fields)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"preview":  prev,
		"payload":  req.Payload,
		"source":   source,
		"received": received,
	})
}
