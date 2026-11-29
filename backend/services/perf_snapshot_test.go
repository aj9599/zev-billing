//go:build perf

// Billing regression snapshot for performance work: runs the billing engine on
// a copy of the generated perf database (see handlers/perf_bench_test.go) and
// writes every amount to a JSON file. Run before and after a change and diff:
//
//	ZEV_PERF_DB=/tmp/perf.db ZEV_SNAPSHOT=/tmp/before.json go test -tags perf -run TestPerfBillingSnapshot ./services
package services

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"testing"
	"time"

	"github.com/aj9599/zev-billing/backend/database"
)

func TestPerfBillingSnapshot(t *testing.T) {
	src := os.Getenv("ZEV_PERF_DB")
	out := os.Getenv("ZEV_SNAPSHOT")
	if src == "" || out == "" {
		t.Skip("ZEV_PERF_DB and ZEV_SNAPSHOT required")
	}
	dst := t.TempDir() + "/snap.db"
	copyFile(t, src, dst)
	if _, err := os.Stat(src + "-wal"); err == nil {
		copyFile(t, src+"-wal", dst+"-wal")
	}
	db, err := database.InitDB(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	// Solar-split charger + total split mode on building 1 exercise the
	// charger pool and the "total" denominator paths.
	db.Exec(`UPDATE billing_settings SET solar_split_mode = 'total' WHERE building_id = 1`)

	bs := NewBillingService(db)
	snap := map[string]interface{}{}
	timed := func(name string, f func() interface{}) {
		s := time.Now()
		snap[name] = f()
		t.Logf("%-40s %8.1f ms", name, float64(time.Since(s).Microseconds())/1000)
	}

	loc := time.Local
	periods := [][2]time.Time{
		{time.Date(2026, 10, 1, 0, 0, 0, 0, loc), time.Date(2026, 11, 1, 0, 0, 0, 0, loc)},
		{time.Date(2026, 3, 1, 0, 0, 0, 0, loc), time.Date(2026, 4, 1, 0, 0, 0, 0, loc)}, // DST switch
		{time.Date(2025, 1, 1, 0, 0, 0, 0, loc), time.Date(2026, 1, 1, 0, 0, 0, 0, loc)},
	}
	for _, p := range periods {
		for _, b := range []int{1, 2} {
			for u := 1; u <= 9; u++ {
				name := fmt.Sprintf("zev b%d u%d %s", b, u, p[0].Format("2006-01"))
				pp := p
				bb, uu := b, u
				timed(name, func() interface{} {
					n, s, bat, tot := bs.calculateZEVConsumption(uu, bb, pp[0], pp[1])
					return []float64{n, s, bat, tot}
				})
			}
			name := fmt.Sprintf("estimate b%d %s", b, p[0].Format("2006-01"))
			pp, bb := p, b
			timed(name, func() interface{} {
				r := bs.estimateBuildingCosts(bb, pp[0], pp[1])
				r.ComputedAt = time.Time{}
				return r
			})
		}
	}
	for _, vz := range []bool{false, true} {
		for _, pr := range [][2]string{{"2026-10-01", "2026-10-31"}, {"2025-01-01", "2025-12-31"}} {
			name := fmt.Sprintf("bills vzev=%v %s", vz, pr[0])
			vv, ppr := vz, pr
			timed(name, func() interface{} {
				inv, skipped, err := bs.GenerateBillsWithOptions([]int{1, 2}, nil, ppr[0], ppr[1], vv, nil, BillingScope{})
				type item struct {
					D          string
					Q, U, T    float64
				}
				type row struct {
					User, Building int
					Total, Net     float64
					Items          []item
				}
				var rows []row
				for _, i := range inv {
					r := row{User: i.UserID, Building: i.BuildingID, Total: i.TotalAmount, Net: i.NetAmount}
					for _, it := range i.Items {
						r.Items = append(r.Items, item{it.Description, it.Quantity, it.UnitPrice, it.TotalPrice})
					}
					rows = append(rows, r)
				}
				return map[string]interface{}{"invoices": rows, "skipped": skipped, "err": fmt.Sprint(err)}
			})
			db.Exec(`DELETE FROM invoice_items`)
			db.Exec(`DELETE FROM invoices`)
		}
	}
	b, _ := json.MarshalIndent(snap, "", " ")
	if err := os.WriteFile(out, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, src, dst string) {
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	o, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if _, err := io.Copy(o, in); err != nil {
		t.Fatal(err)
	}
}
