package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
)

// PortalHandler powers the tenant self-service portal: token-based login plus
// read-only, per-tenant views. Tenants authenticate with an admin-issued access
// code (users.portal_token); on success they get a JWT with role="tenant" whose
// user_id scopes every portal query to their own data.
type PortalHandler struct {
	db        *sql.DB
	jwtSecret string
	limiter   *loginLimiter
}

func NewPortalHandler(db *sql.DB, jwtSecret string) *PortalHandler {
	return &PortalHandler{db: db, jwtSecret: jwtSecret, limiter: newLoginLimiter()}
}

// newPortalToken returns a URL-safe random access code.
func newPortalToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func portalUserID(r *http.Request) (int, bool) {
	v := r.Context().Value(middleware.PortalUserIDKey)
	id, ok := v.(int)
	return id, ok
}

// --- Session checks ---

// portalTokenFingerprint is a short, non-reversible tag of the tenant's current
// access code. It goes into the tenant JWT so that revoking or regenerating
// the code invalidates every session issued with the old one.
func portalTokenFingerprint(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:8])
}

// SessionValid reports whether a tenant session is still allowed: the user
// exists, is active, still has a portal code, and the code is the one the
// session was issued with. Called by middleware.PortalMiddleware on every
// portal request, so revoking access takes effect immediately.
func (h *PortalHandler) SessionValid(userID int, fingerprint string) bool {
	if fingerprint == "" {
		return false
	}
	if strings.HasPrefix(fingerprint, "mz:") {
		// Signed in through mein-zev.ch: valid while the tenant is active and
		// still has the e-mail the session was issued for.
		var email sql.NullString
		var active int
		err := h.db.QueryRow(`SELECT email, COALESCE(is_active, 1) FROM users WHERE id = ? AND user_type = 'regular'`, userID).Scan(&email, &active)
		if err != nil || active == 0 || strings.TrimSpace(email.String) == "" {
			return false
		}
		return subtle.ConstantTimeCompare([]byte(services.RemoteTenantFingerprint(email.String)), []byte(fingerprint)) == 1
	}
	var tok sql.NullString
	var active int
	err := h.db.QueryRow(`SELECT portal_token, is_active FROM users WHERE id = ?`, userID).Scan(&tok, &active)
	if err != nil || active == 0 || !tok.Valid || tok.String == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(portalTokenFingerprint(tok.String)), []byte(fingerprint)) == 1
}

// --- Public: tenant login ---

// Login exchanges an access code for a tenant JWT. Failed attempts are
// throttled per IP like the admin login.
func (h *PortalHandler) Login(w http.ResponseWriter, r *http.Request) {
	ip := getClientIP(r)
	now := time.Now()
	if wait := h.limiter.retryAfter(ip, now); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		http.Error(w, "Too many failed attempts, try again later", http.StatusTooManyRequests)
		return
	}

	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" || len(code) > 128 {
		http.Error(w, "Access code required", http.StatusBadRequest)
		return
	}

	var id int
	var firstName, lastName string
	var active int
	err := h.db.QueryRow(`
		SELECT id, first_name, last_name, is_active FROM users WHERE portal_token = ?
	`, code).Scan(&id, &firstName, &lastName, &active)
	if err == sql.ErrNoRows || (err == nil && active == 0) {
		h.limiter.recordFailure(ip, now)
		http.Error(w, "Invalid access code", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	h.limiter.reset(ip)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": id,
		"role":    "tenant",
		"ptv":     portalTokenFingerprint(code),
		"exp":     time.Now().Add(30 * 24 * time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte(h.jwtSecret))
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"token": signed,
		"name":  strings.TrimSpace(firstName + " " + lastName),
	})
}

// --- Admin: token management ---

// GenerateToken (re)issues a user's portal access code and returns it.
func (h *PortalHandler) GenerateToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}
	tok, err := newPortalToken()
	if err != nil {
		http.Error(w, "Failed to generate token", http.StatusInternalServerError)
		return
	}
	res, err := h.db.Exec(`UPDATE users SET portal_token = ? WHERE id = ?`, tok, id)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": tok})
}

// RevokeToken clears a user's portal access code.
func (h *PortalHandler) RevokeToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}
	if _, err := h.db.Exec(`UPDATE users SET portal_token = NULL WHERE id = ?`, id); err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// GetToken returns a user's current portal access code (empty if none).
func (h *PortalHandler) GetToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}
	var tok sql.NullString
	err = h.db.QueryRow(`SELECT portal_token FROM users WHERE id = ?`, id).Scan(&tok)
	if err == sql.ErrNoRows {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"token": tok.String})
}

// --- Portal (tenant-scoped, read-only) ---
//
// Every query below is keyed on the user id from the tenant token, never on an
// id from the request, and meter/charging data is clipped to the tenant's rent
// period so a follow-up tenant never sees the previous tenant's data (meters
// and RFID cards are reused between tenants).

// portalTenant is the slice of the users row the portal needs for scoping.
type portalTenant struct {
	ID         int
	BuildingID int
	ChargerIDs string
	RentStart  time.Time // zero = no start date
	RentEnd    time.Time // zero = open-ended; exclusive (day after rent_end_date)
}

func (h *PortalHandler) loadTenant(uid int) (*portalTenant, error) {
	var bID sql.NullInt64
	var cards, rs, re sql.NullString
	err := h.db.QueryRow(`
		SELECT building_id, charger_ids, rent_start_date, rent_end_date FROM users WHERE id = ?
	`, uid).Scan(&bID, &cards, &rs, &re)
	if err != nil {
		return nil, err
	}
	t := &portalTenant{ID: uid, BuildingID: int(bID.Int64), ChargerIDs: cards.String}
	if d, ok := parsePortalDate(rs.String); ok {
		t.RentStart = d
	}
	if d, ok := parsePortalDate(re.String); ok {
		t.RentEnd = d.AddDate(0, 0, 1)
	}
	return t, nil
}

// parsePortalDate reads a DATE column (stored as "2006-01-02" or, depending on
// the driver, as an RFC3339 timestamp) as local midnight.
func parsePortalDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 10 {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation("2006-01-02", s[:10], time.Local)
	return d, err == nil
}

// clip narrows [start, end) to the rent period. ok=false if nothing is left.
func (t *portalTenant) clip(start, end time.Time) (time.Time, time.Time, bool) {
	if !t.RentStart.IsZero() && start.Before(t.RentStart) {
		start = t.RentStart
	}
	if !t.RentEnd.IsZero() && end.After(t.RentEnd) {
		end = t.RentEnd
	}
	return start, end, end.After(start)
}

func (t *portalTenant) inRent(ts time.Time) bool {
	if !t.RentStart.IsZero() && ts.Before(t.RentStart) {
		return false
	}
	if !t.RentEnd.IsZero() && !ts.Before(t.RentEnd) {
		return false
	}
	return true
}

func writePortalJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// Me returns the logged-in tenant's profile.
func (h *PortalHandler) Me(w http.ResponseWriter, r *http.Request) {
	uid, ok := portalUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	var firstName, lastName, email string
	var apartment, buildingName, rentStart, rentEnd, language sql.NullString
	err := h.db.QueryRow(`
		SELECT u.first_name, u.last_name, u.email, u.apartment_unit, b.name, u.rent_start_date, u.rent_end_date, u.language
		FROM users u LEFT JOIN buildings b ON u.building_id = b.id
		WHERE u.id = ?
	`, uid).Scan(&firstName, &lastName, &email, &apartment, &buildingName, &rentStart, &rentEnd, &language)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	day := func(s sql.NullString) string {
		if d, ok := parsePortalDate(s.String); ok {
			return d.Format("2006-01-02")
		}
		return ""
	}
	writePortalJSON(w, map[string]interface{}{
		"name":       strings.TrimSpace(firstName + " " + lastName),
		"email":      email,
		"apartment":  apartment.String,
		"building":   buildingName.String,
		"rent_start": day(rentStart),
		"rent_end":   day(rentEnd),
		"language":   language.String,
	})
}

// Invoices lists the tenant's invoices, newest first.
func (h *PortalHandler) Invoices(w http.ResponseWriter, r *http.Request) {
	uid, ok := portalUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	rows, err := h.db.Query(`
		SELECT id, invoice_number, period_start, period_end, total_amount, COALESCE(currency, 'CHF'),
		       COALESCE(status, ''), COALESCE(payment_status, 'unpaid'),
		       COALESCE(pdf_path, '') <> '' AS has_pdf
		FROM invoices WHERE user_id = ? AND COALESCE(status, '') <> 'draft'
		ORDER BY period_start DESC
	`, uid)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type Invoice struct {
		ID            int     `json:"id"`
		InvoiceNumber string  `json:"invoice_number"`
		PeriodStart   string  `json:"period_start"`
		PeriodEnd     string  `json:"period_end"`
		TotalAmount   float64 `json:"total_amount"`
		Currency      string  `json:"currency"`
		Status        string  `json:"status"`
		PaymentStatus string  `json:"payment_status"`
		HasPDF        bool    `json:"has_pdf"`
	}
	invoices := []Invoice{}
	for rows.Next() {
		var inv Invoice
		if err := rows.Scan(&inv.ID, &inv.InvoiceNumber, &inv.PeriodStart, &inv.PeriodEnd,
			&inv.TotalAmount, &inv.Currency, &inv.Status, &inv.PaymentStatus, &inv.HasPDF); err != nil {
			continue
		}
		invoices = append(invoices, inv)
	}
	writePortalJSON(w, invoices)
}

// InvoicePDF serves one of the tenant's invoice PDFs, after verifying ownership.
func (h *PortalHandler) InvoicePDF(w http.ResponseWriter, r *http.Request) {
	uid, ok := portalUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	invoiceID, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid invoice ID", http.StatusBadRequest)
		return
	}

	var invoiceNumber, status string
	var pdfPath sql.NullString
	var ownerID int
	err = h.db.QueryRow(`SELECT invoice_number, pdf_path, user_id, COALESCE(status, '') FROM invoices WHERE id = ?`, invoiceID).
		Scan(&invoiceNumber, &pdfPath, &ownerID, &status)
	if err == sql.ErrNoRows || (err == nil && (ownerID != uid || status == "draft")) {
		// Same response whether it doesn't exist or isn't theirs.
		http.Error(w, "Invoice not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	filePath := resolveInvoicePDFPath(pdfPath, invoiceNumber)
	if filePath == "" {
		http.Error(w, "PDF not available", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(invoiceNumber)+".pdf"))
	http.ServeFile(w, r, filePath)
}

// resolveInvoicePDFPath mirrors the admin DownloadPDF lookup: absolute path, or
// search the known invoice directories by filename. Returns "" if not found.
func resolveInvoicePDFPath(pdfPath sql.NullString, invoiceNumber string) string {
	var filePath, filename string
	if pdfPath.Valid && pdfPath.String != "" {
		if filepath.IsAbs(pdfPath.String) {
			filePath = pdfPath.String
		} else {
			filename = filepath.Base(pdfPath.String)
		}
	} else {
		filename = filepath.Base(fmt.Sprintf("%s.pdf", invoiceNumber))
	}
	if filePath == "" && filename != "" {
		dirs := []string{
			"/home/pi/zev-billing/backend/invoices",
			"/home/pi/zev-billing/invoices",
			"./invoices",
			"./backend/invoices",
		}
		for _, dir := range dirs {
			testPath := filepath.Join(dir, filename)
			if _, err := os.Stat(testPath); err == nil {
				return testPath
			}
		}
		return ""
	}
	if filePath != "" {
		if _, err := os.Stat(filePath); err == nil {
			return filePath
		}
	}
	return ""
}

// Charging lists the tenant's charging sessions, matched by the RFID cards on
// their profile (users.charger_ids), newest first. Only sessions that started
// within the rent period count, because cards can be handed on to the next
// tenant.
func (h *PortalHandler) Charging(w http.ResponseWriter, r *http.Request) {
	uid, ok := portalUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	tenant, err := h.loadTenant(uid)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	var cards []string
	for _, c := range strings.Split(tenant.ChargerIDs, ",") {
		if c = strings.TrimSpace(c); c != "" {
			cards = append(cards, c)
		}
	}

	type Session struct {
		StartTime string  `json:"start_time"`
		EndTime   string  `json:"end_time"`
		TotalKWh  float64 `json:"total_kwh"`
		SolarKWh  float64 `json:"solar_kwh"`
		GridKWh   float64 `json:"grid_kwh"`
	}
	sessions := []Session{}
	if len(cards) > 0 {
		ph := make([]string, len(cards))
		args := make([]interface{}, len(cards))
		for i, c := range cards {
			ph[i] = "?"
			args[i] = c
		}
		q := fmt.Sprintf(`
			SELECT COALESCE(start_time, ''), COALESCE(end_time, ''), COALESCE(total_kwh, 0), COALESCE(solar_kwh, 0), COALESCE(grid_kwh, 0)
			FROM e3dc_session_history
			WHERE rfid IN (%s)
			ORDER BY start_time DESC LIMIT 1000
		`, strings.Join(ph, ","))
		rows, err := h.db.Query(q, args...)
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var s Session
			if err := rows.Scan(&s.StartTime, &s.EndTime, &s.TotalKWh, &s.SolarKWh, &s.GridKWh); err != nil {
				continue
			}
			st, ok := parseFlexibleTime(s.StartTime)
			if !ok || !tenant.inRent(st) {
				continue
			}
			sessions = append(sessions, s)
			if len(sessions) >= 500 {
				break
			}
		}
	}
	writePortalJSON(w, sessions)
}

// PortalDay is one day of the tenant's own apartment meter.
type PortalDay struct {
	Date string  `json:"date"`
	KWh  float64 `json:"kwh"`
}

// Summary returns the tenant's energy for this month (period=month, default)
// or last month (period=last_month): the billing engine's own estimate
// (solar/grid/battery split, charging, cost, without shared meters, custom
// items and VAT) plus daily consumption of the tenant's apartment meter(s).
func (h *PortalHandler) Summary(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("PANIC in portal Summary: %v", rec)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
	}()
	uid, ok := portalUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	tenant, err := h.loadTenant(uid)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	start := monthStart
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1)
	period := "month"
	if r.URL.Query().Get("period") == "last_month" {
		period = "last_month"
		start = monthStart.AddDate(0, -1, 0)
		end = monthStart
	}

	out := struct {
		Period      string                    `json:"period"`
		PeriodStart string                    `json:"period_start"`
		PeriodEnd   string                    `json:"period_end"`
		Currency    string                    `json:"currency"`
		Estimate    *services.UserCostPreview `json:"estimate"`
		Days        []PortalDay               `json:"days"`
		Error       string                    `json:"error,omitempty"`
	}{
		Period:      period,
		PeriodStart: start.Format("2006-01-02"),
		PeriodEnd:   end.AddDate(0, 0, -1).Format("2006-01-02"),
		Currency:    "CHF",
		Days:        []PortalDay{},
	}

	cStart, cEnd, inRent := tenant.clip(start, end)
	if !inRent || tenant.BuildingID == 0 {
		out.Error = "not_in_period"
		writePortalJSON(w, out)
		return
	}

	// The building estimate is cached for a few minutes and shared with the
	// admin dashboard; only this tenant's own row is returned.
	p := services.NewBillingService(h.db).EstimateBuildingCosts(tenant.BuildingID, start, end)
	if p.Currency != "" {
		out.Currency = p.Currency
	}
	out.Error = p.Error
	for i := range p.Users {
		if p.Users[i].UserID == uid {
			u := p.Users[i]
			out.Estimate = &u
			break
		}
	}

	days, err := h.apartmentDays(uid, tenant.BuildingID, cStart, cEnd)
	if err == nil {
		out.Days = days
	}
	writePortalJSON(w, out)
}

// apartmentDays sums the 15-minute consumption of the tenant's apartment
// meter(s) per local day in [start, end).
func (h *PortalHandler) apartmentDays(uid, buildingID int, start, end time.Time) ([]PortalDay, error) {
	rows, err := h.db.Query(`
		SELECT mr.reading_time, mr.consumption_kwh
		FROM meter_readings mr
		JOIN meters m ON mr.meter_id = m.id
		WHERE m.user_id = ? AND m.building_id = ? AND m.meter_type = 'apartment_meter'
		AND mr.reading_time > ? AND mr.reading_time <= ?
	`, uid, buildingID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sums := map[string]float64{}
	for rows.Next() {
		var ts time.Time
		var kwh float64
		if err := rows.Scan(&ts, &kwh); err != nil {
			continue
		}
		if kwh <= 0 {
			continue
		}
		// A reading at 00:00 closes the previous day's last interval.
		day := ts.In(start.Location()).Add(-time.Second).Format("2006-01-02")
		sums[day] += kwh
	}
	out := []PortalDay{}
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		out = append(out, PortalDay{Date: key, KWh: math.Round(sums[key]*1000) / 1000})
	}
	return out, nil
}

// PortalInvoiceEnergy is one invoice with the billed kWh by source, read from
// its stored line items. Used for the tenant's year overview.
type PortalInvoiceEnergy struct {
	ID            int     `json:"id"`
	InvoiceNumber string  `json:"invoice_number"`
	PeriodStart   string  `json:"period_start"`
	PeriodEnd     string  `json:"period_end"`
	TotalAmount   float64 `json:"total_amount"`
	Currency      string  `json:"currency"`
	SolarKWh      float64 `json:"solar_kwh"`
	GridKWh       float64 `json:"grid_kwh"`
	BatteryKWh    float64 `json:"battery_kwh"`
	ChargingKWh   float64 `json:"charging_kwh"`
}

// Years returns the tenant's issued invoices with billed kWh per source, oldest
// first. The numbers are exactly what was invoiced (no recalculation).
func (h *PortalHandler) Years(w http.ResponseWriter, r *http.Request) {
	uid, ok := portalUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	rows, err := h.db.Query(`
		SELECT i.id, i.invoice_number, i.period_start, i.period_end, i.total_amount, COALESCE(i.currency, 'CHF'),
		       COALESCE(SUM(CASE WHEN it.item_type IN ('solar_power', 'vzev_self_solar', 'vzev_virtual_pv') THEN it.quantity END), 0),
		       COALESCE(SUM(CASE WHEN it.item_type = 'normal_power' THEN it.quantity END), 0),
		       COALESCE(SUM(CASE WHEN it.item_type = 'battery_power' THEN it.quantity END), 0),
		       COALESCE(SUM(CASE WHEN it.item_type LIKE 'car_charging_%' THEN it.quantity END), 0)
		FROM invoices i
		LEFT JOIN invoice_items it ON it.invoice_id = i.id
		WHERE i.user_id = ? AND COALESCE(i.status, '') <> 'draft'
		GROUP BY i.id
		ORDER BY i.period_start ASC
	`, uid)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []PortalInvoiceEnergy{}
	for rows.Next() {
		var e PortalInvoiceEnergy
		if err := rows.Scan(&e.ID, &e.InvoiceNumber, &e.PeriodStart, &e.PeriodEnd, &e.TotalAmount, &e.Currency,
			&e.SolarKWh, &e.GridKWh, &e.BatteryKWh, &e.ChargingKWh); err != nil {
			continue
		}
		out = append(out, e)
	}
	writePortalJSON(w, out)
}
