package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/database"
	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
	_ "github.com/mattn/go-sqlite3"
)

const portalTestSecret = "test-secret"

// portalTestEnv: building 1 with apartment meter 10. Anna (id 1) lived there
// until 2026-10-31 and used card "CARD-A"; Ben (id 2) moved in 2026-11-01 and
// got the same meter and the same card handed on.
func portalTestEnv(t *testing.T) (*sql.DB, *PortalHandler, http.Handler) {
	t.Helper()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "p.db")+"?_foreign_keys=ON")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO buildings (id, name) VALUES (1, 'Haus')`)
	exec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, charger_ids, rent_start_date, rent_end_date, portal_token)
		VALUES (1, 'Anna', 'Alt', 'a@x', 1, '1.OG', 'CARD-A', '2025-01-01', '2026-10-31', 'code-anna')`)
	exec(`INSERT INTO users (id, first_name, last_name, email, building_id, apartment_unit, charger_ids, rent_start_date, portal_token)
		VALUES (2, 'Ben', 'Neu', 'b@x', 1, '1.OG', 'CARD-A', '2026-11-01', 'code-ben')`)
	exec(`INSERT INTO meters (id, name, meter_type, building_id, user_id, connection_type, connection_config)
		VALUES (10, 'Whg 1', 'apartment_meter', 1, 2, 'udp', '{}')`)
	exec(`INSERT INTO chargers (id, name, brand, preset, building_id, connection_type, connection_config) VALUES (5, 'WB', 'e3dc', 'e3dc', 1, 'e3dc', '{}')`)
	exec(`INSERT INTO e3dc_session_history (charger_id, session_key, start_time, end_time, total_kwh, rfid) VALUES
		(5, 's1', '2026-10-20 18:00:00', '2026-10-20 20:00:00', 11, 'CARD-A'),
		(5, 's2', '2026-11-05 18:00:00', '2026-11-05 20:00:00', 7, 'CARD-A')`)
	exec(`INSERT INTO invoices (id, invoice_number, user_id, building_id, period_start, period_end, total_amount, status) VALUES
		(100, 'INV-ANNA', 1, 1, '2026-10-01', '2026-10-31', 50, 'issued'),
		(200, 'INV-BEN', 2, 1, '2026-11-01', '2026-11-30', 40, 'issued'),
		(201, 'INV-BEN-DRAFT', 2, 1, '2026-12-01', '2026-12-31', 1, 'draft')`)
	exec(`INSERT INTO invoice_items (invoice_id, description, quantity, unit_price, total_price, item_type) VALUES
		(200, 'Solar', 30, 0.2, 6, 'solar_power'),
		(200, 'Netz', 70, 0.3, 21, 'normal_power'),
		(200, 'Laden', 7, 0.3, 2.1, 'car_charging_normal'),
		(100, 'Solar', 99, 0.2, 19.8, 'solar_power')`)

	h := NewPortalHandler(db, portalTestSecret)
	r := mux.NewRouter()
	r.HandleFunc("/api/portal/login", h.Login).Methods("POST")
	p := r.PathPrefix("/api/portal").Subrouter()
	p.Use(middleware.PortalMiddleware(portalTestSecret, h.SessionValid))
	p.HandleFunc("/me", h.Me).Methods("GET")
	p.HandleFunc("/invoices", h.Invoices).Methods("GET")
	p.HandleFunc("/invoices/{id}/pdf", h.InvoicePDF).Methods("GET")
	p.HandleFunc("/charging", h.Charging).Methods("GET")
	p.HandleFunc("/years", h.Years).Methods("GET")
	return db, h, r
}

func portalLogin(t *testing.T, srv http.Handler, code string) (string, int) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"code": code})
	req := httptest.NewRequest("POST", "/api/portal/login", bytes.NewReader(body))
	req.Header.Set("X-Real-IP", "10.0.0.1")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var res struct{ Token string }
	json.Unmarshal(rec.Body.Bytes(), &res)
	return res.Token, rec.Code
}

func portalGet(srv http.Handler, token, path string, out interface{}) int {
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if out != nil && rec.Code == 200 {
		json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec.Code
}

func TestPortalTenantSeesOnlyOwnInvoices(t *testing.T) {
	_, _, srv := portalTestEnv(t)
	tok, code := portalLogin(t, srv, "code-ben")
	if code != 200 || tok == "" {
		t.Fatalf("login failed: %d", code)
	}
	var inv []struct {
		InvoiceNumber string `json:"invoice_number"`
	}
	if c := portalGet(srv, tok, "/api/portal/invoices", &inv); c != 200 {
		t.Fatalf("invoices: %d", c)
	}
	if len(inv) != 1 || inv[0].InvoiceNumber != "INV-BEN" {
		t.Fatalf("want only INV-BEN (no draft, not Anna's), got %+v", inv)
	}
	// Anna's invoice and Ben's own draft are both "not found".
	if c := portalGet(srv, tok, "/api/portal/invoices/100/pdf", nil); c != 404 {
		t.Errorf("other tenant's PDF: got %d, want 404", c)
	}
	if c := portalGet(srv, tok, "/api/portal/invoices/201/pdf", nil); c != 404 {
		t.Errorf("draft PDF: got %d, want 404", c)
	}
}

func TestPortalYearsUsesInvoicedKWh(t *testing.T) {
	_, _, srv := portalTestEnv(t)
	tok, _ := portalLogin(t, srv, "code-ben")
	var years []PortalInvoiceEnergy
	if c := portalGet(srv, tok, "/api/portal/years", &years); c != 200 {
		t.Fatalf("years: %d", c)
	}
	if len(years) != 1 {
		t.Fatalf("want 1 invoice, got %+v", years)
	}
	y := years[0]
	if y.SolarKWh != 30 || y.GridKWh != 70 || y.ChargingKWh != 7 || y.TotalAmount != 40 {
		t.Errorf("unexpected energy: %+v", y)
	}
}

func TestPortalChargingClippedToRentPeriod(t *testing.T) {
	_, _, srv := portalTestEnv(t)
	tok, _ := portalLogin(t, srv, "code-ben")
	var s []struct {
		TotalKWh float64 `json:"total_kwh"`
	}
	portalGet(srv, tok, "/api/portal/charging", &s)
	if len(s) != 1 || s[0].TotalKWh != 7 {
		t.Fatalf("Ben must only see his own November session, got %+v", s)
	}
	tokA, _ := portalLogin(t, srv, "code-anna")
	portalGet(srv, tokA, "/api/portal/charging", &s)
	if len(s) != 1 || s[0].TotalKWh != 11 {
		t.Fatalf("Anna must only see her October session, got %+v", s)
	}
}

func TestPortalRevokeAndRegenerateEndSessions(t *testing.T) {
	db, _, srv := portalTestEnv(t)
	tok, _ := portalLogin(t, srv, "code-ben")
	if c := portalGet(srv, tok, "/api/portal/me", nil); c != 200 {
		t.Fatalf("me: %d", c)
	}
	// Regenerated code: old session is dead.
	db.Exec(`UPDATE users SET portal_token = 'new-code' WHERE id = 2`)
	if c := portalGet(srv, tok, "/api/portal/me", nil); c != 401 {
		t.Errorf("after regenerate: got %d, want 401", c)
	}
	tok2, _ := portalLogin(t, srv, "new-code")
	if c := portalGet(srv, tok2, "/api/portal/me", nil); c != 200 {
		t.Fatalf("new code: %d", c)
	}
	// Deactivated tenant.
	db.Exec(`UPDATE users SET is_active = 0 WHERE id = 2`)
	if c := portalGet(srv, tok2, "/api/portal/me", nil); c != 401 {
		t.Errorf("after deactivate: got %d, want 401", c)
	}
	// Revoked code.
	db.Exec(`UPDATE users SET is_active = 1, portal_token = NULL WHERE id = 2`)
	if c := portalGet(srv, tok2, "/api/portal/me", nil); c != 401 {
		t.Errorf("after revoke: got %d, want 401", c)
	}
}

func TestPortalRejectsAdminTokenAndThrottlesLogin(t *testing.T) {
	_, h, srv := portalTestEnv(t)
	// An admin-style token (no role) must not open the portal.
	admin, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": 1, "username": "admin", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(portalTestSecret))
	if c := portalGet(srv, admin, "/api/portal/me", nil); c != 403 {
		t.Errorf("admin token on portal: got %d, want 403", c)
	}
	for i := 0; i < maxLoginFails; i++ {
		if _, c := portalLogin(t, srv, "wrong"); c != 401 {
			t.Fatalf("attempt %d: got %d, want 401", i, c)
		}
	}
	if _, c := portalLogin(t, srv, "code-ben"); c != 429 {
		t.Errorf("after %d failures: got %d, want 429", maxLoginFails, c)
	}
	_ = h
}

func TestPortalApartmentDaysOnlyOwnMeterAndRent(t *testing.T) {
	db, h, _ := portalTestEnv(t)
	loc := time.Local
	ins := func(meter int, ts string, kwh float64) {
		tt, _ := time.ParseInLocation("2006-01-02 15:04", ts, loc)
		if _, err := db.Exec(`INSERT INTO meter_readings (meter_id, reading_time, power_kwh, consumption_kwh) VALUES (?, ?, 0, ?)`, meter, tt, kwh); err != nil {
			t.Fatal(err)
		}
	}
	db.Exec(`INSERT INTO meters (id, name, meter_type, building_id, user_id, connection_type, connection_config)
		VALUES (11, 'Nachbar', 'apartment_meter', 1, 1, 'udp', '{}')`)
	ins(10, "2026-10-31 12:00", 5) // before Ben moved in
	ins(10, "2026-11-01 00:15", 1)
	ins(10, "2026-11-01 12:00", 2)
	ins(10, "2026-11-02 00:00", 0.5) // closes Nov 1
	ins(10, "2026-11-02 08:00", 3)
	ins(11, "2026-11-01 12:00", 9) // other tenant's meter

	tenant, _ := h.loadTenant(2)
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, loc)
	end := time.Date(2026, 11, 3, 0, 0, 0, 0, loc)
	cs, ce, ok := tenant.clip(start, end)
	if !ok || !cs.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, loc)) {
		t.Fatalf("clip: %v %v %v", cs, ce, ok)
	}
	days, err := h.apartmentDays(2, 1, cs, ce)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"2026-11-01": 3.5, "2026-11-02": 3}
	if len(days) != 2 {
		t.Fatalf("days: %+v", days)
	}
	for _, d := range days {
		if d.KWh != want[d.Date] {
			t.Errorf("%s: got %v, want %v", d.Date, d.KWh, want[d.Date])
		}
	}
	// Anna moved out: nothing in November.
	anna, _ := h.loadTenant(1)
	if _, _, ok := anna.clip(time.Date(2026, 11, 1, 0, 0, 0, 0, loc), end); ok {
		t.Error("Anna must have no November period")
	}
}

// A tenant token issued through mein-zev.ch ("mz:" fingerprint) works without
// an access code and ends when the e-mail changes or the tenant is switched off.
func TestPortalRemoteTenantSession(t *testing.T) {
	db, _, srv := portalTestEnv(t)
	db.Exec(`UPDATE users SET portal_token = NULL WHERE id = 2`)
	sign := func(fp string) string {
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id": 2, "role": "tenant", "ptv": fp, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(portalTestSecret))
		return tok
	}
	good := sign(services.RemoteTenantFingerprint("B@x"))
	if c := portalGet(srv, good, "/api/portal/me", nil); c != 200 {
		t.Fatalf("remote tenant: %d", c)
	}
	if c := portalGet(srv, sign(services.RemoteTenantFingerprint("a@x")), "/api/portal/me", nil); c != 401 {
		t.Fatalf("other e-mail: %d", c)
	}
	if c := portalGet(srv, sign("mz:"), "/api/portal/me", nil); c != 401 {
		t.Fatalf("empty tag: %d", c)
	}
	db.Exec(`UPDATE users SET email = 'c@x' WHERE id = 2`)
	if c := portalGet(srv, good, "/api/portal/me", nil); c != 401 {
		t.Fatalf("after e-mail change: %d", c)
	}
	db.Exec(`UPDATE users SET email = 'b@x', is_active = 0 WHERE id = 2`)
	if c := portalGet(srv, good, "/api/portal/me", nil); c != 401 {
		t.Fatalf("inactive: %d", c)
	}
}
