package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/aj9599/zev-billing/backend/services"
)

// GetCostPreview returns, per building, what each tenant would pay for the
// energy used so far this month (or today), using the billing engine's own
// solar allocation and current prices. Shared meters, custom items and VAT are
// not included. Query: building_id (0 = all buildings), period = month | today.
func (h *DashboardHandler) GetCostPreview(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("PANIC in GetCostPreview: %v", rec)
			http.Error(w, "Internal server error", http.StatusInternalServerError)
		}
	}()

	buildingID, _ := strconv.Atoi(r.URL.Query().Get("building_id"))
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	if r.URL.Query().Get("period") == "today" {
		start = today
	}
	end := today.AddDate(0, 0, 1) // exclusive: 00:00 of tomorrow

	var ids []int
	if buildingID > 0 {
		ids = []int{buildingID}
	} else {
		rows, err := h.db.QueryContext(r.Context(), `SELECT id FROM buildings WHERE COALESCE(is_group, 0) = 0 ORDER BY name`)
		if err != nil {
			http.Error(w, "Failed to query buildings", http.StatusInternalServerError)
			return
		}
		for rows.Next() {
			var id int
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
	}

	bs := services.NewBillingService(h.db)
	out := []services.BuildingCostPreview{}
	for _, id := range ids {
		p := bs.EstimateBuildingCosts(id, start, end)
		if buildingID == 0 && p.Error != "" {
			continue // overview: hide buildings without prices or tenants
		}
		out = append(out, p)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
