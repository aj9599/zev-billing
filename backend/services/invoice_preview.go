package services

import (
	"fmt"
	"time"
)

// RenderPreviewHTML renders a sample invoice (fictitious tenant, typical
// solar/grid/charging lines and one custom item) with the given layout. It is
// what the layout editor shows; nothing is stored.
func (pg *PDFGenerator) RenderPreviewHTML(layout InvoiceLayout, sender SenderInfo, banking BankingInfo, lang string) (string, error) {
	tr := GetTranslations(lang)
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -1, 0)
	end := start.AddDate(0, 1, -1)

	item := func(desc, typ string, total float64) map[string]interface{} {
		return map[string]interface{}{"description": desc, "item_type": typ, "total_price": total}
	}
	solar, grid, charge := 38.40, 41.85, 22.10
	admin := (solar + grid + charge) * 0.05
	total := solar + grid + charge + admin

	inv := map[string]interface{}{
		"invoice_number": fmt.Sprintf("INV-%d-0001", start.Year()),
		"status":         "issued",
		"currency":       "CHF",
		"period_start":   start.Format("2006-01-02"),
		"period_end":     end.Format("2006-01-02"),
		"generated_at":   now.Format("2006-01-02"),
		"total_amount":   total,
		"user": map[string]interface{}{
			"first_name": "Anna", "last_name": "Muster", "email": "anna.muster@example.ch",
			"address_street": "Sonnenhalde 12", "address_zip": "8400", "address_city": "Winterthur",
			"address_country": "CH", "language": lang, "is_active": true,
		},
		"items": []interface{}{
			item(tr.ApartmentMeter+": Wohnung 2.1", "meter_info", 0),
			item(fmt.Sprintf("%s – %s · %s 12'480.0 kWh → %s 12'930.0 kWh · %s 450.0 kWh",
				start.Format("02.01.2006"), end.Format("02.01.2006"),
				tr.OldReading, tr.NewReading, tr.Consumption), "meter_reading_compact", 0),
			item(fmt.Sprintf("%s: 192.0 kWh × CHF 0.20", tr.SolarPower), "solar_power", solar),
			item(fmt.Sprintf("%s: 258.0 kWh × CHF 0.1622", tr.NormalPowerGrid), "normal_power", grid),
			item(tr.CarCharging, "charging_header", 0),
			item(fmt.Sprintf("%s: 85.0 kWh × CHF 0.26", tr.SolarCharging), "car_charging_normal", charge),
			item("", "separator", 0),
			item(tr.AdditionalServices, "custom_item_header", 0),
			item(fmt.Sprintf("%s: Verwaltungsaufwand (5 %% %s CHF %.2f %s)", tr.CategoryService, tr.Of, solar+grid+charge, tr.OfEnergyCost), "custom_item", admin),
		},
	}
	return pg.renderInvoiceHTML(inv, sender, banking, layout)
}
