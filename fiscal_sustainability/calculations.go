// Package main — Fiscal Sustainability Module
// Implements the r−g debt dynamics framework.
//
// Core equation (debt dynamics):
//
//	Δ(D/Y) = (r − g) × (D/Y) − PB/Y
//
// Where:
//
//	D/Y  = Debt-to-GDP ratio
//	r    = blended avg debt service cost (see rate-reset model below)
//	g    = nominal GDP growth (real 4Q-avg + inflation)
//	PB/Y = Primary Balance as % of GDP (ex-interest; positive = surplus)
//
// Stability condition: r − g < PB / (D/Y)
//
// With PB/Y = −3% (primary deficit, ex-interest, CBO FY2025) and D/Y = 1.225:
//
//	threshold = −0.03 / 1.225 = −2.45%
//
// ── RATE RESET MODEL (exponential convergence) ───────────────────────────────
//
// The blended average cost of federal debt currently stands at ~3.15%.
// Each year ~17% of outstanding debt matures and is rolled at prevailing
// market rates (the scenario's terminal rate). This produces exponential
// convergence — large increments early, decelerating as the gap closes:
//
//	r(t) = r_terminal − (r_terminal − r_initial) × (1 − rollover)^t
//	     = r_terminal − gap₀ × 0.83^t
//
// This is mathematically correct: a weighted average of a fixed stock of
// loans rolling over at constant fractional rate. It produces the characteristic
// "fast then slow" rate-reset trajectory seen in historical episodes.
//
// Example (Base, DGS10 = 4.26%, rollover = 17%):
//
//	t=1: 3.34%   t=3: 3.63%   t=5: 3.82%   t=10: 4.09%
//
// ── GROWTH CORRELATION ───────────────────────────────────────────────────────
//
// Higher rates suppress real growth; lower rates stimulate it. Modelled as
// a ±0.3pp growth sensitivity per ±1pp rate scenario:
//
//	Bear: r_term = DGS10+1pp, g = g_base − 0.30pp
//	Base: r_term = DGS10,     g = g_base
//	Bull: r_term = DGS10-1pp, g = g_base + 0.30pp
//
// This produces numbers consistent with CBO Long-Term Budget Outlook 2025:
//
//	Bull ≈ 130-134%   Base ≈ 140-145%   Bear ≈ 153-158%
package main

import (
	"fmt"
	"math"

	"fed_structural_trap/shared"
)

// ---- Fallback constants (used when FRED fetch fails) -------------------------

const (
	// FallbackDebtGDP: Debt/GDP ratio (~Dec 2025). Source: GFDEGDQ188S.
	FallbackDebtGDP = 1.225 // 122.5%

	// FallbackPrimaryBalanceGDP: primary balance (ex-interest) as % of GDP.
	// Total unified deficit ≈ −6% GDP; net interest ≈ −3% GDP → primary ≈ −3%.
	// Source: CBO FY2025 Budget & Economic Outlook.
	FallbackPrimaryBalanceGDP = -0.030 // −3.0% of GDP (ex-interest, CBO FY2025)

	// FallbackRealGrowth: structural real GDP growth fallback.
	// CBO long-run estimate is 1.8-2.0%; use 2.0% as central case.
	FallbackRealGrowth = 0.020 // 2.0%

	// FallbackInflation: PCE trend / Fed target.
	FallbackInflation = 0.025 // 2.5%

	// ── Rate Reset Model ───────────────────────────────────────────────────────
	//
	// RateResetInitial: current blended average cost of all outstanding federal
	// debt. Weighted average across all maturity buckets (bills, notes, bonds).
	// Source: TreasuryDirect Monthly Statement of Public Debt, early 2026.
	RateResetInitial = 0.0315 // 3.15% — current blended average debt service cost

	// RolloverFraction: share of outstanding debt that matures and is
	// refinanced each year at prevailing market rates.
	// Empirical: ~15-17% based on Treasury maturity profile. Use 17%.
	RolloverFraction = 0.17 // 17% annual rollover

	// ── Scenario Growth Sensitivity ────────────────────────────────────────────
	//
	// GrowthScenarioDelta: growth adjustment per scenario (IS-LM: higher rates
	// suppress investment/consumption → slower growth; lower rates → faster).
	// 0.30pp per 1pp rate shift is a conservative, defensible calibration.
	GrowthScenarioDelta = 0.003 // 0.3pp per 1pp rate change

	// FRED series IDs
	SeriesDGS10   = "DGS10"           // 10Y Treasury yield, daily, %
	SeriesRealGDP = "A191RL1Q225SBEA" // Real GDP growth (SAAR), quarterly, %
	SeriesDebtGDP = "GFDEGDQ188S"     // Federal Debt/GDP ratio, quarterly, %
)

// ---- Rate reset model -------------------------------------------------------

// RateAtYear returns the blended average federal debt cost at year t.
//
// Uses exponential convergence: as a fixed 17% of the debt stock rolls over
// each year at the terminal rate, the blended average asymptotically approaches
// terminal. The gap closes by 17% per year, producing large early increments
// that decelerate as the blended average closes in on the terminal rate.
//
//	r(t) = r_terminal − (r_terminal − r_initial) × (1 − rollover)^t
//
// Works in both directions: converges up (if terminal > initial) or down.
func RateAtYear(terminal float64, t int) float64 {
	if t <= 0 {
		return RateResetInitial
	}
	gap := (terminal - RateResetInitial) * math.Pow(1-RolloverFraction, float64(t))
	return terminal - gap
}

// YearsTo95Pct returns years until the blended average is within 5% of the
// initial-to-terminal gap — i.e., 95% convergence. Used for display only.
func YearsTo95Pct(terminal float64) int {
	gap := math.Abs(terminal - RateResetInitial)
	if gap < 0.0001 {
		return 0
	}
	// 0.83^t = 0.05 → t = log(0.05)/log(0.83)
	t := math.Log(0.05) / math.Log(1-RolloverFraction)
	return int(t) + 1
}

// ---- Debt dynamics math -----------------------------------------------------

// RMinusG computes the nominal rate-minus-growth gap.
func RMinusG(r, g float64) float64 { return r - g }

// DebtGDPChange returns the one-period Δ(D/Y) using the precise IMF/CBO formula.
//
// Precise discrete-time derivation (from first principles):
//
//	D_{t+1} = D_t×(1+r) − PB×Y_t
//	Y_{t+1} = Y_t×(1+g)
//	d_{t+1} = d_t×(1+r)/(1+g) − pb/(1+g)
//	Δd      = d_t×(r−g)/(1+g) − pb/(1+g)
//
// Key distinction from the simplified formula Δd = (r−g)×d − pb:
// BOTH the interest/growth term AND the primary balance term are divided by (1+g).
// The PB term division typically dominates (since |pb| ≈ 3% >> |(r−g)×d| in base case),
// so the precise formula gives slightly LOWER Δd than the approximation.
// Magnitude: Δd_precise = Δd_simplified / (1+g). At g=4.5%, difference is ~4.3% per period,
// or roughly −0.8 to −1.1pp cumulatively over a 10-year horizon.
//
// Parameters:
//   - g: nominal GDP growth rate (decimal) — needed for the denominator
//   - primaryBalance: positive = surplus (reduces debt), negative = deficit
func DebtGDPChange(rMinusG, g, debtGDP, primaryBalanceGDP float64) float64 {
	denom := 1 + g
	return (rMinusG/denom)*debtGDP - primaryBalanceGDP/denom
}

// StabilityThreshold returns the maximum r−g consistent with stable D/Y = 0.
//
//	Δ(D/Y) = 0 → (r−g)_max = PB/Y / (D/Y)
//
// Negative when PB/Y < 0 (deficit): r must be below g for stability.
func StabilityThreshold(primaryBalanceGDP, debtGDP float64) float64 {
	return primaryBalanceGDP / debtGDP
}

// SustainabilityBoundary traces the fiscal boundary on the (IORB, BS) chart.
// See full derivation in package comment (term premium model).
func SustainabilityBoundary(
	iorbRange [2]float64, iorbSteps int,
	nominalGrowth, primaryBalanceGDP, debtGDP float64,
) [][2]float64 {
	threshold := StabilityThreshold(primaryBalanceGDP, debtGDP)
	maxR := nominalGrowth + threshold

	result := make([][2]float64, 0, iorbSteps)
	step := (iorbRange[1] - iorbRange[0]) / float64(iorbSteps-1)

	for i := 0; i < iorbSteps; i++ {
		iorb := iorbRange[0] + float64(i)*step
		bsB := 6500 + (iorb/100.0+0.0050-maxR)/0.0001
		if bsB < 4000 {
			bsB = 4000
		}
		if bsB > 12000 {
			bsB = 12000
		}
		result = append(result, [2]float64{iorb, bsB})
	}
	return result
}

// ---- Scenario projection ----------------------------------------------------

// FiscalScenario defines a 10-year debt projection scenario.
// r follows the exponential rate-reset model from RateResetInitial toward RTerminal.
// G is scenario-specific to capture the growth-rate correlation with rates.
type FiscalScenario struct {
	Label             string
	InitialDebtGDP    float64
	PrimaryBalanceGDP float64
	RTerminal         float64 // scenario's long-run equilibrium rate (blended avg ceiling)
	G                 float64 // scenario-specific nominal growth (includes IS-LM sensitivity)
}

// Project returns annual D/GDP values for n years using the rate-reset model
// with the precise IMF/CBO discrete-time formula.
// Each year t: r(t) via exponential convergence, then Δd = (r-g)/(1+g)×d − pb/(1+g).
func (s FiscalScenario) Project(years int) []shared.DataPoint {
	points := make([]shared.DataPoint, years+1)
	d := s.InitialDebtGDP
	points[0] = shared.DataPoint{Value: d * 100}
	for y := 1; y <= years; y++ {
		r := RateAtYear(s.RTerminal, y)
		d += DebtGDPChange(RMinusG(r, s.G), s.G, d, s.PrimaryBalanceGDP)
		points[y] = shared.DataPoint{Value: d * 100}
	}
	return points
}

// DynamicScenarios builds three scenarios anchored to live FRED data.
//
// Terminal rates are symmetric ±1pp around DGS10.
// Growth is correlated: Bear g−0.3pp (rate suppression), Bull g+0.3pp (rate stimulus).
//
// Expected output (DGS10≈4.26%, g_base≈4.5%, D/Y=122.5%):
//
//	Bull  ≈ 130-134%   (consistent with CBO Long-Term Baseline ~133%)
//	Base  ≈ 140-145%
//	Bear  ≈ 153-158%
func DynamicScenarios(liveR, liveRealGrowth, inflation, debtGDP, primaryBalanceGDP float64) []FiscalScenario {
	g := liveRealGrowth + inflation
	rBear := liveR + 0.01
	rBase := liveR
	rBull := liveR - 0.01

	// Growth correlation (IS-LM channel): ±0.3pp per ±1pp rate scenario
	gBear := g - GrowthScenarioDelta
	gBase := g
	gBull := g + GrowthScenarioDelta

	return []FiscalScenario{
		{
			Label: fmt.Sprintf("Bear: r_term=%.1f%%, g=%.1f%% (r-g=%+.1f%%)",
				rBear*100, gBear*100, (rBear-gBear)*100),
			InitialDebtGDP:    debtGDP,
			PrimaryBalanceGDP: primaryBalanceGDP,
			RTerminal:         rBear,
			G:                 gBear,
		},
		{
			Label: fmt.Sprintf("Base: r_term=%.1f%%, g=%.1f%% (r-g=%+.1f%%)",
				rBase*100, gBase*100, (rBase-gBase)*100),
			InitialDebtGDP:    debtGDP,
			PrimaryBalanceGDP: primaryBalanceGDP,
			RTerminal:         rBase,
			G:                 gBase,
		},
		{
			Label: fmt.Sprintf("Bull: r_term=%.1f%%, g=%.1f%% (r-g=%+.1f%%)",
				rBull*100, gBull*100, (rBull-gBull)*100),
			InitialDebtGDP:    debtGDP,
			PrimaryBalanceGDP: primaryBalanceGDP,
			RTerminal:         rBull,
			G:                 gBull,
		},
	}
}
