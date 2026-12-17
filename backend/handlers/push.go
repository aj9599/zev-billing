package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/aj9599/zev-billing/backend/remoteproto"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/golang-jwt/jwt/v5"
)

// PushHandler serves Settings › Push-Nachrichten: turn push on for this
// browser, test it, choose what is reported.
type PushHandler struct {
	db  *sql.DB
	svc *services.RemoteAccessService
}

func NewPushHandler(db *sql.DB, svc *services.RemoteAccessService) *PushHandler {
	return &PushHandler{db: db, svc: svc}
}

func pushError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	code, key := http.StatusBadGateway, "portal"
	if errors.Is(err, services.ErrNotPaired) {
		code, key = http.StatusConflict, "not_paired"
	}
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": key, "message": err.Error()})
}

// Get returns the portal key, the registered browsers and the offline
// threshold. paired=false when this Pi is not paired with mein-zev.ch.
func (h *PushHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	resp := map[string]interface{}{
		"paired":                true,
		"meter_offline_minutes": int(services.MeterOfflineThreshold(ctx, h.db).Minutes()),
		"subscriptions":         []remoteproto.DevicePushSubInfo{},
		"device_choices":        []int{5, 10, 30, 60, 120},
	}
	var key remoteproto.PushKey
	err := h.svc.PortalCall(ctx, remoteproto.PushKeyPath, nil, &key)
	if err == nil {
		resp["public_key"] = key.PublicKey
		var list remoteproto.PushList
		if err = h.svc.PortalCall(ctx, remoteproto.PushListPath, nil, &list); err == nil {
			resp["subscriptions"] = list.Subscriptions
			if len(list.DeviceChoices) > 0 {
				resp["device_choices"] = list.DeviceChoices
			}
		}
	}
	switch {
	case errors.Is(err, services.ErrNotPaired):
		resp["paired"] = false
	case err != nil:
		resp["error"] = err.Error()
	}
	writeRemoteJSON(w, resp)
}

// Subscribe registers this browser (or updates its choices).
func (h *PushHandler) Subscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		Label string                `json:"label"`
		Prefs remoteproto.PushPrefs `json:"prefs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Endpoint == "" {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	user := ""
	if claims, ok := r.Context().Value(middleware.ClaimsKey).(jwt.MapClaims); ok {
		user, _ = claims["username"].(string)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	err := h.svc.PortalCall(ctx, remoteproto.PushSubscribePath, remoteproto.DevicePushSub{
		Endpoint: req.Endpoint, P256dh: req.Keys.P256dh, Auth: req.Keys.Auth, Label: req.Label, User: user, Prefs: req.Prefs,
	}, nil)
	if err != nil {
		pushError(w, err)
		return
	}
	writeRemoteJSON(w, map[string]bool{"ok": true})
}

// Unsubscribe removes a browser.
func (h *PushHandler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	var req remoteproto.PushEndpoint
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Endpoint == "" {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := h.svc.PortalCall(ctx, remoteproto.PushUnsubscribePath, req, nil); err != nil {
		pushError(w, err)
		return
	}
	writeRemoteJSON(w, map[string]bool{"ok": true})
}

// Test sends a test message (to one browser, or all when endpoint is empty).
func (h *PushHandler) Test(w http.ResponseWriter, r *http.Request) {
	var req remoteproto.PushEndpoint
	_ = json.NewDecoder(r.Body).Decode(&req)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	var res remoteproto.PushTestResult
	if err := h.svc.PortalCall(ctx, remoteproto.PushTestPath, req, &res); err != nil {
		pushError(w, err)
		return
	}
	writeRemoteJSON(w, res)
}

// SetMeterOffline changes after how many minutes a meter counts as offline
// (also used by the e-mail alert).
func (h *PushHandler) SetMeterOffline(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Minutes int `json:"minutes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	m := services.ClampMeterOfflineMinutes(req.Minutes)
	if _, err := h.db.Exec(`UPDATE email_alert_settings SET meter_offline_minutes = ? WHERE id = 1`, m); err != nil {
		http.Error(w, "Failed to save", http.StatusInternalServerError)
		return
	}
	writeRemoteJSON(w, map[string]int{"meter_offline_minutes": m})
}
