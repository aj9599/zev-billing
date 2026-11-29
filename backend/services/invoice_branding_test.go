package services

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// 1×1 transparent PNG.
var testLogo = "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89, 0, 0, 0, 0x0a, 0x49, 0x44,
	0x41, 0x54, 0x78, 0x9c, 0x63, 0, 1, 0, 0, 5, 0, 1, 0x0d, 0x0a, 0x2d, 0xb4, 0, 0, 0, 0,
	0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
})

func TestSafeLogoDataURL(t *testing.T) {
	cases := map[string]bool{
		testLogo:                               true,
		"data:image/jpeg;base64,/9j/4A=":       true,
		"":                                     false,
		"data:image/svg+xml;base64,PHN2Zz4=":   false, // SVG could carry script
		"data:image/png;base64,abc\"><script>": false,
		"https://example.com/logo.png":         false,
		"data:image/png;base64," + strings.Repeat("A", maxLogoDataURLBytes): false,
	}
	for in, want := range cases {
		if got := ValidLogoDataURL(in); got != want {
			t.Errorf("ValidLogoDataURL(%.40q) = %v, want %v", in, got, want)
		}
	}
}

func previewHTML(t *testing.T, l InvoiceLayout) string {
	t.Helper()
	html, err := NewPDFGenerator(nil).RenderPreviewHTML(l,
		SenderInfo{Name: "ZEV Sonnenhalde", Address: "Sonnenhalde 10", Zip: "8400", City: "Winterthur", Country: "CH"},
		BankingInfo{Name: "Bank", IBAN: "CH9300762011623852957", AccountHolder: "ZEV Sonnenhalde"}, "de")
	if err != nil {
		t.Fatal(err)
	}
	return html
}

func TestInvoiceQRIsLocal(t *testing.T) {
	html := previewHTML(t, InvoiceLayout{})
	if strings.Contains(html, "qrserver") || strings.Contains(html, `src="http`) || strings.Contains(html, "url(http") {
		t.Fatal("invoice HTML must not load anything from the internet")
	}
	if !strings.Contains(html, `<img src="data:image/png;base64,`) {
		t.Fatal("QR code image missing")
	}
	if strings.Contains(html, "ISSUED") || !strings.Contains(html, "Ausgestellt") {
		t.Fatal("status should be shown in the invoice language")
	}
}

func TestEmptyLayoutUsesStandardLogo(t *testing.T) {
	html := previewHTML(t, InvoiceLayout{})
	if !strings.Contains(html, `class="logo logo-medium"><img src="`+DefaultLogoDataURL+`"`) {
		t.Error("empty layout should print the standard mein-zev.ch logo")
	}
	if !ValidLogoDataURL(DefaultLogoDataURL) {
		t.Error("standard logo must pass the logo validation")
	}
	if html := previewHTML(t, InvoiceLayout{LogoData: LogoNone}); strings.Contains(html, `class="logo`) {
		t.Error(`logo "none" should print no logo`)
	}
	for _, s := range []string{`class="footer-line"`, `class="sender-contact"`} {
		if strings.Contains(html, s) {
			t.Errorf("empty layout should not render %s", s)
		}
	}
}

func TestLayoutBranding(t *testing.T) {
	html := previewHTML(t, InvoiceLayout{
		LogoData: testLogo, LogoPosition: "right", LogoSize: "large",
		ContactPhone: "052 123 45 67", ContactEmail: "info@<b>sonnenhalde.ch", VATNumber: "CHE-123.456.789 MWST",
		ShowFooterLine: true, PrimaryColor: "#B45309",
	})
	right := html[strings.Index(html, `<div class="header-right">`):]
	if !strings.Contains(right[:400], `class="logo logo-large"`) {
		t.Error("logo should sit in the right header block")
	}
	if strings.Contains(html, "info@<b>") {
		t.Error("contact fields must be HTML-escaped")
	}
	if !strings.Contains(html, `class="footer-line"`) || !strings.Contains(html, "CH93 0076 2011 6238 5295 7") {
		t.Error("footer line with IBAN expected")
	}
	if !strings.Contains(html, "#B45309") {
		t.Error("accent colour expected")
	}
}

func TestSwissQRImage(t *testing.T) {
	url, err := swissQRImageDataURL(strings.Repeat("SPC\r\n", 31))
	if err != nil || !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("qr image: %v", err)
	}
}

func TestPercentCustomItem(t *testing.T) {
	db := newTestDB(t)
	insertBuilding(t, db, 1, "Haus")
	if _, err := db.Exec(`INSERT INTO custom_line_items (id, building_id, description, amount, frequency, category, amount_type)
		VALUES (1, 1, 'Verwaltungsaufwand', 5, 'monthly', 'service', 'percent'),
		       (2, 1, 'Zählermiete', 120, 'yearly', 'meter_rent', 'fixed')`); err != nil {
		t.Fatal(err)
	}
	bs := &BillingService{db: db}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 2, 1, 0, 0, 0, 0, time.Local)
	items, total, err := bs.getCustomLineItemsWithTranslations(1, GetTranslations("de"), 0.5, start, end, []int{1, 2}, 200, "CHF")
	if err != nil {
		t.Fatal(err)
	}
	// 5 % of 200 = 10 (no proration); 120/yr × 31/365 × 0.5 occupancy.
	wantFixed := 120 * (31.0 / 365.0) * 0.5
	if !almostEqual(total, 10+wantFixed) {
		t.Fatalf("total = %.4f, want %.4f", total, 10+wantFixed)
	}
	found := false
	for _, it := range items {
		if it.ItemType == "custom_item" && strings.Contains(it.Description, "Verwaltungsaufwand (5 % von CHF 200.00 Stromkosten)") {
			found = almostEqual(it.TotalPrice, 10)
		}
	}
	if !found {
		t.Fatalf("percent item missing or wrong: %+v", items)
	}
}
