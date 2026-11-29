package services

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// UserCostPreview is a running estimate of what one tenant would pay for the
// energy used so far in the period. It uses exactly the billing engine's
// allocation (solar split per 15-minute interval, charging per RFID/OCMF) and
// the prices valid in the period, but leaves out shared meters, custom items
// and VAT, so it is an estimate, never an invoice.
type UserCostPreview struct {
	UserID        int     `json:"user_id"`
	Name          string  `json:"name"`
	Apartment     string  `json:"apartment"`
	SolarKwh      float64 `json:"solar_kwh"`
	GridKwh       float64 `json:"grid_kwh"`
	BatteryKwh    float64 `json:"battery_kwh"`
	ChargingKwh   float64 `json:"charging_kwh"`
	EnergyCost    float64 `json:"energy_cost"`
	ChargingCost  float64 `json:"charging_cost"`
	TotalCost     float64 `json:"total_cost"`
	SolarSavings  float64 `json:"solar_savings"` // solar kWh × (grid price − solar price)
	SolarSharePct float64 `json:"solar_share_pct"`
}

// BuildingCostPreview groups the tenant estimates of one building.
type BuildingCostPreview struct {
	BuildingID   int               `json:"building_id"`
	BuildingName string            `json:"building_name"`
	PeriodStart  string            `json:"period_start"`
	PeriodEnd    string            `json:"period_end"`
	Currency     string            `json:"currency"`
	Users        []UserCostPreview `json:"users"`
	TotalCost    float64           `json:"total_cost"`
	SolarSavings float64           `json:"solar_savings"`
	Error        string            `json:"error,omitempty"`
	ComputedAt   time.Time         `json:"computed_at"`
}

type costPreviewCacheEntry struct {
	at   time.Time
	data BuildingCostPreview
}

var (
	costPreviewMu    sync.Mutex
	costPreviewCache = map[string]costPreviewCacheEntry{}
)

// costPreviewTTL keeps the Pi from re-running the month allocation on every
// dashboard refresh; meter data only changes every 15 minutes anyway.
const costPreviewTTL = 5 * time.Minute

// EstimateBuildingCosts returns the tenant cost estimate for one (non-group)
// building from start (inclusive) to end (exclusive). Results are cached for a
// few minutes.
func (bs *BillingService) EstimateBuildingCosts(buildingID int, start, end time.Time) BuildingCostPreview {
	key := fmt.Sprintf("%d|%s|%s", buildingID, start.Format("2006-01-02"), end.Format("2006-01-02"))
	costPreviewMu.Lock()
	if e, ok := costPreviewCache[key]; ok && time.Since(e.at) < costPreviewTTL {
		costPreviewMu.Unlock()
		return e.data
	}
	costPreviewMu.Unlock()

	res := bs.estimateBuildingCosts(buildingID, start, end)

	costPreviewMu.Lock()
	costPreviewCache[key] = costPreviewCacheEntry{at: time.Now(), data: res}
	costPreviewMu.Unlock()
	return res
}

func (bs *BillingService) estimateBuildingCosts(buildingID int, start, end time.Time) BuildingCostPreview {
	defer bs.zevScope()() // one meter-data read for all tenants
	res := BuildingCostPreview{
		BuildingID:  buildingID,
		PeriodStart: start.Format("2006-01-02"),
		PeriodEnd:   end.Add(-24 * time.Hour).Format("2006-01-02"),
		Currency:    "CHF",
		Users:       []UserCostPreview{},
		ComputedAt:  time.Now(),
	}
	bs.db.QueryRow("SELECT name FROM buildings WHERE id = ?", buildingID).Scan(&res.BuildingName)

	segments, err := bs.loadPriceSegments(buildingID, start, end)
	if err != nil || len(segments) == 0 {
		res.Error = "no_pricing"
		return res
	}
	res.Currency = segments[0].Settings.Currency
	if res.Currency == "" {
		res.Currency = "CHF"
	}

	userPeriods, err := bs.getUserPeriodsForBilling(buildingID, nil, start, end)
	if err != nil {
		res.Error = "no_users"
		return res
	}

	// Apartment labels (read once, before the per-user calculations).
	apartments := map[int]string{}
	if rows, err := bs.db.Query("SELECT id, COALESCE(apartment_unit, '') FROM users WHERE building_id = ?", buildingID); err == nil {
		for rows.Next() {
			var id int
			var apt string
			if rows.Scan(&id, &apt) == nil {
				apartments[id] = apt
			}
		}
		rows.Close()
	}

	for _, up := range userPeriods {
		if !up.BillingEnd.After(up.BillingStart) {
			continue
		}
		u := UserCostPreview{
			UserID:    up.UserID,
			Name:      strings.TrimSpace(up.FirstName + " " + up.LastName),
			Apartment: apartments[up.UserID],
		}
		for _, seg := range segments {
			segStart, segEnd, ok := clipToSegment(seg, up.BillingStart, up.BillingEnd)
			if !ok {
				continue
			}
			normal, solar, battery, _ := bs.calculateZEVConsumption(up.UserID, buildingID, segStart, segEnd)
			s := seg.Settings
			u.GridKwh += normal
			u.SolarKwh += solar
			u.BatteryKwh += battery
			u.EnergyCost += normal*s.NormalPowerPrice + solar*s.SolarPowerPrice + battery*s.BatteryPowerPrice
			if d := s.NormalPowerPrice - s.SolarPowerPrice; d > 0 {
				u.SolarSavings += solar * d
			}
		}
		if strings.TrimSpace(up.ChargerIDs) != "" {
			segs, _, _ := bs.computeCharging(buildingID, BillingModeApartments, up.ChargerIDs, 0, segments, up.BillingStart, up.BillingEnd)
			for _, cs := range segs {
				s := cs.seg.Settings
				u.ChargingKwh += cs.modeNormal + cs.modePriority + cs.splitSolar + cs.splitBattery + cs.splitGrid + cs.pvSolar + cs.pvBattery + cs.pvPriority
				u.ChargingCost += (cs.modeNormal+cs.splitSolar+cs.pvSolar)*s.CarChargingNormalPrice +
					(cs.modePriority+cs.splitGrid+cs.pvPriority)*s.CarChargingPriorityPrice +
					(cs.splitBattery+cs.pvBattery)*s.BatteryChargingPrice
			}
		}
		u.TotalCost = u.EnergyCost + u.ChargingCost
		if tot := u.GridKwh + u.SolarKwh + u.BatteryKwh; tot > 0 {
			u.SolarSharePct = u.SolarKwh / tot * 100
		}
		if u.TotalCost <= 0 && u.GridKwh+u.SolarKwh+u.BatteryKwh+u.ChargingKwh <= 0 && !up.IsActive {
			continue // former tenant with nothing in this period
		}
		res.TotalCost += u.TotalCost
		res.SolarSavings += u.SolarSavings
		res.Users = append(res.Users, u)
	}

	sort.Slice(res.Users, func(i, j int) bool { return res.Users[i].TotalCost > res.Users[j].TotalCost })
	return res
}
