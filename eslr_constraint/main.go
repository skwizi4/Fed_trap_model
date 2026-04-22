// eslr_constraint/main.go
// Entry point for Module 2 — eSLR Reserve Floor.
//
// What it does:
//  1. Loads real G-SIB data from data/gsib_eslr.json (sourced from 10-K filings)
//  2. Per-bank: SLR buffer above minimum, TLE absorption capacity (worst-case)
//  3. System-level: dynamic reserve floor = Σ(G-SIB TLE) × 12%
//  4. Fetches live reserves (WRESBAL) + ON RRP (RRPONTSYD) from FRED
//  5. Writes results/eslr_results.json for scenario_engine
//
// Run: go run ./eslr_constraint/
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"fed_structural_trap/shared"
)

func main() {
	fmt.Println("=== eSLR Constraint Module — Module 2 ===")

	data, err := loadGSIBData("eslr_constraint/data/gsib_eslr.json")
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}

	// ── Fetch live liquidity data from FRED ───────────────────────────────────
	// We sum two Fed liability categories:
	//   WRESBAL  — bank reserves (commercial bank deposits at the Fed), $M → /1000 for $B
	//   RRPONTSYD — ON RRP (money market fund deposits at the Fed), already in $B
	//
	// Together these represent the total short-term liquidity the private sector
	// holds at the Fed. As ON RRP drains to zero, future QT hits reserves directly.
	apiKey := os.Getenv("FRED_API_KEY")
	client := shared.NewFREDClient(apiKey)

	reservesB := 0.0
	rrpB := 0.0

	reservesDP, err := client.FetchSeriesLatest("WRESBAL")
	if err != nil {
		fmt.Printf("  WARN: WRESBAL fetch failed (%v), reserves set to 0\n", err)
	} else {
		reservesB = reservesDP.Value / 1000.0 // millions → billions
		fmt.Printf("  Bank reserves (WRESBAL):   $%.1fB (%s)\n",
			reservesB, reservesDP.Date.Format("2006-01-02"))
	}

	rrpDP, err := client.FetchSeriesLatest("RRPONTSYD")
	if err != nil {
		fmt.Printf("  WARN: RRPONTSYD fetch failed (%v), ON RRP set to 0\n", err)
	} else {
		rrpB = rrpDP.Value // already in $B
		fmt.Printf("  ON RRP (RRPONTSYD):        $%.3fB (%s)\n",
			rrpB, rrpDP.Date.Format("2006-01-02"))
	}

	// Total liquidity held at Fed by private sector
	totalLiquidityB := reservesB + rrpB
	fmt.Printf("  Total Fed liabilities:     $%.1fB  (reserves + ON RRP)\n", totalLiquidityB)

	// ── Per-bank analysis ──────────────────────────────────────────────────────
	bankResults := AnalyseBanks(data)
	totalTLE := TotalGSIBTLE(data)

	fmt.Printf("\n%-18s  %5s  %6s  %8s  %10s  %10s\n",
		"Bank", "SLR%", "Buf pp", "Tier1 $B", "TLE $B", "TLECap $B")
	fmt.Println("─────────────────────────────────────────────────────────────────────")
	for _, r := range bankResults {
		fmt.Printf("%-18s  %5.2f  %6.2f  %8.1f  %10.1f  %10.1f\n",
			r.Bank, r.SLRPct, r.BufferPP, r.Tier1B, r.TlEB, r.TLECapacityB)
	}
	fmt.Printf("  %-16s  %5s  %6s  %8s  %10.1f\n",
		"SYSTEM TOTAL", "–", "–", "–", totalTLE)

	// ── Dynamic reserve floor (12% of total G-SIB TLE) ────────────────────────
	floorLow, floorMid, floorHigh := SystemReserveFloor(data)

	fmt.Printf("\n── System Reserve Floor (dynamic: Σ TLE × 12%%) ────────────\n")
	fmt.Printf("  Total G-SIB TLE:    $%.0fB\n", totalTLE)
	fmt.Printf("  Floor threshold:    12%% of TLE  (SRF-adjusted consensus)\n")
	fmt.Printf("  Floor LOW:  $%.0fB  (mid − $200B)\n", floorLow)
	fmt.Printf("  Floor MID:  $%.0fB  (used in model)\n", floorMid)
	fmt.Printf("  Floor HIGH: $%.0fB  (mid + $200B)\n", floorHigh)

	// Compare live reserves (not total liquidity) to the floor —
	// only bank reserves count toward the SLR eSLR constraint.
	if reservesB > 0 {
		margin := reservesB - floorMid
		fmt.Printf("\n  Live bank reserves:  $%.1fB (WRESBAL)\n", reservesB)
		fmt.Printf("  ON RRP buffer:       $%.3fB (RRPONTSYD, draining)\n", rrpB)
		fmt.Printf("  vs floor mid:        %+.1fB", margin)
		if margin < 0 {
			fmt.Printf("  ← BELOW FLOOR — REPO STRESS ZONE\n")
		} else if margin < 200 {
			fmt.Printf("  ← WARNING: thin margin (<$200B)\n")
		} else {
			fmt.Printf("  ← margin adequate\n")
		}
	}

	// ── Write outputs ──────────────────────────────────────────────────────────
	type Output struct {
		ReserveFloorLowB  float64      `json:"reserve_floor_low_b"`
		ReserveFloorHighB float64      `json:"reserve_floor_high_b"`
		ReserveFloorMidB  float64      `json:"reserve_floor_mid_b"`
		TotalGSIBTleB     float64      `json:"total_gsib_tle_b"`
		FloorThresholdPct float64      `json:"floor_threshold_pct"` // 12%
		LiveReservesB     float64      `json:"live_reserves_b"`
		LiveOnRRPB        float64      `json:"live_onrrp_b"`
		TotalLiquidityB   float64      `json:"total_liquidity_b"`
		MarginVsFloorB    float64      `json:"margin_vs_floor_mid_b"`
		Banks             []SLRResult  `json:"banks"`
		FloorCurve        [][2]float64 `json:"floor_curve_bs_vs_floor"`
	}

	margin := reservesB - floorMid
	if reservesB == 0 {
		margin = 0
	}
	out := Output{
		ReserveFloorLowB:  floorLow,
		ReserveFloorHighB: floorHigh,
		ReserveFloorMidB:  floorMid,
		TotalGSIBTleB:     totalTLE,
		FloorThresholdPct: 12.0,
		LiveReservesB:     reservesB,
		LiveOnRRPB:        rrpB,
		TotalLiquidityB:   totalLiquidityB,
		MarginVsFloorB:    margin,
		Banks:             bankResults,
		FloorCurve:        ReserveFloorCurve(floorMid),
	}

	if err := os.MkdirAll("results", 0755); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR mkdir: %v\n", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile("results/eslr_results.json", b, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR write: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("\n  Wrote results/eslr_results.json")
}
