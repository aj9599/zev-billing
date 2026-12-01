package services

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/aj9599/zev-billing/backend/models"
)

// generateVZEVBillsWithOptions handles virtual energy allocation with custom item selection
func (bs *BillingService) generateVZEVBillsWithOptions(complexID int, groupBuildingsJSON string, userIDs []int, start, end time.Time, segments []PriceSegment, customItemIDs []int, sharedMeterIDs *[]int) ([]models.Invoice, []SkippedBill, error) {
	log.Printf("\n=== vZEV BILLING START ===")
	log.Printf("Complex ID: %d, Period: %s to %s", complexID, start.Format("2006-01-02"), end.Format("2006-01-02"))

	// Parse group buildings
	var groupBuildings []int
	if groupBuildingsJSON != "" {
		if err := json.Unmarshal([]byte(groupBuildingsJSON), &groupBuildings); err != nil {
			return nil, nil, fmt.Errorf("failed to parse group buildings: %v", err)
		}
	}

	if len(groupBuildings) == 0 {
		return nil, nil, fmt.Errorf("no buildings in complex group")
	}

	log.Printf("Complex contains %d buildings: %v", len(groupBuildings), groupBuildings)

	// Get all user periods for all buildings in complex
	type UserInfo struct {
		UserID     int
		BuildingID int
		UserPeriod UserPeriod
	}

	allUsers := []UserInfo{}
	for _, buildingID := range groupBuildings {
		userPeriods, err := bs.getUserPeriodsForBilling(buildingID, userIDs, start, end)
		if err != nil {
			continue
		}

		for _, userPeriod := range userPeriods {
			allUsers = append(allUsers, UserInfo{
				UserID:     userPeriod.UserID,
				BuildingID: buildingID,
				UserPeriod: userPeriod,
			})
		}
	}

	log.Printf("Total users across complex: %d", len(allUsers))

	// Calculate vZEV energy distribution for each (user, price segment) pair so
	// a bill that spans a price change is priced correctly. Each segment is
	// clipped to the user's actual billing period.
	userSegmentResults := make(map[int][]vzevSegmentResult)

	for _, userInfo := range allUsers {
		for _, seg := range segments {
			segStart, segEnd, ok := clipToSegment(seg, userInfo.UserPeriod.BillingStart, userInfo.UserPeriod.BillingEnd)
			if !ok {
				continue
			}
			result, err := bs.calculateVZEVEnergyForUser(
				userInfo.UserID,
				userInfo.BuildingID,
				groupBuildings,
				segStart,
				segEnd,
			)
			if err != nil {
				log.Printf("ERROR: Failed to calculate vZEV energy for user %d (segment %s..%s): %v",
					userInfo.UserID, segStart.Format("2006-01-02"), segEnd.Format("2006-01-02"), err)
				continue
			}
			userSegmentResults[userInfo.UserID] = append(userSegmentResults[userInfo.UserID], vzevSegmentResult{
				Segment: PriceSegment{Start: segStart, End: segEnd, Settings: seg.Settings},
				Result:  result,
			})

			log.Printf("  User %d segment %s..%s: total=%.3f self=%.3f virtual=%.3f grid=%.3f",
				userInfo.UserID,
				segStart.Format("2006-01-02"), segEnd.Format("2006-01-02"),
				result.TotalConsumption, result.SelfConsumedSolar, result.VirtualPV, result.GridEnergy)
		}
	}

	// Generate invoices for each user
	invoices := []models.Invoice{}
	skipped := []SkippedBill{}

	for _, userInfo := range allUsers {
		segResults := userSegmentResults[userInfo.UserID]
		if len(segResults) == 0 {
			continue
		}

		invoice, err := bs.generateVZEVInvoiceWithOptions(
			userInfo.UserPeriod,
			userInfo.BuildingID,
			start,
			end,
			segResults,
			customItemIDs,
			sharedMeterIDs,
			groupBuildings,
		)

		if err != nil {
			log.Printf("ERROR: Failed to generate vZEV invoice for user %d: %v", userInfo.UserID, err)
			skipped = append(skipped, newSkippedBill(userInfo.UserPeriod, userInfo.BuildingID, err))
			continue
		}

		invoices = append(invoices, *invoice)
	}

	log.Printf("\n=== vZEV BILLING COMPLETE: %d invoices, %d skipped ===", len(invoices), len(skipped))
	return invoices, skipped, nil
}

// vzevSegmentResult pairs a price segment with the vZEV energy allocation
// computed for it. Used by generateVZEVInvoiceWithOptions to emit one set of
// cost line items per segment.
type vzevSegmentResult struct {
	Segment PriceSegment
	Result  *VZEVEnergyResult
}

// calculateVZEVEnergyForUser splits one tenant's consumption into own-building
// solar, own-building battery, solar from other buildings of the complex
// (virtual PV) and grid, interval by interval.
//
// Each building's pool is the same one ZEV billing uses (zevPoolFor): apartment
// meters, solar-split chargers and solar-priced split meters share the solar,
// battery charge/discharge is taken into account and the "total" split mode
// applies. Per 15-minute interval and building:
//
//	usable solar = production − battery charge
//	own solar    = min(usable solar, consumption)   → split by consumption share
//	own battery  = min(discharge, rest)              → split like in ZEV
//	surplus      = usable solar − own solar          → offered to the complex
//	deficit      = consumption − own solar − battery → may take virtual PV
//
// The complex's surplus covers at most the complex's deficit; each tenant gets
// a share proportional to their own remaining (grid) energy. So the solar given
// out never exceeds what was produced and not stored in a battery.
func (bs *BillingService) calculateVZEVEnergyForUser(userID, userBuildingID int, allBuildingsInComplex []int, start, end time.Time) (*VZEVEnergyResult, error) {
	log.Printf("    [vZEV] Calculating energy for user %d in building %d", userID, userBuildingID)

	pools := make(map[int]*zevPool, len(allBuildingsInComplex))
	for _, bid := range allBuildingsInComplex {
		if p := bs.zevPoolFor(bid, start, end); p != nil {
			pools[bid] = p
		}
	}

	result := &VZEVEnergyResult{}
	own := pools[userBuildingID]
	if own == nil {
		log.Printf("    [vZEV] No readings for building %d in this period", userBuildingID)
		return result, nil
	}
	mine := own.userCons[userID]

	intervalCount := 0
	for _, ts := range own.timestamps {
		userConsumption := mine[ts]
		if userConsumption <= 0 {
			continue
		}
		intervalCount++
		result.TotalConsumption += userConsumption

		// Surplus and deficit of every building of the complex in this interval.
		totalSurplus, totalDeficit := 0.0, 0.0
		for _, bid := range allBuildingsInComplex {
			p := pools[bid]
			if p == nil {
				continue
			}
			iv := p.intervals[ts]
			if iv == nil {
				continue
			}
			surplus, deficit := vzevBuildingBalance(iv)
			totalSurplus += surplus
			totalDeficit += deficit
		}

		// Own building first: solar → battery → rest, exactly like ZEV.
		iv := own.intervals[ts]
		var userSolar, userBattery, userRest float64
		if iv != nil {
			userSolar, userBattery, userRest = SplitSolarBatteryGrid(
				userConsumption, iv.BuildingConsumption, iv.SolarProduction,
				iv.BatteryCharge, iv.BatteryDischarge)
		} else {
			userRest = userConsumption
		}

		// Then a share of the complex's surplus, in proportion to what is left.
		userVirtualPV := 0.0
		if userRest > 0 && totalDeficit > 0 && totalSurplus > 0 {
			userVirtualPV = math.Min(totalSurplus, totalDeficit) * (userRest / totalDeficit)
			if userVirtualPV > userRest {
				userVirtualPV = userRest
			}
		}
		userGrid := userRest - userVirtualPV
		if userGrid < 0 {
			userGrid = 0
		}

		result.SelfConsumedSolar += userSolar
		result.Battery += userBattery
		result.VirtualPV += userVirtualPV
		result.GridEnergy += userGrid

		if intervalCount <= 5 {
			log.Printf("    [vZEV] %s: User %.3f kWh -> own solar %.3f, battery %.3f, virtual %.3f, grid %.3f",
				ts.Format("15:04"), userConsumption, userSolar, userBattery, userVirtualPV, userGrid)
		}
	}

	log.Printf("    [vZEV] Processed %d intervals", intervalCount)
	return result, nil
}

// vzevBuildingBalance returns what one building can give to the rest of the
// complex (solar left after its own consumption and battery charging) and what
// it still needs after its own solar and battery, for one interval.
func vzevBuildingBalance(iv *zevInterval) (surplus, deficit float64) {
	usable := iv.SolarProduction - iv.BatteryCharge
	if usable < 0 {
		usable = 0
	}
	ownSolar := math.Min(usable, iv.BuildingConsumption)
	surplus = usable - ownSolar
	rest := iv.BuildingConsumption - ownSolar
	if rest < 0 {
		rest = 0
	}
	deficit = rest - math.Min(iv.BatteryDischarge, rest)
	return surplus, deficit
}

// sortTimestamps sorts ascending. Was an O(n²) exchange sort: a yearly bill
// has ~35'000 intervals, i.e. ~600 million comparisons per tenant.
func sortTimestamps(timestamps []time.Time) {
	sort.Slice(timestamps, func(i, j int) bool { return timestamps[i].Before(timestamps[j]) })
}

// generateVZEVInvoiceWithOptions creates a vZEV invoice with custom item selection.
// segResults pairs each price segment with the vZEV energy allocation computed
// for that segment, so a bill that spans a price change is priced correctly.
// Shared meters, custom items, proration and the meter-reading summary line
// are computed once on the full user period; segResults[0].Segment.Settings
// provides the invoice currency.
func (bs *BillingService) generateVZEVInvoiceWithOptions(userPeriod UserPeriod, buildingID int, fullStart, fullEnd time.Time, segResults []vzevSegmentResult, customItemIDs []int, sharedMeterIDs *[]int, complexBuildings []int) (*models.Invoice, error) {
	if len(segResults) == 0 {
		return nil, fmt.Errorf("no vZEV segment results supplied")
	}
	primary := segResults[0].Segment.Settings
	multiSeg := len(segResults) > 1

	tr := GetTranslations(userPeriod.Language)

	invoiceYear := fullStart.Year()
	// Stored period_end is the inclusive last billed day (for display). Billing math uses the exclusive [fullStart, fullEnd) window.
	displayEnd := fullEnd.AddDate(0, 0, -1)
	timestamp := time.Now().Format("20060102150405")
	invoiceNumber := fmt.Sprintf("VZEV-%d-%d-%d-%s", invoiceYear, buildingID, userPeriod.UserID, timestamp)

	items := []models.InvoiceItem{}
	totalAmount := 0.0

	start := userPeriod.BillingStart
	end := userPeriod.BillingEnd

	// Add vZEV mode notice
	items = append(items, models.InvoiceItem{
		Description: tr.VZEVNotice,
		Quantity:    0,
		UnitPrice:   0,
		TotalPrice:  0,
		ItemType:    "vzev_notice",
	})

	// Add period notice if prorated
	if userPeriod.ProrationFactor < 1.0 {
		items = append(items, models.InvoiceItem{
			Description: fmt.Sprintf("⚠️ %s: %s to %s (%.1f%% of billing period)",
				tr.PartialPeriod,
				start.Format("02.01.2006"),
				end.Format("02.01.2006"),
				userPeriod.ProrationFactor*100),
			Quantity:   0,
			UnitPrice:  0,
			TotalPrice: 0,
			ItemType:   "proration_notice",
		})
	}

	items = append(items, models.InvoiceItem{
		Description: "",
		Quantity:    0,
		UnitPrice:   0,
		TotalPrice:  0,
		ItemType:    "separator",
	})

	// Meter reading info
	meterReadingFrom, meterReadingTo, meterName := bs.getMeterReadings(userPeriod.UserID, start, end)

	// Sum consumption across all segments for the meter-reading summary line.
	var totalConsumption float64
	for _, sr := range segResults {
		totalConsumption += sr.Result.TotalConsumption
	}

	items = append(items, models.InvoiceItem{
		Description: fmt.Sprintf("%s: %s", tr.ApartmentMeter, meterName),
		Quantity:    0,
		UnitPrice:   0,
		TotalPrice:  0,
		ItemType:    "meter_info",
	})

	items = append(items, models.InvoiceItem{
		Description: fmt.Sprintf("%s: %s-%s | %s: %.3f kWh | %s: %.3f kWh | %s: %.3f kWh",
			tr.Period, start.Format("02.01"), end.AddDate(0, 0, -1).Format("02.01"),
			tr.OldReading, meterReadingFrom,
			tr.NewReading, meterReadingTo,
			tr.Consumption, totalConsumption),
		Quantity:   totalConsumption,
		UnitPrice:  0,
		TotalPrice: 0,
		ItemType:   "meter_reading_compact",
	})

	items = append(items, models.InvoiceItem{
		Description: "",
		Quantity:    0,
		UnitPrice:   0,
		TotalPrice:  0,
		ItemType:    "separator",
	})

	// Energy breakdown with correct vZEV logic, emitted per price segment.
	items = append(items, models.InvoiceItem{
		Description: tr.VZEVBreakdown,
		Quantity:    0,
		UnitPrice:   0,
		TotalPrice:  0,
		ItemType:    "vzev_breakdown_header",
	})

	for _, sr := range segResults {
		suffix := segmentSuffix(sr.Segment, multiSeg)
		s := sr.Segment.Settings
		er := sr.Result

		// 1. Self-consumed solar (from own building)
		if er.SelfConsumedSolar > 0 {
			cost := er.SelfConsumedSolar * s.SolarPowerPrice
			totalAmount += cost
			items = append(items, models.InvoiceItem{
				Description: fmt.Sprintf("%s%s: %.3f kWh × %.3f %s/kWh",
					tr.VZEVOwnSolar, suffix, er.SelfConsumedSolar, s.SolarPowerPrice, s.Currency),
				Quantity:   er.SelfConsumedSolar,
				UnitPrice:  s.SolarPowerPrice,
				TotalPrice: cost,
				ItemType:   "vzev_self_solar",
			})
			log.Printf("  Self-Consumed Solar%s: %.3f kWh × %.3f = %.3f %s",
				suffix, er.SelfConsumedSolar, s.SolarPowerPrice, cost, s.Currency)
		}

		// 1b. Battery of the own building
		if er.Battery > 0 {
			cost := er.Battery * s.BatteryPowerPrice
			totalAmount += cost
			items = append(items, models.InvoiceItem{
				Description: fmt.Sprintf("%s%s: %.3f kWh × %.3f %s/kWh",
					tr.BatteryPower, suffix, er.Battery, s.BatteryPowerPrice, s.Currency),
				Quantity:   er.Battery,
				UnitPrice:  s.BatteryPowerPrice,
				TotalPrice: cost,
				ItemType:   "battery_power",
			})
			log.Printf("  Battery%s: %.3f kWh × %.3f = %.3f %s",
				suffix, er.Battery, s.BatteryPowerPrice, cost, s.Currency)
		}

		// 2. Virtual PV (from other buildings in vZEV)
		if er.VirtualPV > 0 {
			cost := er.VirtualPV * s.VZEVExportPrice
			totalAmount += cost
			items = append(items, models.InvoiceItem{
				Description: fmt.Sprintf("%s%s: %.3f kWh × %.3f %s/kWh",
					tr.VZEVVirtualPV, suffix, er.VirtualPV, s.VZEVExportPrice, s.Currency),
				Quantity:   er.VirtualPV,
				UnitPrice:  s.VZEVExportPrice,
				TotalPrice: cost,
				ItemType:   "vzev_virtual_pv",
			})
			log.Printf("  Virtual PV%s: %.3f kWh × %.3f = %.3f %s",
				suffix, er.VirtualPV, s.VZEVExportPrice, cost, s.Currency)
		}

		// 3. Grid energy
		if er.GridEnergy > 0 {
			cost := er.GridEnergy * s.NormalPowerPrice
			totalAmount += cost
			items = append(items, models.InvoiceItem{
				Description: fmt.Sprintf("%s%s: %.3f kWh × %.3f %s/kWh",
					tr.NormalPowerGrid, suffix, er.GridEnergy, s.NormalPowerPrice, s.Currency),
				Quantity:   er.GridEnergy,
				UnitPrice:  s.NormalPowerPrice,
				TotalPrice: cost,
				ItemType:   "normal_power",
			})
			log.Printf("  Grid Energy%s: %.3f kWh × %.3f = %.3f %s",
				suffix, er.GridEnergy, s.NormalPowerPrice, cost, s.Currency)
		}
	}

	// Car charging — mode-based and solar-split chargers handled together. The
	// tenant's RFID cards are looked up on the chargers of EVERY building of the
	// complex (a shared garage is often its own building). Each charger's solar
	// split uses its own building's pool (the vZEV virtual-PV sharing applies to
	// apartment energy, not to charger billing).
	if userPeriod.ChargerIDs != "" {
		segs := make([]PriceSegment, 0, len(segResults))
		var winStart, winEnd time.Time
		for _, sr := range segResults {
			segs = append(segs, sr.Segment)
			if winStart.IsZero() || sr.Segment.Start.Before(winStart) {
				winStart = sr.Segment.Start
			}
			if sr.Segment.End.After(winEnd) {
				winEnd = sr.Segment.End
			}
		}
		chargerBuildings := complexBuildings
		if len(chargerBuildings) == 0 {
			chargerBuildings = []int{buildingID}
		}
		var chargingSegs []chargingSeg
		var firstSessionOverall, lastSessionOverall time.Time
		counterReset := false
		for _, cb := range chargerBuildings {
			cs, fS, lS := bs.computeCharging(cb, BillingModeApartments, userPeriod.ChargerIDs, 0, segs, winStart, winEnd)
			chargingSegs = mergeChargingSegs(chargingSegs, cs)
			if !fS.IsZero() && (firstSessionOverall.IsZero() || fS.Before(firstSessionOverall)) {
				firstSessionOverall = fS
			}
			if lS.After(lastSessionOverall) {
				lastSessionOverall = lS
			}
			if bs.chargingCounterResetDetected(cb, BillingScope{Mode: BillingModeApartments}, userPeriod.ChargerIDs, winStart, winEnd) {
				counterReset = true
			}
		}
		totalAmount += appendChargingItems(&items, chargingSegs, firstSessionOverall, lastSessionOverall, multiSeg, tr, tr.CarCharging)
		if counterReset {
			items = append(items, models.InvoiceItem{Description: tr.ChargerCounterResetWarning, ItemType: "charging_warning"})
		}
	}

	// Shared meters and custom items (pro-rated)
	totalActiveUsers, _ := bs.countActiveUsers(buildingID)
	if totalActiveUsers == 0 {
		totalActiveUsers = 1
	}

	sharedMeterItems, sharedMeterCost, _ := bs.calculateSharedMeterCostsWithTranslations(
		buildingID, start, end, userPeriod.UserID, totalActiveUsers, tr, primary.Currency, userPeriod.ProrationFactor, primary, sharedMeterIDs,
	)
	if len(sharedMeterItems) > 0 {
		items = append(items, sharedMeterItems...)
		totalAmount += sharedMeterCost
	}

	// Custom items with frequency and occupancy proration
	customItems, customCost, _ := bs.getCustomLineItemsWithTranslations(buildingID, tr, userPeriod.ProrationFactor, fullStart, fullEnd, customItemIDs, totalAmount, primary.Currency)
	if len(customItems) > 0 {
		items = append(items, customItems...)
		totalAmount += customCost
	}

	// Resolve VAT (MwSt.) from the primary segment; gross becomes the stored total.
	netAmount, vatAmount, grossAmount := vatBreakdown(totalAmount, primary)
	totalAmount = grossAmount

	// SAFETY: never persist a 0.00 vZEV invoice (see generateUserInvoiceForPeriodWithOptionsAndScope).
	if grossAmount <= zeroBillEpsilon {
		return nil, fmt.Errorf("%s 0.00 invoice not created for %s %s: no billable consumption found for this period — check meter linkage, readings and pricing",
			primary.Currency, userPeriod.FirstName, userPeriod.LastName)
	}

	// Create invoice record (+ items) atomically; vZEV flag set.
	invoiceID, err := bs.insertInvoiceWithItems(
		invoiceNumber, userPeriod.UserID, buildingID,
		fullStart.Format("2006-01-02"), displayEnd.Format("2006-01-02"),
		totalAmount, netAmount, vatAmount, primary.VATRate, primary.VATIncluded, primary.Currency,
		true, items,
	)
	if err != nil {
		return nil, err
	}

	invoice := &models.Invoice{
		ID:            int(invoiceID),
		InvoiceNumber: invoiceNumber,
		UserID:        userPeriod.UserID,
		BuildingID:    buildingID,
		PeriodStart:   fullStart.Format("2006-01-02"),
		PeriodEnd:     displayEnd.Format("2006-01-02"),
		TotalAmount:   totalAmount,
		NetAmount:     netAmount,
		VATAmount:     vatAmount,
		VATRate:       primary.VATRate,
		VATIncluded:   primary.VATIncluded,
		Currency:      primary.Currency,
		Status:        "issued",
		IsVZEV:        true,
		Items:         items,
		GeneratedAt:   time.Now(),
	}

	return invoice, nil
}

// mergeChargingSegs adds the charging energy of b to a, segment by segment.
// Both come from computeCharging with the same price segments, so they line up
// by index; a nil a simply takes b.
func mergeChargingSegs(a, b []chargingSeg) []chargingSeg {
	if a == nil {
		return b
	}
	for i := range a {
		if i >= len(b) {
			break
		}
		a[i].modeNormal += b[i].modeNormal
		a[i].modePriority += b[i].modePriority
		a[i].splitSolar += b[i].splitSolar
		a[i].splitBattery += b[i].splitBattery
		a[i].splitGrid += b[i].splitGrid
		a[i].pvSolar += b[i].pvSolar
		a[i].pvBattery += b[i].pvBattery
		a[i].pvPriority += b[i].pvPriority
	}
	return a
}
