package handlers

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/middleware"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

// PortalHandler powers the tenant self-service portal: read-only, per-tenant
// views. Tenants sign in on mein-zev.ch; the Pi's remote gateway then issues a
// JWT with role="tenant" whose user_id scopes every portal query to their own
// data (see services.RemoteAccessService.enterTenant).
type PortalHandler struct {
	db        *sql.DB
	jwtSecret string
}

func NewPortalHandler(db *sql.DB, jwtSecret string) *PortalHandler {
	return &PortalHandler{db: db, jwtSecret: jwtSecret}
}

func portalUserID(r *http.Request) (int, bool) {
	v := r.Context().Value(middleware.PortalUserIDKey)
	id, ok := v.(int)
	return id, ok
}

// SessionValid reports whether a tenant session is still allowed: the user is
// an active tenant, moved out at most services.TenantAccessDays ago, and still
// has the e-mail the session was issued for.
// Called by middleware.PortalMiddleware on every portal request, so switching
// a tenant off or changing the e-mail ends access at once. Sessions from the
// former access codes (no "mz:" tag) are no longer accepted.
func (h *PortalHandler) SessionValid(userID int, fingerprint string) bool {
	if !strings.HasPrefix(fingerprint, "mz:") {
		return false
	}
	var email sql.NullString
	err := h.db.QueryRow(`SELECT u.email FROM users u WHERE u.id = ? AND `+services.TenantAccessSQL, userID, services.TenantAccessCutoff()).Scan(&email)
	if err != nil || strings.TrimSpace(email.String) == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(services.RemoteTenantFingerprint(email.String)), []byte(fingerprint)) == 1
}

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
//
// E3/DC wallboxes report their own sessions (e3dc_session_history, with the
// device's solar/grid split). All other chargers (Zaptec, Loxone, HTTP,
// Modbus TCP, UDP, MQTT) are grouped into sessions from their 15-minute
// readings with the same attribution the invoice uses.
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
		StartTime   string  `json:"start_time"`
		EndTime     string  `json:"end_time"`
		ChargerName string  `json:"charger_name"`
		TotalKWh    float64 `json:"total_kwh"`
		SolarKWh    float64 `json:"solar_kwh"`
		GridKWh     float64 `json:"grid_kwh"`
		// Mode-based chargers: energy per charge mode, as billed.
		NormalKWh   float64 `json:"normal_kwh"`
		PriorityKWh float64 `json:"priority_kwh"`
		sortKey     time.Time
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
			SELECT COALESCE(h.start_time, ''), COALESCE(h.end_time, ''), COALESCE(c.name, ''),
			       COALESCE(h.total_kwh, 0), COALESCE(h.solar_kwh, 0), COALESCE(h.grid_kwh, 0)
			FROM e3dc_session_history h
			LEFT JOIN chargers c ON c.id = h.charger_id
			WHERE h.rfid IN (%s)
			ORDER BY h.start_time DESC LIMIT 1000
		`, strings.Join(ph, ","))
		rows, err := h.db.Query(q, args...)
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}
		for rows.Next() {
			var s Session
			if err := rows.Scan(&s.StartTime, &s.EndTime, &s.ChargerName, &s.TotalKWh, &s.SolarKWh, &s.GridKWh); err != nil {
				continue
			}
			st, ok := parseFlexibleTime(s.StartTime)
			if !ok || !tenant.inRent(st) {
				continue
			}
			s.sortKey = st
			sessions = append(sessions, s)
			if len(sessions) >= 500 {
				break
			}
		}
		rows.Close()

		// Other chargers: at most the last 24 months, clipped to the rent.
		now := time.Now()
		from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -24, 0)
		to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1)
		if f, t, ok := tenant.clip(from, to); ok {
			list, err := services.NewBillingService(h.db).TenantChargingSessions(cards, f, t)
			if err != nil {
				log.Printf("[PORTAL] charging sessions for user %d: %v", uid, err)
			}
			for _, cs := range list {
				s := Session{
					StartTime:   cs.Start.Format(time.RFC3339),
					EndTime:     cs.End.Format(time.RFC3339),
					ChargerName: cs.ChargerName,
					TotalKWh:    cs.TotalKWh,
					sortKey:     cs.Start,
				}
				if cs.ModeSplit {
					s.NormalKWh, s.PriorityKWh = cs.NormalKWh, cs.PriorityKWh
				}
				sessions = append(sessions, s)
			}
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool { return sessions[i].sortKey.After(sessions[j].sortKey) })
	if len(sessions) > 500 {
		sessions = sessions[:500]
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
