// fiscal_sustainability/main.go
// Entry point for Module 3 — Fiscal Sustainability.
//
// What it does:
//   1. Fetches 3 live FRED series: DGS10, A191RL1Q225SBEA, GFDEGDQ188S
//   2. Computes r−g, stability threshold, exceedance
//   3. Runs three 10-year Debt/GDP projections with exponential rate reset
//   4. Computes sustainability boundary curve (term-premium model)
//   5. Writes results/fiscal_results.json for scenario_engine + chart
//
// Run: go run ./fiscal_sustainability/
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"fed_structural_trap/shared"
)

func main() {
	fmt.Println("=== Fiscal Sustainability Module — Module 3 ===")
	fmt.Println()

	apiKey := os.Getenv("FRED_API_KEY")
	client := shared.NewFREDClient(apiKey)

	// ── 1. Fetch live FRED data ───────────────────────────────────────────────
	fmt.Println("Fetching FRED series...")

	// 10Y Treasury yield — current market rate used as scenario terminal anchor
	dgs10, err := client.FetchSeriesLatest(SeriesDGS10)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  WARN: DGS10 fetch failed (%v), using fallback 4.30%%\n", err)
		dgs10.Value = 4.30
	} else {
		fmt.Printf("  10Y Treasury yield:   %.2f%% (%s)\n", dgs10.Value, dgs10.Date.Format("2006-01-02"))
	}

	// Federal Debt/GDP — FRED returns as percent (e.g. 122.5), divide by 100
	debtGDP := FallbackDebtGDP
	debtGDPPts, err := client.FetchSeriesLatest(SeriesDebtGDP)
	if err != nil {
		fmt.Printf("  WARN: Debt/GDP fetch failed (%v), using %.1f%%\n", err, FallbackDebtGDP*100)
	} else {
		debtGDP = debtGDPPts.Value / 100.0
		fmt.Printf("  Federal Debt/GDP:     %.1f%% (%s)\n",
			debtGDPPts.Value, debtGDPPts.Date.Format("2006-01-02"))
	}

	// Real GDP growth — A191RL1Q225SBEA is SAAR quarterly, already in %.
	//
	// CRITICAL: Do NOT use FetchSeriesLatest here. A single quarterly reading
	// can be dominated by transitory shocks (e.g. Q1 2026 ≈ +0.5% due to
	// tariff-driven import front-loading). Using one quarter as the structural
	// growth assumption for a 10-year projection is methodologically wrong.
	//
	// CBO and Fed staff use a 4-quarter (1-year) trailing average to smooth
	// cyclical noise and approximate trend growth. We do the same.
	realGrowth := FallbackRealGrowth
	realGDPPts, err := client.FetchSeries(SeriesRealGDP)
	if err != nil {
		fmt.Printf("  WARN: Real GDP fetch failed (%v), using structural fallback %.1f%%\n",
			err, FallbackRealGrowth*100)
	} else if len(realGDPPts) == 0 {
		fmt.Printf("  WARN: Real GDP series empty, using structural fallback %.1f%%\n",
			FallbackRealGrowth*100)
	} else {
		// Take last 4 quarters and average → 1-year trailing average
		pts := realGDPPts
		if len(pts) > 4 {
			pts = pts[len(pts)-4:]
		}
		avg, _ := shared.AverageValue(pts)
		realGrowth = avg / 100.0
		latest := realGDPPts[len(realGDPPts)-1]
		fmt.Printf("  Real GDP growth:      %.2f%% (4Q trailing avg; latest quarter %.2f%% on %s)\n",
			realGrowth*100, latest.Value, latest.Date.Format("2006-01-02"))
	}

	// Primary balance: not available as a FRED series → use CBO FY2025 estimate.
	// PRIMARY balance = total deficit minus net interest payments.
	// Total unified deficit ≈ −6% GDP; net interest ≈ −3% GDP → primary ≈ −3%.
	primaryBalanceGDP := FallbackPrimaryBalanceGDP
	fmt.Printf("  Primary balance/GDP:  %.1f%% (CBO FY2025, ex-interest)\n", primaryBalanceGDP*100)

	// ── 2. Core snapshot calculations ────────────────────────────────────────
	// These use the LIVE DGS10 as r for the current-state snapshot (waterfall
	// chart on the right). The multi-year projections use the rate-reset model.
	r := dgs10.Value / 100.0
	inflation := FallbackInflation
	g := realGrowth + inflation // nominal growth = real (4Q avg) + PCE inflation
	rg := RMinusG(r, g)
	threshold := StabilityThreshold(primaryBalanceGDP, debtGDP)
	exceedance := rg - threshold
	annualDebtGDPChange := DebtGDPChange(rg, g, debtGDP, primaryBalanceGDP)

	fmt.Println("\n── Fiscal Sustainability Snapshot (live DGS10) ──────────")
	fmt.Printf("  10Y yield (r):        %.2f%%  [FRED: DGS10 — market rate]\n", r*100)
	fmt.Printf("  Real growth (4Q avg): %.2f%%  [FRED: A191RL1Q225SBEA]\n", realGrowth*100)
	fmt.Printf("  Inflation (PCE):      %.2f%%  [constant: Fed target trend]\n", inflation*100)
	fmt.Printf("  Nominal growth (g):   %.2f%%  (%.1f%% + %.1f%%)\n",
		g*100, realGrowth*100, inflation*100)
	fmt.Printf("  r − g (live):         %+.2f%%\n", rg*100)
	fmt.Printf("  Primary Balance/GDP:  %.1f%%  (CBO FY2025, ex-interest)\n", primaryBalanceGDP*100)
	fmt.Printf("  Debt/GDP:             %.1f%%  [FRED: GFDEGDQ188S]\n", debtGDP*100)
	fmt.Println("─────────────────────────────────────────────────────────")
	fmt.Printf("  Stability threshold:  r−g < %.2f%%\n", threshold*100)
	fmt.Printf("  Exceedance:           %+.2f pp", exceedance*100)
	if exceedance > 0 {
		fmt.Printf("  ← DIVERGING (r−g too high by %.2f pp)\n", exceedance*100)
	} else {
		fmt.Printf("  ← stable\n")
	}
	fmt.Printf("  Annual Δ(D/GDP):      %+.2f pp/yr  [instantaneous, live DGS10]\n",
		annualDebtGDPChange*100)

	// ── 3. Rate-reset model info ──────────────────────────────────────────────
	convergenceYrs := YearsTo95Pct(r) // years for blended avg to reach 95% of gap to DGS10
	fmt.Println("\n── Rate Reset Model (exponential convergence) ───────────")
	fmt.Printf("  Initial blended avg:  %.2f%%  (TreasuryDirect weighted avg)\n", RateResetInitial*100)
	fmt.Printf("  Rollover fraction:    %.0f%%/yr  (~17%% of debt matures annually)\n",
		RolloverFraction*100)
	fmt.Printf("  Convergence to DGS10: ~%d years to 95%% of gap\n", convergenceYrs)
	fmt.Printf("  Growth correlation:   ±%.1fpp per ±1pp rate scenario\n", GrowthScenarioDelta*100)

	// ── 4. Dynamic scenario projections ──────────────────────────────────────
	scenarios := DynamicScenarios(r, realGrowth, inflation, debtGDP, primaryBalanceGDP)

	type ScenOutput struct {
		Label      string    `json:"label"`
		RG         float64   `json:"r_minus_g_pct"`
		DebtIn10Y  float64   `json:"debt_gdp_in_10y_pct"`
		Diverging  bool      `json:"diverging"`
		Projection []float64 `json:"debt_gdp_series_pct"`
	}

	scenOutputs := make([]ScenOutput, 0, len(scenarios))
	fmt.Println("\n── 10-Year D/GDP Projections (exp. rate reset + growth corr.) ─")
	fmt.Printf("  %-50s  %9s  %9s\n", "Scenario", "r-g_term", "D/GDP@10Y")
	fmt.Println("  " + string(make([]byte, 72)))

	for _, sc := range scenarios {
		pts := sc.Project(10)
		proj := make([]float64, len(pts))
		for i, p := range pts {
			proj[i] = p.Value
		}
		final := proj[len(proj)-1]
		rgTerm := RMinusG(sc.RTerminal, sc.G)
		fmt.Printf("  %-50s  %+8.2f%%  %8.1f%%\n", sc.Label, rgTerm*100, final)
		scenOutputs = append(scenOutputs, ScenOutput{
			Label:      sc.Label,
			RG:         rgTerm * 100,
			DebtIn10Y:  final,
			Diverging:  rgTerm > threshold,
			Projection: proj,
		})
	}

	// ── 5. Sustainability boundary curve ─────────────────────────────────────
	boundaryCurve := SustainabilityBoundary(
		[2]float64{1.0, 6.0}, 51,
		g, primaryBalanceGDP, debtGDP,
	)

	// ── 6. Write output ───────────────────────────────────────────────────────
	type Output struct {
		LiveR               float64      `json:"live_r_pct"`
		LiveRealGrowth      float64      `json:"live_real_growth_pct"`
		Inflation           float64      `json:"inflation_pct"`
		G                   float64      `json:"g_pct"`
		RMinusG             float64      `json:"r_minus_g_pct"`
		DebtGDP             float64      `json:"debt_gdp"`
		PrimaryBalanceGDP   float64      `json:"primary_balance_gdp_pct"`
		StabilityThreshold  float64      `json:"stability_threshold_rg_pct"`
		ExceedancePP        float64      `json:"exceedance_pp"`
		AnnualDebtGDPChange float64      `json:"annual_debt_gdp_change_pp"`
		// Rate reset model parameters
		RateResetInitialPct float64      `json:"rate_reset_initial_pct"`
		RolloverFractionPct float64      `json:"rollover_fraction_pct"`
		Scenarios           []ScenOutput `json:"scenarios"`
		BoundaryCurve       [][2]float64 `json:"boundary_curve_iorb_vs_bs"`
	}

	out := Output{
		LiveR:               r * 100,
		LiveRealGrowth:      realGrowth * 100,
		Inflation:           inflation * 100,
		G:                   g * 100,
		RMinusG:             rg * 100,
		DebtGDP:             debtGDP * 100,
		PrimaryBalanceGDP:   primaryBalanceGDP * 100,
		StabilityThreshold:  threshold * 100,
		ExceedancePP:        exceedance * 100,
		AnnualDebtGDPChange: annualDebtGDPChange * 100,
		RateResetInitialPct: RateResetInitial * 100,
		RolloverFractionPct: RolloverFraction * 100,
		Scenarios:           scenOutputs,
		BoundaryCurve:       boundaryCurve,
	}

	if err := os.MkdirAll("results", 0755); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR mkdir: %v\n", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile("results/fiscal_results.json", b, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR write: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("\n  Wrote results/fiscal_results.json")
}
