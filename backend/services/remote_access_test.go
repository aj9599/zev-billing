package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/remoteproto"
)

// fakePortal implements the device side of the mein-zev.ch portal API.
type fakePortal struct {
	mu       sync.Mutex
	code     string
	poll     string
	claimed  bool
	deviceID string
	secret   string
	removed  bool
	allowed  []string
	beats    []remoteproto.Heartbeat
}

func (f *fakePortal) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/device/pair/start", func(w http.ResponseWriter, r *http.Request) {
		var info remoteproto.DeviceInfo
		json.NewDecoder(r.Body).Decode(&info)
		f.mu.Lock()
		f.code, f.poll = remoteproto.NewPairingCode(), remoteproto.NewSecret()
		resp := remoteproto.PairStartResponse{Code: f.code, PollToken: f.poll, ExpiresAt: time.Now().Add(10 * time.Minute)}
		f.mu.Unlock()
		json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/api/device/pair/poll", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			PollToken string `json:"poll_token"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		defer f.mu.Unlock()
		if req.PollToken != f.poll {
			json.NewEncoder(w).Encode(remoteproto.PairPollResponse{Status: "expired"})
			return
		}
		if !f.claimed {
			json.NewEncoder(w).Encode(remoteproto.PairPollResponse{Status: "pending"})
			return
		}
		json.NewEncoder(w).Encode(remoteproto.PairPollResponse{Status: "paired", DeviceID: f.deviceID, DeviceSecret: f.secret,
			TunnelToken: "tunnel-token", Hostname: "test.mein-zev.ch", Name: "Test"})
	})
	mux.HandleFunc("/api/device/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		_, err := remoteproto.VerifyDeviceToken(tok, func(id string) (string, bool) {
			return f.secret, id == f.deviceID && !f.removed
		})
		if err == remoteproto.ErrUnknownDevice {
			http.Error(w, `{"error":"unknown_device"}`, http.StatusGone)
			return
		}
		if err != nil {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		var hb remoteproto.Heartbeat
		json.NewDecoder(r.Body).Decode(&hb)
		f.beats = append(f.beats, hb)
		json.NewEncoder(w).Encode(remoteproto.HeartbeatResponse{Name: "Test", Hostname: "test.mein-zev.ch", AllowedUIDs: f.allowed})
	})
	return mux
}

func (f *fakePortal) ticket(t *testing.T, uid string) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	tk, err := remoteproto.SignTicket(f.secret, remoteproto.Ticket{DeviceID: f.deviceID, UID: uid, Email: uid + "@example.ch"})
	if err != nil {
		t.Fatal(err)
	}
	return "/__mein-zev/enter?t=" + url.QueryEscape(tk)
}

func enter(t *testing.T, gw http.Handler, path string) (*httptest.ResponseRecorder, *http.Cookie) {
	t.Helper()
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	for _, c := range rec.Result().Cookies() {
		if c.Name == "zevr" {
			return rec, c
		}
	}
	return rec, nil
}

func get(gw http.Handler, path string, c *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, req)
	return rec
}

// TestRemoteAccessEndToEnd pairs the Pi with a (fake) portal, opens it with a
// ticket, checks the gateway and finally removes the device in the portal.
func TestRemoteAccessEndToEnd(t *testing.T) {
	fp := &fakePortal{deviceID: "dev_1", secret: remoteproto.NewSecret(), allowed: []string{"arno"}}
	portal := httptest.NewServer(fp.handler())
	defer portal.Close()

	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("APP:" + r.URL.Path))
	}))
	defer app.Close()
	t.Setenv("REMOTE_GATEWAY_UPSTREAM", app.URL)

	db := newTestDB(t)
	insertBuilding(t, db, 1, "Wohnpark Test")
	dir := t.TempDir()
	// A harmless stand-in for cloudflared so nothing is downloaded or run.
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "bin", "cloudflared"), []byte("#!/bin/sh\nsleep 60\n"), 0o755)
	t.Setenv("PATH", "/usr/bin:/bin")
	svc := NewRemoteAccessService(db, "jwt-secret", dir, func() string { return "install-123" }, func() string { return "2.7.0" },
		func(ctx context.Context) (float64, float64, float64, bool) { return 11.2, 7.9, -3.3, true })
	svc.Start()
	defer svc.Stop()
	if err := svc.SetPortalURL(portal.URL); err != nil {
		t.Fatal(err)
	}

	// Before pairing the gateway lets nothing through.
	gw := svc.Gateway()
	if rec := get(gw, "/api/x", nil); rec.Code != 401 {
		t.Fatalf("unpaired: %d", rec.Code)
	}

	st, err := svc.StartPairing(context.Background())
	if err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	if st.PairingCode == "" || st.PairingCode != fp.code {
		t.Fatalf("code = %q", st.PairingCode)
	}
	fp.mu.Lock()
	fp.claimed = true
	fp.mu.Unlock()

	deadline := time.Now().Add(10 * time.Second)
	for !svc.Status().Paired {
		if time.Now().After(deadline) {
			t.Fatal("Pi did not get paired")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if s := svc.Status(); s.Hostname != "test.mein-zev.ch" || !s.Enabled || !s.HasTunnel {
		t.Fatalf("status after pairing: %+v", s)
	}
	svc.beat(context.Background())
	fp.mu.Lock()
	last := fp.beats[len(fp.beats)-1]
	fp.mu.Unlock()
	if last.SolarKW != 11.2 || last.Version != "2.7.0" || last.Buildings != 1 {
		t.Fatalf("heartbeat: %+v", last)
	}

	// Ticket -> app token + session cookie.
	path := fp.ticket(t, "arno")
	rec, session := enter(t, gw, path)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "localStorage.setItem('token'") || session == nil || !session.HttpOnly || !session.Secure {
		t.Fatalf("enter: %d %s", rec.Code, rec.Body.String())
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM admin_users WHERE username = 'portal:arno@example.ch'`).Scan(&n)
	if n != 1 {
		t.Fatal("portal admin user not created")
	}
	// Ticket cannot be used twice.
	if rec, _ := enter(t, gw, path); rec.Code != http.StatusFound {
		t.Fatalf("replayed ticket: %d", rec.Code)
	}
	// A ticket signed with another secret is refused.
	bad, _ := remoteproto.SignTicket("other-secret", remoteproto.Ticket{DeviceID: "dev_1", UID: "arno"})
	if rec, c := enter(t, gw, "/__mein-zev/enter?t="+url.QueryEscape(bad)); c != nil || rec.Code != http.StatusFound {
		t.Fatalf("foreign ticket: %d", rec.Code)
	}

	// With the cookie the app answers; without it, nothing gets through.
	if rec := get(gw, "/api/dashboard/stats", session); rec.Body.String() != "APP:/api/dashboard/stats" {
		t.Fatalf("proxied: %d %q", rec.Code, rec.Body.String())
	}
	if rec := get(gw, "/api/dashboard/stats", nil); rec.Code != 401 {
		t.Fatalf("api without cookie: %d", rec.Code)
	}
	if rec := get(gw, "/", nil); rec.Code != http.StatusFound || !strings.HasSuffix(rec.Header().Get("Location"), "/open/dev_1") {
		t.Fatalf("page without cookie: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	forged := &http.Cookie{Name: "zevr", Value: strings.Replace(session.Value, ".", "x.", 1)}
	if rec := get(gw, "/api/x", forged); rec.Code != 401 {
		t.Fatalf("forged cookie: %d", rec.Code)
	}

	// Access revoked in the portal: next heartbeat closes the session.
	fp.mu.Lock()
	fp.allowed = []string{"someone-else"}
	fp.mu.Unlock()
	svc.beat(context.Background())
	if rec := get(gw, "/api/x", session); rec.Code != 401 {
		t.Fatalf("revoked: %d", rec.Code)
	}
	fp.mu.Lock()
	fp.allowed = []string{"arno"}
	fp.mu.Unlock()
	svc.beat(context.Background())

	// Switching remote access off closes the door at once.
	svc.SetEnabled(false)
	if rec := get(gw, "/api/x", session); rec.Code != 401 {
		t.Fatalf("disabled: %d", rec.Code)
	}
	svc.SetEnabled(true)
	if rec := get(gw, "/api/x", session); rec.Code != 200 {
		t.Fatalf("re-enabled: %d", rec.Code)
	}

	// A fresh session lasts gatewaySessionTTL and is not re-issued on every call.
	if exp := session.Expires; exp.Before(time.Now().Add(gatewaySessionTTL - time.Minute)) {
		t.Fatalf("session expires too early: %v", exp)
	}
	if rec := get(gw, "/api/x", session); zevrCookie(rec) != nil {
		t.Fatal("fresh session was renewed")
	}
	// Used again later: the session is extended, Issued stays.
	svc.mu.Lock()
	secret := svc.cfg.DeviceSecret
	svc.mu.Unlock()
	now := time.Now()
	issued := now.Add(-20 * 24 * time.Hour).Unix()
	older := &http.Cookie{Name: "zevr", Value: remoteproto.SignSession(secret, remoteproto.Session{UID: "arno", Email: "arno@example.ch", Issued: issued, Expires: now.Add(2 * time.Hour).Unix()})}
	rec = get(gw, "/api/x", older)
	renewed := zevrCookie(rec)
	if rec.Code != 200 || renewed == nil {
		t.Fatalf("renewal: %d %v", rec.Code, renewed)
	}
	rs, err := remoteproto.VerifySession(secret, renewed.Value, now)
	if err != nil || rs.Issued != issued || rs.Expires < now.Add(gatewaySessionTTL-time.Minute).Unix() {
		t.Fatalf("renewed session: %+v %v", rs, err)
	}
	// Close to the maximum: extended only up to Issued + gatewaySessionMax.
	nearMax := now.Add(-gatewaySessionMax + 3*24*time.Hour).Unix()
	c := &http.Cookie{Name: "zevr", Value: remoteproto.SignSession(secret, remoteproto.Session{UID: "arno", Email: "arno@example.ch", Issued: nearMax, Expires: now.Add(time.Hour).Unix()})}
	if r := zevrCookie(get(gw, "/api/x", c)); r == nil {
		t.Fatal("near max: not renewed")
	} else if rs, _ := remoteproto.VerifySession(secret, r.Value, now); rs.Expires != nearMax+int64(gatewaySessionMax/time.Second) {
		t.Fatalf("near max: expires %d, want %d", rs.Expires, nearMax+int64(gatewaySessionMax/time.Second))
	}
	// Past the maximum: still valid until its own expiry, but never extended.
	pastMax := now.Add(-gatewaySessionMax - time.Hour).Unix()
	c = &http.Cookie{Name: "zevr", Value: remoteproto.SignSession(secret, remoteproto.Session{UID: "arno", Email: "arno@example.ch", Issued: pastMax, Expires: now.Add(time.Hour).Unix()})}
	if rec := get(gw, "/api/x", c); rec.Code != 200 || zevrCookie(rec) != nil {
		t.Fatalf("past max: %d renewed=%v", rec.Code, zevrCookie(rec) != nil)
	}
	// Cookie from an older version (no Issued): renewed, maximum counts from now.
	c = &http.Cookie{Name: "zevr", Value: remoteproto.SignSession(secret, remoteproto.Session{UID: "arno", Email: "arno@example.ch", Expires: now.Add(time.Hour).Unix()})}
	if r := zevrCookie(get(gw, "/api/x", c)); r == nil {
		t.Fatal("legacy cookie not renewed")
	}
	// An expired session is not brought back.
	c = &http.Cookie{Name: "zevr", Value: remoteproto.SignSession(secret, remoteproto.Session{UID: "arno", Email: "arno@example.ch", Issued: issued, Expires: now.Add(-time.Minute).Unix()})}
	if rec := get(gw, "/api/x", c); rec.Code != 401 || zevrCookie(rec) != nil {
		t.Fatalf("expired: %d", rec.Code)
	}

	// Removed in the portal: the Pi forgets the pairing on its next heartbeat.
	fp.mu.Lock()
	fp.removed = true
	fp.mu.Unlock()
	svc.beat(context.Background())
	if svc.Status().Paired {
		t.Fatal("Pi still paired after removal in portal")
	}
	if rec := get(gw, "/api/x", session); rec.Code != 401 {
		t.Fatalf("after removal: %d", rec.Code)
	}
}

func TestPairingCode(t *testing.T) {
	c := remoteproto.NewPairingCode()
	if len(c) != 7 || c[3] != '-' {
		t.Fatalf("code %q", c)
	}
	if got := remoteproto.NormalizeCode(" k7q 4m2 "); got != "K7Q-4M2" {
		t.Fatalf("normalize: %q", got)
	}
}

// TestRemoteAccessTenant: a tenant who signed in on mein-zev.ch with the e-mail
// stored on the Pi gets into the tenant portal, and only there.
func TestRemoteAccessTenant(t *testing.T) {
	fp := &fakePortal{deviceID: "dev_1", secret: remoteproto.NewSecret(), allowed: []string{"arno"}}
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("APP:" + r.URL.Path))
	}))
	defer app.Close()
	t.Setenv("REMOTE_GATEWAY_UPSTREAM", app.URL)

	db := newTestDB(t)
	insertBuilding(t, db, 1, "Sonnenhalde")
	mustExec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, user_type, is_active) VALUES
		(7, 'Lea', 'Muster', ' Lea@Example.ch ', 1, 'Wohnung 2', 'regular', 1),
		(8, 'Old', 'Tenant', 'old@example.ch', 1, 'Wohnung 3', 'regular', 0),
		(9, 'Admin', 'Verwaltung', 'admin@example.ch', 1, '', 'administration', 1),
		(10, 'No', 'Mail', '', 1, 'Wohnung 4', 'regular', 1)`)
	mustExec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, user_type, is_active, rent_end_date) VALUES
		(11, 'Gone', 'Long', 'gone@example.ch', 1, 'Wohnung 5', 'regular', 1, '2026-06-30'),
		(12, 'Gone', 'Recent', 'recent@example.ch', 1, 'Wohnung 6', 'regular', 1, '2026-10-31')`)
	TenantClock = func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.Local) }
	defer func() { TenantClock = time.Now }()

	svc := NewRemoteAccessService(db, "jwt-secret", t.TempDir(), func() string { return "install-123" }, func() string { return "2.8.0" }, nil)
	svc.cfg = remoteConfig{PortalURL: "https://portal.test", DeviceID: fp.deviceID, DeviceSecret: fp.secret, Enabled: true}

	// Heartbeat lists only the active regular tenant with an e-mail, hashed.
	tenants := svc.portalTenants(context.Background())
	// Moved out within 90 days still listed (12), longer ago not (11).
	if len(tenants) != 2 || tenants[1].ID != 12 {
		t.Fatalf("tenants after move-out: %+v", tenants)
	}
	tenants = tenants[:1]
	if len(tenants) != 1 || tenants[0].ID != 7 || tenants[0].Label != "Sonnenhalde · Wohnung 2" ||
		tenants[0].EmailHash != remoteproto.TenantEmailHash("lea@example.ch") {
		t.Fatalf("tenants: %+v", tenants)
	}
	raw, _ := json.Marshal(tenants)
	if strings.Contains(strings.ToLower(string(raw)), "lea@") {
		t.Fatal("e-mail leaves the Pi in clear text")
	}

	tenantTicket := func(id int, email string) string {
		tk, err := remoteproto.SignTicket(fp.secret, remoteproto.Ticket{DeviceID: fp.deviceID, UID: "fb-lea", Email: email, Scope: remoteproto.ScopeTenant, TenantID: id})
		if err != nil {
			t.Fatal(err)
		}
		return "/__mein-zev/enter?t=" + url.QueryEscape(tk)
	}
	gw := svc.Gateway()

	// Wrong e-mail or inactive tenant: no session.
	if rec, c := enter(t, gw, tenantTicket(7, "mallory@example.ch")); c != nil || rec.Code != http.StatusForbidden {
		t.Fatalf("wrong e-mail: %d", rec.Code)
	}
	if rec, c := enter(t, gw, tenantTicket(8, "old@example.ch")); c != nil || rec.Code != http.StatusForbidden {
		t.Fatalf("inactive tenant: %d", rec.Code)
	}
	if rec, c := enter(t, gw, tenantTicket(11, "gone@example.ch")); c != nil || rec.Code != http.StatusForbidden {
		t.Fatalf("moved out long ago: %d", rec.Code)
	}

	rec, session := enter(t, gw, tenantTicket(7, "LEA@example.ch"))
	if rec.Code != 200 || session == nil || !strings.Contains(rec.Body.String(), "localStorage.setItem('portal_token'") ||
		!strings.Contains(rec.Body.String(), "location.replace('/portal')") {
		t.Fatalf("tenant enter: %d %s", rec.Code, rec.Body.String())
	}
	var admins int
	db.QueryRow(`SELECT COUNT(*) FROM admin_users WHERE username LIKE 'portal:%'`).Scan(&admins)
	if admins != 0 {
		t.Fatal("tenant got an admin login")
	}

	// Tenant portal and assets pass, the admin app does not.
	for _, p := range []string{"/portal", "/portal/x", "/api/portal/me", "/assets/index-abc.js", "/favicon.svg", "/manifest.webmanifest"} {
		if rec := get(gw, p, session); rec.Body.String() != "APP:"+p {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	for _, p := range []string{"/api/users", "/api/dashboard/stats", "/api/portal", "/ws", "/api/auth/login"} {
		if rec := get(gw, p, session); rec.Code != http.StatusForbidden {
			t.Fatalf("%s reachable for tenant: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	if rec := get(gw, "/", session); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/portal" {
		t.Fatalf("/ for tenant: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if rec := get(gw, "/users", session); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/portal" {
		t.Fatalf("/users for tenant: %d", rec.Code)
	}
	post := httptest.NewRequest("POST", "/api/users", strings.NewReader("{}"))
	post.AddCookie(session)
	prec := httptest.NewRecorder()
	gw.ServeHTTP(prec, post)
	if prec.Code != http.StatusForbidden {
		t.Fatalf("POST /api/users for tenant: %d", prec.Code)
	}

	// The admin allow-list from the portal does not apply to tenants...
	svc.allowed = map[string]bool{"arno": true}
	if rec := get(gw, "/api/portal/me", session); rec.Code != 200 {
		t.Fatalf("tenant with allow-list: %d", rec.Code)
	}
	// ...but the Pi's own data does: moved out ends the session at once.
	mustExec(`UPDATE users SET is_active = 0 WHERE id = 7`)
	if rec := get(gw, "/api/portal/me", session); rec.Code != 401 {
		t.Fatalf("after move-out: %d", rec.Code)
	}
	mustExec(`UPDATE users SET is_active = 1, email = 'new@example.ch' WHERE id = 7`)
	if rec := get(gw, "/api/portal/me", session); rec.Code != 401 {
		t.Fatalf("after e-mail change: %d", rec.Code)
	}
}

func zevrCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == "zevr" && c.MaxAge >= 0 {
			return c
		}
	}
	return nil
}
