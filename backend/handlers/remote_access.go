package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/aj9599/zev-billing/backend/services"
)

// RemoteAccessHandler serves Settings › Fernzugriff (mein-zev.ch).
type RemoteAccessHandler struct {
	svc *services.RemoteAccessService
}

func NewRemoteAccessHandler(svc *services.RemoteAccessService) *RemoteAccessHandler {
	return &RemoteAccessHandler{svc: svc}
}

func writeRemoteJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// Get returns the current state.
func (h *RemoteAccessHandler) Get(w http.ResponseWriter, r *http.Request) {
	writeRemoteJSON(w, h.svc.Status())
}

// Update switches remote access on/off or changes the portal address.
func (h *RemoteAccessHandler) Update(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled   *bool   `json:"enabled"`
		PortalURL *string `json:"portal_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	if req.PortalURL != nil {
		if err := h.svc.SetPortalURL(*req.PortalURL); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if req.Enabled != nil {
		if err := h.svc.SetEnabled(*req.Enabled); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	writeRemoteJSON(w, h.svc.Status())
}

// StartPairing gets a pairing code from the portal.
func (h *RemoteAccessHandler) StartPairing(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	st, err := h.svc.StartPairing(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeRemoteJSON(w, st)
}

// CancelPairing drops the current code.
func (h *RemoteAccessHandler) CancelPairing(w http.ResponseWriter, r *http.Request) {
	h.svc.CancelPairing()
	writeRemoteJSON(w, h.svc.Status())
}

// Unpair removes this device from the portal.
func (h *RemoteAccessHandler) Unpair(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	h.svc.Unpair(ctx)
	writeRemoteJSON(w, h.svc.Status())
}

// LiveTotals returns the live energy flow over all buildings, for the portal
// heartbeat. It reuses the dashboard's live calculation.
func (h *DashboardHandler) LiveTotals(ctx context.Context) (solar, consumption, grid float64, ok bool) {
	req := httptest.NewRequest(http.MethodGet, "/api/dashboard/energy-flow/live", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.GetEnergyFlowLive(rec, req)
	if rec.Code != http.StatusOK {
		return 0, 0, 0, false
	}
	var body struct {
		Solar       float64 `json:"solar_power_kw"`
		Consumption float64 `json:"consumption_power_kw"`
		Grid        float64 `json:"grid_power_kw"`
		LiveSources int     `json:"live_sources"`
		AvgSources  int     `json:"average_sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		return 0, 0, 0, false
	}
	return body.Solar, body.Consumption, body.Grid, body.LiveSources+body.AvgSources > 0
}
