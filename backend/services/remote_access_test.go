package services

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/portalsvc"
)

type fakeTunnels struct{ created, deleted int }

func (f *fakeTunnels) Enabled() bool { return true }
func (f *fakeTunnels) Create(ctx context.Context, name, hostname, service string) (string, string, string, error) {
	f.created++
	return "tun-1", "dns-1", "tunnel-token-1", nil
}
func (f *fakeTunnels) Delete(ctx context.Context, tunnelID, dnsID string) error {
	f.deleted++
	return nil
}

func portalCall(t *testing.T, base, who, method, path string, body interface{}, out interface{}) int {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, base+path, r)
	req.Header.Set("Content-Type", "application/json")
	if who != "" {
		req.Header.Set("Authorization", "Bearer dev:"+who)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

// TestRemoteAccessEndToEnd pairs a Pi with a portal, opens it with a ticket,
// checks the gateway and finally removes the device in the portal.
func TestRemoteAccessEndToEnd(t *testing.T) {
	// --- portal
	store, err := portalsvc.OpenStore(filepath.Join(t.TempDir(), "portal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tun := &fakeTunnels{}
	portal := httptest.NewServer(portalsvc.NewServer(portalsvc.Config{
		PublicURL: "http://portal.test", BaseDomain: "mein-zev.ch", InstallerEmails: []string{"arno@example.ch"}, DevLogin: true,
	}, store, portalsvc.DevVerifier{}, tun).Handler())
	defer portal.Close()

	// --- the app behind the gateway (stands in for nginx)
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("APP:" + r.URL.Path))
	}))
	defer app.Close()
	t.Setenv("REMOTE_GATEWAY_UPSTREAM", app.URL)

	// --- the Pi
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

	st, err := svc.StartPairing(context.Background())
	if err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	if len(st.PairingCode) != 7 {
		t.Fatalf("code = %q", st.PairingCode)
	}

	// Someone without the code cannot see anything.
	var devs []map[string]interface{}
	if code := portalCall(t, portal.URL, "arno@example.ch", "GET", "/api/devices", nil, &devs); code != 200 || len(devs) != 0 {
		t.Fatalf("devices before pairing: %d %v", code, devs)
	}

	var found map[string]interface{}
	if code := portalCall(t, portal.URL, "arno@example.ch", "POST", "/api/pair/lookup", map[string]string{"code": strings.ToLower(strings.ReplaceAll(st.PairingCode, "-", ""))}, &found); code != 200 {
		t.Fatalf("lookup: %d", code)
	}
	if dev := found["device"].(map[string]interface{}); dev["name"] != "Wohnpark Test" {
		t.Fatalf("lookup device: %v", dev)
	}
	var claimed map[string]interface{}
	if code := portalCall(t, portal.URL, "arno@example.ch", "POST", "/api/pair/claim", map[string]string{"code": st.PairingCode, "name": "Wohnpark Test"}, &claimed); code != 200 {
		t.Fatalf("claim: %d %v", code, claimed)
	}
	if claimed["hostname"] != "wohnpark-test.mein-zev.ch" || tun.created != 1 {
		t.Fatalf("claimed: %v (tunnels %d)", claimed, tun.created)
	}
	// The code is used up.
	if code := portalCall(t, portal.URL, "arno@example.ch", "POST", "/api/pair/claim", map[string]string{"code": st.PairingCode}, nil); code != 404 {
		t.Fatalf("second claim: %d", code)
	}

	// Pi picks up its credentials (polls every 3 s).
	deadline := time.Now().Add(10 * time.Second)
	for !svc.Status().Paired {
		if time.Now().After(deadline) {
			t.Fatal("Pi did not get paired")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if s := svc.Status(); s.Hostname != "wohnpark-test.mein-zev.ch" || !s.Enabled {
		t.Fatalf("status after pairing: %+v", s)
	}
	svc.beat(context.Background())

	portalCall(t, portal.URL, "arno@example.ch", "GET", "/api/devices", nil, &devs)
	if len(devs) != 1 || devs[0]["online"] != true || devs[0]["status"].(map[string]interface{})["solar_kw"] != 11.2 {
		t.Fatalf("devices after heartbeat: %v", devs)
	}
	devID := devs[0]["id"].(string)

	// A stranger neither sees nor opens it.
	var other []map[string]interface{}
	portalCall(t, portal.URL, "eve@example.ch", "GET", "/api/devices", nil, &other)
	if len(other) != 0 {
		t.Fatalf("stranger sees %v", other)
	}
	if code := portalCall(t, portal.URL, "eve@example.ch", "POST", "/api/devices/"+devID+"/open", nil, nil); code != 404 {
		t.Fatalf("stranger open: %d", code)
	}

	// Open via ticket.
	var open map[string]string
	if code := portalCall(t, portal.URL, "arno@example.ch", "POST", "/api/devices/"+devID+"/open", nil, &open); code != 200 {
		t.Fatalf("open: %d", code)
	}
	u, _ := url.Parse(open["url"])
	if u.Host != "wohnpark-test.mein-zev.ch" || u.Path != "/__mein-zev/enter" {
		t.Fatalf("open url: %s", open["url"])
	}
	gw := svc.Gateway()

	rec := httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest("GET", u.RequestURI(), nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "localStorage.setItem('token'") {
		t.Fatalf("enter: %d %s", rec.Code, rec.Body.String())
	}
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "zevr" {
			session = c
		}
	}
	if session == nil || !session.HttpOnly || !session.Secure {
		t.Fatalf("no proper session cookie: %v", rec.Result().Cookies())
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM admin_users WHERE username = 'portal:arno@example.ch'`).Scan(&n)
	if n != 1 {
		t.Fatal("portal admin user not created")
	}

	// Ticket cannot be used twice.
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest("GET", u.RequestURI(), nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("replayed ticket: %d", rec.Code)
	}

	// With the cookie the app answers; without it, nothing gets through.
	req := httptest.NewRequest("GET", "/api/dashboard/stats", nil)
	req.AddCookie(session)
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, req)
	if rec.Body.String() != "APP:/api/dashboard/stats" {
		t.Fatalf("proxied: %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest("GET", "/api/dashboard/stats", nil))
	if rec.Code != 401 {
		t.Fatalf("api without cookie: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusFound || !strings.HasSuffix(rec.Header().Get("Location"), "/open/"+devID) {
		t.Fatalf("page without cookie: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	forged := &http.Cookie{Name: "zevr", Value: strings.Replace(session.Value, ".", "x.", 1)}
	req = httptest.NewRequest("GET", "/api/x", nil)
	req.AddCookie(forged)
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("forged cookie: %d", rec.Code)
	}

	// Switching remote access off closes the door at once.
	svc.SetEnabled(false)
	req = httptest.NewRequest("GET", "/api/x", nil)
	req.AddCookie(session)
	rec = httptest.NewRecorder()
	gw.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatalf("disabled: %d", rec.Code)
	}
	svc.SetEnabled(true)

	// Removed in the portal: the Pi forgets the pairing on its next heartbeat.
	if code := portalCall(t, portal.URL, "arno@example.ch", "DELETE", "/api/devices/"+devID, nil, nil); code != 200 || tun.deleted != 1 {
		t.Fatalf("delete: %d deleted=%d", code, tun.deleted)
	}
	svc.beat(context.Background())
	if svc.Status().Paired {
		t.Fatal("Pi still paired after removal in portal")
	}
}
