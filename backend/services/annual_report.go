package services

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// SolarPriceAdvantage returns what one kWh of the building's own solar power
// saves compared to grid power (normal price − solar price) between start
// (inclusive) and end (exclusive), weighted by the days each price was valid.
// ok is false when no prices are configured for any day of the period. The
// result never goes below zero, like the solar savings in the cost preview.
func (bs *BillingService) SolarPriceAdvantage(buildingID int, start, end time.Time) (perKwh float64, currency string, ok bool) {
	segments, err := bs.loadPriceSegments(buildingID, start, end)
	if err != nil || len(segments) == 0 {
		return 0, "", false
	}
	var weighted, covered float64
	for _, seg := range segments {
		a, b, inside := clipToSegment(seg, start, end)
		if !inside {
			continue
		}
		hours := b.Sub(a).Hours()
		d := seg.Settings.NormalPowerPrice - seg.Settings.SolarPowerPrice
		if d < 0 {
			d = 0
		}
		weighted += d * hours
		covered += hours
		if currency == "" {
			currency = seg.Settings.Currency
		}
	}
	if covered <= 0 {
		return 0, "", false
	}
	if currency == "" {
		currency = "CHF"
	}
	return weighted / covered, currency, true
}

// RenderPDF converts a complete HTML document to PDF with the same converter
// the invoices use and returns the PDF bytes. Nothing is kept on disk.
func (pg *PDFGenerator) RenderPDF(html string, name string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "zev-report-")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(dir)

	htmlPath := filepath.Join(dir, name+".html")
	pdfPath := filepath.Join(dir, name+".pdf")
	if err := os.WriteFile(htmlPath, []byte(html), 0644); err != nil {
		return nil, fmt.Errorf("failed to write HTML: %v", err)
	}
	if err := pg.convertHTMLToPDF(htmlPath, pdfPath); err != nil {
		return nil, err
	}
	return os.ReadFile(pdfPath)
}
