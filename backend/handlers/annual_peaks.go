package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"math"
	"strings"
	"time"
)

// AnnualPeak is the highest 15-minute power of a month at the grid meter(s):
// kW = kWh of the 15-minute interval × 4. Relevant for power-based grid tariffs.
type AnnualPeak struct {
	Month    int     `json:"month"`
	ImportKw float64 `json:"import_kw"`
	ExportKw float64 `json:"export_kw"`
	ImportAt string  `json:"import_at,omitempty"` // start of the 15-min interval
	ExportAt string  `json:"export_at,omitempty"`
}

// maxIntervalGap: an interval only counts when the meter's previous reading is
// at most this far back. Longer gaps (collector offline, no interpolation)
// would pile several quarter hours into one row and fake a peak.
const maxIntervalGap = 20 * time.Minute

func scanDBTime(v interface{}) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, true
	case string:
		return parseFlexibleTime(t)
	case []byte:
		return parseFlexibleTime(string(t))
	}
	return time.Time{}, false
}

// computeAnnualPeaks sums the grid meters per 15-minute interval and keeps the
// highest import and export per month. Months without data stay 0.
func computeAnnualPeaks(db *sql.DB, ctx context.Context, gridIDs []int, yearStart, end time.Time) ([]AnnualPeak, bool) {
	peaks := make([]AnnualPeak, 12)
	for i := range peaks {
		peaks[i].Month = i + 1
	}
	if len(gridIDs) == 0 {
		return peaks, false
	}
	type slot struct{ imp, exp float64 }
	slots := map[int64]*slot{}
	for _, id := range gridIDs {
		rows, err := db.QueryContext(rowsCtx(ctx), `
			SELECT reading_time, COALESCE(consumption_kwh, 0), COALESCE(consumption_export, 0)
			FROM meter_readings
			WHERE meter_id = ? AND reading_time >= ? AND reading_time < ?
			ORDER BY reading_time ASC`, id, yearStart.Add(-maxIntervalGap), end)
		if err != nil {
			continue
		}
		var prev time.Time
		for rows.Next() {
			var rt interface{}
			var imp, exp float64
			if rows.Scan(&rt, &imp, &exp) != nil {
				continue
			}
			t, ok := scanDBTime(rt)
			if !ok {
				continue
			}
			contiguous := !prev.IsZero() && t.Sub(prev) <= maxIntervalGap && t.After(prev)
			prev = t
			if !contiguous {
				continue
			}
			// The row at time t holds the energy of the interval that ends at t.
			key := t.Add(-time.Minute).Truncate(15 * time.Minute).Unix()
			s := slots[key]
			if s == nil {
				s = &slot{}
				slots[key] = s
			}
			if imp > 0 {
				s.imp += imp
			}
			if exp > 0 {
				s.exp += exp
			}
		}
		rows.Close()
	}
	loc := yearStart.Location()
	has := false
	for key, s := range slots {
		start := time.Unix(key, 0).In(loc)
		if start.Before(yearStart) || !start.Before(end) {
			continue
		}
		mi := int(start.Month()) - 1
		if start.Year() != yearStart.Year() {
			continue
		}
		p := &peaks[mi]
		if kw := s.imp * 4; kw > p.ImportKw {
			p.ImportKw, p.ImportAt = kw, start.Format(time.RFC3339)
		}
		if kw := s.exp * 4; kw > p.ExportKw {
			p.ExportKw, p.ExportAt = kw, start.Format(time.RFC3339)
		}
	}
	for i := range peaks {
		peaks[i].ImportKw = math.Round(peaks[i].ImportKw*100) / 100
		peaks[i].ExportKw = math.Round(peaks[i].ExportKw*100) / 100
		if peaks[i].ImportKw > 0 || peaks[i].ExportKw > 0 {
			has = true
		}
	}
	return peaks, has
}

const colPeakImport = "#7d8f99"
const colPeakExport = "#355a96"

// annualPeakBox renders the «Spitzenleistung pro Monat» box for the PDF.
func annualPeakBox(r AnnualReport, L map[string]string, months []string) string {
	if !r.HasPeaks {
		return ""
	}
	const W, H, left, top, bottom = 680.0, 170.0, 46.0, 8.0, 22.0
	maxV := 0.0
	for _, p := range r.Peaks {
		maxV = math.Max(maxV, math.Max(p.ImportKw, p.ExportKw))
	}
	axis := niceMax(maxV)
	plotH := H - top - bottom
	scale := plotH / axis
	zero := top + plotH
	bw := (W - left) / 12
	var b strings.Builder
	fmt.Fprintf(&b, `<svg width="100%%" viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg" style="font-family:Helvetica,Arial,sans-serif">`, W, H)
	for i := 1; i <= 4; i++ {
		v := axis * float64(i) / 4
		y := zero - v*scale
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#eceef1"/>`, left, W, y, y)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" text-anchor="end">%s</text>`, left-5, y+3.5, colInk2, fmtNum(v, 1))
	}
	for i, p := range r.Peaks {
		x := left + float64(i)*bw + bw*0.15
		w := bw * 0.33
		if p.ImportKw > 0 {
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="%s"/>`, x, zero-p.ImportKw*scale, w, p.ImportKw*scale, colPeakImport)
		}
		if p.ExportKw > 0 {
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="%s"/>`, x+w+bw*0.04, zero-p.ExportKw*scale, w, p.ExportKw*scale, colPeakExport)
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" text-anchor="middle">%s</text>`, left+float64(i)*bw+bw/2, H-6, colInk2, months[i])
	}
	fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#9ca3af"/>`, left, W, zero, zero)
	b.WriteString(`</svg>`)
	return fmt.Sprintf(`<div class="box"><h2>%s</h2><p class="note">%s</p>%s<div class="legend"><span><i style="background:%s"></i>%s</span><span><i style="background:%s"></i>%s</span></div></div>`,
		html.EscapeString(L["peaks"]), html.EscapeString(L["peaksNote"]), b.String(),
		colPeakImport, html.EscapeString(L["peakImport"]), colPeakExport, html.EscapeString(L["peakExport"]))
}
