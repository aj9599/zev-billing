package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aj9599/zev-billing/backend/models"
	"github.com/aj9599/zev-billing/backend/services"
	"github.com/gorilla/mux"
)

type AutoBillingHandler struct {
	db        *sql.DB
	scheduler *services.AutoBillingScheduler
}

func NewAutoBillingHandler(db *sql.DB, scheduler *services.AutoBillingScheduler) *AutoBillingHandler {
	return &AutoBillingHandler{db: db, scheduler: scheduler}
}

type ApartmentSelection struct {
	BuildingID    int    `json:"building_id"`
	ApartmentUnit string `json:"apartment_unit"`
	UserID        *int   `json:"user_id,omitempty"`
}

// Helper function to parse comma-separated IDs
func parseIDList(idStr string) []int {
	if idStr == "" {
		return []int{}
	}
	parts := strings.Split(idStr, ",")
	ids := []int{}
	for _, p := range parts {
		if id, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// Helper function to convert ID slice to comma-separated string
func idListToString(ids []int) string {
	if len(ids) == 0 {
		return ""
	}
	result := ""
	for i, id := range ids {
		if i > 0 {
			result += ","
		}
		result += strconv.Itoa(id)
	}
	return result
}

// normalizeBillContent validates the meters/chargers/both selector, defaulting to "both".
func normalizeBillContent(v string) string {
	switch v {
	case services.BillContentMeters, services.BillContentChargers, services.BillContentBoth:
		return v
	default:
		return services.BillContentBoth
	}
}

// autoBillingSelectColumns is the column list shared by List and Get so the two
// stay in lock-step with scanAutoBillingConfigRow.
const autoBillingSelectColumns = `id, name, building_ids, apartments_json, custom_item_ids, frequency, generation_day,
	first_execution_date, is_active, is_vzev, billing_mode, COALESCE(bill_content, 'both'), charger_id,
	COALESCE(auto_send_email, 0), last_run, next_run,
	sender_name, sender_address, sender_city, sender_zip, sender_country,
	bank_name, bank_iban, bank_account_holder, created_at, updated_at`

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...interface{}) error
}

// scanAutoBillingConfigRow scans one auto-billing config row (selected via
// autoBillingSelectColumns) into the JSON response map used by List and Get.
func scanAutoBillingConfigRow(sc rowScanner) (map[string]interface{}, error) {
	var config models.AutoBillingConfig
	var buildingIDsStr string
	var apartmentsJSON, customItemIDsStr, firstExecutionDate sql.NullString
	var isVZEV bool
	var billingMode, billContent sql.NullString
	var chargerID sql.NullInt64
	var autoSendEmail bool
	var lastRun, nextRun sql.NullTime
	var senderName, senderAddress, senderCity, senderZip, senderCountry sql.NullString
	var bankName, bankIBAN, bankAccountHolder sql.NullString

	if err := sc.Scan(
		&config.ID, &config.Name, &buildingIDsStr, &apartmentsJSON, &customItemIDsStr,
		&config.Frequency, &config.GenerationDay, &firstExecutionDate,
		&config.IsActive, &isVZEV, &billingMode, &billContent, &chargerID, &autoSendEmail, &lastRun, &nextRun,
		&senderName, &senderAddress, &senderCity, &senderZip, &senderCountry,
		&bankName, &bankIBAN, &bankAccountHolder,
		&config.CreatedAt, &config.UpdatedAt,
	); err != nil {
		return nil, err
	}

	buildingIDs := parseIDList(buildingIDsStr)
	var customItemIDs []int
	if customItemIDsStr.Valid && customItemIDsStr.String != "" {
		customItemIDs = parseIDList(customItemIDsStr.String)
	}
	var apartments []ApartmentSelection
	if apartmentsJSON.Valid && apartmentsJSON.String != "" {
		if err := json.Unmarshal([]byte(apartmentsJSON.String), &apartments); err != nil {
			log.Printf("WARNING: Failed to parse apartments JSON for config %d: %v", config.ID, err)
			apartments = []ApartmentSelection{}
		}
	}

	m := map[string]interface{}{
		"id":              config.ID,
		"name":            config.Name,
		"building_ids":    buildingIDs,
		"apartments":      apartments,
		"custom_item_ids": customItemIDs,
		"frequency":       config.Frequency,
		"generation_day":  config.GenerationDay,
		"is_active":       config.IsActive,
		"is_vzev":         isVZEV,
		"created_at":      config.CreatedAt,
		"updated_at":      config.UpdatedAt,
		"auto_send_email": autoSendEmail,
	}
	if billingMode.Valid && billingMode.String != "" {
		m["billing_mode"] = billingMode.String
	} else {
		m["billing_mode"] = "apartments"
	}
	if billContent.Valid && billContent.String != "" {
		m["bill_content"] = billContent.String
	} else {
		m["bill_content"] = "both"
	}
	if chargerID.Valid {
		m["charger_id"] = int(chargerID.Int64)
	}
	if firstExecutionDate.Valid {
		m["first_execution_date"] = firstExecutionDate.String
	}
	if lastRun.Valid {
		m["last_run"] = lastRun.Time.Format(time.RFC3339)
	}
	if nextRun.Valid {
		m["next_run"] = nextRun.Time.Format(time.RFC3339)
	}
	if senderName.Valid {
		m["sender_name"] = senderName.String
	}
	if senderAddress.Valid {
		m["sender_address"] = senderAddress.String
	}
	if senderCity.Valid {
		m["sender_city"] = senderCity.String
	}
	if senderZip.Valid {
		m["sender_zip"] = senderZip.String
	}
	if senderCountry.Valid {
		m["sender_country"] = senderCountry.String
	}
	if bankName.Valid {
		m["bank_name"] = bankName.String
	}
	if bankIBAN.Valid {
		m["bank_iban"] = bankIBAN.String
	}
	if bankAccountHolder.Valid {
		m["bank_account_holder"] = bankAccountHolder.String
	}
	return m, nil
}

func (h *AutoBillingHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.Query(`SELECT ` + autoBillingSelectColumns + ` FROM auto_billing_configs ORDER BY created_at DESC`)
	if err != nil {
		log.Printf("ERROR: Failed to query auto billing configs: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	configs := []map[string]interface{}{}
	for rows.Next() {
		configMap, err := scanAutoBillingConfigRow(rows)
		if err != nil {
			log.Printf("ERROR: Failed to scan config: %v", err)
			continue
		}
		configs = append(configs, configMap)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(configs)
}

func (h *AutoBillingHandler) Get(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	response, err := scanAutoBillingConfigRow(
		h.db.QueryRow(`SELECT `+autoBillingSelectColumns+` FROM auto_billing_configs WHERE id = ?`, id),
	)
	if err == sql.ErrNoRows {
		http.Error(w, "Config not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("ERROR: Failed to get config: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *AutoBillingHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name               string               `json:"name"`
		BuildingIDs        []int                `json:"building_ids"`
		Apartments         []ApartmentSelection `json:"apartments"`
		CustomItemIDs      []int                `json:"custom_item_ids"`
		Frequency          string               `json:"frequency"`
		GenerationDay      int                  `json:"generation_day"`
		FirstExecutionDate string               `json:"first_execution_date"`
		IsActive           bool                 `json:"is_active"`
		IsVZEV             bool                 `json:"is_vzev"`
		BillingMode        string               `json:"billing_mode"`
		BillContent        string               `json:"bill_content"`
		ChargerID          *int                 `json:"charger_id"`
		AutoSendEmail      bool                 `json:"auto_send_email"`
		SenderName         string               `json:"sender_name"`
		SenderAddress      string               `json:"sender_address"`
		SenderCity         string               `json:"sender_city"`
		SenderZip          string               `json:"sender_zip"`
		SenderCountry      string               `json:"sender_country"`
		BankName           string               `json:"bank_name"`
		BankIBAN           string               `json:"bank_iban"`
		BankAccountHolder  string               `json:"bank_account_holder"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("ERROR: Failed to decode request: %v", err)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Convert building IDs to comma-separated string
	buildingIDsStr := idListToString(req.BuildingIDs)

	// Convert custom item IDs to comma-separated string
	customItemIDsStr := idListToString(req.CustomItemIDs)

	// Convert apartments to JSON
	apartmentsJSON, err := json.Marshal(req.Apartments)
	if err != nil {
		log.Printf("ERROR: Failed to marshal apartments: %v", err)
		http.Error(w, "Failed to process apartments", http.StatusInternalServerError)
		return
	}

	// Calculate next run using the scheduler's function
	nextRun := services.CalculateInitialNextRun(req.Frequency, req.GenerationDay, req.FirstExecutionDate)

	// Prepare first_execution_date for database
	var firstExecDateValue interface{}
	if req.FirstExecutionDate != "" {
		firstExecDateValue = req.FirstExecutionDate
	} else {
		firstExecDateValue = nil
	}

	billingMode := req.BillingMode
	if billingMode == "" {
		billingMode = "apartments"
	}
	billContent := normalizeBillContent(req.BillContent)
	var chargerIDValue interface{}
	if billingMode == "charger" && req.ChargerID != nil {
		chargerIDValue = *req.ChargerID
	} else {
		chargerIDValue = nil
	}

	result, err := h.db.Exec(`
		INSERT INTO auto_billing_configs (
			name, building_ids, apartments_json, custom_item_ids, frequency, generation_day,
			first_execution_date, is_active, is_vzev, billing_mode, bill_content, charger_id, auto_send_email, next_run,
			sender_name, sender_address, sender_city, sender_zip, sender_country,
			bank_name, bank_iban, bank_account_holder
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, req.Name, buildingIDsStr, string(apartmentsJSON), customItemIDsStr, req.Frequency, req.GenerationDay,
		firstExecDateValue, req.IsActive, req.IsVZEV, billingMode, billContent, chargerIDValue, req.AutoSendEmail, nextRun,
		req.SenderName, req.SenderAddress, req.SenderCity,
		req.SenderZip, req.SenderCountry, req.BankName, req.BankIBAN, req.BankAccountHolder)

	if err != nil {
		log.Printf("ERROR: Failed to create auto billing config: %v", err)
		http.Error(w, "Failed to create config", http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()
	log.Printf("SUCCESS: Created auto billing config ID %d (%s, vZEV: %v, mode: %s, charger: %v, CustomItems: %v)",
		id, req.Name, req.IsVZEV, billingMode, req.ChargerID, req.CustomItemIDs)

	response := map[string]interface{}{
		"id":                  id,
		"name":                req.Name,
		"building_ids":        req.BuildingIDs,
		"apartments":          req.Apartments,
		"custom_item_ids":     req.CustomItemIDs,
		"frequency":           req.Frequency,
		"generation_day":      req.GenerationDay,
		"is_active":           req.IsActive,
		"is_vzev":             req.IsVZEV,
		"billing_mode":        billingMode,
		"bill_content":        billContent,
		"auto_send_email":     req.AutoSendEmail,
		"next_run":            nextRun.Format(time.RFC3339),
		"sender_name":         req.SenderName,
		"sender_address":      req.SenderAddress,
		"sender_city":         req.SenderCity,
		"sender_zip":          req.SenderZip,
		"sender_country":      req.SenderCountry,
		"bank_name":           req.BankName,
		"bank_iban":           req.BankIBAN,
		"bank_account_holder": req.BankAccountHolder,
	}

	if req.ChargerID != nil {
		response["charger_id"] = *req.ChargerID
	}
	if req.FirstExecutionDate != "" {
		response["first_execution_date"] = req.FirstExecutionDate
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func (h *AutoBillingHandler) Update(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	var req struct {
		Name               string               `json:"name"`
		BuildingIDs        []int                `json:"building_ids"`
		Apartments         []ApartmentSelection `json:"apartments"`
		CustomItemIDs      []int                `json:"custom_item_ids"`
		Frequency          string               `json:"frequency"`
		GenerationDay      int                  `json:"generation_day"`
		FirstExecutionDate string               `json:"first_execution_date"`
		IsActive           bool                 `json:"is_active"`
		IsVZEV             bool                 `json:"is_vzev"`
		BillingMode        string               `json:"billing_mode"`
		BillContent        string               `json:"bill_content"`
		ChargerID          *int                 `json:"charger_id"`
		AutoSendEmail      bool                 `json:"auto_send_email"`
		SenderName         string               `json:"sender_name"`
		SenderAddress      string               `json:"sender_address"`
		SenderCity         string               `json:"sender_city"`
		SenderZip          string               `json:"sender_zip"`
		SenderCountry      string               `json:"sender_country"`
		BankName           string               `json:"bank_name"`
		BankIBAN           string               `json:"bank_iban"`
		BankAccountHolder  string               `json:"bank_account_holder"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("ERROR: Failed to decode request: %v", err)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Convert building IDs to comma-separated string
	buildingIDsStr := idListToString(req.BuildingIDs)

	// Convert custom item IDs to comma-separated string
	customItemIDsStr := idListToString(req.CustomItemIDs)

	// Convert apartments to JSON
	apartmentsJSON, err := json.Marshal(req.Apartments)
	if err != nil {
		log.Printf("ERROR: Failed to marshal apartments: %v", err)
		http.Error(w, "Failed to process apartments", http.StatusInternalServerError)
		return
	}

	// Calculate next run using the scheduler's function
	nextRun := services.CalculateInitialNextRun(req.Frequency, req.GenerationDay, req.FirstExecutionDate)

	// Prepare first_execution_date for database
	var firstExecDateValue interface{}
	if req.FirstExecutionDate != "" {
		firstExecDateValue = req.FirstExecutionDate
	} else {
		firstExecDateValue = nil
	}

	billingMode := req.BillingMode
	if billingMode == "" {
		billingMode = "apartments"
	}
	billContent := normalizeBillContent(req.BillContent)
	var chargerIDValue interface{}
	if billingMode == "charger" && req.ChargerID != nil {
		chargerIDValue = *req.ChargerID
	} else {
		chargerIDValue = nil
	}

	_, err = h.db.Exec(`
		UPDATE auto_billing_configs SET
			name = ?, building_ids = ?, apartments_json = ?, custom_item_ids = ?, frequency = ?,
			generation_day = ?, first_execution_date = ?, is_active = ?, is_vzev = ?,
			billing_mode = ?, bill_content = ?, charger_id = ?, auto_send_email = ?, next_run = ?,
			sender_name = ?, sender_address = ?, sender_city = ?,
			sender_zip = ?, sender_country = ?, bank_name = ?,
			bank_iban = ?, bank_account_holder = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, req.Name, buildingIDsStr, string(apartmentsJSON), customItemIDsStr, req.Frequency, req.GenerationDay,
		firstExecDateValue, req.IsActive, req.IsVZEV, billingMode, billContent, chargerIDValue, req.AutoSendEmail, nextRun,
		req.SenderName, req.SenderAddress, req.SenderCity,
		req.SenderZip, req.SenderCountry, req.BankName, req.BankIBAN,
		req.BankAccountHolder, id)

	if err != nil {
		log.Printf("ERROR: Failed to update auto billing config: %v", err)
		http.Error(w, "Failed to update config", http.StatusInternalServerError)
		return
	}

	log.Printf("SUCCESS: Updated auto billing config ID %d (vZEV: %v, mode: %s, charger: %v, CustomItems: %v)",
		id, req.IsVZEV, billingMode, req.ChargerID, req.CustomItemIDs)

	response := map[string]interface{}{
		"id":                  id,
		"name":                req.Name,
		"building_ids":        req.BuildingIDs,
		"apartments":          req.Apartments,
		"custom_item_ids":     req.CustomItemIDs,
		"frequency":           req.Frequency,
		"generation_day":      req.GenerationDay,
		"is_active":           req.IsActive,
		"is_vzev":             req.IsVZEV,
		"billing_mode":        billingMode,
		"bill_content":        billContent,
		"auto_send_email":     req.AutoSendEmail,
		"next_run":            nextRun.Format(time.RFC3339),
		"sender_name":         req.SenderName,
		"sender_address":      req.SenderAddress,
		"sender_city":         req.SenderCity,
		"sender_zip":          req.SenderZip,
		"sender_country":      req.SenderCountry,
		"bank_name":           req.BankName,
		"bank_iban":           req.BankIBAN,
		"bank_account_holder": req.BankAccountHolder,
	}

	if req.ChargerID != nil {
		response["charger_id"] = *req.ChargerID
	}
	if req.FirstExecutionDate != "" {
		response["first_execution_date"] = req.FirstExecutionDate
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func (h *AutoBillingHandler) Delete(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	_, err = h.db.Exec("DELETE FROM auto_billing_configs WHERE id = ?", id)
	if err != nil {
		log.Printf("ERROR: Failed to delete auto billing config ID %d: %v", id, err)
		http.Error(w, "Failed to delete config", http.StatusInternalServerError)
		return
	}

	log.Printf("SUCCESS: Deleted auto billing config ID %d", id)
	w.WriteHeader(http.StatusNoContent)
}

// RunNow executes a single auto-billing config on demand (test / manual run).
// Generates the bills, produces PDFs, and — if auto_send_email is set on the
// config — also sends them to the recipients via SMTP. The scheduled next_run
// is left untouched so the periodic schedule still fires as configured.
func (h *AutoBillingHandler) RunNow(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, "Invalid ID", http.StatusBadRequest)
		return
	}

	if h.scheduler == nil {
		http.Error(w, "Auto-billing scheduler not initialised", http.StatusInternalServerError)
		return
	}

	result, err := h.scheduler.RunConfigNow(id)
	if err != nil {
		log.Printf("ERROR: Manual auto-billing run for config %d failed: %v", id, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": err.Error(),
		})
		return
	}

	log.Printf("SUCCESS: Manual auto-billing run for config %d (%s) - %d invoices, %d PDFs, %d emails sent, %d failed",
		id, result.ConfigName, result.InvoicesGenerated, result.PDFsGenerated, result.EmailsSent, result.EmailsFailed)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "success",
		"result": result,
	})
}

// GetCustomItemsForBuildings returns all custom items for the specified buildings
func (h *AutoBillingHandler) GetCustomItemsForBuildings(w http.ResponseWriter, r *http.Request) {
	buildingIDsStr := r.URL.Query().Get("building_ids")
	if buildingIDsStr == "" {
		http.Error(w, "building_ids parameter required", http.StatusBadRequest)
		return
	}

	buildingIDs := parseIDList(buildingIDsStr)
	if len(buildingIDs) == 0 {
		http.Error(w, "No valid building IDs provided", http.StatusBadRequest)
		return
	}

	// Build query with placeholders
	placeholders := make([]string, len(buildingIDs))
	args := make([]interface{}, len(buildingIDs))
	for i, id := range buildingIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := `
		SELECT cli.id, cli.building_id, cli.description, cli.amount, cli.frequency, cli.category, cli.is_active,
		       b.name as building_name, COALESCE(cli.amount_type, 'fixed')
		FROM custom_line_items cli
		JOIN buildings b ON cli.building_id = b.id
		WHERE cli.building_id IN (` + strings.Join(placeholders, ",") + `)
		AND cli.is_active = 1
		ORDER BY b.name, cli.category, cli.description
	`

	rows, err := h.db.Query(query, args...)
	if err != nil {
		log.Printf("ERROR: Failed to query custom items: %v", err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	items := []map[string]interface{}{}
	for rows.Next() {
		var id, buildingID int
		var description, frequency, category, buildingName, amountType string
		var amount float64
		var isActive bool

		if err := rows.Scan(&id, &buildingID, &description, &amount, &frequency, &category, &isActive, &buildingName, &amountType); err != nil {
			log.Printf("ERROR: Failed to scan custom item: %v", err)
			continue
		}

		items = append(items, map[string]interface{}{
			"id":            id,
			"building_id":   buildingID,
			"building_name": buildingName,
			"description":   description,
			"amount":        amount,
			"frequency":     frequency,
			"category":      category,
			"is_active":     isActive,
			"amount_type":   amountType,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}
