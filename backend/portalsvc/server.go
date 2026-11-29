// Package portalsvc is the mein-zev.ch portal: one login (Firebase) for every
// ZEV Billing Pi, device status at a glance, people and access rights, and
// pairing of new devices. It stores only accounts, devices and rights; billing
// data stays on each Pi.
package portalsvc

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/aj9599/zev-billing/backend/remoteproto"
	"github.com/gorilla/mux"
)

//go:embed web
var webFS embed.FS

const (
	pairingTTL   = 10 * time.Minute
	onlineWithin = 150 * time.Second
)

// Config is read from the environment by cmd/portal.
type Config struct {
	PublicURL       string // https://mein-zev.ch
	BaseDomain      string // mein-zev.ch (device hostnames are <slug>.BaseDomain)
	FirebaseAPIKey  string
	FirebaseDomain  string // <project>.firebaseapp.com
	FirebaseProject string
	InstallerEmails []string
	DevLogin        bool
}

// Server is the portal HTTP server.
type Server struct {
	cfg      Config
	store    *Store
	verifier TokenVerifier
	tunnels  Tunnels
	limiter  *rateLimiter
}

func NewServer(cfg Config, store *Store, verifier TokenVerifier, tunnels Tunnels) *Server {
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	for i, e := range cfg.InstallerEmails {
		cfg.InstallerEmails[i] = strings.ToLower(strings.TrimSpace(e))
	}
	return &Server{cfg: cfg, store: store, verifier: verifier, tunnels: tunnels, limiter: newRateLimiter()}
}

type ctxKey int

const accountKey ctxKey = 1

// Handler returns all routes.
func (s *Server) Handler() http.Handler {
	r := mux.NewRouter()
	r.HandleFunc("/api/config", s.handleConfig).Methods("GET")
	r.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })

	dev := r.PathPrefix("/api/device").Subrouter()
	dev.HandleFunc("/pair/start", s.handlePairStart).Methods("POST")
	dev.HandleFunc("/pair/poll", s.handlePairPoll).Methods("POST")
	dev.HandleFunc("/heartbeat", s.handleHeartbeat).Methods("POST")
	dev.HandleFunc("/unpair", s.handleDeviceUnpair).Methods("POST")

	api := r.PathPrefix("/api").Subrouter()
	api.Use(s.auth)
	api.HandleFunc("/me", s.handleMe).Methods("GET")
	api.HandleFunc("/devices", s.handleDevices).Methods("GET")
	api.HandleFunc("/devices/{id}", s.handleDeviceUpdate).Methods("PATCH")
	api.HandleFunc("/devices/{id}", s.handleDeviceDelete).Methods("DELETE")
	api.HandleFunc("/devices/{id}/open", s.handleOpen).Methods("POST")
	api.HandleFunc("/pair/lookup", s.handlePairLookup).Methods("POST")
	api.HandleFunc("/pair/claim", s.handlePairClaim).Methods("POST")
	api.HandleFunc("/accounts", s.installerOnly(s.handleAccounts)).Methods("GET")
	api.HandleFunc("/accounts", s.installerOnly(s.handleAccountCreate)).Methods("POST")
	api.HandleFunc("/accounts/{id:[0-9]+}", s.installerOnly(s.handleAccountUpdate)).Methods("PUT")
	api.HandleFunc("/accounts/{id:[0-9]+}", s.installerOnly(s.handleAccountDelete)).Methods("DELETE")
	r.PathPrefix("/api/").HandlerFunc(func(w http.ResponseWriter, r *http.Request) { jsonError(w, http.StatusNotFound, "not_found") })

	r.PathPrefix("/").Handler(s.static())
	return securityHeaders(limitBody(r))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://www.gstatic.com https://apis.google.com; "+
			"connect-src 'self' https://*.googleapis.com; frame-src https://*.firebaseapp.com https://accounts.google.com; "+
			"img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static() http.Handler {
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	index, _ := fs.ReadFile(sub, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" && !strings.HasSuffix(p, "/") {
			if _, err := fs.Stat(sub, p); err == nil {
				w.Header().Set("Cache-Control", "no-cache")
				files.ServeHTTP(w, r)
				return
			}
		}
		// Single-page app: every other path gets index.html.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, code int, key string) {
	writeJSON(w, code, map[string]string{"error": key})
}

func decode(r *http.Request, v interface{}) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func clientIP(r *http.Request) string {
	if ip := r.Header.Get("Cf-Connecting-Ip"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func accountFrom(r *http.Request) *Account {
	a, _ := r.Context().Value(accountKey).(*Account)
	return a
}

func (s *Server) isInstallerEmail(email string) bool {
	email = strings.ToLower(email)
	for _, e := range s.cfg.InstallerEmails {
		if e != "" && e == email {
			return true
		}
	}
	return false
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || tok == "" {
			jsonError(w, http.StatusUnauthorized, "login_required")
			return
		}
		id, err := s.verifier.Verify(r.Context(), tok)
		if err != nil {
			jsonError(w, http.StatusUnauthorized, "login_required")
			return
		}
		if id.Email == "" || !id.EmailVerified {
			// Otherwise anyone could register with someone else's address and
			// inherit their invitation.
			jsonError(w, http.StatusForbidden, "email_not_verified")
			return
		}
		acc, err := s.store.ResolveAccount(id.UID, id.Email, id.Name, s.isInstallerEmail(id.Email))
		if err != nil {
			log.Printf("[PORTAL] resolve account %s: %v", id.Email, err)
			jsonError(w, http.StatusInternalServerError, "server_error")
			return
		}
		if acc.Disabled {
			jsonError(w, http.StatusForbidden, "account_disabled")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accountKey, acc)))
	})
}

func (s *Server) installerOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a := accountFrom(r); a == nil || a.Role != RoleInstaller {
			jsonError(w, http.StatusForbidden, "installer_only")
			return
		}
		h(w, r)
	}
}

// ---------------------------------------------------------------------------
// public
// ---------------------------------------------------------------------------

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"firebase": map[string]string{
			"apiKey":     s.cfg.FirebaseAPIKey,
			"authDomain": s.cfg.FirebaseDomain,
			"projectId":  s.cfg.FirebaseProject,
		},
		"base_domain": s.cfg.BaseDomain,
		"dev_login":   s.cfg.DevLogin,
	})
}

// ---------------------------------------------------------------------------
// device-facing endpoints
// ---------------------------------------------------------------------------

func (s *Server) handlePairStart(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.limiter.allow("pairstart:"+ip, 10, 10*time.Minute) {
		jsonError(w, http.StatusTooManyRequests, "too_many_requests")
		return
	}
	var info remoteproto.DeviceInfo
	if err := decode(r, &info); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	info.Name = clip(info.Name, 80)
	info.Hostname = clip(info.Hostname, 80)
	info.Version = clip(info.Version, 40)
	info.InstallID = clip(info.InstallID, 128)
	raw, _ := json.Marshal(info)
	p := &Pairing{PollToken: remoteproto.NewSecret(), Info: raw, ExpiresAt: time.Now().Add(pairingTTL), CreatedIP: ip}
	var err error
	for i := 0; i < 5; i++ {
		p.Code = remoteproto.NewPairingCode()
		if err = s.store.InsertPairing(p); err == nil {
			break
		}
	}
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, remoteproto.PairStartResponse{Code: p.Code, PollToken: p.PollToken, ExpiresAt: p.ExpiresAt})
}

func (s *Server) handlePairPoll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PollToken string `json:"poll_token"`
	}
	if err := decode(r, &req); err != nil || req.PollToken == "" {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	p, err := s.store.PairingByPollToken(req.PollToken)
	if err != nil {
		writeJSON(w, http.StatusOK, remoteproto.PairPollResponse{Status: "expired"})
		return
	}
	if p.DeviceID == "" {
		if time.Now().After(p.ExpiresAt) {
			s.store.DeletePairing(p.Code)
			writeJSON(w, http.StatusOK, remoteproto.PairPollResponse{Status: "expired"})
			return
		}
		writeJSON(w, http.StatusOK, remoteproto.PairPollResponse{Status: "pending"})
		return
	}
	d, err := s.store.DeviceByID(p.DeviceID)
	if err != nil {
		writeJSON(w, http.StatusOK, remoteproto.PairPollResponse{Status: "pending"})
		return
	}
	// Hand the secret out exactly once.
	s.store.DeletePairing(p.Code)
	writeJSON(w, http.StatusOK, remoteproto.PairPollResponse{
		Status: "paired", DeviceID: d.ID, DeviceSecret: d.Secret, TunnelToken: d.TunnelToken,
		Hostname: s.hostname(d), Name: d.Name,
	})
}

func (s *Server) deviceFromToken(r *http.Request) (*Device, error) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return nil, errors.New("no token")
	}
	var dev *Device
	_, err := remoteproto.VerifyDeviceToken(tok, func(id string) (string, bool) {
		d, err := s.store.DeviceByID(id)
		if err != nil {
			return "", false
		}
		dev = d
		return d.Secret, true
	})
	if err != nil {
		return nil, err
	}
	return dev, nil
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	d, err := s.deviceFromToken(r)
	if errors.Is(err, remoteproto.ErrUnknownDevice) {
		jsonError(w, http.StatusGone, "unknown_device")
		return
	}
	if err != nil {
		jsonError(w, http.StatusUnauthorized, "bad_device_token")
		return
	}
	var hb remoteproto.Heartbeat
	if err := decode(r, &hb); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	hb.Version = clip(hb.Version, 40)
	hb.Hostname = clip(hb.Hostname, 80)
	if len(hb.Warnings) > 10 {
		hb.Warnings = hb.Warnings[:10]
	}
	raw, _ := json.Marshal(hb)
	if err := s.store.RecordHeartbeat(d.ID, hb.Version, raw); err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	uids, err := s.store.AllowedUIDs(d)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, remoteproto.HeartbeatResponse{Name: d.Name, Hostname: s.hostname(d), AllowedUIDs: uids, TunnelToken: d.TunnelToken})
}

func (s *Server) handleDeviceUnpair(w http.ResponseWriter, r *http.Request) {
	d, err := s.deviceFromToken(r)
	if errors.Is(err, remoteproto.ErrUnknownDevice) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if err != nil {
		jsonError(w, http.StatusUnauthorized, "bad_device_token")
		return
	}
	s.removeDevice(r.Context(), d)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) removeDevice(ctx context.Context, d *Device) {
	if s.tunnels != nil && s.tunnels.Enabled() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := s.tunnels.Delete(cctx, d.TunnelID, d.DNSRecordID); err != nil {
			log.Printf("[PORTAL] removing tunnel of %s: %v", d.Name, err)
		}
	}
	if err := s.store.DeleteDevice(d.ID); err != nil {
		log.Printf("[PORTAL] delete device %s: %v", d.ID, err)
	}
	log.Printf("[PORTAL] device %s (%s) removed", d.Name, d.ID)
}

// ---------------------------------------------------------------------------
// user endpoints
// ---------------------------------------------------------------------------

func (s *Server) hostname(d *Device) string { return d.Slug + "." + s.cfg.BaseDomain }

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	a := accountFrom(r)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"id": a.ID, "email": a.Email, "name": a.Name, "role": a.Role,
		"tunnels_enabled": s.tunnels != nil && s.tunnels.Enabled(),
	})
}

type deviceView struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Hostname  string          `json:"hostname"`
	Online    bool            `json:"online"`
	LastSeen  *time.Time      `json:"last_seen"`
	Version   string          `json:"version"`
	Status    json.RawMessage `json:"status"`
	Owner     *ownerView      `json:"owner"`
	CanManage bool            `json:"can_manage"`
	HasTunnel bool            `json:"has_tunnel"`
	CreatedAt time.Time       `json:"created_at"`
}

type ownerView struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (s *Server) view(a *Account, d *Device, owners map[int64]*Account) deviceView {
	v := deviceView{ID: d.ID, Name: d.Name, Hostname: s.hostname(d), Version: d.Version, Status: d.Status,
		CanManage: CanManage(a, d), HasTunnel: d.TunnelToken != "", CreatedAt: d.CreatedAt}
	if !d.LastSeen.IsZero() {
		t := d.LastSeen
		v.LastSeen = &t
		v.Online = time.Since(d.LastSeen) < onlineWithin
	}
	if len(v.Status) == 0 {
		v.Status = json.RawMessage("{}")
	}
	if d.OwnerID.Valid {
		o := owners[d.OwnerID.Int64]
		if o == nil {
			o, _ = s.store.AccountByID(d.OwnerID.Int64)
			owners[d.OwnerID.Int64] = o
		}
		if o != nil {
			v.Owner = &ownerView{ID: o.ID, Name: o.Name, Email: o.Email}
		}
	}
	return v
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	a := accountFrom(r)
	devs, err := s.store.DevicesFor(a)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	owners := map[int64]*Account{}
	out := make([]deviceView, 0, len(devs))
	for _, d := range devs {
		out = append(out, s.view(a, d, owners))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) loadDevice(w http.ResponseWriter, r *http.Request, manage bool) (*Account, *Device, bool) {
	a := accountFrom(r)
	d, err := s.store.DeviceByID(mux.Vars(r)["id"])
	if err != nil || !s.store.CanOpen(a, d) {
		jsonError(w, http.StatusNotFound, "not_found")
		return nil, nil, false
	}
	if manage && !CanManage(a, d) {
		jsonError(w, http.StatusForbidden, "forbidden")
		return nil, nil, false
	}
	return a, d, true
}

func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	a, d, ok := s.loadDevice(w, r, false)
	if !ok {
		return
	}
	if d.TunnelToken == "" {
		jsonError(w, http.StatusConflict, "no_tunnel")
		return
	}
	tk, err := remoteproto.SignTicket(d.Secret, remoteproto.Ticket{DeviceID: d.ID, UID: a.FirebaseUID, Email: a.Email, Name: a.Name})
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	u := "https://" + s.hostname(d) + remoteproto.GatewayPrefix + "enter?t=" + url.QueryEscape(tk)
	writeJSON(w, http.StatusOK, map[string]string{"url": u})
}

func (s *Server) handleDeviceUpdate(w http.ResponseWriter, r *http.Request) {
	a, d, ok := s.loadDevice(w, r, true)
	if !ok {
		return
	}
	var req struct {
		Name       *string `json:"name"`
		OwnerEmail *string `json:"owner_email"`
	}
	if err := decode(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	name, owner := d.Name, d.OwnerID
	if req.Name != nil {
		if n := strings.TrimSpace(*req.Name); n != "" {
			name = clip(n, 80)
		}
	}
	if req.OwnerEmail != nil {
		if a.Role != RoleInstaller {
			jsonError(w, http.StatusForbidden, "installer_only")
			return
		}
		e := strings.TrimSpace(*req.OwnerEmail)
		if e == "" {
			owner = sql.NullInt64{}
		} else {
			o, err := s.ownerFor(a, e)
			if err != nil {
				jsonError(w, http.StatusBadRequest, "bad_email")
				return
			}
			owner = sql.NullInt64{Int64: o.ID, Valid: true}
		}
	}
	if err := s.store.UpdateDeviceMeta(d.ID, name, owner); err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	d, _ = s.store.DeviceByID(d.ID)
	writeJSON(w, http.StatusOK, s.view(a, d, map[int64]*Account{}))
}

func (s *Server) handleDeviceDelete(w http.ResponseWriter, r *http.Request) {
	_, d, ok := s.loadDevice(w, r, true)
	if !ok {
		return
	}
	s.removeDevice(r.Context(), d)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ownerFor finds or invites the account for an owner e-mail.
func (s *Server) ownerFor(by *Account, email string) (*Account, error) {
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return nil, err
	}
	return s.store.InviteAccount(addr.Address, "", RoleOwner, by.ID)
}

func (s *Server) handlePairLookup(w http.ResponseWriter, r *http.Request) {
	a := accountFrom(r)
	if !s.limiter.allow(fmt.Sprintf("lookup:%d", a.ID), 20, 10*time.Minute) {
		jsonError(w, http.StatusTooManyRequests, "too_many_requests")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := decode(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	p, err := s.store.PairingByCode(remoteproto.NormalizeCode(req.Code))
	if err != nil || p.DeviceID != "" || time.Now().After(p.ExpiresAt) {
		jsonError(w, http.StatusNotFound, "code_unknown")
		return
	}
	var info remoteproto.DeviceInfo
	_ = json.Unmarshal(p.Info, &info)
	resp := map[string]interface{}{"device": info, "expires_at": p.ExpiresAt}
	if existing, err := s.store.DeviceByInstallID(info.InstallID); err == nil {
		resp["existing"] = map[string]interface{}{"id": existing.ID, "name": existing.Name, "can_manage": CanManage(a, existing)}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePairClaim(w http.ResponseWriter, r *http.Request) {
	a := accountFrom(r)
	if !s.limiter.allow(fmt.Sprintf("lookup:%d", a.ID), 20, 10*time.Minute) {
		jsonError(w, http.StatusTooManyRequests, "too_many_requests")
		return
	}
	var req struct {
		Code       string `json:"code"`
		Name       string `json:"name"`
		Slug       string `json:"slug"`
		OwnerEmail string `json:"owner_email"`
	}
	if err := decode(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	code := remoteproto.NormalizeCode(req.Code)
	p, err := s.store.PairingByCode(code)
	if err != nil || p.DeviceID != "" || time.Now().After(p.ExpiresAt) {
		jsonError(w, http.StatusNotFound, "code_unknown")
		return
	}
	var info remoteproto.DeviceInfo
	_ = json.Unmarshal(p.Info, &info)

	// Same Pi paired again (e.g. after a reset): keep device, tunnel and
	// address, just hand out a fresh secret.
	if existing, err := s.store.DeviceByInstallID(info.InstallID); err == nil {
		if !CanManage(a, existing) {
			jsonError(w, http.StatusForbidden, "device_owned_by_someone_else")
			return
		}
		if err := s.store.ClaimPairing(code, existing.ID); err != nil {
			jsonError(w, http.StatusConflict, "code_unknown")
			return
		}
		if err := s.store.UpdateDeviceSecret(existing.ID, remoteproto.NewSecret()); err != nil {
			s.store.ReleasePairing(code)
			jsonError(w, http.StatusInternalServerError, "server_error")
			return
		}
		d, _ := s.store.DeviceByID(existing.ID)
		writeJSON(w, http.StatusOK, s.view(a, d, map[int64]*Account{}))
		return
	}

	name := clip(strings.TrimSpace(req.Name), 80)
	if name == "" {
		name = info.Name
	}
	if name == "" {
		name = info.Hostname
	}
	if name == "" {
		name = "ZEV-Anlage"
	}
	slug := Slugify(req.Slug)
	if slug == "" {
		slug = Slugify(name)
	}
	if !validSlug(slug) {
		jsonError(w, http.StatusBadRequest, "bad_address")
		return
	}
	if req.Slug != "" && s.store.SlugTaken(slug) {
		jsonError(w, http.StatusConflict, "address_taken")
		return
	}
	slug = s.uniqueSlug(slug)

	owner := sql.NullInt64{Int64: a.ID, Valid: true}
	if strings.TrimSpace(req.OwnerEmail) != "" && a.Role == RoleInstaller {
		o, err := s.ownerFor(a, req.OwnerEmail)
		if err != nil {
			jsonError(w, http.StatusBadRequest, "bad_email")
			return
		}
		owner = sql.NullInt64{Int64: o.ID, Valid: true}
	}

	d := &Device{ID: "dev_" + remoteproto.RandomID(9), Name: name, Slug: slug, InstallID: info.InstallID,
		Secret: remoteproto.NewSecret(), OwnerID: owner}
	if err := s.store.ClaimPairing(code, d.ID); err != nil {
		jsonError(w, http.StatusConflict, "code_unknown")
		return
	}
	if s.tunnels != nil && s.tunnels.Enabled() {
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		tid, dnsID, token, err := s.tunnels.Create(ctx, "zev-"+slug, s.hostname(d), fmt.Sprintf("http://localhost:%d", remoteproto.GatewayPort))
		if err != nil {
			s.store.ReleasePairing(code)
			log.Printf("[PORTAL] tunnel for %s: %v", slug, err)
			jsonError(w, http.StatusBadGateway, "tunnel_failed")
			return
		}
		d.TunnelID, d.DNSRecordID, d.TunnelToken = tid, dnsID, token
	}
	if err := s.store.InsertDevice(d); err != nil {
		s.store.ReleasePairing(code)
		if d.TunnelID != "" {
			_ = s.tunnels.Delete(context.WithoutCancel(r.Context()), d.TunnelID, d.DNSRecordID)
		}
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	log.Printf("[PORTAL] %s paired device %s as %s", a.Email, d.Name, s.hostname(d))
	d, _ = s.store.DeviceByID(d.ID)
	writeJSON(w, http.StatusOK, s.view(a, d, map[int64]*Account{}))
}

func (s *Server) uniqueSlug(base string) string {
	slug := base
	for i := 2; s.store.SlugTaken(slug) || reservedSlugs[slug]; i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	return slug
}

var reservedSlugs = map[string]bool{"www": true, "api": true, "app": true, "admin": true, "portal": true, "mail": true, "status": true}

var slugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)

func validSlug(s string) bool { return slugRe.MatchString(s) && !reservedSlugs[s] }

// Slugify turns "Überbauung Bachmatt" into "ueberbauung-bachmatt".
func Slugify(s string) string {
	repl := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "ae", "Ö", "oe", "Ü", "ue", "ß", "ss",
		"é", "e", "è", "e", "ê", "e", "à", "a", "â", "a", "ç", "c", "ô", "o", "î", "i", "ï", "i")
	s = strings.ToLower(repl.Replace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	return out
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// ---------------------------------------------------------------------------
// accounts (installer)
// ---------------------------------------------------------------------------

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListAccounts()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type accountReq struct {
	Email     string   `json:"email"`
	Name      string   `json:"name"`
	Role      string   `json:"role"`
	DeviceIDs []string `json:"device_ids"`
}

func validRole(r string) bool { return r == RoleInstaller || r == RoleOwner }

func (s *Server) handleAccountCreate(w http.ResponseWriter, r *http.Request) {
	a := accountFrom(r)
	var req accountReq
	if err := decode(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if req.Role == "" {
		req.Role = RoleOwner
	}
	if !validRole(req.Role) {
		jsonError(w, http.StatusBadRequest, "bad_role")
		return
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(req.Email))
	if err != nil {
		jsonError(w, http.StatusBadRequest, "bad_email")
		return
	}
	if _, err := s.store.AccountByEmail(addr.Address); err == nil {
		jsonError(w, http.StatusConflict, "account_exists")
		return
	}
	acc, err := s.store.InviteAccount(addr.Address, clip(strings.TrimSpace(req.Name), 80), req.Role, a.ID)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if err := s.store.SetAccess(acc.ID, req.DeviceIDs); err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) accountParam(w http.ResponseWriter, r *http.Request) (*Account, bool) {
	var id int64
	fmt.Sscanf(mux.Vars(r)["id"], "%d", &id)
	acc, err := s.store.AccountByID(id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "not_found")
		return nil, false
	}
	return acc, true
}

func (s *Server) handleAccountUpdate(w http.ResponseWriter, r *http.Request) {
	me := accountFrom(r)
	acc, ok := s.accountParam(w, r)
	if !ok {
		return
	}
	var req accountReq
	if err := decode(r, &req); err != nil {
		jsonError(w, http.StatusBadRequest, "bad_request")
		return
	}
	if req.Role == "" {
		req.Role = acc.Role
	}
	if !validRole(req.Role) {
		jsonError(w, http.StatusBadRequest, "bad_role")
		return
	}
	if acc.ID == me.ID && req.Role != RoleInstaller {
		jsonError(w, http.StatusBadRequest, "cannot_demote_self")
		return
	}
	if s.isInstallerEmail(acc.Email) {
		req.Role = RoleInstaller // bootstrap installers stay installers
	}
	name := clip(strings.TrimSpace(req.Name), 80)
	if name == "" {
		name = acc.Name
	}
	if err := s.store.UpdateAccount(acc.ID, name, req.Role); err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	if req.DeviceIDs != nil {
		if err := s.store.SetAccess(acc.ID, req.DeviceIDs); err != nil {
			jsonError(w, http.StatusInternalServerError, "server_error")
			return
		}
	}
	acc, _ = s.store.AccountByID(acc.ID)
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleAccountDelete(w http.ResponseWriter, r *http.Request) {
	me := accountFrom(r)
	acc, ok := s.accountParam(w, r)
	if !ok {
		return
	}
	if acc.ID == me.ID || s.isInstallerEmail(acc.Email) {
		jsonError(w, http.StatusBadRequest, "cannot_delete")
		return
	}
	if err := s.store.DeleteAccount(acc.ID); err != nil {
		jsonError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// rate limiter
// ---------------------------------------------------------------------------

type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newRateLimiter() *rateLimiter { return &rateLimiter{hits: map[string][]time.Time{}} }

func (l *rateLimiter) allow(key string, max int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < window {
			keep = append(keep, t)
		}
	}
	if len(keep) >= max {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	if len(l.hits) > 10000 { // simple bound
		for k, v := range l.hits {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > window {
				delete(l.hits, k)
			}
		}
	}
	return true
}
