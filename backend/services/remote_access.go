package services

// Remote access through the mein-zev.ch portal.
//
// A paired Pi does three things:
//  1. It runs a Cloudflare tunnel (cloudflared) that the portal set up for it.
//     The tunnel ends at the gateway below, never at nginx directly.
//  2. The gateway (127.0.0.1:8090) lets a request through only with a valid
//     session cookie. The cookie is set after the browser brings a one-time
//     ticket from the portal. Everything else is redirected to the portal.
//  3. Every minute it sends a heartbeat (status, live power) to the portal and
//     learns who may currently open it, so revoked people lose access quickly.
//
// Tenants can come through the portal too: the heartbeat lists active tenants
// with a hash of their e-mail. Whoever signs in on mein-zev.ch with that
// e-mail gets a tenant ticket, and the gateway then lets that session reach
// only the tenant portal (/portal and /api/portal), never the admin app.
//
// The LAN stays exactly as before: nginx on port 80 and the normal login are
// not touched, and nothing here is needed for billing to work.

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/aj9599/zev-billing/backend/authtoken"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/aj9599/zev-billing/backend/remoteproto"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// DefaultPortalURL is used until an admin sets another portal address.
const DefaultPortalURL = "https://mein-zev.ch"

const (
	gatewayCookie  = "zevr"
	gatewayMarker  = "zevr_remote" // readable by the app, says "you came via the portal"
	heartbeatEvery = 60 * time.Second
	// A session via mein-zev.ch ends after gatewaySessionTTL without use and
	// is renewed while the app is used (at most once per gatewayRenewEvery).
	// After gatewaySessionMax the user has to come through the portal again
	// (with a still signed-in portal account that happens without typing).
	// Access withdrawn in the portal still ends a session within a minute
	// (heartbeat), so the long lifetime does not weaken revocation.
	gatewaySessionTTL = 30 * 24 * time.Hour
	gatewayRenewEvery = 12 * time.Hour
	gatewaySessionMax = 90 * 24 * time.Hour
)

// RemoteLiveFunc returns current solar, consumption and grid power in kW.
type RemoteLiveFunc func(ctx context.Context) (solar, consumption, grid float64, ok bool)

// RemoteAccessService manages pairing, the tunnel, the heartbeat and the gateway.
type RemoteAccessService struct {
	db        *sql.DB
	jwtSecret string
	dataDir   string
	installID func() string
	version   func() string
	live      RemoteLiveFunc
	upstream  *url.URL
	client    *http.Client

	mu        sync.Mutex
	cfg       remoteConfig
	pairing   *pairingState
	allowed   map[string]bool // Firebase uids that may open this device; nil = unknown yet
	lastBeat  time.Time
	lastError string
	usedJTI   map[string]time.Time

	tunnel *tunnelRunner
	stopHB context.CancelFunc
}

type remoteConfig struct {
	PortalURL    string
	Enabled      bool
	DeviceID     string
	DeviceSecret string
	DeviceName   string
	Hostname     string
	TunnelToken  string
	PairedAt     sql.NullTime
}

func (c remoteConfig) paired() bool { return c.DeviceID != "" && c.DeviceSecret != "" }

type pairingState struct {
	Code      string
	PollToken string
	ExpiresAt time.Time
	cancel    context.CancelFunc
}

// RemoteAccessStatus is what the settings page shows.
type RemoteAccessStatus struct {
	PortalURL       string     `json:"portal_url"`
	Enabled         bool       `json:"enabled"`
	Paired          bool       `json:"paired"`
	DeviceName      string     `json:"device_name"`
	Hostname        string     `json:"hostname"`
	PairedAt        *time.Time `json:"paired_at,omitempty"`
	LastHeartbeat   *time.Time `json:"last_heartbeat,omitempty"`
	LastError       string     `json:"last_error,omitempty"`
	HasTunnel       bool       `json:"has_tunnel"`
	TunnelState     string     `json:"tunnel_state"` // off | starting | running | error | missing
	TunnelError     string     `json:"tunnel_error,omitempty"`
	AllowedCount    int        `json:"allowed_count"`
	PairingCode     string     `json:"pairing_code,omitempty"`
	PairingExpires  *time.Time `json:"pairing_expires,omitempty"`
	CloudflaredPath string     `json:"cloudflared_path,omitempty"`
}

// NewRemoteAccessService creates the service. dataDir is where the database
// lives; a downloaded cloudflared is kept in dataDir/bin.
func NewRemoteAccessService(db *sql.DB, jwtSecret, dataDir string, installID, version func() string, live RemoteLiveFunc) *RemoteAccessService {
	up := os.Getenv("REMOTE_GATEWAY_UPSTREAM")
	if up == "" {
		up = "http://127.0.0.1:80"
	}
	u, err := url.Parse(up)
	if err != nil {
		log.Printf("[REMOTE] bad REMOTE_GATEWAY_UPSTREAM %q: %v", up, err)
		u, _ = url.Parse("http://127.0.0.1:80")
	}
	s := &RemoteAccessService{
		db: db, jwtSecret: jwtSecret, dataDir: dataDir,
		installID: installID, version: version, live: live,
		upstream: u,
		client:   &http.Client{Timeout: 20 * time.Second},
		usedJTI:  map[string]time.Time{},
	}
	s.tunnel = &tunnelRunner{binDir: filepath.Join(dataDir, "bin")}
	return s
}

// Start loads the saved pairing and, if enabled, starts tunnel and heartbeat.
func (s *RemoteAccessService) Start() {
	if err := s.ensureTable(); err != nil {
		log.Printf("[REMOTE] cannot prepare table: %v", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		log.Printf("[REMOTE] cannot load config: %v", err)
		return
	}
	s.applyLocked()
}

// Stop ends the tunnel and the heartbeat.
func (s *RemoteAccessService) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopHB != nil {
		s.stopHB()
		s.stopHB = nil
	}
	if s.pairing != nil && s.pairing.cancel != nil {
		s.pairing.cancel()
	}
	s.tunnel.stop()
}

func (s *RemoteAccessService) ensureTable() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS remote_access (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		portal_url TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		device_id TEXT NOT NULL DEFAULT '',
		device_secret TEXT NOT NULL DEFAULT '',
		device_name TEXT NOT NULL DEFAULT '',
		hostname TEXT NOT NULL DEFAULT '',
		tunnel_token TEXT NOT NULL DEFAULT '',
		paired_at DATETIME,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT OR IGNORE INTO remote_access (id, portal_url) VALUES (1, ?)`, DefaultPortalURL)
	return err
}

func (s *RemoteAccessService) loadLocked() error {
	var c remoteConfig
	var enabled int
	err := s.db.QueryRow(`SELECT portal_url, enabled, device_id, device_secret, device_name, hostname, tunnel_token, paired_at
		FROM remote_access WHERE id = 1`).Scan(&c.PortalURL, &enabled, &c.DeviceID, &c.DeviceSecret, &c.DeviceName, &c.Hostname, &c.TunnelToken, &c.PairedAt)
	if err != nil {
		return err
	}
	c.Enabled = enabled == 1
	if c.PortalURL == "" {
		c.PortalURL = DefaultPortalURL
	}
	s.cfg = c
	return nil
}

func (s *RemoteAccessService) saveLocked() error {
	enabled := 0
	if s.cfg.Enabled {
		enabled = 1
	}
	var paired interface{}
	if s.cfg.PairedAt.Valid {
		paired = s.cfg.PairedAt.Time
	}
	_, err := s.db.Exec(`UPDATE remote_access SET portal_url = ?, enabled = ?, device_id = ?, device_secret = ?,
		device_name = ?, hostname = ?, tunnel_token = ?, paired_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = 1`,
		s.cfg.PortalURL, enabled, s.cfg.DeviceID, s.cfg.DeviceSecret, s.cfg.DeviceName, s.cfg.Hostname, s.cfg.TunnelToken, paired)
	return err
}

// applyLocked starts or stops tunnel and heartbeat to match the config.
func (s *RemoteAccessService) applyLocked() {
	if s.stopHB != nil {
		s.stopHB()
		s.stopHB = nil
	}
	if !s.cfg.paired() || !s.cfg.Enabled {
		s.tunnel.stop()
		return
	}
	if s.cfg.TunnelToken != "" {
		s.tunnel.start(s.cfg.TunnelToken)
	} else {
		s.tunnel.stop()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.stopHB = cancel
	go s.heartbeatLoop(ctx)
}

// Status returns the state for the settings page.
func (s *RemoteAccessService) Status() RemoteAccessStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := RemoteAccessStatus{
		PortalURL:  s.cfg.PortalURL,
		Enabled:    s.cfg.Enabled,
		Paired:     s.cfg.paired(),
		DeviceName: s.cfg.DeviceName,
		Hostname:   s.cfg.Hostname,
		HasTunnel:  s.cfg.TunnelToken != "",
		LastError:  s.lastError,
	}
	if s.cfg.PairedAt.Valid {
		t := s.cfg.PairedAt.Time
		st.PairedAt = &t
	}
	if !s.lastBeat.IsZero() {
		t := s.lastBeat
		st.LastHeartbeat = &t
	}
	st.TunnelState, st.TunnelError, st.CloudflaredPath = s.tunnel.state()
	if !st.Paired || !st.Enabled {
		st.TunnelState = "off"
	}
	st.AllowedCount = len(s.allowed)
	if p := s.pairing; p != nil && time.Now().Before(p.ExpiresAt) {
		st.PairingCode = p.Code
		t := p.ExpiresAt
		st.PairingExpires = &t
	}
	return st
}

// SetEnabled switches remote access on or off without forgetting the pairing.
func (s *RemoteAccessService) SetEnabled(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Enabled = on
	if err := s.saveLocked(); err != nil {
		return err
	}
	s.applyLocked()
	return nil
}

// SetPortalURL changes the portal address (only while not paired).
func (s *RemoteAccessService) SetPortalURL(raw string) error {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		raw = DefaultPortalURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("invalid portal address")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.paired() && raw != s.cfg.PortalURL {
		return errors.New("unpair first to change the portal address")
	}
	s.cfg.PortalURL = raw
	return s.saveLocked()
}

// deviceInfo collects what the portal shows while pairing.
func (s *RemoteAccessService) deviceInfo() remoteproto.DeviceInfo {
	host, _ := os.Hostname()
	info := remoteproto.DeviceInfo{InstallID: s.installID(), Hostname: host, Version: s.version()}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM buildings WHERE COALESCE(is_group,0) = 0`).Scan(&info.Buildings)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE COALESCE(is_active,1) = 1 AND COALESCE(user_type,'regular') = 'regular'`).Scan(&info.Apartments)
	_ = s.db.QueryRow(`SELECT name FROM buildings WHERE COALESCE(is_group,0) = 0 ORDER BY id LIMIT 1`).Scan(&info.Name)
	return info
}

// StartPairing asks the portal for a pairing code and waits in the background
// until someone enters it in the portal (or it expires).
func (s *RemoteAccessService) StartPairing(ctx context.Context) (RemoteAccessStatus, error) {
	s.mu.Lock()
	portal := s.cfg.PortalURL
	if s.pairing != nil && s.pairing.cancel != nil {
		s.pairing.cancel()
		s.pairing = nil
	}
	s.mu.Unlock()

	var resp remoteproto.PairStartResponse
	if err := s.postJSON(ctx, portal+"/api/device/pair/start", "", s.deviceInfo(), &resp); err != nil {
		return s.Status(), fmt.Errorf("portal not reachable: %w", err)
	}
	pctx, cancel := context.WithDeadline(context.Background(), resp.ExpiresAt.Add(5*time.Second))
	s.mu.Lock()
	s.pairing = &pairingState{Code: resp.Code, PollToken: resp.PollToken, ExpiresAt: resp.ExpiresAt, cancel: cancel}
	s.lastError = ""
	s.mu.Unlock()
	go s.pollPairing(pctx, portal, resp.PollToken)
	return s.Status(), nil
}

// CancelPairing drops the current code.
func (s *RemoteAccessService) CancelPairing() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairing != nil && s.pairing.cancel != nil {
		s.pairing.cancel()
	}
	s.pairing = nil
}

func (s *RemoteAccessService) pollPairing(ctx context.Context, portal, pollToken string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[REMOTE] panic in pairing poll: %v", r)
		}
	}()
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.mu.Lock()
			if s.pairing != nil && s.pairing.PollToken == pollToken {
				s.pairing = nil
			}
			s.mu.Unlock()
			return
		case <-t.C:
		}
		var resp remoteproto.PairPollResponse
		if err := s.postJSON(ctx, portal+"/api/device/pair/poll", "", map[string]string{"poll_token": pollToken}, &resp); err != nil {
			continue // portal briefly unreachable: keep trying until the code expires
		}
		switch resp.Status {
		case "pending":
			continue
		case "paired":
			s.mu.Lock()
			s.cfg.DeviceID = resp.DeviceID
			s.cfg.DeviceSecret = resp.DeviceSecret
			s.cfg.TunnelToken = resp.TunnelToken
			s.cfg.Hostname = resp.Hostname
			s.cfg.DeviceName = resp.Name
			s.cfg.Enabled = true
			s.cfg.PairedAt = sql.NullTime{Time: time.Now(), Valid: true}
			s.pairing = nil
			s.allowed = nil
			if err := s.saveLocked(); err != nil {
				s.lastError = "save failed: " + err.Error()
			}
			s.applyLocked()
			s.mu.Unlock()
			log.Printf("[REMOTE] paired with %s as %s (%s)", portal, resp.Name, resp.Hostname)
			return
		default: // expired
			s.mu.Lock()
			if s.pairing != nil && s.pairing.PollToken == pollToken {
				s.pairing = nil
			}
			s.mu.Unlock()
			return
		}
	}
}

// Unpair tells the portal (best effort) and forgets the pairing locally.
func (s *RemoteAccessService) Unpair(ctx context.Context) {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if cfg.paired() {
		if tok, err := remoteproto.SignDeviceToken(cfg.DeviceSecret, cfg.DeviceID); err == nil {
			if err := s.postJSON(ctx, cfg.PortalURL+"/api/device/unpair", tok, map[string]string{}, nil); err != nil {
				log.Printf("[REMOTE] portal unpair failed (removing locally anyway): %v", err)
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetLocked()
}

func (s *RemoteAccessService) forgetLocked() {
	s.cfg.DeviceID, s.cfg.DeviceSecret, s.cfg.TunnelToken = "", "", ""
	s.cfg.Hostname, s.cfg.DeviceName = "", ""
	s.cfg.PairedAt = sql.NullTime{}
	s.allowed = nil
	s.lastBeat = time.Time{}
	if err := s.saveLocked(); err != nil {
		log.Printf("[REMOTE] save after unpair failed: %v", err)
	}
	s.applyLocked()
}

// ---------------------------------------------------------------------------
// Heartbeat
// ---------------------------------------------------------------------------

func (s *RemoteAccessService) heartbeatLoop(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[REMOTE] panic in heartbeat: %v", r)
		}
	}()
	s.beat(ctx)
	t := time.NewTicker(heartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.beat(ctx)
		}
	}
}

func (s *RemoteAccessService) collectHeartbeat(ctx context.Context) remoteproto.Heartbeat {
	info := s.deviceInfo()
	hb := remoteproto.Heartbeat{Version: info.Version, Hostname: info.Hostname, Buildings: info.Buildings, Apartments: info.Apartments, Currency: "CHF"}
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM meters WHERE COALESCE(is_active,1) = 1 AND COALESCE(is_archived,0) = 0`).Scan(&hb.Meters)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM chargers WHERE COALESCE(is_active,1) = 1`).Scan(&hb.Chargers)
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(total_amount - COALESCE(paid_amount,0)),0) FROM invoices
		WHERE status != 'draft' AND COALESCE(payment_status,'unpaid') != 'paid'`).Scan(&hb.OpenInvoices, &hb.OpenAmount)
	if s.live != nil {
		lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		hb.SolarKW, hb.ConsumptionKW, hb.GridKW, hb.LiveOK = s.live(lctx)
		cancel()
	}
	hb.TunnelState, _, _ = s.tunnel.state()
	hb.Tenants = s.portalTenants(ctx)
	hb.OfflineMeters, hb.OfflineAfterMin = s.offlineMeters(ctx)
	return hb
}

// offlineMeters lists the meters that are offline right now, for push
// notifications through mein-zev.ch.
func (s *RemoteAccessService) offlineMeters(ctx context.Context) ([]remoteproto.OfflineMeterRef, int) {
	threshold := MeterOfflineThreshold(ctx, s.db)
	list, err := ListOfflineMeters(ctx, s.db, threshold, time.Now())
	if err != nil {
		log.Printf("[REMOTE] listing offline meters: %v", err)
		return nil, int(threshold.Minutes())
	}
	out := make([]remoteproto.OfflineMeterRef, 0, len(list))
	for _, m := range list {
		if len(out) >= remoteproto.MaxOfflineMeters {
			break
		}
		ref := remoteproto.OfflineMeterRef{ID: m.ID, Name: m.Name, Building: m.Building}
		if !m.Last.IsZero() {
			t := m.Last
			ref.Since = &t
		}
		out = append(out, ref)
	}
	return out, int(threshold.Minutes())
}

// TenantAccessDays is how long a tenant keeps portal access after the end of
// the tenancy, so the final invoice can still be seen.
const TenantAccessDays = 90

// TenantAccessSQL is the condition (on users table alias u) for a tenant who
// may use the tenant portal: active, regular, and not moved out more than
// TenantAccessDays ago. It takes one argument: TenantAccessCutoff().
const TenantAccessSQL = `u.user_type = 'regular' AND COALESCE(u.is_active, 1) = 1
	AND (TRIM(COALESCE(u.rent_end_date, '')) = '' OR date(u.rent_end_date) >= ?)`

// TenantClock is the clock for TenantAccessCutoff (tests move it).
var TenantClock = time.Now

// TenantAccessCutoff is the earliest rent end date that still has access.
func TenantAccessCutoff() string {
	return TenantClock().AddDate(0, 0, -TenantAccessDays).Format("2006-01-02")
}

// portalTenants lists the active tenants with an e-mail address, for the
// portal to match against signed-in people.
func (s *RemoteAccessService) portalTenants(ctx context.Context) []remoteproto.TenantRef {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.email, COALESCE(u.apartment_unit, ''), COALESCE(b.name, '')
		FROM users u LEFT JOIN buildings b ON b.id = u.building_id
		WHERE `+TenantAccessSQL+` AND TRIM(COALESCE(u.email, '')) != ''
		ORDER BY u.id LIMIT ?`, TenantAccessCutoff(), remoteproto.MaxTenants)
	if err != nil {
		log.Printf("[REMOTE] listing tenants: %v", err)
		return nil
	}
	defer rows.Close()
	var out []remoteproto.TenantRef
	for rows.Next() {
		var id int
		var email, unit, building string
		if rows.Scan(&id, &email, &unit, &building) != nil {
			continue
		}
		label := strings.TrimSpace(building)
		if u := strings.TrimSpace(unit); u != "" {
			if label != "" {
				label += " · "
			}
			label += u
		}
		out = append(out, remoteproto.TenantRef{ID: id, EmailHash: remoteproto.TenantEmailHash(email), Label: label})
	}
	return out
}

// tenantMatches reports whether users.id is a tenant with portal access (see
// TenantAccessSQL) whose e-mail is the given one.
func (s *RemoteAccessService) tenantMatches(id int, email string) bool {
	var stored string
	err := s.db.QueryRow(`SELECT COALESCE(u.email, '') FROM users u WHERE u.id = ? AND `+TenantAccessSQL, id, TenantAccessCutoff()).Scan(&stored)
	return err == nil && strings.TrimSpace(stored) != "" &&
		remoteproto.TenantEmailHash(stored) == remoteproto.TenantEmailHash(email)
}

// tenantPathAllowed is what a tenant session may reach: the tenant portal,
// its API and the static files the single-page app needs.
func tenantPathAllowed(p string) bool {
	switch {
	case p == "/portal" || strings.HasPrefix(p, "/portal/"):
		return true
	case strings.HasPrefix(p, "/api/portal/"):
		return true
	case strings.HasPrefix(p, "/assets/"):
		return true
	}
	// Top-level static files: icons, manifest, service worker.
	rest := strings.TrimPrefix(p, "/")
	return rest != "" && !strings.Contains(rest, "/") && filepath.Ext(rest) != "" && !strings.Contains(rest, "..")
}

func (s *RemoteAccessService) beat(ctx context.Context) {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if !cfg.paired() {
		return
	}
	tok, err := remoteproto.SignDeviceToken(cfg.DeviceSecret, cfg.DeviceID)
	if err != nil {
		return
	}
	var resp remoteproto.HeartbeatResponse
	err = s.postJSON(ctx, cfg.PortalURL+"/api/device/heartbeat", tok, s.collectHeartbeat(ctx), &resp)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.DeviceID != cfg.DeviceID {
		return // unpaired or re-paired meanwhile
	}
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusGone {
		log.Printf("[REMOTE] portal no longer knows this device, removing pairing")
		s.lastError = "removed in portal"
		s.forgetLocked()
		return
	}
	if err != nil {
		s.lastError = err.Error()
		return
	}
	s.lastError = ""
	s.lastBeat = time.Now()
	allowed := make(map[string]bool, len(resp.AllowedUIDs))
	for _, u := range resp.AllowedUIDs {
		allowed[u] = true
	}
	s.allowed = allowed
	changed := false
	if resp.Name != "" && resp.Name != s.cfg.DeviceName {
		s.cfg.DeviceName, changed = resp.Name, true
	}
	if resp.Hostname != "" && resp.Hostname != s.cfg.Hostname {
		s.cfg.Hostname, changed = resp.Hostname, true
	}
	if resp.TunnelToken != "" && resp.TunnelToken != s.cfg.TunnelToken {
		s.cfg.TunnelToken, changed = resp.TunnelToken, true
		if s.cfg.Enabled {
			s.tunnel.start(s.cfg.TunnelToken)
		}
	}
	if changed {
		_ = s.saveLocked()
	}
}

type statusError struct {
	code int
	body string
}

func (e *statusError) Error() string { return fmt.Sprintf("portal answered %d: %s", e.code, e.body) }

func (s *RemoteAccessService) postJSON(ctx context.Context, u, bearer string, in, out interface{}) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return &statusError{code: res.StatusCode, body: strings.TrimSpace(string(data))}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Gateway
// ---------------------------------------------------------------------------

// ListenGateway serves the gateway on 127.0.0.1 only. The tunnel connects here.
func (s *RemoteAccessService) ListenGateway(port int) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Gateway(),
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       180 * time.Second,
	}
	go func() {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			log.Printf("[REMOTE] gateway cannot listen on %s: %v", addr, err)
			return
		}
		log.Printf("[REMOTE] gateway listening on %s", addr)
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("[REMOTE] gateway stopped: %v", err)
		}
	}()
}

// Gateway returns the HTTP handler behind the tunnel.
func (s *RemoteAccessService) Gateway() http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(s.upstream)
	orig := proxy.Director
	proxy.Director = func(r *http.Request) {
		orig(r)
		r.Host = s.upstream.Host
		r.Header.Set("X-Forwarded-Proto", "https")
		if ip := r.Header.Get("Cf-Connecting-Ip"); ip != "" {
			r.Header.Set("X-Real-IP", ip)
		}
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("[REMOTE] upstream error: %v", err)
		http.Error(w, "ZEV Billing is not answering", http.StatusBadGateway)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, remoteproto.GatewayPrefix) {
			s.gatewayOwn(w, r)
			return
		}
		sess, ok := s.sessionFrom(r)
		if !ok {
			s.denied(w, r)
			return
		}
		if sess.Scope == remoteproto.ScopeTenant && !tenantPathAllowed(r.URL.Path) {
			if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/ws") {
				http.Redirect(w, r, "/portal", http.StatusFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":"tenant portal only"}`))
			return
		}
		s.renewSession(w, sess, time.Now())
		proxy.ServeHTTP(w, r)
	})
}

func (s *RemoteAccessService) sessionFrom(r *http.Request) (remoteproto.Session, bool) {
	c, err := r.Cookie(gatewayCookie)
	if err != nil {
		return remoteproto.Session{}, false
	}
	s.mu.Lock()
	cfg, allowed := s.cfg, s.allowed
	s.mu.Unlock()
	if !cfg.paired() || !cfg.Enabled {
		return remoteproto.Session{}, false
	}
	sess, err := remoteproto.VerifySession(cfg.DeviceSecret, c.Value, time.Now())
	if err != nil {
		return remoteproto.Session{}, false
	}
	if sess.Scope == remoteproto.ScopeTenant {
		// Tenants are checked against the Pi's own data: moved out, switched
		// off or e-mail changed ends the session at once.
		if !s.tenantMatches(sess.TenantID, sess.Email) {
			return remoteproto.Session{}, false
		}
		return sess, true
	}
	if sess.Scope != "" {
		return remoteproto.Session{}, false
	}
	// Once the portal told us who may open the device, enforce it right away.
	if allowed != nil && !allowed[sess.UID] {
		return remoteproto.Session{}, false
	}
	return sess, true
}

func (s *RemoteAccessService) openURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.PortalURL + "/open/" + url.PathEscape(s.cfg.DeviceID)
}

func (s *RemoteAccessService) denied(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws") || r.Method != http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":"remote session required"}`))
		return
	}
	http.Redirect(w, r, s.openURL(), http.StatusFound)
}

func (s *RemoteAccessService) gatewayOwn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	switch strings.TrimPrefix(r.URL.Path, remoteproto.GatewayPrefix) {
	case "enter":
		s.enter(w, r)
	case "login":
		http.Redirect(w, r, s.openURL(), http.StatusFound)
	case "logout":
		for _, name := range []string{gatewayCookie, gatewayMarker} {
			http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Secure: true})
		}
		s.mu.Lock()
		portal := s.cfg.PortalURL
		s.mu.Unlock()
		http.Redirect(w, r, portal+"/", http.StatusFound)
	default:
		http.NotFound(w, r)
	}
}

func (s *RemoteAccessService) enter(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if !cfg.paired() || !cfg.Enabled {
		http.Error(w, "Remote access is switched off on this device.", http.StatusForbidden)
		return
	}
	tk, err := remoteproto.VerifyTicket(cfg.DeviceSecret, cfg.DeviceID, r.URL.Query().Get("t"))
	if err != nil {
		log.Printf("[REMOTE] rejected ticket: %v", err)
		http.Redirect(w, r, s.openURL(), http.StatusFound)
		return
	}
	if !s.useJTI(tk.JTI, tk.Expires) {
		http.Redirect(w, r, s.openURL(), http.StatusFound)
		return
	}
	if tk.Scope == remoteproto.ScopeTenant {
		s.enterTenant(w, r, cfg, tk)
		return
	}
	userID, username, pwHash, err := s.ensurePortalAdmin(tk.Email, tk.UID)
	if err != nil {
		log.Printf("[REMOTE] cannot prepare app user: %v", err)
		http.Error(w, "Could not sign you in.", http.StatusInternalServerError)
		return
	}
	now := time.Now()
	// Same sliding login as a local sign-in; the app renews it while used.
	appToken, err := authtoken.Issue(s.jwtSecret, userID, username, pwHash, now, now)
	if err != nil {
		http.Error(w, "Could not sign you in.", http.StatusInternalServerError)
		return
	}
	setSessionCookies(w, cfg.DeviceSecret, remoteproto.Session{UID: tk.UID, Email: tk.Email, Issued: now.Unix()}, now)
	s.logAdmin("Remote Login", fmt.Sprintf("%s opened the app via mein-zev.ch", tk.Email), r.Header.Get("Cf-Connecting-Ip"))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = enterPage.Execute(w, map[string]string{"Token": appToken})
}

var enterPage = template.Must(template.New("enter").Parse(`<!DOCTYPE html><html lang="de"><head><meta charset="utf-8"><title>ZEV Abrechnung</title></head>
<body style="font-family:system-ui,sans-serif;color:#14232a;background:#f4f6f7;display:grid;place-items:center;height:100vh;margin:0">
<p>Anmeldung läuft…</p>
<script>
localStorage.setItem('token', {{.Token}});
localStorage.removeItem('must_change_password');
location.replace('/');
</script></body></html>`))

// enterTenant signs a tenant into the tenant portal (same token the access
// code login gives, tagged so it stays valid only while the e-mail matches).
func (s *RemoteAccessService) enterTenant(w http.ResponseWriter, r *http.Request, cfg remoteConfig, tk remoteproto.Ticket) {
	if !s.tenantMatches(tk.TenantID, tk.Email) {
		log.Printf("[REMOTE] tenant ticket for user %d does not match its e-mail", tk.TenantID)
		http.Error(w, "Für diese E-Mail ist hier kein Mieterzugang hinterlegt.", http.StatusForbidden)
		return
	}
	now := time.Now()
	// The tenant portal does not refresh its token, so it lives as long as
	// the gateway session can (the gateway re-checks the tenant on each call).
	portalToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": tk.TenantID,
		"role":    "tenant",
		"ptv":     RemoteTenantFingerprint(tk.Email),
		"exp":     now.Add(gatewaySessionMax).Unix(),
	}).SignedString([]byte(s.jwtSecret))
	if err != nil {
		http.Error(w, "Could not sign you in.", http.StatusInternalServerError)
		return
	}
	setSessionCookies(w, cfg.DeviceSecret, remoteproto.Session{UID: tk.UID, Email: tk.Email, Issued: now.Unix(), Scope: remoteproto.ScopeTenant, TenantID: tk.TenantID}, now)
	log.Printf("[REMOTE] tenant %d opened the tenant portal via mein-zev.ch", tk.TenantID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = enterTenantPage.Execute(w, map[string]string{"Token": portalToken})
}

// setSessionCookies writes the gateway session (valid gatewaySessionTTL from
// now, but never beyond gatewaySessionMax after the portal sign-in) and the
// marker cookie that tells the app it came in through mein-zev.ch.
func setSessionCookies(w http.ResponseWriter, secret string, sess remoteproto.Session, now time.Time) {
	if sess.Issued == 0 || sess.Issued > now.Unix() {
		sess.Issued = now.Unix()
	}
	exp := now.Add(gatewaySessionTTL)
	if limit := time.Unix(sess.Issued, 0).Add(gatewaySessionMax); exp.After(limit) {
		exp = limit
	}
	sess.Expires = exp.Unix()
	http.SetCookie(w, &http.Cookie{
		Name: gatewayCookie, Value: remoteproto.SignSession(secret, sess),
		Path: "/", Expires: exp, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	// The marker outlives the session so the app can offer "sign in via
	// mein-zev.ch" after the session ran out.
	http.SetCookie(w, &http.Cookie{Name: gatewayMarker, Value: "1", Path: "/", MaxAge: int((gatewaySessionMax + gatewaySessionTTL) / time.Second), Secure: true, SameSite: http.SameSiteLaxMode})
}

// renewSession extends a valid gateway session while the app is in use, at
// most once per gatewayRenewEvery, up to gatewaySessionMax after sign-in.
func (s *RemoteAccessService) renewSession(w http.ResponseWriter, sess remoteproto.Session, now time.Time) {
	if time.Unix(sess.Expires, 0).Sub(now) > gatewaySessionTTL-gatewayRenewEvery {
		return
	}
	if sess.Issued != 0 && now.Unix() >= sess.Issued+int64(gatewaySessionMax/time.Second) {
		return
	}
	s.mu.Lock()
	secret := s.cfg.DeviceSecret
	s.mu.Unlock()
	if sess.Issued == 0 {
		// Cookie from before renewals existed: it was issued at most a few
		// hours ago, so start counting the maximum from now.
		sess.Issued = now.Unix()
	}
	// Set before proxying: the reverse proxy adds the app's own headers.
	setSessionCookies(w, secret, sess, now)
}

// RemoteTenantFingerprint is the "ptv" of a tenant token issued through
// mein-zev.ch. handlers.PortalHandler.SessionValid recognises the "mz:" prefix
// and checks it against the tenant's current e-mail instead of an access code.
func RemoteTenantFingerprint(email string) string {
	return "mz:" + remoteproto.TenantEmailHash(email)[:16]
}

var enterTenantPage = template.Must(template.New("enter-tenant").Parse(`<!DOCTYPE html><html lang="de"><head><meta charset="utf-8"><title>Mieterportal</title></head>
<body style="font-family:system-ui,sans-serif;color:#14232a;background:#f4f6f7;display:grid;place-items:center;height:100vh;margin:0">
<p>Anmeldung läuft…</p>
<script>
localStorage.setItem('portal_token', {{.Token}});
localStorage.removeItem('token');
location.replace('/portal');
</script></body></html>`))

func (s *RemoteAccessService) useJTI(jti string, exp time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.usedJTI {
		if now.After(v) {
			delete(s.usedJTI, k)
		}
	}
	if _, seen := s.usedJTI[jti]; seen {
		return false
	}
	s.usedJTI[jti] = exp.Add(time.Minute)
	return true
}

// ensurePortalAdmin returns the app login for a portal person, creating it on
// first use. It is named "portal:<email>" so the admin log shows who did what.
// Its password is random and never shown, so it only works through the portal.
func (s *RemoteAccessService) ensurePortalAdmin(email, uid string) (int, string, string, error) {
	who := strings.ToLower(strings.TrimSpace(email))
	if who == "" {
		who = uid
	}
	username := "portal:" + who
	var id int
	var existing string
	err := s.db.QueryRow(`SELECT id, password_hash FROM admin_users WHERE username = ?`, username).Scan(&id, &existing)
	if err == nil {
		return id, username, existing, nil
	}
	if err != sql.ErrNoRows {
		return 0, "", "", err
	}
	pw := make([]byte, 32)
	if _, err := rand.Read(pw); err != nil {
		return 0, "", "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(pw)), bcrypt.DefaultCost)
	if err != nil {
		return 0, "", "", err
	}
	res, err := s.db.Exec(`INSERT INTO admin_users (username, password_hash) VALUES (?, ?)`, username, string(hash))
	if err != nil {
		return 0, "", "", err
	}
	nid, err := res.LastInsertId()
	return int(nid), username, string(hash), err
}

func (s *RemoteAccessService) logAdmin(action, details, ip string) {
	_, _ = s.db.Exec(`INSERT INTO admin_logs (action, details, ip_address) VALUES (?, ?, ?)`, action, details, ip)
}

// ---------------------------------------------------------------------------
// cloudflared
// ---------------------------------------------------------------------------

type tunnelRunner struct {
	binDir string

	mu      sync.Mutex
	token   string
	cancel  context.CancelFunc
	st      string
	errText string
	path    string
}

func (t *tunnelRunner) state() (string, string, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.st == "" {
		return "off", "", t.path
	}
	return t.st, t.errText, t.path
}

func (t *tunnelRunner) set(st, errText string) {
	t.mu.Lock()
	t.st, t.errText = st, errText
	t.mu.Unlock()
}

func (t *tunnelRunner) start(token string) {
	t.mu.Lock()
	if t.cancel != nil && t.token == token {
		t.mu.Unlock()
		return
	}
	if t.cancel != nil {
		t.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel, t.token, t.st, t.errText = cancel, token, "starting", ""
	t.mu.Unlock()
	go t.run(ctx, token)
}

func (t *tunnelRunner) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	t.token, t.st, t.errText = "", "off", ""
}

func (t *tunnelRunner) run(ctx context.Context, token string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[REMOTE] panic in tunnel runner: %v", r)
		}
	}()
	backoff := 5 * time.Second
	for ctx.Err() == nil {
		bin, err := t.binary(ctx)
		if err != nil {
			t.set("missing", err.Error())
			log.Printf("[REMOTE] cloudflared not available: %v", err)
		} else {
			t.mu.Lock()
			t.path = bin
			t.mu.Unlock()
			cmd := exec.CommandContext(ctx, bin, "tunnel", "--no-autoupdate", "run")
			// The token goes in via the environment so it never shows up in `ps`.
			cmd.Env = append(os.Environ(), "TUNNEL_TOKEN="+token)
			out := &tailBuffer{max: 4096}
			cmd.Stdout, cmd.Stderr = out, out
			started := time.Now()
			if err := cmd.Start(); err != nil {
				t.set("error", err.Error())
			} else {
				t.set("running", "")
				log.Printf("[REMOTE] tunnel started")
				err = cmd.Wait()
				if ctx.Err() != nil {
					return
				}
				msg := lastLine(out.String())
				if msg == "" && err != nil {
					msg = err.Error()
				}
				t.set("error", msg)
				log.Printf("[REMOTE] tunnel exited: %v %s", err, msg)
				if time.Since(started) > 5*time.Minute {
					backoff = 5 * time.Second
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 2*time.Minute {
			backoff *= 2
		}
	}
}

// binary finds cloudflared on PATH or in binDir, and downloads the official
// release from GitHub into binDir if neither exists.
func (t *tunnelRunner) binary(ctx context.Context) (string, error) {
	if p, err := exec.LookPath("cloudflared"); err == nil {
		return p, nil
	}
	local := filepath.Join(t.binDir, "cloudflared")
	if fi, err := os.Stat(local); err == nil && fi.Mode()&0o111 != 0 {
		return local, nil
	}
	arch := runtime.GOARCH
	switch arch {
	case "arm64", "amd64", "386":
	case "arm":
		arch = "arm"
	default:
		return "", fmt.Errorf("no cloudflared build for %s", arch)
	}
	src := "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-" + arch
	log.Printf("[REMOTE] downloading cloudflared from %s", src)
	dctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(dctx, http.MethodGet, src, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download cloudflared: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download cloudflared: HTTP %d", res.StatusCode)
	}
	if err := os.MkdirAll(t.binDir, 0o755); err != nil {
		return "", err
	}
	tmp := local + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, io.LimitReader(res.Body, 200<<20)); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	f.Close()
	if err := os.Rename(tmp, local); err != nil {
		return "", err
	}
	return local, nil
}

type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if len(l) > 300 {
				l = l[:300]
			}
			return l
		}
	}
	return ""
}
