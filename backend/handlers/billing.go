package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/models"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

type BillingHandler struct {
	db             *sql.DB
	billingService *services.BillingService
	pdfGenerator   *services.PDFGenerator
}

func NewBillingHandler(db *sql.DB, billingService *services.BillingService, pdfGenerator *services.PDFGenerator) *BillingHandler {
	return &BillingHandler{
		db:             db,
		billingService: billingService,
		pdfGenerator:   pdfGenerator,
	}
}

func (h *BillingHandler) logToDatabase(action, details, ip string) {
	_, err := h.db.Exec(`
		INSERT INTO admin_logs (action, details, ip_address)
		VALUES (?, ?, ?)
	`, action, details, ip)
	if err != nil {
		log.Printf("[BILLING] Failed to write admin log: %v", err)
	}
}

type GenerateBillsRequest struct {
	BuildingIDs []int  `json:"building_ids"`
	UserIDs     []int  `json:"user_ids"`
	StartDate   string `json:"start_date"`
	EndDate     string `json:"end_date"`
	IsVZEV      bool   `json:"is_vzev"`

	// Billing mode: "apartments" (default), "building", or "charger".
	// "apartments": existing per-apartment flow.
	// "building":   for buildings without apartment management — one invoice per user covering all chargers in the building (matched by charger_id, no RFID required).
	// "charger":    one invoice per user containing only the consumption of a specific charger (use case: billing a company for company-car charging at home).
	BillingMode string `json:"billing_mode"`
	ChargerID   *int   `json:"charger_id,omitempty"`

	// Bill content: "" / "both" (meters + chargers), "meters" (skip charging),
	// or "chargers" (skip meter consumption). Works for every building type.
	BillContent string `json:"bill_content"`

	// Custom item IDs to include in bills (NEW)
	CustomItemIDs []int `json:"custom_item_ids"`

	// Shared meter config IDs to include. A nil pointer (field omitted) means
	// "bill every configured shared meter" (legacy / auto-billing). A non-nil
	// slice — including an empty one — means "bill exactly these" (so an empty
	// selection bills none). The manual bill modal always sends this.
	SharedMeterIDs *[]int `json:"shared_meter_ids,omitempty"`

	// Sender information
	SenderName    string `json:"sender_name"`
	SenderAddress string `json:"sender_address"`
	SenderCity    string `json:"sender_city"`
	SenderZip     string `json:"sender_zip"`
	SenderCountry string `json:"sender_country"`

	// Banking information
	BankName          string `json:"bank_name"`
	BankIBAN          string `json:"bank_iban"`
	BankAccountHolder string `json:"bank_account_holder"`

	// Number of data check warnings the user saw and accepted before
	// generating (0 = none). Only recorded in the admin log.
	DataCheckWarnings int `json:"data_check_warnings,omitempty"`
}

func (h *BillingHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	buildingID := r.URL.Query().Get("building_id")

	var query string
	var args []interface{}

	if buildingID != "" {
		query = `
			SELECT id, building_id, is_complex, normal_power_price, solar_power_price,
			       battery_power_price, battery_charging_price, car_charging_normal_price, car_charging_priority_price,
			       vzev_export_price, COALESCE(solar_split_mode, 'metered'), vat_included, vat_rate, currency, valid_from,
			       valid_to, is_active, created_at, updated_at
			FROM billing_settings
			WHERE building_id = ?
			ORDER BY valid_from DESC
		`
		args = append(args, buildingID)
	} else {
		query = `
    		SELECT id, building_id, is_complex, normal_power_price, solar_power_price,
           			battery_power_price, battery_charging_price, car_charging_normal_price, car_charging_priority_price,
           			vzev_export_price, COALESCE(solar_split_mode, 'metered'), vat_included, vat_rate, currency, valid_from,
           			valid_to, is_active, created_at, updated_at
    		FROM billing_settings
    		ORDER BY building_id, valid_from DESC
		`
	}

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("ERROR: Failed to query billing settings: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	settings := []models.BillingSettings{}
	for rows.Next() {
		var s models.BillingSettings
		var validTo sql.NullString
		err := rows.Scan(
			&s.ID, &s.BuildingID, &s.IsComplex, &s.NormalPowerPrice, &s.SolarPowerPrice,
			&s.BatteryPowerPrice, &s.BatteryChargingPrice, &s.CarChargingNormalPrice, &s.CarChargingPriorityPrice, &s.VZEVExportPrice,
			&s.SolarSplitMode, &s.VATIncluded, &s.VATRate,
			&s.Currency, &s.ValidFrom, &validTo, &s.IsActive, &s.CreatedAt, &s.UpdatedAt,
		)
		if err == nil {
			if validTo.Valid {
				s.ValidTo = validTo.String
			}
			settings = append(settings, s)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(settings)
}

func (h *BillingHandler) CreateSettings(w http.ResponseWriter, r *http.Request) {
	var s models.BillingSettings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		log.Printf("ERROR: Failed to decode billing settings: %v", err)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	validTo := sql.NullString{}
	if s.ValidTo != "" {
		validTo.Valid = true
		validTo.String = s.ValidTo
	}

	if s.SolarSplitMode != "total" {
		s.SolarSplitMode = "metered"
	}

	result, err := h.db.Exec(`
    	INSERT INTO billing_settings (
        	building_id, is_complex, normal_power_price, solar_power_price, battery_power_price, battery_charging_price,
        	car_charging_normal_price, car_charging_priority_price,
        	vzev_export_price, solar_split_mode, vat_included, vat_rate, currency, valid_from, valid_to, is_active
    		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, s.BuildingID, s.IsComplex, s.NormalPowerPrice, s.SolarPowerPrice, s.BatteryPowerPrice, s.BatteryChargingPrice,
		s.CarChargingNormalPrice, s.CarChargingPriorityPrice,
		s.VZEVExportPrice, s.SolarSplitMode, s.VATIncluded, s.VATRate, s.Currency, s.ValidFrom, validTo, s.IsActive)

	if err != nil {
		log.Printf("ERROR: Failed to create billing settings: %v", err)
		http.Error(w, "Failed to create settings", http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	s.ID = int(id)

	log.Printf("SUCCESS: Created billing settings ID %d for building %d", s.ID, s.BuildingID)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(s)
}

func (h *BillingHandler) DeleteSettings(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	_, err = h.db.Exec("DELETE FROM billing_settings WHERE id = ?", id)
	if err != nil {
		log.Printf("ERROR: Failed to delete billing settings ID %d: %v", id, err)
		http.Error(w, "Failed to delete settings", http.StatusInternalServerError)
		return
	}

	log.Printf("SUCCESS: Deleted billing settings ID %d", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *BillingHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var s models.BillingSettings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		log.Printf("ERROR: Failed to decode billing settings: %v", err)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Update a specific pricing row by id. Each building can have several
	// pricing periods (different valid_from/valid_to), so updating by
	// building_id would clobber the wrong row and silently drop the date
	// change — match the exact row instead and persist every field.
	if s.ID == 0 {
		http.Error(w, "Missing pricing id", http.StatusBadRequest)
		return
	}

	validTo := sql.NullString{}
	if s.ValidTo != "" {
		validTo.Valid = true
		validTo.String = s.ValidTo
	}

	if s.SolarSplitMode != "total" {
		s.SolarSplitMode = "metered"
	}

	result, err := h.db.Exec(`
		UPDATE billing_settings SET
			building_id = ?, is_complex = ?, normal_power_price = ?, solar_power_price = ?, battery_power_price = ?, battery_charging_price = ?,
			car_charging_normal_price = ?, car_charging_priority_price = ?,
			vzev_export_price = ?, solar_split_mode = ?, vat_included = ?, vat_rate = ?, currency = ?, valid_from = ?, valid_to = ?,
			is_active = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, s.BuildingID, s.IsComplex, s.NormalPowerPrice, s.SolarPowerPrice, s.BatteryPowerPrice, s.BatteryChargingPrice,
		s.CarChargingNormalPrice, s.CarChargingPriorityPrice,
		s.VZEVExportPrice, s.SolarSplitMode, s.VATIncluded, s.VATRate, s.Currency, s.ValidFrom, validTo,
		s.IsActive, s.ID)

	if err != nil {
		log.Printf("ERROR: Failed to update billing settings ID %d: %v", s.ID, err)
		http.Error(w, "Failed to update settings", http.StatusInternalServerError)
		return
	}

	if rowsAffected, _ := result.RowsAffected(); rowsAffected == 0 {
		http.Error(w, "Pricing not found", http.StatusNotFound)
		return
	}

	log.Printf("SUCCESS: Updated billing settings ID %d for building %d", s.ID, s.BuildingID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
}

// ListBillingProfiles returns all saved sender/banking profiles.
func (h *BillingHandler) ListBillingProfiles(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`
		SELECT id, name, sender_name, sender_address, sender_zip, sender_city, sender_country,
		       bank_name, bank_iban, bank_account_holder
		FROM billing_profiles
		ORDER BY name COLLATE NOCASE ASC
	`)
	if err != nil {
		log.Printf("ERROR: Failed to query billing profiles: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	profiles := []models.BillingProfile{}
	for rows.Next() {
		var p models.BillingProfile
		if err := rows.Scan(&p.ID, &p.Name, &p.SenderName, &p.SenderAddress, &p.SenderZip,
			&p.SenderCity, &p.SenderCountry, &p.BankName, &p.BankIBAN, &p.BankAccountHolder); err == nil {
			profiles = append(profiles, p)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(profiles)
}

// CreateBillingProfile saves a new sender/banking profile.
func (h *BillingHandler) CreateBillingProfile(w http.ResponseWriter, r *http.Request) {
	var p models.BillingProfile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(p.Name) == "" {
		http.Error(w, "Profile name is required", http.StatusBadRequest)
		return
	}
	result, err := h.db.Exec(`
		INSERT INTO billing_profiles
			(name, sender_name, sender_address, sender_zip, sender_city, sender_country,
			 bank_name, bank_iban, bank_account_holder)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, p.Name, p.SenderName, p.SenderAddress, p.SenderZip, p.SenderCity, p.SenderCountry,
		p.BankName, p.BankIBAN, p.BankAccountHolder)
	if err != nil {
		log.Printf("ERROR: Failed to create billing profile: %v", err)
		http.Error(w, "Failed to save profile", http.StatusInternalServerError)
		return
	}
	id, _ := result.LastInsertId()
	p.ID = int(id)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

// DeleteBillingProfile removes a saved profile.
func (h *BillingHandler) DeleteBillingProfile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}
	if _, err := h.db.Exec("DELETE FROM billing_profiles WHERE id = ?", id); err != nil {
		log.Printf("ERROR: Failed to delete billing profile %d: %v", id, err)
		http.Error(w, "Failed to delete profile", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *BillingHandler) GenerateBills(w http.ResponseWriter, r *http.Request) {
	var req GenerateBillsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("ERROR: Failed to decode generate bills request: %v", err)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	log.Printf("=== Starting bill generation ===")
	log.Printf("Mode: %s, Buildings: %v, Users: %v, Period: %s to %s",
		func() string {
			if req.IsVZEV {
				return "vZEV"
			} else {
				return "ZEV"
			}
		}(),
		req.BuildingIDs, req.UserIDs, req.StartDate, req.EndDate)
	log.Printf("Billing Mode: %s, Charger ID: %v", req.BillingMode, req.ChargerID)
	log.Printf("Custom Item IDs: %v", req.CustomItemIDs)
	log.Printf("Sender: %s, IBAN: %s", req.SenderName, req.BankIBAN)

	customItemIDs := req.CustomItemIDs
	if customItemIDs == nil {
		customItemIDs = []int{}
	}

	invoices, skipped, err := h.billingService.GenerateBillsWithOptions(
		req.BuildingIDs,
		req.UserIDs,
		req.StartDate,
		req.EndDate,
		req.IsVZEV,
		customItemIDs,
		services.BillingScope{
			Mode:           req.BillingMode,
			ChargerID:      req.ChargerID,
			Content:        req.BillContent,
			SharedMeterIDs: req.SharedMeterIDs,
		},
	)

	if err != nil {
		log.Printf("ERROR: Bill generation failed: %v", err)
		h.logToDatabase("Bill Generation Failed", fmt.Sprintf("Period: %s to %s, Error: %v", req.StartDate, req.EndDate, err), getClientIP(r))
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// If every selected tenant was skipped (e.g. all would be 0.00), treat the whole
	// run as a failure with a descriptive message rather than reporting "success, 0 bills".
	if len(invoices) == 0 && len(skipped) > 0 {
		var reasons []string
		for _, sk := range skipped {
			reasons = append(reasons, fmt.Sprintf("%s — %s", sk.UserName, sk.Reason))
		}
		msg := "No invoices were created. " + strings.Join(reasons, "; ")
		log.Printf("ERROR: %s", msg)
		h.logToDatabase("Bill Generation Failed", fmt.Sprintf("Period: %s to %s — %s", req.StartDate, req.EndDate, msg), getClientIP(r))
		http.Error(w, msg, http.StatusUnprocessableEntity)
		return
	}

	log.Printf("Generated %d invoices (%d skipped), now creating PDFs...", len(invoices), len(skipped))

	// Prepare sender and banking info for PDF generation
	senderInfo := services.SenderInfo{
		Name:    req.SenderName,
		Address: req.SenderAddress,
		City:    req.SenderCity,
		Zip:     req.SenderZip,
		Country: req.SenderCountry,
	}

	bankingInfo := services.BankingInfo{
		Name:          req.BankName,
		IBAN:          req.BankIBAN,
		AccountHolder: req.BankAccountHolder,
	}

	// Generate PDFs for each invoice
	successCount := 0
	for i, invoice := range invoices {
		// Load full invoice with items and user details
		fullInvoice, err := h.loadFullInvoice(invoice.ID)
		if err != nil {
			log.Printf("WARNING: Failed to load full invoice %d: %v", invoice.ID, err)
			continue
		}

		// Convert invoice struct to map for PDF generator
		invoiceMap := h.invoiceToMap(fullInvoice)

		// Generate PDF
		pdfPath, err := h.pdfGenerator.GenerateInvoicePDF(invoiceMap, senderInfo, bankingInfo)
		if err != nil {
			log.Printf("WARNING: Failed to generate PDF for invoice %d: %v", invoice.ID, err)
			continue
		}

		// Update invoice with PDF path
		_, err = h.db.Exec("UPDATE invoices SET pdf_path = ? WHERE id = ?", pdfPath, invoice.ID)
		if err != nil {
			log.Printf("WARNING: Failed to update PDF path for invoice %d: %v", invoice.ID, err)
		} else {
			successCount++
			log.Printf("✓ Generated PDF %d/%d: %s", i+1, len(invoices), pdfPath)
		}
	}

	log.Printf("=== Bill generation completed successfully ===")
	log.Printf("Generated %d invoices with %d PDFs", len(invoices), successCount)

	mode := "ZEV"
	if req.IsVZEV {
		mode = "vZEV"
	}
	details := fmt.Sprintf("%s mode: %d invoices, %d PDFs, period %s to %s", mode, len(invoices), successCount, req.StartDate, req.EndDate)
	if req.DataCheckWarnings > 0 {
		details += fmt.Sprintf(" — generated despite %d data check warning(s)", req.DataCheckWarnings)
	}
	h.logToDatabase("Bills Generated", details, getClientIP(r))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"invoices": invoices,
		"skipped":  skipped,
	})
}

// CheckBillingData runs the data check for a planned billing run (same body as
// GenerateBills) and returns the findings. It changes nothing.
func (h *BillingHandler) CheckBillingData(w http.ResponseWriter, r *http.Request) {
	var req GenerateBillsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	result, err := h.billingService.CheckBillingData(
		req.BuildingIDs, req.UserIDs, req.StartDate, req.EndDate, req.IsVZEV,
		services.BillingScope{Mode: req.BillingMode, ChargerID: req.ChargerID, Content: req.BillContent},
		time.Now(),
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// Helper function to load full invoice with items and user
func (h *BillingHandler) loadFullInvoice(invoiceID int) (models.Invoice, error) {
	var inv models.Invoice

	var paidAt sql.NullString
	err := h.db.QueryRow(`
		SELECT i.id, i.invoice_number, i.user_id, i.building_id,
		       i.period_start, i.period_end, i.total_amount, i.currency,
		       i.status, i.generated_at,
		       i.net_amount, i.vat_amount, i.vat_rate, i.vat_included,
		       COALESCE(i.payment_status, 'unpaid'), COALESCE(i.paid_amount, 0), i.paid_at
		FROM invoices i WHERE i.id = ?
	`, invoiceID).Scan(
		&inv.ID, &inv.InvoiceNumber, &inv.UserID, &inv.BuildingID,
		&inv.PeriodStart, &inv.PeriodEnd, &inv.TotalAmount, &inv.Currency,
		&inv.Status, &inv.GeneratedAt,
		&inv.NetAmount, &inv.VATAmount, &inv.VATRate, &inv.VATIncluded,
		&inv.PaymentStatus, &inv.PaidAmount, &paidAt,
	)

	if err != nil {
		return inv, err
	}
	if paidAt.Valid {
		inv.PaidAt = &paidAt.String
	}

	// Load invoice items
	itemRows, err := h.db.Query(`
		SELECT id, invoice_id, description, quantity, unit_price, total_price, item_type
		FROM invoice_items WHERE invoice_id = ?
		ORDER BY id ASC
	`, inv.ID)

	if err == nil {
		defer itemRows.Close()
		inv.Items = []models.InvoiceItem{}
		for itemRows.Next() {
			var item models.InvoiceItem
			if err := itemRows.Scan(&item.ID, &item.InvoiceID, &item.Description,
				&item.Quantity, &item.UnitPrice, &item.TotalPrice, &item.ItemType); err == nil {
				inv.Items = append(inv.Items, item)
			}
		}
	}

	// Load user details
	var user models.User
	var language sql.NullString
	err = h.db.QueryRow(`
    	SELECT id, first_name, last_name, email, phone, 
           address_street, address_city, address_zip, address_country,
           COALESCE(language, 'de'), is_active
    	FROM users WHERE id = ?
	`, inv.UserID).Scan(
		&user.ID, &user.FirstName, &user.LastName, &user.Email, &user.Phone,
		&user.AddressStreet, &user.AddressCity, &user.AddressZip, &user.AddressCountry,
		&language, &user.IsActive,
	)

	if language.Valid {
		user.Language = language.String
	} else {
		user.Language = "de"
	}

	if err == nil {
		inv.User = &user
	}

	return inv, nil
}

// Helper function to convert Invoice struct to map for PDF generator
func (h *BillingHandler) invoiceToMap(inv models.Invoice) map[string]interface{} {
	invoiceMap := make(map[string]interface{})

	invoiceMap["id"] = inv.ID
	invoiceMap["invoice_number"] = inv.InvoiceNumber
	invoiceMap["user_id"] = inv.UserID
	invoiceMap["building_id"] = inv.BuildingID
	invoiceMap["period_start"] = inv.PeriodStart
	invoiceMap["period_end"] = inv.PeriodEnd
	invoiceMap["total_amount"] = inv.TotalAmount
	invoiceMap["net_amount"] = inv.NetAmount
	invoiceMap["vat_amount"] = inv.VATAmount
	invoiceMap["vat_rate"] = inv.VATRate
	invoiceMap["vat_included"] = inv.VATIncluded
	invoiceMap["currency"] = inv.Currency
	invoiceMap["status"] = inv.Status
	invoiceMap["generated_at"] = inv.GeneratedAt.Format("2006-01-02")

	// Convert items
	items := make([]interface{}, len(inv.Items))
	for i, item := range inv.Items {
		itemMap := make(map[string]interface{})
		itemMap["id"] = item.ID
		itemMap["invoice_id"] = item.InvoiceID
		itemMap["description"] = item.Description
		itemMap["quantity"] = item.Quantity
		itemMap["unit_price"] = item.UnitPrice
		itemMap["total_price"] = item.TotalPrice
		itemMap["item_type"] = item.ItemType
		items[i] = itemMap
	}
	invoiceMap["items"] = items

	// Convert user
	if inv.User != nil {
		userMap := make(map[string]interface{})
		userMap["id"] = inv.User.ID
		userMap["first_name"] = inv.User.FirstName
		userMap["last_name"] = inv.User.LastName
		userMap["email"] = inv.User.Email
		userMap["phone"] = inv.User.Phone
		userMap["address_street"] = inv.User.AddressStreet
		userMap["address_city"] = inv.User.AddressCity
		userMap["address_zip"] = inv.User.AddressZip
		userMap["address_country"] = inv.User.AddressCountry
		userMap["language"] = inv.User.Language
		userMap["is_active"] = inv.User.IsActive
		invoiceMap["user"] = userMap
	}

	return invoiceMap
}

func (h *BillingHandler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("user_id")
	buildingID := r.URL.Query().Get("building_id")

	log.Printf("Listing invoices - User: %s, Building: %s", userID, buildingID)

	query := `
		SELECT i.id, i.invoice_number, i.user_id, i.building_id,
		       i.period_start, i.period_end, i.total_amount, i.currency,
		       i.status, i.generated_at, i.pdf_path,
		       i.net_amount, i.vat_amount, i.vat_rate, i.vat_included,
		       COALESCE(i.payment_status, 'unpaid'), COALESCE(i.paid_amount, 0), i.paid_at
		FROM invoices i
		WHERE 1=1
	`
	args := []interface{}{}

	if userID != "" {
		query += " AND i.user_id = ?"
		args = append(args, userID)
	}
	if buildingID != "" {
		query += " AND i.building_id = ?"
		args = append(args, buildingID)
	}

	query += " ORDER BY i.generated_at DESC"

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("ERROR: Failed to query invoices: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	invoices := []models.Invoice{}
	for rows.Next() {
		var inv models.Invoice
		var pdfPath, paidAt sql.NullString
		err := rows.Scan(
			&inv.ID, &inv.InvoiceNumber, &inv.UserID, &inv.BuildingID,
			&inv.PeriodStart, &inv.PeriodEnd, &inv.TotalAmount, &inv.Currency,
			&inv.Status, &inv.GeneratedAt, &pdfPath,
			&inv.NetAmount, &inv.VATAmount, &inv.VATRate, &inv.VATIncluded,
			&inv.PaymentStatus, &inv.PaidAmount, &paidAt,
		)
		if err == nil {
			if pdfPath.Valid {
				inv.PDFPath = pdfPath.String
			}
			if paidAt.Valid {
				inv.PaidAt = &paidAt.String
			}
			invoices = append(invoices, inv)
		}
	}

	log.Printf("Found %d invoices", len(invoices))

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(invoices)
}

func (h *BillingHandler) GetInvoice(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	inv, err := h.loadFullInvoice(id)
	if err == sql.ErrNoRows {
		log.Printf("ERROR: Invoice ID %d not found", id)
		http.Error(w, "Invoice not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("ERROR: Failed to query invoice ID %d: %v", id, err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inv)
}

// UpdateInvoicePayment records the payment state of an invoice: unpaid, partial
// or fully paid (with the paid amount and a timestamp).
func (h *BillingHandler) UpdateInvoicePayment(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	var req struct {
		PaymentStatus string   `json:"payment_status"`
		PaidAmount    *float64 `json:"paid_amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	if req.PaymentStatus != "unpaid" && req.PaymentStatus != "partial" && req.PaymentStatus != "paid" {
		http.Error(w, "payment_status must be unpaid, partial or paid", http.StatusBadRequest)
		return
	}

	var total float64
	if err := h.db.QueryRow("SELECT total_amount FROM invoices WHERE id = ?", id).Scan(&total); err == sql.ErrNoRows {
		http.Error(w, "Invoice not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	var paidAmount float64
	var paidAt interface{}
	switch req.PaymentStatus {
	case "paid":
		paidAmount = total
		if req.PaidAmount != nil {
			paidAmount = *req.PaidAmount
		}
		paidAt = time.Now().Format("2006-01-02 15:04:05")
	case "partial":
		if req.PaidAmount == nil || *req.PaidAmount <= 0 {
			http.Error(w, "paid_amount is required for a partial payment", http.StatusBadRequest)
			return
		}
		paidAmount = *req.PaidAmount
		paidAt = time.Now().Format("2006-01-02 15:04:05")
	default: // unpaid
		paidAmount = 0
		paidAt = nil
	}

	if _, err := h.db.Exec(
		`UPDATE invoices SET payment_status = ?, paid_amount = ?, paid_at = ? WHERE id = ?`,
		req.PaymentStatus, paidAmount, paidAt, id,
	); err != nil {
		log.Printf("ERROR: Failed to update invoice %d payment: %v", id, err)
		http.Error(w, "Failed to update payment", http.StatusInternalServerError)
		return
	}

	h.logToDatabase("Invoice Payment Updated",
		fmt.Sprintf("Invoice #%d marked %s (%.2f)", id, req.PaymentStatus, paidAmount), getClientIP(r))

	inv, err := h.loadFullInvoice(id)
	if err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inv)
}

func (h *BillingHandler) DeleteInvoice(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	// Get PDF path before deletion to clean up file
	var pdfPath sql.NullString
	h.db.QueryRow("SELECT pdf_path FROM invoices WHERE id = ?", id).Scan(&pdfPath)

	// Delete invoice items first
	_, err = h.db.Exec("DELETE FROM invoice_items WHERE invoice_id = ?", id)
	if err != nil {
		log.Printf("ERROR: Failed to delete invoice items for invoice ID %d: %v", id, err)
		http.Error(w, "Failed to delete invoice items", http.StatusInternalServerError)
		return
	}

	// Delete invoice
	_, err = h.db.Exec("DELETE FROM invoices WHERE id = ?", id)
	if err != nil {
		log.Printf("ERROR: Failed to delete invoice ID %d: %v", id, err)
		http.Error(w, "Failed to delete invoice", http.StatusInternalServerError)
		return
	}

	// Delete PDF file if exists
	if pdfPath.Valid && pdfPath.String != "" {
		invoicesDir := "/home/pi/zev-billing/invoices"
		if _, err := os.Stat(invoicesDir); os.IsNotExist(err) {
			invoicesDir = "./invoices"
		}
		fullPath := filepath.Join(invoicesDir, pdfPath.String)
		os.Remove(fullPath) // Ignore errors
	}

	log.Printf("SUCCESS: Deleted invoice ID %d", id)
	h.logToDatabase("Invoice Deleted", fmt.Sprintf("Invoice ID %d deleted", id), getClientIP(r))
	w.WriteHeader(http.StatusNoContent)
}

func (h *BillingHandler) BackupDatabase(w http.ResponseWriter, r *http.Request) {
	// Create a backup of the database
	dbPath := "./zev-billing.db"
	backupName := fmt.Sprintf("zev-billing-backup-%s.db", time.Now().Format("20060102-150405"))

	// Read the database file
	data, err := os.ReadFile(dbPath)
	if err != nil {
		log.Printf("ERROR: Failed to read database for backup: %v", err)
		http.Error(w, "Failed to read database", http.StatusInternalServerError)
		return
	}

	// Set headers for file download
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", backupName))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))

	w.Write(data)
	log.Printf("SUCCESS: Database backup created: %s", backupName)
	h.logToDatabase("Database Backup", fmt.Sprintf("Backup created: %s", backupName), getClientIP(r))
}

func (h *BillingHandler) ExportData(w http.ResponseWriter, r *http.Request) {
	buildingID := r.URL.Query().Get("building_id")
	userID := r.URL.Query().Get("user_id")
	startDate := r.URL.Query().Get("start_date")
	endDate := r.URL.Query().Get("end_date")
	exportType := r.URL.Query().Get("type") // "meters" or "chargers"

	log.Printf("Exporting data - Type: %s, Building: %s, User: %s, Period: %s to %s",
		exportType, buildingID, userID, startDate, endDate)

	var query string
	var args []interface{}

	if exportType == "chargers" {
		query = `
			SELECT cs.session_time, c.name as charger_name, b.name as building_name, 
			       cs.user_id, cs.power_kwh, cs.mode, cs.state
			FROM charger_sessions cs
			JOIN chargers c ON cs.charger_id = c.id
			JOIN buildings b ON c.building_id = b.id
			WHERE 1=1
		`
	} else {
		query = `
			SELECT mr.reading_time, m.name as meter_name, m.meter_type, b.name as building_name, 
			       u.first_name, u.last_name, mr.power_kwh
			FROM meter_readings mr
			JOIN meters m ON mr.meter_id = m.id
			JOIN buildings b ON m.building_id = b.id
			LEFT JOIN users u ON m.user_id = u.id
			WHERE 1=1
		`
	}

	if buildingID != "" {
		if exportType == "chargers" {
			query += " AND c.building_id = ?"
		} else {
			query += " AND m.building_id = ?"
		}
		args = append(args, buildingID)
	}

	if userID != "" && exportType != "chargers" {
		query += " AND m.user_id = ?"
		args = append(args, userID)
	}

	if startDate != "" {
		if exportType == "chargers" {
			query += " AND cs.session_time >= ?"
		} else {
			query += " AND mr.reading_time >= ?"
		}
		args = append(args, startDate)
	}

	if endDate != "" {
		if exportType == "chargers" {
			query += " AND cs.session_time <= ?"
		} else {
			query += " AND mr.reading_time <= ?"
		}
		args = append(args, endDate)
	}

	if exportType == "chargers" {
		query += " ORDER BY cs.session_time ASC"
	} else {
		query += " ORDER BY mr.reading_time ASC"
	}

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("ERROR: Failed to export data: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	// Create CSV
	var csv strings.Builder

	if exportType == "chargers" {
		csv.WriteString("Timestamp,Charger Name,Building,User ID,Power (kWh),Mode,State\n")
		for rows.Next() {
			var timestamp, chargerName, buildingName, userID, mode, state string
			var power float64
			if err := rows.Scan(&timestamp, &chargerName, &buildingName, &userID, &power, &mode, &state); err != nil {
				continue
			}
			csv.WriteString(fmt.Sprintf("%s,%s,%s,%s,%.4f,%s,%s\n",
				timestamp, chargerName, buildingName, userID, power, mode, state))
		}
	} else {
		csv.WriteString("Timestamp,Meter Name,Meter Type,Building,User First Name,User Last Name,Power (kWh)\n")
		for rows.Next() {
			var timestamp, meterName, meterType, buildingName string
			var firstName, lastName sql.NullString
			var power float64
			if err := rows.Scan(&timestamp, &meterName, &meterType, &buildingName, &firstName, &lastName, &power); err != nil {
				continue
			}
			fnStr := ""
			lnStr := ""
			if firstName.Valid {
				fnStr = firstName.String
			}
			if lastName.Valid {
				lnStr = lastName.String
			}
			csv.WriteString(fmt.Sprintf("%s,%s,%s,%s,%s,%s,%.4f\n",
				timestamp, meterName, meterType, buildingName, fnStr, lnStr, power))
		}
	}

	filename := fmt.Sprintf("zev-export-%s-%s.csv", exportType, time.Now().Format("20060102-150405"))

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	w.Write([]byte(csv.String()))

	log.Printf("SUCCESS: Exported data to %s", filename)
	h.logToDatabase("Data Exported", fmt.Sprintf("Type: %s, File: %s", exportType, filename), getClientIP(r))
}

// DownloadPDF serves the generated PDF file for an invoice
func (h *BillingHandler) DownloadPDF(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	invoiceID, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid invoice ID", http.StatusBadRequest)
		return
	}

	// Get invoice from database to get the invoice number
	var invoiceNumber string
	var pdfPath sql.NullString

	err = h.db.QueryRow(`
		SELECT invoice_number, pdf_path 
		FROM invoices 
		WHERE id = ?
	`, invoiceID).Scan(&invoiceNumber, &pdfPath)

	if err == sql.ErrNoRows {
		http.Error(w, "Invoice not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("Database error: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	// Determine PDF file path
	var filePath string
	var filename string

	// Get the filename (either from database or construct from invoice number)
	if pdfPath.Valid && pdfPath.String != "" {
		// Check if it's a full path or just filename
		if filepath.IsAbs(pdfPath.String) {
			filePath = pdfPath.String
		} else {
			filename = pdfPath.String
		}
	} else {
		// Construct filename from invoice number
		filename = fmt.Sprintf("%s.pdf", invoiceNumber)
	}

	// If we have a filename (not full path), search in possible directories
	if filePath == "" && filename != "" {
		possibleDirs := []string{
			"/home/pi/zev-billing/backend/invoices",
			"/home/pi/zev-billing/invoices",
			"./invoices",
			"./backend/invoices",
		}

		// Try each directory until we find the file
		for _, dir := range possibleDirs {
			testPath := filepath.Join(dir, filename)
			if _, err := os.Stat(testPath); err == nil {
				filePath = testPath
				log.Printf("Found PDF at: %s", filePath)
				break
			}
		}

		// If still not found, use default directory
		if filePath == "" {
			filePath = filepath.Join("./invoices", filename)
		}
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		log.Printf("PDF file not found: %s", filePath)
		log.Printf("Searched filename: %s", filename)
		log.Printf("Invoice number: %s", invoiceNumber)
		log.Printf("Invoice ID: %d", invoiceID)

		// PDF was never generated or has been deleted
		http.Error(w, "PDF file not found. Please regenerate the invoice from the Billing page.", http.StatusNotFound)
		return
	}

	// Serve the file
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%s.pdf", invoiceNumber))

	http.ServeFile(w, r, filePath)
	log.Printf("Served PDF: %s", filePath)
}

// DebugListPDFs lists all available PDF files for debugging
func (h *BillingHandler) DebugListPDFs(w http.ResponseWriter, r *http.Request) {
	type PDFInfo struct {
		Directory string   `json:"directory"`
		Files     []string `json:"files"`
		Exists    bool     `json:"exists"`
	}

	possibleDirs := []string{
		"/home/pi/zev-billing/backend/invoices",
		"/home/pi/zev-billing/invoices",
		"./invoices",
		"./backend/invoices",
	}

	result := make([]PDFInfo, 0)

	for _, dir := range possibleDirs {
		info := PDFInfo{
			Directory: dir,
			Files:     []string{},
			Exists:    false,
		}

		if entries, err := os.ReadDir(dir); err == nil {
			info.Exists = true
			for _, entry := range entries {
				if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".pdf") {
					info.Files = append(info.Files, entry.Name())
				}
			}
		}

		result = append(result, info)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
