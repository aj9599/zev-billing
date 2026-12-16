package handlers

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"strings"
	"time"
)

// The PDF uses only tables and inline SVG so both converters (wkhtmltopdf's
// old WebKit and headless Chromium) render it the same.

var annualLabels = map[string]map[string]string{
	"de": {
		"title": "Jahresübersicht", "compare": "Vergleich mit", "solar": "Solarertrag", "consumption": "Verbrauch Haus",
		"selfuse": "Eigenverbrauch", "selfuseSub": "kWh vom Solarstrom selbst genutzt", "savings": "Ersparnis (geschätzt)",
		"savingsSub": "Solarstrom statt Netzstrom", "noPrices": "keine Tarife hinterlegt", "autarky": "Autarkie",
		"peaks": "Spitzenleistung pro Monat", "peaksNote": "Höchste 15-Minuten-Leistung je Monat am Netzzähler (kW = kWh × 4), relevant für Leistungstarife.",
		"peakImport": "Netzbezug-Spitze", "peakExport": "Einspeise-Spitze",
		"gridImport": "Netzbezug", "gridExport": "Einspeisung", "ev": "E-Auto geladen", "vsPrev": "gegenüber",
		"points": "Punkte", "monthly": "Monatsverlauf", "monthlyNote": "Balken: Verbrauch, aufgeteilt in Solar und Netz. Unter der Linie: eingespeister Überschuss. Gestrichelt: Verbrauch",
		"selfUsed": "Solar selbst genutzt", "details": "Monate im Detail", "month": "Monat", "total": "Total",
		"noData": "keine Daten", "from": "bis", "battery": "Batterie geladen / entladen",
		"footer":  "Werte aus den Zählerdaten, gleiche Berechnung wie das Energiefluss-Diagramm. Ersparnis = selbst genutzter Solarstrom × (Netzpreis − Solarpreis). Kein Teil der Abrechnung.",
		"created": "Erstellt am", "file": "Jahresuebersicht",
		"months": "Jan,Feb,Mär,Apr,Mai,Jun,Jul,Aug,Sep,Okt,Nov,Dez",
	},
	"en": {
		"title": "Annual overview", "compare": "compared with", "solar": "Solar yield", "consumption": "Building consumption",
		"selfuse": "Self-consumption", "selfuseSub": "kWh of solar power used on site", "savings": "Savings (estimated)",
		"savingsSub": "solar instead of grid power", "noPrices": "no tariffs configured", "autarky": "Self-sufficiency",
		"peaks": "Peak power per month", "peaksNote": "Highest 15-minute power per month at the grid meter (kW = kWh × 4), relevant for demand tariffs.",
		"peakImport": "Import peak", "peakExport": "Feed-in peak",
		"gridImport": "Grid import", "gridExport": "Feed-in", "ev": "EV charged", "vsPrev": "vs.",
		"points": "points", "monthly": "Monthly trend", "monthlyNote": "Bars: consumption split into solar and grid. Below the line: surplus fed into the grid. Dashed: consumption",
		"selfUsed": "Solar used on site", "details": "Months in detail", "month": "Month", "total": "Total",
		"noData": "no data", "from": "to", "battery": "Battery charged / discharged",
		"footer":  "Values from meter data, same calculation as the energy flow diagram. Savings = solar used on site × (grid price − solar price). Not part of the invoices.",
		"created": "Created on", "file": "Annual-overview",
		"months": "Jan,Feb,Mar,Apr,May,Jun,Jul,Aug,Sep,Oct,Nov,Dec",
	},
}

const (
	colSolar     = "#f2a600"
	colSolarSoft = "#fbd772"
	colGrid      = "#257de0"
	colEV        = "#16a34a"
	colInk2      = "#6b7280"
	colAccent    = "#0d6073"
)

// fmtNum formats with Swiss thousands separators (1’234).
func fmtNum(v float64, decimals int) string {
	neg := v < 0
	v = math.Abs(v)
	s := fmt.Sprintf("%.*f", decimals, v)
	intPart, frac := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteString("’")
		}
		b.WriteRune(c)
	}
	out := b.String() + frac
	if neg && strings.Trim(out, "0.’") != "" {
		out = "−" + out
	}
	return out
}

func pctChange(cur, prev float64) (float64, bool) {
	if prev < 0.5 {
		return 0, false
	}
	return (cur - prev) / prev * 100, true
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func annualFileName(r AnnualReport) string {
	name := unsafeFileChars.ReplaceAllString(strings.ReplaceAll(r.BuildingName, " ", "-"), "")
	if name == "" {
		name = fmt.Sprintf("gebaeude-%d", r.BuildingID)
	}
	return fmt.Sprintf("Jahresuebersicht-%d-%s.pdf", r.Year, name)
}

func swissDate(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	return t.Format("02.01.2006")
}

func renderAnnualReportHTML(r AnnualReport, lang string) string {
	L, ok := annualLabels[lang]
	if !ok {
		L = annualLabels["de"]
	}
	months := strings.Split(L["months"], ",")
	t, p := r.Totals, r.Previous.Totals
	hasPrev := r.Previous.HasData

	delta := func(cur, prev float64, goodWhenUp bool) string {
		if !hasPrev {
			return ""
		}
		d, ok := pctChange(cur, prev)
		if !ok {
			return ""
		}
		col := colInk2
		if math.Abs(d) >= 1 {
			if (d > 0) == goodWhenUp {
				col = "#15803d"
			} else {
				col = "#b91c1c"
			}
		}
		sign := "+"
		if d < 0 {
			sign = "−"
		}
		return fmt.Sprintf(`<div class="d" style="color:%s">%s%s %% %s %d</div>`, col, sign, fmtNum(math.Abs(d), 0), L["vsPrev"], r.Previous.Year)
	}
	pointsDelta := func(cur, prev float64) string {
		if !hasPrev || prev <= 0 {
			return ""
		}
		d := cur - prev
		col := colInk2
		if math.Abs(d) >= 1 {
			col = map[bool]string{true: "#15803d", false: "#b91c1c"}[d > 0]
		}
		sign := "+"
		if d < 0 {
			sign = "−"
		}
		return fmt.Sprintf(`<div class="d" style="color:%s">%s%s %s %s %d</div>`, col, sign, fmtNum(math.Abs(d), 0), L["points"], L["vsPrev"], r.Previous.Year)
	}
	kpi := func(dot, label, value, sub string, hero bool) string {
		cls := "kpi"
		if hero {
			cls += " hero"
		}
		d := ""
		if dot != "" {
			d = fmt.Sprintf(`<i style="background:%s"></i>`, dot)
		}
		return fmt.Sprintf(`<td class="%s"><div class="l">%s%s</div><div class="v">%s</div>%s</td>`, cls, d, html.EscapeString(label), value, sub)
	}

	savings := `<div class="d">` + L["noPrices"] + `</div>`
	savingsVal := "–"
	if r.HasPrices && t.Savings != nil {
		savingsVal = html.EscapeString(r.Currency) + " " + fmtNum(*t.Savings, 0)
		savings = `<div class="d">` + L["savingsSub"] + `</div>`
		if hasPrev && p.Savings != nil {
			savings = delta(*t.Savings, *p.Savings, true)
		}
	}

	var row1, row2 []string
	if r.HasSolar {
		row1 = append(row1,
			kpi(colSolar, L["solar"], fmtNum(t.SolarKwh, 0)+" kWh", delta(t.SolarKwh, p.SolarKwh, true), false))
	}
	row1 = append(row1, kpi("#64748b", L["consumption"], fmtNum(t.ConsumptionKwh, 0)+" kWh", delta(t.ConsumptionKwh, p.ConsumptionKwh, false), false))
	if r.HasSolar {
		row1 = append(row1,
			kpi(colSolar, L["selfuse"], fmtNum(t.SelfConsumptionPct, 0)+" %", `<div class="d">`+fmtNum(t.SelfConsumedKwh, 0)+" "+L["selfuseSub"]+`</div>`, false),
			kpi("", L["savings"], savingsVal, savings, true))
		row2 = append(row2, kpi("", L["autarky"], fmtNum(t.AutarkyPct, 0)+" %", pointsDelta(t.AutarkyPct, p.AutarkyPct), false))
	}
	if r.HasGrid {
		row2 = append(row2, kpi(colGrid, L["gridImport"], fmtNum(t.GridImportKwh, 0)+" kWh", delta(t.GridImportKwh, p.GridImportKwh, false), false))
		if r.HasSolar {
			row2 = append(row2, kpi(colSolarSoft, L["gridExport"], fmtNum(t.GridExportKwh, 0)+" kWh", delta(t.GridExportKwh, p.GridExportKwh, true), false))
		}
	}
	if r.HasCharging {
		row2 = append(row2, kpi(colEV, L["ev"], fmtNum(t.EvChargingKwh, 0)+" kWh", delta(t.EvChargingKwh, p.EvChargingKwh, true), false))
	}
	kpiRow := func(cells []string) string {
		if len(cells) == 0 {
			return ""
		}
		for len(cells) < 4 {
			cells = append(cells, `<td class="empty"></td>`)
		}
		return `<table class="kpis"><tr>` + strings.Join(cells, "") + `</tr></table>`
	}

	// Month table
	var rows strings.Builder
	for i, m := range r.Months {
		if !m.HasData {
			fmt.Fprintf(&rows, `<tr class="muted"><td>%s</td><td colspan="7" style="text-align:left">%s</td></tr>`, months[i], L["noData"])
			continue
		}
		aut := "–"
		if m.ConsumptionKwh > 0.001 {
			a := 100.0
			if r.HasGrid {
				a = math.Max(0, math.Min(100, (m.ConsumptionKwh-m.GridImportKwh)/m.ConsumptionKwh*100))
			}
			aut = fmtNum(a, 0) + " %"
		}
		sv := "–"
		if m.Savings != nil {
			sv = fmtNum(*m.Savings, 0)
		}
		fmt.Fprintf(&rows, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
			months[i], fmtNum(m.SolarKwh, 0), fmtNum(m.ConsumptionKwh, 0), fmtNum(m.GridImportKwh, 0), fmtNum(m.GridExportKwh, 0),
			fmtNum(m.EvChargingKwh, 0), aut, sv)
	}
	totSv := "–"
	if t.Savings != nil {
		totSv = fmtNum(*t.Savings, 0)
	}
	cur := html.EscapeString(r.Currency)

	batteryLine := ""
	if r.HasBattery {
		batteryLine = fmt.Sprintf(`<p class="note">%s: %s / %s kWh</p>`, L["battery"], fmtNum(t.BatteryChargedKwh, 0), fmtNum(t.BatteryDischKwh, 0))
	}

	period := fmt.Sprintf("%s %s %s", swissDate(r.PeriodStart), L["from"], swissDate(r.PeriodEnd))
	compare := ""
	if hasPrev {
		compare = fmt.Sprintf(" · %s %d", L["compare"], r.Previous.Year)
	}

	return fmt.Sprintf(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>%s %d</title><style>
@page{size:A4;margin:14mm}
body{margin:0;font-family:"Helvetica Neue",Helvetica,Arial,sans-serif;color:#1f2937;font-size:10.5pt;-webkit-print-color-adjust:exact;print-color-adjust:exact}
h1{font-size:20pt;margin:0;color:%s}h2{font-size:12pt;margin:0 0 2pt}
.sub{color:%s;margin:2pt 0 12pt}
.kpis{width:100%%;table-layout:fixed;border-collapse:separate;border-spacing:5pt 0;margin:0 -5pt 6pt -5pt;width:calc(100%% + 10pt)}
.kpi{width:25%%;border:1px solid #e5e7eb;border-radius:8px;padding:6pt 8pt;vertical-align:top}
.kpi.hero{background:#e6f0f2;border-color:#e6f0f2}.kpi.hero .v{color:%s}
.empty{width:25%%;border:0}
.l{font-size:8.5pt;color:%s}.l i{display:inline-block;width:7pt;height:7pt;border-radius:2pt;margin-right:4pt}
.v{font-size:15pt;font-weight:700;margin:1pt 0}.d{font-size:8pt;color:%s}
.box{border:1px solid #e5e7eb;border-radius:8px;padding:8pt 10pt;margin-top:7pt;page-break-inside:avoid}
.note{font-size:8.5pt;color:%s;margin:2pt 0 6pt}
.legend span{font-size:8.5pt;color:%s;margin-right:12pt}.legend i{display:inline-block;width:8pt;height:8pt;border-radius:2pt;margin-right:4pt}
table.m{width:100%%;border-collapse:collapse;font-size:9pt}
table.m th,table.m td{padding:2.6pt 5pt;text-align:right;border-bottom:1px solid #eceef1}
table.m th:first-child,table.m td:first-child{text-align:left}
table.m th{color:%s;font-weight:600;font-size:8pt}
table.m tfoot td{font-weight:700;border-bottom:0}
tr.muted td{color:#9ca3af}
.foot{font-size:7.5pt;color:#9ca3af;margin-top:10pt}
</style></head><body>
<h1>%s %d</h1>
<div class="sub">%s · %s%s</div>
%s%s
<div class="box"><h2>%s</h2><p class="note">%s %d.</p>%s
<div class="legend"><span><i style="background:%s"></i>%s</span><span><i style="background:%s"></i>%s</span><span><i style="background:%s"></i>%s</span>%s</div></div>
%s
<div class="box"><h2>%s</h2>%s
<table class="m"><thead><tr><th>%s</th><th>%s kWh</th><th>%s kWh</th><th>%s kWh</th><th>%s kWh</th><th>%s kWh</th><th>%s</th><th>%s %s</th></tr></thead>
<tbody>%s</tbody>
<tfoot><tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s %%</td><td>%s</td></tr></tfoot></table></div>
<div class="foot">%s %s · %s</div>
</body></html>`,
		L["title"], r.Year,
		colAccent, colInk2, colAccent, colInk2, colInk2, colInk2, colInk2, colInk2,
		L["title"], r.Year,
		html.EscapeString(r.BuildingName), period, compare,
		kpiRow(row1), kpiRow(row2),
		L["monthly"], L["monthlyNote"], r.Previous.Year, annualChartSVG(r, months),
		colSolar, L["selfUsed"], colGrid, L["gridImport"], colSolarSoft, L["gridExport"],
		prevLegend(hasPrev, L["consumption"], r.Previous.Year),
		annualPeakBox(r, L, months),
		L["details"], batteryLine,
		L["month"], L["solar"], L["consumption"], L["gridImport"], L["gridExport"], L["ev"], L["autarky"], L["savings"], cur,
		rows.String(),
		L["total"], fmtNum(t.SolarKwh, 0), fmtNum(t.ConsumptionKwh, 0), fmtNum(t.GridImportKwh, 0), fmtNum(t.GridExportKwh, 0),
		fmtNum(t.EvChargingKwh, 0), fmtNum(t.AutarkyPct, 0), totSv,
		L["created"], time.Now().Format("02.01.2006"), L["footer"],
	)
}

func prevLegend(has bool, label string, year int) string {
	if !has {
		return ""
	}
	return fmt.Sprintf(`<span><svg width="16" height="8" style="margin-right:4pt"><line x1="0" y1="4" x2="16" y2="4" stroke="#64748b" stroke-width="2" stroke-dasharray="4 3"/></svg>%s %d</span>`, html.EscapeString(label), year)
}

// niceMax rounds up to a round axis maximum (1, 1.5, 2, 2.5, 3, 4, 5, 6, 8 × 10^n).
func niceMax(v float64) float64 {
	if v <= 0 {
		return 1
	}
	exp := math.Pow(10, math.Floor(math.Log10(v)))
	for _, f := range []float64{1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10} {
		if v <= f*exp {
			return f * exp
		}
	}
	return 10 * exp
}

// annualChartSVG draws the monthly balance: consumption above zero (solar
// used on site + grid import), feed-in below zero, previous year dashed.
func annualChartSVG(r AnnualReport, months []string) string {
	const W, H, left, top, bottom = 680.0, 220.0, 46.0, 8.0, 22.0
	maxUp, maxDown := 0.0, 0.0
	for i, m := range r.Months {
		maxUp = math.Max(maxUp, m.ConsumptionKwh)
		maxDown = math.Max(maxDown, m.GridExportKwh)
		if r.Previous.HasData {
			maxUp = math.Max(maxUp, r.Previous.Months[i].ConsumptionKwh)
		}
	}
	up := niceMax(maxUp)
	down := 0.0
	if maxDown > 0 {
		down = niceMax(maxDown)
	}
	plotH := H - top - bottom
	scale := plotH / (up + down)
	zero := top + up*scale
	bw := (W - left) / 12

	var b strings.Builder
	fmt.Fprintf(&b, `<svg width="100%%" viewBox="0 0 %.0f %.0f" xmlns="http://www.w3.org/2000/svg" style="font-family:Helvetica,Arial,sans-serif">`, W, H)
	tick := func(v float64) {
		y := zero - v*scale
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#eceef1"/>`, left, W, y, y)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" text-anchor="end">%s</text>`, left-5, y+3.5, colInk2, fmtNum(math.Abs(v), 0))
	}
	for i := 1; i <= 4; i++ {
		tick(up * float64(i) / 4)
	}
	if down > 0 {
		tick(-down)
	}
	for i, m := range r.Months {
		x := left + float64(i)*bw + bw*0.2
		w := bw * 0.6
		if m.HasData {
			self := math.Min(m.SelfConsumedKwh, m.ConsumptionKwh)
			rest := math.Max(0, m.ConsumptionKwh-self)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x, zero-self*scale, w, self*scale, colSolar)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x, zero-(self+rest)*scale, w, rest*scale, colGrid)
			if m.GridExportKwh > 0 {
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, x, zero+0.5, w, m.GridExportKwh*scale, colSolarSoft)
			}
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" font-size="10" fill="%s" text-anchor="middle">%s</text>`, x+w/2, H-6, colInk2, months[i])
	}
	fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#9ca3af"/>`, left, W, zero, zero)
	if r.Previous.HasData {
		var pts []string
		for i, m := range r.Previous.Months {
			if !m.HasData {
				continue
			}
			pts = append(pts, fmt.Sprintf("%.1f,%.1f", left+float64(i)*bw+bw/2, zero-m.ConsumptionKwh*scale))
		}
		if len(pts) > 1 {
			fmt.Fprintf(&b, `<polyline fill="none" stroke="#64748b" stroke-width="1.6" stroke-dasharray="5 4" points="%s"/>`, strings.Join(pts, " "))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}
