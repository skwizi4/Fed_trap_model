// soma_carry/main.go
// Entry point for Module 1 — SOMA Carry Engine.
//
// What it does:
//   1. Pulls live data from FRED (WSHOTSL, WSHOMCB, WRESBAL, IORB, RRPONTSYD, RRPONTSYOFFR)
//   2. Builds a Snapshot of current Fed balance sheet
//   3. Calculates current NetCarry and BreakevenIORB (including $10B opex)
//   4. Projects DeferredAsset forward under three IORB scenarios
//   5. Writes results/soma_carry_results.json for the scenario_engine
//
// Run: go run ./soma_carry/
// Env: FRED_API_KEY
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"fed_structural_trap/shared"
)

// FRED series IDs used in this module.
// Units: WSHOTSL / WSHOMCB / WRESBAL are in MILLIONS → divide by 1000 to get $B.
// RRPONTSYD is already in BILLIONS. IORB / RRPONTSYOFFR are in percent.
const (
	seriesIORB         = "IORB"         // IORB rate, daily, %
	seriesRRPONTSYD    = "RRPONTSYD"    // ON RRP balance, daily, $B (already billions)
	seriesRRPONTSYOFFR = "RRPONTSYOFFR" // ON RRP offering rate, daily, %
	seriesWSHOTSL      = "WSHOTSL"      // SOMA Treasuries held outright, weekly, $M → /1000
	seriesWSHOMCB      = "WSHOMCB"      // SOMA MBS held outright, weekly, $M → /1000
	seriesWRESBAL      = "WRESBAL"      // Reserve balances w/ Fed (weekly avg), $M → /1000
)

// SOMASummary is written to JSON for the scenario engine and chart script.
type SOMASummary struct {
	AsOf              string  `json:"as_of"`
	SOMABalanceB      float64 `json:"soma_balance_b"`
	ReservesB         float64 `json:"reserves_b"`
	IONRBRate         float64 `json:"iorb_rate_pct"`
	ONRRPBalanceB     float64 `json:"onrrp_balance_b"`
	ONRRPRate         float64 `json:"onrrp_rate_pct"`
	NetCarryAnnualB   float64 `json:"net_carry_annual_b"`
	BreakevenIORBPct  float64 `json:"breakeven_iorb_pct"`
	DeferredAssetB    float64 `json:"deferred_asset_seed_b"`
	SOMAWeightedYield float64 `json:"soma_weighted_yield_pct"`
	OperatingExpenses float64 `json:"operating_expenses_b"`
}

// ScenarioResult holds a projected deferred asset path under one IORB assumption.
type ScenarioResult struct {
	Label    string             `json:"label"`
	IONRBPct float64            `json:"iorb_pct"`
	Points   []shared.DataPoint `json:"points"`
}

func main() {
	apiKey := os.Getenv("FRED_API_KEY")
	client := shared.NewFREDClient(apiKey)

	fmt.Println("=== SOMA Carry Engine — Module 1 ===")
	fmt.Printf("FRED API key: %s\n\n", keyStatus(apiKey))

	// ── 1. Fetch live data ──────────────────────────────────────────────────
	fmt.Println("Fetching FRED series...")

	somaT, err := fetchLatest(client, seriesWSHOTSL, "SOMA Treasuries")
	if err != nil {
		fatal(err)
	}
	somaMBS, err := fetchLatest(client, seriesWSHOMCB, "SOMA MBS")
	if err != nil {
		fatal(err)
	}
	reserves, err := fetchLatest(client, seriesWRESBAL, "Reserve balances")
	if err != nil {
		fatal(err)
	}
	iorb, err := fetchLatest(client, seriesIORB, "IORB rate")
	if err != nil {
		fatal(err)
	}
	onrrpBal, err := fetchLatest(client, seriesRRPONTSYD, "ON RRP balance")
	if err != nil {
		fatal(err)
	}
	onrrpRate, err := fetchLatest(client, seriesRRPONTSYOFFR, "ON RRP rate")
	if err != nil {
		fatal(err)
	}

	// ── 2. Build snapshot ───────────────────────────────────────────────────
	// WSHOTSL, WSHOMCB, WRESBAL are in $M → divide by 1000 for $B.
	// RRPONTSYD is already in $B.
	snap := Snapshot{
		Date:         iorb.Date,
		SOMABalance:  (somaT.Value + somaMBS.Value) / 1000.0,
		Reserves:     reserves.Value / 1000.0,
		IONRBRate:    iorb.Value,
		ONRRPBalance: onrrpBal.Value, // already in $B
		ONRRPRate:    onrrpRate.Value,
	}

	// ── 3. Core calculations ────────────────────────────────────────────────
	netCarry := NetCarryAnnual(snap)
	breakeven := BreakevenIORB(snap)

	summary := SOMASummary{
		AsOf:              snap.Date.Format("2006-01-02"),
		SOMABalanceB:      snap.SOMABalance,
		ReservesB:         snap.Reserves,
		IONRBRate:         snap.IONRBRate,
		ONRRPBalanceB:     snap.ONRRPBalance,
		ONRRPRate:         snap.ONRRPRate,
		NetCarryAnnualB:   netCarry,
		BreakevenIORBPct:  breakeven,
		DeferredAssetB:    DeferredAssetSeedQ4_2025,
		SOMAWeightedYield: SOMAWeightedYield * 100,
		OperatingExpenses: OperatingExpensesB,
	}

	printSummary(summary)

	// ── 4. Scenario projection (12-month forward, monthly steps) ────────────
	// Base: current IORB; Bear: +1pp; Bull: −1pp (symmetric around live rate)
	scenarios := projectScenarios(snap)

	// ── 5. Write outputs ────────────────────────────────────────────────────
	if err := os.MkdirAll("results", 0755); err != nil {
		fatal(err)
	}

	writeJSON("results/soma_carry_results.json", summary)
	writeJSON("results/soma_carry_scenarios.json", scenarios)

	fmt.Println("\nOutputs written to results/")
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func fetchLatest(c *shared.FREDClient, id, label string) (shared.DataPoint, error) {
	dp, err := c.FetchSeriesLatest(id)
	if err != nil {
		return shared.DataPoint{}, fmt.Errorf("series %s (%s): %w", id, label, err)
	}
	fmt.Printf("  %-20s %-12s  %.3f\n", label, dp.Date.Format("2006-01-02"), dp.Value)
	return dp, nil
}

func printSummary(s SOMASummary) {
	fmt.Println("\n── SOMA Carry Summary ──────────────────────────────────")
	fmt.Printf("  As of:               %s\n", s.AsOf)
	fmt.Printf("  SOMA Balance:        $%.1fB\n", s.SOMABalanceB)
	fmt.Printf("  Reserves:            $%.1fB\n", s.ReservesB)
	fmt.Printf("  IORB:                %.2f%%\n", s.IONRBRate)
	fmt.Printf("  ON RRP Balance:      $%.1fB\n", s.ONRRPBalanceB)
	fmt.Printf("  ON RRP Rate:         %.2f%%\n", s.ONRRPRate)
	fmt.Println("─────────────────────────────────────────────────────────")
	fmt.Printf("  SOMA Weighted Yield: %.2f%% (2025 Fed annual financials)\n", s.SOMAWeightedYield)
	fmt.Printf("  Operating Expenses:  $%.1fB/yr (Fed 2025 annual report)\n", s.OperatingExpenses)
	fmt.Printf("  SOMA income:         $%.1fB/yr\n", s.SOMAWeightedYield/100*s.SOMABalanceB)
	fmt.Printf("  Reserve cost:        $%.1fB/yr\n", s.IONRBRate/100*s.ReservesB)
	fmt.Printf("  Net Carry (annual):  $%.1fB/yr", s.NetCarryAnnualB)
	if s.NetCarryAnnualB < 0 {
		fmt.Printf("  ← FED IS LOSING MONEY\n")
	} else {
		fmt.Printf("  ← Fed profitable at current rates\n")
	}
	fmt.Printf("  Breakeven IORB:      %.2f%%\n", s.BreakevenIORBPct)
	fmt.Printf("  Deferred Asset:      $%.1fB (year-end 2025 estimate)\n", s.DeferredAssetB)
	fmt.Println("─────────────────────────────────────────────────────────")
}

// projectScenarios runs 12-month monthly projection of Deferred Asset under
// three IORB paths anchored to the LIVE current IORB from FRED:
//
//	Bear  = current IORB + 1.00pp (rates back up)
//	Base  = current IORB          (no change)
//	Bull  = current IORB - 1.00pp (continued cuts)
func projectScenarios(snap Snapshot) []ScenarioResult {
	liveIORB := snap.IONRBRate
	iorbPaths := []struct {
		label string
		iorb  float64
	}{
		{fmt.Sprintf("Bear (IORB +1pp → %.2f%%)", liveIORB+1.0), liveIORB + 1.0},
		{fmt.Sprintf("Base (IORB unchanged → %.2f%%)", liveIORB), liveIORB},
		{fmt.Sprintf("Bull (IORB -1pp → %.2f%%)", liveIORB-1.0), liveIORB - 1.0},
	}

	results := make([]ScenarioResult, 0, len(iorbPaths))
	start := time.Now()

	for _, path := range iorbPaths {
		monthlyCarry := make([]shared.DataPoint, 12)
		for m := 0; m < 12; m++ {
			s := snap
			s.IONRBRate = path.iorb
			s.Date = start.AddDate(0, m+1, 0)
			monthlyCarry[m] = shared.DataPoint{
				Date:  s.Date,
				Value: NetCarryAnnual(s),
			}
		}
		projected := DeferredAssetTimeSeries(monthlyCarry)
		results = append(results, ScenarioResult{
			Label:    path.label,
			IONRBPct: path.iorb,
			Points:   projected,
		})
	}
	return results
}

func writeJSON(path string, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fatal(err)
	}
	if err := os.WriteFile(path, b, 0644); err != nil {
		fatal(err)
	}
	fmt.Printf("  Wrote %s\n", path)
}

func keyStatus(k string) string {
	if k == "" {
		return "not set (public endpoints only)"
	}
	return "set (" + k[:4] + "...)"
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
	os.Exit(1)
}
