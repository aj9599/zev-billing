package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/aj9599/zev-billing/backend/services"
)

// The annual report sums a building's energy per calendar month with exactly
// the same rules as the dashboard's energy flow (buildingMeterSet /
// buildingEnergy). It only reads meter data; invoices are not touched.

// AnnualMonth is one calendar month (or the part of it that has passed).
type AnnualMonth struct {
	Month             int      `json:"month"`
	HasData           bool     `json:"has_data"`
	SolarKwh          float64  `json:"solar_kwh"`
	ConsumptionKwh    float64  `json:"consumption_kwh"`
	SelfConsumedKwh   float64  `json:"self_consumed_kwh"`
	GridImportKwh     float64  `json:"grid_import_kwh"`
	GridExportKwh     float64  `json:"grid_export_kwh"`
	EvChargingKwh     float64  `json:"ev_charging_kwh"`
	BatteryChargedKwh float64  `json:"battery_charged_kwh"`
	BatteryDischKwh   float64  `json:"battery_discharged_kwh"`
	Savings           *float64 `json:"savings"` // nil when no prices are set
}

// AnnualTotals sums months and adds the derived percentages.
type AnnualTotals struct {
	AnnualMonth
	SelfConsumptionPct float64 `json:"self_consumption_pct"` // share of solar used in the house
	AutarkyPct         float64 `json:"autarky_pct"`          // share of consumption not from the grid
}

type AnnualPrevious struct {
	Year    int           `json:"year"`
	HasData bool          `json:"has_data"`
	Months  []AnnualMonth `json:"months"`
	// Totals cover the same part of the year as the current report, so a
	// running year is compared with the same dates of the previous year.
	Totals AnnualTotals `json:"totals"`
}

type AnnualReport struct {
	BuildingID    int            `json:"building_id"`
	BuildingName  string         `json:"building_name"`
	Year          int            `json:"year"`
	PeriodStart   string         `json:"period_start"`
	PeriodEnd     string         `json:"period_end"` // last day included
	IsRunningYear bool           `json:"is_running_year"`
	Currency      string         `json:"currency"`
	HasPrices     bool           `json:"has_prices"`
	HasSolar      bool           `json:"has_solar"`
	HasGrid       bool           `json:"has_grid"`
	HasBattery    bool           `json:"has_battery"`
	HasCharging   bool           `json:"has_charging"`
	Months        []AnnualMonth  `json:"months"`
	Totals        AnnualTotals   `json:"totals"`
	Previous      AnnualPrevious `json:"previous"`
	// Highest 15-min power per month at the grid meter (only with a grid meter).
	Peaks    []AnnualPeak `json:"peaks"`
	HasPeaks bool         `json:"has_peaks"`
	ComputedAt    time.Time      `json:"computed_at"`
}

type annualCacheEntry struct {
	at     time.Time
	report AnnualReport
}

var (
	annualMu    sync.Mutex
	annualCache = map[string]annualCacheEntry{}
)

func annualCacheTTL(running bool) time.Duration {
	if running {
		return 10 * time.Minute // new readings every 15 minutes
	}
	return 6 * time.Hour
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func (m *AnnualMonth) add(o AnnualMonth) {
	m.SolarKwh += o.SolarKwh
	m.ConsumptionKwh += o.ConsumptionKwh
	m.SelfConsumedKwh += o.SelfConsumedKwh
	m.GridImportKwh += o.GridImportKwh
	m.GridExportKwh += o.GridExportKwh
	m.EvChargingKwh += o.EvChargingKwh
	m.BatteryChargedKwh += o.BatteryChargedKwh
	m.BatteryDischKwh += o.BatteryDischKwh
	if o.Savings != nil {
		s := *o.Savings
		if m.Savings != nil {
			s += *m.Savings
		}
		m.Savings = &s
	}
	if o.HasData {
		m.HasData = true
	}
}

func (m AnnualMonth) rounded() AnnualMonth {
	m.SolarKwh = round2(m.SolarKwh)
	m.ConsumptionKwh = round2(m.ConsumptionKwh)
	m.SelfConsumedKwh = round2(m.SelfConsumedKwh)
	m.GridImportKwh = round2(m.GridImportKwh)
	m.GridExportKwh = round2(m.GridExportKwh)
	m.EvChargingKwh = round2(m.EvChargingKwh)
	m.BatteryChargedKwh = round2(m.BatteryChargedKwh)
	m.BatteryDischKwh = round2(m.BatteryDischKwh)
	if m.Savings != nil {
		s := round2(*m.Savings)
		m.Savings = &s
	}
	return m
}

func totalsOf(sum AnnualMonth, hasGrid bool) AnnualTotals {
	t := AnnualTotals{AnnualMonth: sum.rounded()}
	if sum.SolarKwh > 0.001 {
		t.SelfConsumptionPct = math.Min(100, sum.SelfConsumedKwh/sum.SolarKwh*100)
	}
	if sum.ConsumptionKwh > 0.001 {
		if hasGrid {
			t.AutarkyPct = (sum.ConsumptionKwh - sum.GridImportKwh) / sum.ConsumptionKwh * 100
		} else {
			t.AutarkyPct = 100
		}
		t.AutarkyPct = math.Max(0, math.Min(100, t.AutarkyPct))
	}
	t.SelfConsumptionPct = math.Round(t.SelfConsumptionPct*10) / 10
	t.AutarkyPct = math.Round(t.AutarkyPct*10) / 10
	return t
}

// annualPeriod computes one month-like period of a building.
func annualPeriod(db *sql.DB, ctx context.Context, bs *services.BillingService, set buildingMeterSet, bid int, start, end time.Time) (AnnualMonth, buildingEnergy) {
	e := set.energyBetween(db, ctx, start, end)
	cons, self := e.consumption()
	m := AnnualMonth{
		SolarKwh:          e.Solar,
		ConsumptionKwh:    cons,
		SelfConsumedKwh:   self,
		GridImportKwh:     e.GridImport,
		GridExportKwh:     e.GridExport,
		EvChargingKwh:     e.EvCharging,
		BatteryChargedKwh: e.BatteryCharged,
		BatteryDischKwh:   e.BatteryDischarged,
	}
	m.HasData = e.Solar+cons+e.GridImport+e.GridExport+e.EvCharging+e.BatteryCharged+e.BatteryDischarged > 0.0005
	if adv, _, ok := bs.SolarPriceAdvantage(bid, start, end); ok {
		s := self * adv
		m.Savings = &s
	}
	return m, e
}

// computeAnnualReport builds the report for one (non-group) building.
func computeAnnualReport(db *sql.DB, ctx context.Context, bid, year int, now time.Time) (AnnualReport, error) {
	r := AnnualReport{BuildingID: bid, Year: year, Currency: "CHF", ComputedAt: now}
	var isGroup bool
	if err := db.QueryRowContext(ctx, `SELECT name, COALESCE(is_group, 0) FROM buildings WHERE id = ?`, bid).Scan(&r.BuildingName, &isGroup); err != nil {
		return r, fmt.Errorf("building not found")
	}
	if isGroup {
		return r, fmt.Errorf("group")
	}

	loc := now.Location()
	yearStart := time.Date(year, 1, 1, 0, 0, 0, 0, loc)
	yearEnd := yearStart.AddDate(1, 0, 0)
	tomorrow := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	end := yearEnd // exclusive
	if tomorrow.Before(yearEnd) {
		end = tomorrow
		r.IsRunningYear = true
	}
	if !yearStart.Before(end) {
		return r, fmt.Errorf("future")
	}
	r.PeriodStart = yearStart.Format("2006-01-02")
	r.PeriodEnd = end.AddDate(0, 0, -1).Format("2006-01-02")

	bs := services.NewBillingService(db)
	set := loadBuildingMeterSet(db, ctx, bid)
	r.HasSolar = len(set.solar) > 0
	r.HasGrid = len(set.grid) > 0
	r.HasBattery = len(set.battery) > 0
	r.HasCharging = len(set.chargers) > 0
	if _, cur, ok := bs.SolarPriceAdvantage(bid, yearStart, end); ok {
		r.HasPrices = true
		r.Currency = cur
	}

	// Current year, month by month (00:00 first day → 00:00 first day of next month).
	var sum AnnualMonth
	r.Months = make([]AnnualMonth, 12)
	for i := 0; i < 12; i++ {
		ms := yearStart.AddDate(0, i, 0)
		me := ms.AddDate(0, 1, 0)
		r.Months[i] = AnnualMonth{Month: i + 1}
		if !ms.Before(end) {
			continue // not started yet
		}
		if me.After(end) {
			me = end
		}
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		m, _ := annualPeriod(db, ctx, bs, set, bid, ms, me)
		m.Month = i + 1
		sum.add(m)
		r.Months[i] = m.rounded()
	}
	r.Totals = totalsOf(sum, r.HasGrid)
	r.Peaks, r.HasPeaks = computeAnnualPeaks(db, ctx, set.grid, yearStart, end)

	// Previous year: full months for the chart, totals for the same dates.
	prevStart := yearStart.AddDate(-1, 0, 0)
	prevCut := end.AddDate(-1, 0, 0) // same day one year earlier (exclusive)
	r.Previous = AnnualPrevious{Year: year - 1, Months: make([]AnnualMonth, 12)}
	var prevSum AnnualMonth
	for i := 0; i < 12; i++ {
		ms := prevStart.AddDate(0, i, 0)
		me := ms.AddDate(0, 1, 0)
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		m, _ := annualPeriod(db, ctx, bs, set, bid, ms, me)
		m.Month = i + 1
		r.Previous.Months[i] = m.rounded()
		if m.HasData {
			r.Previous.HasData = true
		}
		switch {
		case !me.After(prevCut):
			prevSum.add(m)
		case ms.Before(prevCut):
			// Running month: compare only the days that have passed this year.
			part, _ := annualPeriod(db, ctx, bs, set, bid, ms, prevCut)
			prevSum.add(part)
		}
	}
	r.Previous.Totals = totalsOf(prevSum, r.HasGrid)
	return r, nil
}

// loadAnnualReport returns the cached report or computes it.
func (h *DashboardHandler) loadAnnualReport(ctx context.Context, bid, year int) (AnnualReport, error) {
	now := time.Now()
	key := fmt.Sprintf("%d|%d", bid, year)
	annualMu.Lock()
	if e, ok := annualCache[key]; ok && time.Since(e.at) < annualCacheTTL(e.report.IsRunningYear) {
		annualMu.Unlock()
		return e.report, nil
	}
	annualMu.Unlock()

	t0 := time.Now()
	rep, err := computeAnnualReport(h.db, ctx, bid, year, now)
	if err != nil {
		return rep, err
	}
	if d := time.Since(t0); d > 2*time.Second {
		log.Printf("Annual report building %d / %d took %v", bid, year, d.Round(time.Millisecond))
	}
	annualMu.Lock()
	annualCache[key] = annualCacheEntry{at: now, report: rep}
	annualMu.Unlock()
	return rep, nil
}

func parseAnnualQuery(r *http.Request) (bid, year int, ok bool) {
	bid, err := strconv.Atoi(r.URL.Query().Get("building_id"))
	if err != nil || bid <= 0 {
		return 0, 0, false
	}
	year = time.Now().Year()
	if y := r.URL.Query().Get("year"); y != "" {
		if year, err = strconv.Atoi(y); err != nil || year < 2000 || year > 2100 {
			return 0, 0, false
		}
	}
	return bid, year, true
}

func writeAnnualError(w http.ResponseWriter, err error) {
	switch err.Error() {
	case "building not found":
		http.Error(w, "Building not found", http.StatusNotFound)
	case "group":
		http.Error(w, "Annual report is available per building, not for groups", http.StatusBadRequest)
	case "future":
		http.Error(w, "Year has not started yet", http.StatusBadRequest)
	default:
		log.Printf("Annual report failed: %v", err)
		http.Error(w, "Failed to build annual report", http.StatusInternalServerError)
	}
}

// GetAnnualReport returns the year overview of one building.
// Query: building_id (required), year (default: current year).
func (h *DashboardHandler) GetAnnualReport(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("PANIC in GetAnnualReport: %v", rec)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
	}()
	bid, year, ok := parseAnnualQuery(r)
	if !ok {
		http.Error(w, "building_id and a valid year are required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rep, err := h.loadAnnualReport(ctx, bid, year)
	if err != nil {
		writeAnnualError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rep)
}

// GetAnnualReportPDF returns the same overview as a PDF download.
// Query: building_id, year, lang (de | en, default de).
func (h *DashboardHandler) GetAnnualReportPDF(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("PANIC in GetAnnualReportPDF: %v", rec)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
	}()
	bid, year, ok := parseAnnualQuery(r)
	if !ok {
		http.Error(w, "building_id and a valid year are required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	rep, err := h.loadAnnualReport(ctx, bid, year)
	if err != nil {
		writeAnnualError(w, err)
		return
	}
	html := renderAnnualReportHTML(rep, r.URL.Query().Get("lang"))
	pdf, err := services.NewPDFGenerator(h.db).RenderPDF(html, fmt.Sprintf("jahresuebersicht-%d-%d", bid, year))
	if err != nil {
		log.Printf("Annual report PDF failed: %v", err)
		http.Error(w, "PDF could not be created", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, annualFileName(rep)))
	w.Write(pdf)
}
