package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"
)

// Data check before a billing run.
//
// CheckBillingData looks at the meter and charger data of a billing period
// BEFORE invoices are created and reports anything that would make the
// invoices wrong or incomplete: meters without data, gaps, implausible jumps,
// tenants without a meter, charging energy that belongs to no tenant, a period
// that has not ended yet. It never changes data and never blocks a run — the
// caller shows the findings and the user decides whether to bill anyway.
//
// Timestamps: reading_time / session_time are stored as local wall-clock time
// and the billing queries compare them against period boundaries built from
// the plain dates (see GenerateBillsWithOptions). All comparisons here
// therefore use the wall clock (wallClock) so the check sees exactly the same
// readings as the billing run.

// Data check severities.
const (
	DataCheckWarning = "warning" // likely wrong or incomplete invoice amounts
	DataCheckInfo    = "info"    // worth a look, often harmless
)

// Data check issue codes (the frontend translates them; params fill the text).
const (
	DCPeriodIncomplete   = "period_incomplete"
	DCMeterNoData        = "meter_no_data"
	DCMeterLateStart     = "meter_late_start"
	DCMeterEarlyEnd      = "meter_early_end"
	DCMeterGaps          = "meter_gaps"
	DCMeterSpike         = "meter_spike"
	DCMeterBackwards     = "meter_backwards"
	DCMeterNegative      = "meter_negative"
	DCMeterZero          = "meter_zero"
	DCTenantNoMeter      = "tenant_no_meter"
	DCChargerNoData      = "charger_no_data"
	DCChargerStale       = "charger_stale"
	DCChargerUnassigned  = "charger_unassigned"
	DCChargerUnknownRFID = "charger_unknown_card"
)

// Thresholds of the data check.
const (
	dcGapMin            = time.Hour      // a hole of at least 1 h between two readings counts as a gap
	dcEdgeMin           = time.Hour      // data starting/ending this much inside the period is reported
	dcChargerStaleMin   = 24 * time.Hour // a polled charger silent this long before the period end
	dcApartmentMaxKW    = 50.0           // average power above this on an apartment meter = implausible jump
	dcBackwardsEpsilon  = 0.01           // kWh a cumulative counter may wobble back without being reported
	dcChargerMinKwh     = 0.1            // unassigned / unknown-card energy below this is not reported
	dcTimeLayout        = "02.01.2006 15:04"
	dcDateLayout        = "02.01.2006"
	dcUnassignedCardKey = "\x00unassigned"
)

// DataCheckIssue is one finding of the data check.
type DataCheckIssue struct {
	Severity     string            `json:"severity"`
	Code         string            `json:"code"`
	BuildingID   int               `json:"building_id"`
	BuildingName string            `json:"building_name"`
	Subject      string            `json:"subject"` // meter, charger or tenant name
	Params       map[string]string `json:"params"`
	Message      string            `json:"message"` // German text, for logs and as fallback
}

// DataCheckResult is the outcome of CheckBillingData.
type DataCheckResult struct {
	PeriodStart     string           `json:"period_start"`
	PeriodEnd       string           `json:"period_end"`
	CheckedMeters   int              `json:"checked_meters"`
	CheckedChargers int              `json:"checked_chargers"`
	Warnings        int              `json:"warnings"`
	Infos           int              `json:"infos"`
	Issues          []DataCheckIssue `json:"issues"`
}

// wallClock returns t's wall-clock reading as a UTC time, so timestamps stored
// with different offsets compare the way the billing queries compare them.
func wallClock(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

func dcHours(d time.Duration) string {
	h := d.Hours()
	if h >= 10 {
		return fmt.Sprintf("%.0f", h)
	}
	return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", h), "0"), ".")
}

func dcKwh(v float64) string { return fmt.Sprintf("%.1f", v) }

// dcMessage builds the German text of an issue (used in logs, auto-billing
// warnings and as UI fallback). Keep in sync with dataCheck.code.* in de.ts.
func dcMessage(code string, p map[string]string) string {
	switch code {
	case DCPeriodIncomplete:
		return fmt.Sprintf("Der Zeitraum ist noch nicht zu Ende. Daten gibt es erst bis %s, der Rest fehlt auf der Rechnung.", p["until"])
	case DCMeterNoData:
		return "Keine Messwerte im ganzen Zeitraum. Der Verbrauch dieses Zählers fehlt auf den Rechnungen."
	case DCMeterLateStart:
		return fmt.Sprintf("Die ersten Messwerte gibt es erst ab %s. Die Werte davor fehlen.", p["from"])
	case DCMeterEarlyEnd:
		return fmt.Sprintf("Die letzten Messwerte sind vom %s. Die Werte danach fehlen.", p["until"])
	case DCMeterGaps:
		return fmt.Sprintf("Lücken in den Messwerten: %s, zusammen %s Std. Grösste Lücke: %s bis %s. Der Verbrauch wird danach nachgeholt, die Solarverteilung in dieser Zeit stimmt aber nicht genau.", p["count"], p["hours"], p["from"], p["to"])
	case DCMeterSpike:
		return fmt.Sprintf("Unplausibel hoher Verbrauch: %s-mal, am stärksten am %s mit %s kWh (entspricht %s kW).", p["count"], p["at"], p["kwh"], p["kw"])
	case DCMeterBackwards:
		return fmt.Sprintf("Der Zählerstand ist %s-mal zurückgegangen, zuerst am %s. Zählerwechsel oder Messfehler?", p["count"], p["at"])
	case DCMeterNegative:
		return fmt.Sprintf("Messwerte mit negativem Verbrauch: %s.", p["count"])
	case DCMeterZero:
		return "Der Zähler liefert Werte, zeigt aber im ganzen Zeitraum keinen Verbrauch."
	case DCTenantNoMeter:
		return "Diesem Mieter ist kein Wohnungszähler zugeordnet. Die Rechnung enthält keinen Stromverbrauch."
	case DCChargerNoData:
		return "Keine Ladedaten im Zeitraum. Falls in dieser Zeit geladen wurde, fehlt es auf den Rechnungen."
	case DCChargerStale:
		return fmt.Sprintf("Die Ladestation liefert seit %s keine Daten mehr. Ladungen danach fehlen.", p["since"])
	case DCChargerUnassigned:
		return fmt.Sprintf("%s kWh wurden ohne RFID-Karte geladen und werden niemandem verrechnet.", p["kwh"])
	case DCChargerUnknownRFID:
		return fmt.Sprintf("Karte %s hat %s kWh geladen, gehört aber keinem Mieter. Die Energie wird niemandem verrechnet.", p["card"], p["kwh"])
	}
	return code
}

type dataChecker struct {
	bs     *BillingService
	start  time.Time // wall clock, inclusive
	end    time.Time // wall clock, exclusive (00:00 of the day after)
	cutoff time.Time // min(end, now): data cannot exist after this
	res    *DataCheckResult
	names  map[int]string
}

func (c *dataChecker) add(sev, code string, buildingID int, subject string, params map[string]string) {
	if params == nil {
		params = map[string]string{}
	}
	c.res.Issues = append(c.res.Issues, DataCheckIssue{
		Severity:     sev,
		Code:         code,
		BuildingID:   buildingID,
		BuildingName: c.buildingName(buildingID),
		Subject:      subject,
		Params:       params,
		Message:      dcMessage(code, params),
	})
	if sev == DataCheckWarning {
		c.res.Warnings++
	} else {
		c.res.Infos++
	}
}

func (c *dataChecker) buildingName(id int) string {
	if id == 0 {
		return ""
	}
	if n, ok := c.names[id]; ok {
		return n
	}
	var n string
	c.bs.db.QueryRow(`SELECT name FROM buildings WHERE id = ?`, id).Scan(&n)
	c.names[id] = n
	return n
}

// parseDataCheckTime reads a stored DATETIME (driver time or text) as wall clock.
func parseDataCheckTime(v sql.NullString) (time.Time, bool) {
	if !v.Valid || strings.TrimSpace(v.String) == "" {
		return time.Time{}, false
	}
	s := strings.TrimSpace(v.String)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return wallClock(t), true
		}
	}
	return time.Time{}, false
}

// CheckBillingData checks the data of a planned billing run. The parameters
// are the same as for GenerateBillsWithOptions. now is the current time.
func (bs *BillingService) CheckBillingData(buildingIDs, userIDs []int, startDate, endDate string, isVZEV bool, scope BillingScope, now time.Time) (*DataCheckResult, error) {
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return nil, fmt.Errorf("invalid start date: %v", err)
	}
	endDay, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return nil, fmt.Errorf("invalid end date: %v", err)
	}
	end := endDay.Add(24 * time.Hour)
	if !end.After(start) {
		return nil, fmt.Errorf("end date before start date")
	}

	c := &dataChecker{
		bs:    bs,
		start: start,
		end:   end,
		res: &DataCheckResult{
			PeriodStart: startDate,
			PeriodEnd:   endDate,
			Issues:      []DataCheckIssue{},
		},
		names: map[int]string{},
	}
	nowWall := wallClock(now)
	c.cutoff = end
	if nowWall.Before(end) {
		c.cutoff = nowWall
		until := nowWall
		if until.Before(start) {
			until = start
		}
		c.add(DataCheckWarning, DCPeriodIncomplete, 0, "", map[string]string{"until": until.Format(dcTimeLayout)})
	}
	if !c.cutoff.After(start) {
		// Period lies completely in the future — nothing else to check.
		return c.res, nil
	}

	// Which buildings hold the data: the selected buildings, or for a vZEV
	// complex its member buildings.
	var dataBuildings []int
	seen := map[int]bool{}
	for _, id := range buildingIDs {
		var isGroup bool
		var group string
		if err := bs.db.QueryRow(`SELECT COALESCE(is_group, 0), COALESCE(group_buildings, '') FROM buildings WHERE id = ?`, id).Scan(&isGroup, &group); err != nil {
			continue
		}
		members := []int{id}
		if isGroup {
			members = nil
			if group != "" {
				json.Unmarshal([]byte(group), &members)
			}
		}
		for _, m := range members {
			if !seen[m] {
				seen[m] = true
				dataBuildings = append(dataBuildings, m)
			}
		}
	}

	apartments := scope.Mode == "" || scope.Mode == BillingModeApartments || isVZEV

	if scope.includeMeters() && scope.Mode != BillingModeCharger {
		for _, b := range dataBuildings {
			c.checkMeters(b)
			if apartments {
				c.checkTenantsHaveMeters(b, userIDs)
			}
		}
	}
	if scope.includeChargers() {
		// RFID cards a tenant owns. In a vZEV complex tenants of every member
		// building count, otherwise only tenants of the charger's building.
		var complexCards map[string]bool
		if isVZEV {
			complexCards = c.knownCards(dataBuildings...)
		}
		for _, b := range dataBuildings {
			cards := complexCards
			if cards == nil {
				cards = c.knownCards(b)
			}
			c.checkChargers(b, scope, apartments, cards)
		}
	}

	// Warnings first, then by building and subject — stable for the UI.
	sort.SliceStable(c.res.Issues, func(i, j int) bool {
		a, b := c.res.Issues[i], c.res.Issues[j]
		if a.Severity != b.Severity {
			return a.Severity == DataCheckWarning
		}
		if a.BuildingName != b.BuildingName {
			return a.BuildingName < b.BuildingName
		}
		return a.Subject < b.Subject
	})

	log.Printf("[DATA-CHECK] %s to %s: %d meter(s), %d charger(s) checked, %d warning(s), %d note(s)",
		startDate, endDate, c.res.CheckedMeters, c.res.CheckedChargers, c.res.Warnings, c.res.Infos)
	return c.res, nil
}

// checkMeters checks every meter of the building that the billing reads.
func (c *dataChecker) checkMeters(buildingID int) {
	rows, err := c.bs.db.Query(`
		SELECT id, name, meter_type, COALESCE(is_active, 1), COALESCE(is_archived, 0),
		       replacement_date, replaced_by_meter_id
		FROM meters
		WHERE building_id = ?
		AND meter_type IN ('apartment_meter', 'solar_meter', 'battery_meter', 'total_meter')
		ORDER BY name
	`, buildingID)
	if err != nil {
		log.Printf("[DATA-CHECK] meters of building %d: %v", buildingID, err)
		return
	}
	type meterRow struct {
		id               int
		name, meterType  string
		active, archived bool
		replacementDate  sql.NullString
		replacedByID     sql.NullInt64
	}
	var meters []meterRow
	for rows.Next() {
		var m meterRow
		if err := rows.Scan(&m.id, &m.name, &m.meterType, &m.active, &m.archived, &m.replacementDate, &m.replacedByID); err != nil {
			log.Printf("[DATA-CHECK] scan meter: %v", err)
			continue
		}
		meters = append(meters, m)
	}
	rows.Close()

	// A replacement meter's replacement_date is stored on the OLD meter.
	replacedAt := map[int]time.Time{} // new meter id → time it took over
	for _, m := range meters {
		if rd, ok := parseDataCheckTime(m.replacementDate); ok && m.replacedByID.Valid {
			replacedAt[int(m.replacedByID.Int64)] = rd
		}
	}

	for _, m := range meters {
		from, to := c.start, c.cutoff
		if m.archived || !m.active {
			// An old meter only matters up to its replacement inside the period.
			rd, ok := parseDataCheckTime(m.replacementDate)
			if !ok || !rd.After(c.start) {
				continue
			}
			if rd.Before(to) {
				to = rd
			}
		}
		if t, ok := replacedAt[m.id]; ok && t.After(from) {
			from = t
		}
		if !to.After(from) {
			continue
		}
		c.res.CheckedMeters++
		c.checkMeter(buildingID, m.id, m.name, m.meterType, from, to)
	}
}

// checkMeter looks at one meter's readings in [from, to].
func (c *dataChecker) checkMeter(buildingID, meterID int, name, meterType string, from, to time.Time) {
	rows, err := c.bs.db.Query(`
		SELECT reading_time, power_kwh, COALESCE(consumption_kwh, 0)
		FROM meter_readings
		WHERE meter_id = ? AND reading_time >= ? AND reading_time <= ?
		ORDER BY reading_time ASC
	`, meterID, from, to)
	if err != nil {
		log.Printf("[DATA-CHECK] readings of meter %d: %v", meterID, err)
		return
	}
	defer rows.Close()

	var (
		n                 int
		first, prevT      time.Time
		prevPower         float64
		gapCount          int
		gapTotal, gapMax  time.Duration
		gapFrom, gapTo    time.Time
		spikeCount        int
		spikeKw, spikeKwh float64
		spikeAt           time.Time
		backCount         int
		backAt            time.Time
		negCount          int
		consumption       float64
	)
	for rows.Next() {
		var t time.Time
		var power, cons float64
		if err := rows.Scan(&t, &power, &cons); err != nil {
			continue
		}
		t = wallClock(t)
		consumption += cons
		if cons < 0 {
			negCount++
		}
		if n == 0 {
			first = t
		} else {
			d := t.Sub(prevT)
			if d >= dcGapMin {
				gapCount++
				gapTotal += d
				if d > gapMax {
					gapMax, gapFrom, gapTo = d, prevT, t
				}
			}
			if power < prevPower-dcBackwardsEpsilon {
				if backCount == 0 {
					backAt = t
				}
				backCount++
			}
			if meterType == "apartment_meter" && cons > 0 && d > 0 {
				kw := cons / d.Hours()
				if kw > dcApartmentMaxKW {
					spikeCount++
					if kw > spikeKw {
						spikeKw, spikeKwh, spikeAt = kw, cons, t
					}
				}
			}
		}
		prevT, prevPower = t, power
		n++
	}

	if n == 0 {
		c.add(DataCheckWarning, DCMeterNoData, buildingID, name, nil)
		return
	}
	if first.Sub(from) >= dcEdgeMin {
		c.add(DataCheckWarning, DCMeterLateStart, buildingID, name, map[string]string{"from": first.Format(dcTimeLayout)})
	}
	if to.Sub(prevT) >= dcEdgeMin {
		c.add(DataCheckWarning, DCMeterEarlyEnd, buildingID, name, map[string]string{"until": prevT.Format(dcTimeLayout)})
	}
	if gapCount > 0 {
		c.add(DataCheckWarning, DCMeterGaps, buildingID, name, map[string]string{
			"count": fmt.Sprint(gapCount),
			"hours": dcHours(gapTotal),
			"from":  gapFrom.Format(dcTimeLayout),
			"to":    gapTo.Format(dcTimeLayout),
		})
	}
	if spikeCount > 0 {
		c.add(DataCheckWarning, DCMeterSpike, buildingID, name, map[string]string{
			"count": fmt.Sprint(spikeCount),
			"at":    spikeAt.Format(dcTimeLayout),
			"kwh":   dcKwh(spikeKwh),
			"kw":    fmt.Sprintf("%.0f", spikeKw),
		})
	}
	if backCount > 0 {
		c.add(DataCheckWarning, DCMeterBackwards, buildingID, name, map[string]string{
			"count": fmt.Sprint(backCount),
			"at":    backAt.Format(dcTimeLayout),
		})
	}
	if negCount > 0 {
		c.add(DataCheckWarning, DCMeterNegative, buildingID, name, map[string]string{"count": fmt.Sprint(negCount)})
	}
	if meterType == "apartment_meter" && n > 1 && math.Abs(consumption) < 1e-9 && to.Sub(from) >= 24*time.Hour {
		c.add(DataCheckInfo, DCMeterZero, buildingID, name, nil)
	}
}

// checkTenantsHaveMeters reports billed tenants without an apartment meter.
func (c *dataChecker) checkTenantsHaveMeters(buildingID int, userIDs []int) {
	periods, err := c.bs.getUserPeriodsForBilling(buildingID, userIDs, c.start, c.end)
	if err != nil {
		return
	}
	for _, up := range periods {
		var count int
		c.bs.db.QueryRow(`
			SELECT COUNT(*) FROM meters
			WHERE user_id = ? AND meter_type = 'apartment_meter'
		`, up.UserID).Scan(&count)
		if count == 0 {
			name := strings.TrimSpace(up.FirstName + " " + up.LastName)
			c.add(DataCheckWarning, DCTenantNoMeter, buildingID, name, nil)
		}
	}
}

// checkChargers checks the chargers the run bills.
func (c *dataChecker) checkChargers(buildingID int, scope BillingScope, apartments bool, knownCards map[string]bool) {
	rows, err := c.bs.db.Query(`
		SELECT id, name, COALESCE(connection_type, ''), COALESCE(connection_config, '{}')
		FROM chargers
		WHERE building_id = ? AND is_active = 1
		ORDER BY name
	`, buildingID)
	if err != nil {
		log.Printf("[DATA-CHECK] chargers of building %d: %v", buildingID, err)
		return
	}
	type chargerRow struct {
		id                   int
		name, connType, conf string
	}
	var chargers []chargerRow
	for rows.Next() {
		var ch chargerRow
		if err := rows.Scan(&ch.id, &ch.name, &ch.connType, &ch.conf); err == nil {
			chargers = append(chargers, ch)
		}
	}
	rows.Close()

	for _, ch := range chargers {
		if scope.Mode == BillingModeCharger && scope.ChargerID != nil && *scope.ChargerID != ch.id {
			continue
		}
		c.res.CheckedChargers++

		var cfg map[string]interface{}
		json.Unmarshal([]byte(ch.conf), &cfg)
		idle := getConfigString(cfg, "state_idle", "50")
		modeNormal, modePriority := resolveModeMapping(ch.connType, cfg)

		srows, err := c.bs.db.Query(`
			SELECT COALESCE(user_id, ''), session_time, power_kwh, COALESCE(mode, ''), COALESCE(state, '')
			FROM charger_sessions
			WHERE charger_id = ? AND session_time >= ? AND session_time <= ?
			ORDER BY session_time ASC
		`, ch.id, c.start, c.cutoff)
		if err != nil {
			log.Printf("[DATA-CHECK] sessions of charger %d: %v", ch.id, err)
			continue
		}
		var readings []chargeReading
		for srows.Next() {
			var r chargeReading
			if err := srows.Scan(&r.UserID, &r.SessionTime, &r.PowerKwh, &r.Mode, &r.State); err == nil {
				r.SessionTime = wallClock(r.SessionTime)
				readings = append(readings, r)
			}
		}
		srows.Close()

		// Zaptec only stores finished sessions, so "no data" just means nobody charged.
		sessionBased := ch.connType == "zaptec_api"

		if len(readings) == 0 {
			sev := DataCheckWarning
			if sessionBased {
				sev = DataCheckInfo
			}
			c.add(sev, DCChargerNoData, buildingID, ch.name, nil)
			continue
		}
		if !sessionBased {
			last := readings[len(readings)-1].SessionTime
			if c.cutoff.Sub(last) >= dcChargerStaleMin {
				c.add(DataCheckWarning, DCChargerStale, buildingID, ch.name, map[string]string{"since": last.Format(dcTimeLayout)})
			}
		}

		// RFID billing: energy that no tenant card owns is billed to nobody.
		// E3/DC wallboxes bill from their own session history, so skip them.
		if !apartments || ch.connType == "e3dc_api" {
			continue
		}
		mapped := make([]chargeReading, len(readings))
		for i, r := range readings {
			u := strings.TrimSpace(r.UserID)
			if u == "" || strings.EqualFold(u, "unknown") {
				u = dcUnassignedCardKey
			}
			r.UserID = u
			mapped[i] = r
		}
		byCard := billableChargeByUser(mapped, idle, modeNormal, modePriority)
		var unknownCards []string
		for card := range byCard {
			unknownCards = append(unknownCards, card)
		}
		sort.Strings(unknownCards)
		for _, card := range unknownCards {
			cc := byCard[card]
			kwh := cc.normal + cc.priority
			if kwh < dcChargerMinKwh {
				continue
			}
			if card == dcUnassignedCardKey {
				c.add(DataCheckWarning, DCChargerUnassigned, buildingID, ch.name, map[string]string{"kwh": dcKwh(kwh)})
			} else if !knownCards[card] {
				c.add(DataCheckWarning, DCChargerUnknownRFID, buildingID, ch.name, map[string]string{"card": card, "kwh": dcKwh(kwh)})
			}
		}
	}
}

// knownCards returns every RFID card linked to a user of the buildings.
func (c *dataChecker) knownCards(buildingIDs ...int) map[string]bool {
	out := map[string]bool{}
	for _, b := range buildingIDs {
		rows, err := c.bs.db.Query(`SELECT COALESCE(charger_ids, '') FROM users WHERE building_id = ?`, b)
		if err != nil {
			continue
		}
		for rows.Next() {
			var ids string
			if rows.Scan(&ids) == nil {
				for _, card := range cleanRfidList(ids) {
					out[card] = true
				}
			}
		}
		rows.Close()
	}
	return out
}

// DataCheckSummary is a short German text of the warnings, for logs and the
// auto-billing result. Empty when there are no warnings.
func (r *DataCheckResult) DataCheckSummary() []string {
	if r == nil {
		return nil
	}
	var out []string
	for _, is := range r.Issues {
		if is.Severity != DataCheckWarning {
			continue
		}
		prefix := is.Subject
		if is.BuildingName != "" && prefix != "" {
			prefix = is.BuildingName + ", " + prefix
		} else if is.BuildingName != "" {
			prefix = is.BuildingName
		}
		if prefix != "" {
			out = append(out, "Datenprüfung: "+prefix+": "+is.Message)
		} else {
			out = append(out, "Datenprüfung: "+is.Message)
		}
	}
	return out
}
