package handlers

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/aj9599/zev-billing/backend/models"
	"github.com/aj9599/zev-billing/backend/services"

	"github.com/gorilla/mux"
)

// BillLayoutHandler exposes per-building customisations for the invoice's main
// page (logo, title, accent colour, contact lines, intro/footer text). The
// QR-bill page stays untouched to remain compliant with the Swiss QR-bill
// standard.
type BillLayoutHandler struct {
	db  *sql.DB
	pdf *services.PDFGenerator
}

func NewBillLayoutHandler(db *sql.DB) *BillLayoutHandler {
	return &BillLayoutHandler{db: db, pdf: services.NewPDFGenerator(db)}
}

// billLayoutPayload is the JSON shape shared by GET, PUT and the preview.
type billLayoutPayload struct {
	BuildingID     int    `json:"building_id"`
	Title          string `json:"title"`
	IntroText      string `json:"intro_text"`
	FooterText     string `json:"footer_text"`
	PrimaryColor   string `json:"primary_color"`
	LogoData       string `json:"logo_data"`
	LogoPosition   string `json:"logo_position"`
	LogoSize       string `json:"logo_size"`
	ContactPhone   string `json:"contact_phone"`
	ContactEmail   string `json:"contact_email"`
	ContactWebsite string `json:"contact_website"`
	VATNumber      string `json:"vat_number"`
	ShowFooterLine bool   `json:"show_footer_line"`
}

func payloadFromLayout(buildingID int, l services.InvoiceLayout) billLayoutPayload {
	return billLayoutPayload{
		BuildingID:     buildingID,
		Title:          l.Title,
		IntroText:      l.IntroText,
		FooterText:     l.FooterText,
		PrimaryColor:   models.NormalizeBillAccent(l.PrimaryColor),
		LogoData:       l.LogoData,
		LogoPosition:   normalizeLogoPosition(l.LogoPosition),
		LogoSize:       normalizeLogoSize(l.LogoSize),
		ContactPhone:   l.ContactPhone,
		ContactEmail:   l.ContactEmail,
		ContactWebsite: l.ContactWebsite,
		VATNumber:      l.VATNumber,
		ShowFooterLine: l.ShowFooterLine,
	}
}

func (p billLayoutPayload) toLayout() services.InvoiceLayout {
	return services.InvoiceLayout{
		Title:          strings.TrimSpace(p.Title),
		IntroText:      p.IntroText,
		FooterText:     p.FooterText,
		PrimaryColor:   models.NormalizeBillAccent(p.PrimaryColor),
		LogoData:       strings.TrimSpace(p.LogoData),
		LogoPosition:   normalizeLogoPosition(p.LogoPosition),
		LogoSize:       normalizeLogoSize(p.LogoSize),
		ContactPhone:   strings.TrimSpace(p.ContactPhone),
		ContactEmail:   strings.TrimSpace(p.ContactEmail),
		ContactWebsite: strings.TrimSpace(p.ContactWebsite),
		VATNumber:      strings.TrimSpace(p.VATNumber),
		ShowFooterLine: p.ShowFooterLine,
	}
}

func normalizeLogoPosition(s string) string {
	if s == "right" {
		return "right"
	}
	return "left"
}

func normalizeLogoSize(s string) string {
	switch s {
	case "small", "large":
		return s
	}
	return "medium"
}

// Get returns the bill layout for a building or empty defaults when none exists.
func (h *BillLayoutHandler) Get(w http.ResponseWriter, r *http.Request) {
	buildingID, err := strconv.Atoi(mux.Vars(r)["building_id"])
	if err != nil {
		http.Error(w, "Invalid building_id", http.StatusBadRequest)
		return
	}

	layout, err := services.LoadBillLayout(h.db, buildingID)
	if err != nil && err != sql.ErrNoRows {
		log.Printf("ERROR: Failed to load bill layout for building %d: %v", buildingID, err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payloadFromLayout(buildingID, layout))
}

// Upsert stores or updates the bill layout for a building.
func (h *BillLayoutHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	buildingID, err := strconv.Atoi(mux.Vars(r)["building_id"])
	if err != nil {
		http.Error(w, "Invalid building_id", http.StatusBadRequest)
		return
	}

	var req billLayoutPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	l := req.toLayout()
	if l.LogoData != "" && l.LogoData != services.LogoNone && !services.ValidLogoDataURL(l.LogoData) {
		http.Error(w, "Logo must be a PNG or JPEG image under 900 KB", http.StatusBadRequest)
		return
	}
	footerLine := 0
	if l.ShowFooterLine {
		footerLine = 1
	}

	_, err = h.db.Exec(`
		INSERT INTO bill_layouts (building_id, title, intro_text, footer_text, primary_color,
			logo_data, logo_position, logo_size, contact_phone, contact_email,
			contact_website, vat_number, show_footer_line, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(building_id) DO UPDATE SET
			title = excluded.title,
			intro_text = excluded.intro_text,
			footer_text = excluded.footer_text,
			primary_color = excluded.primary_color,
			logo_data = excluded.logo_data,
			logo_position = excluded.logo_position,
			logo_size = excluded.logo_size,
			contact_phone = excluded.contact_phone,
			contact_email = excluded.contact_email,
			contact_website = excluded.contact_website,
			vat_number = excluded.vat_number,
			show_footer_line = excluded.show_footer_line,
			updated_at = CURRENT_TIMESTAMP
	`, buildingID, l.Title, l.IntroText, l.FooterText, l.PrimaryColor,
		l.LogoData, l.LogoPosition, l.LogoSize, l.ContactPhone, l.ContactEmail,
		l.ContactWebsite, l.VATNumber, footerLine)

	if err != nil {
		log.Printf("ERROR: Failed to save bill layout for building %d: %v", buildingID, err)
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payloadFromLayout(buildingID, l))
}

// Preview renders a sample invoice with the (unsaved) layout from the request
// body, so the editor can show the real result while typing. Sender and bank
// details come from the first saved billing profile, or sample values.
func (h *BillLayoutHandler) Preview(w http.ResponseWriter, r *http.Request) {
	buildingID, err := strconv.Atoi(mux.Vars(r)["building_id"])
	if err != nil {
		http.Error(w, "Invalid building_id", http.StatusBadRequest)
		return
	}
	var req billLayoutPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = "de"
	}

	sender, banking := h.previewSenderAndBank(buildingID)
	html, err := h.pdf.RenderPreviewHTML(req.toLayout(), sender, banking, lang)
	if err != nil {
		log.Printf("ERROR: bill layout preview for building %d: %v", buildingID, err)
		http.Error(w, "Preview failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(html))
}

func (h *BillLayoutHandler) previewSenderAndBank(buildingID int) (services.SenderInfo, services.BankingInfo) {
	var s services.SenderInfo
	var b services.BankingInfo
	err := h.db.QueryRow(`
		SELECT COALESCE(sender_name, ''), COALESCE(sender_address, ''), COALESCE(sender_zip, ''),
		       COALESCE(sender_city, ''), COALESCE(sender_country, ''),
		       COALESCE(bank_name, ''), COALESCE(bank_iban, ''), COALESCE(bank_account_holder, '')
		FROM billing_profiles ORDER BY id LIMIT 1
	`).Scan(&s.Name, &s.Address, &s.Zip, &s.City, &s.Country, &b.Name, &b.IBAN, &b.AccountHolder)
	if err == nil && s.Name != "" && b.IBAN != "" {
		if b.AccountHolder == "" {
			b.AccountHolder = s.Name
		}
		return s, b
	}

	name := ""
	_ = h.db.QueryRow(`SELECT COALESCE(name, '') FROM buildings WHERE id = ?`, buildingID).Scan(&name)
	if name == "" {
		name = "ZEV Musterhaus"
	}
	return services.SenderInfo{
			Name: name, Address: "Musterstrasse 1", Zip: "8000", City: "Zürich", Country: "CH",
		}, services.BankingInfo{
			Name: "Musterbank", IBAN: "CH9300762011623852957", AccountHolder: name,
		}
}
