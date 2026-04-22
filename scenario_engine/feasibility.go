// Package main — Scenario Engine
// Identifies the "feasibility zone": the region on the (IORB, Balance Sheet)
// plane where BOTH hard structural constraints are simultaneously satisfied.
//
// TWO hard constraints on this chart:
//
//   SOMA Carry (Red diagonal):
//     NetCarry = SOMA_income − IORB×Reserves − ONRRP_cost − OpEx ≥ 0
//     Above the red curve → Fed loses money. IORB must be LOW enough.
//     Curve slopes up-right: larger BS → more SOMA income → higher IORB tolerated.
//     IMPORTANT: Reserves are held FIXED at the current live level.
//     They do not scale with the balance sheet on this chart because they are
//     structurally sticky (regulatory floor). Scaling reserves with BS would
//     understate the SOMA loss at high IORB on a smaller balance sheet.
//
//   eSLR Floor (Blue vertical):
//     Reserves = BS × reserveFraction ≥ reserve_floor
//     Left of blue line → reserves below floor → repo stress risk.
//     BS must be LARGE enough.
//     Here reserves DO scale proportionally — we're asking "how big does the
//     balance sheet need to be so that the reserves fraction clears the floor?"
//
// ONE warning reference line (not a hard constraint):
//
//   Fiscal Warning (Green horizontal):
//     Horizontal line at IORB = soma.BreakevenIORBPct
//     Above this level, the Fed accumulates losses AND short-term debt costs rise.
//     This is a WARNING ZONE, not a binding constraint on these axes.
//     Fiscal sustainability (r−g framework) depends on long-term 10Y yields,
//     not IORB. Drawing it as a function of BS would be a methodological error.
//
// Feasibility zone (Yellow): SOMA satisfied AND eSLR satisfied.
// Fiscal sustainability is analysed separately in Module 3.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

// ---- Data structures --------------------------------------------------------

// SOMASummary from soma_carry results
type SOMASummary struct {
	IORBRate            float64 `json:"iorb_rate_pct"`
	SOMABalanceB        float64 `json:"soma_balance_b"`
	ReservesB           float64 `json:"reserves_b"`
	ONRRPBalanceB       float64 `json:"onrrp_balance_b"`
	ONRRPRate           float64 `json:"onrrp_rate_pct"`
	BreakevenIORBPct    float64 `json:"breakeven_iorb_pct"`
	NetCarryAnnualB     float64 `json:"net_carry_annual_b"`
	SOMAWeightedYieldPct float64 `json:"soma_weighted_yield_pct"` // already in %, e.g. 2.15
	OperatingExpensesB  float64 `json:"operating_expenses_b"`    // $B/yr
}

// ESLRResults from eslr_constraint results
type ESLRResults struct {
	FloorMidB float64 `json:"reserve_floor_mid_b"`
}

// FiscalResults from fiscal_sustainability results (loaded for display only)
type FiscalResults struct {
	RMinusG            float64 `json:"r_minus_g_pct"`
	StabilityThreshold float64 `json:"stability_threshold_rg_pct"`
	ExceedancePP       float64 `json:"exceedance_pp"`
}

// FeasibilityPoint is one cell on the 2D grid.
type FeasibilityPoint struct {
	IORBPct       float64 `json:"iorb_pct"`
	BalanceSheetB float64 `json:"balance_sheet_b"`
	SOMASatisfied bool    `json:"soma_satisfied"`
	ESLRSatisfied bool    `json:"eslr_satisfied"`
	AllSatisfied  bool    `json:"all_satisfied"` // SOMA AND eSLR only
}

// ---- Load helpers -----------------------------------------------------------

func loadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return json.Unmarshal(b, v)
}

// ---- Feasibility grid -------------------------------------------------------

// FeasibilityGrid computes feasibility across a 2D grid.
//
// ONLY two hard constraints are checked:
//  1. SOMA carry ≥ 0 (Fed not losing money)
//  2. Estimated reserves ≥ eSLR floor (repo market stability)
//
// Reserve treatment:
//   - SOMA carry: reserves fixed at soma.ReservesB (regulatory sticky floor).
//     Does NOT scale with BS — varying BS changes SOMA income, not reserve cost.
//   - eSLR check: reserves estimated as bs × reserveFraction (proportional).
//     This answers "how big must BS be so reserves clear the floor?"
//
// Fiscal sustainability (r−g) is a SEPARATE analysis (Module 3) and is NOT
// included here. It depends on 10Y yields, not on IORB/BS directly, so
// expressing it as a region on this chart would be methodologically incorrect.
func FeasibilityGrid(
	soma SOMASummary,
	eslrFloorB float64,
	iorbRange [2]float64, iorbSteps int,
	bsRange [2]float64, bsSteps int,
) ([]FeasibilityPoint, int) {

	// Reserve fraction: used only for eSLR scaling, not for SOMA carry cost.
	reserveFraction := soma.ReservesB / soma.SOMABalanceB

	// Source SOMA parameters from live module output — no magic numbers.
	somaYield := soma.SOMAWeightedYieldPct / 100.0 // e.g. 2.15% → 0.0215
	opExB := soma.OperatingExpensesB               // $B/yr
	fixedReserves := soma.ReservesB                // sticky regulatory floor (held fixed)
	onrrpCost := (soma.ONRRPRate / 100.0) * soma.ONRRPBalanceB

	iorbStep := (iorbRange[1] - iorbRange[0]) / float64(iorbSteps-1)
	bsStep := (bsRange[1] - bsRange[0]) / float64(bsSteps-1)

	grid := make([]FeasibilityPoint, 0, iorbSteps*bsSteps)
	feasibleCount := 0

	for i := 0; i < iorbSteps; i++ {
		iorb := iorbRange[0] + float64(i)*iorbStep

		for j := 0; j < bsSteps; j++ {
			bs := bsRange[0] + float64(j)*bsStep

			// Constraint 1: SOMA carry
			// Reserves fixed at current live level — they do not scale with BS.
			// SOMA ≈ BS − $500B non-SOMA assets.
			estSOMA := math.Max(0, bs-500)
			iorBDecimal := iorb / 100.0
			netCarry := somaYield*estSOMA - iorBDecimal*fixedReserves - onrrpCost - opExB
			somaSatisfied := netCarry >= 0

			// Constraint 2: eSLR floor
			// Estimated reserves scale proportionally with BS size.
			estReserves := bs * reserveFraction
			eslrSatisfied := estReserves >= eslrFloorB

			// Both hard constraints must hold. Fiscal omitted — see package comment.
			all := somaSatisfied && eslrSatisfied
			if all {
				feasibleCount++
			}

			grid = append(grid, FeasibilityPoint{
				IORBPct:       iorb,
				BalanceSheetB: bs,
				SOMASatisfied: somaSatisfied,
				ESLRSatisfied: eslrSatisfied,
				AllSatisfied:  all,
			})
		}
	}
	return grid, feasibleCount
}

// ---- Chart data preparation -------------------------------------------------

// ChartData bundles everything the Python script needs to draw the final chart.
type ChartData struct {
	// Grid for the feasibility heatmap
	IORBAxis       []float64 `json:"iorb_axis"`
	BSAxis         []float64 `json:"bs_axis_b"`
	FeasibleMatrix [][]bool  `json:"feasible_matrix"` // [iorb_idx][bs_idx]

	// Two hard constraint curves
	SOMACurve        [][2]float64 `json:"soma_curve_iorb_vs_bs"` // red diagonal
	ESLRMinBS        float64      `json:"eslr_min_bs_b"`          // blue vertical
	ESLRReserveFloor float64      `json:"eslr_reserve_floor_b"`   // raw reserve floor

	// Fiscal warning — horizontal line only (NOT a hard constraint on these axes)
	// Value = SOMA breakeven IORB. Above this level both SOMA losses and
	// short-term debt costs accelerate simultaneously.
	FiscalWarningIORB float64 `json:"fiscal_warning_iorb_pct"`

	// Current Fed position
	CurrentIORB     float64 `json:"current_iorb_pct"`
	CurrentBS       float64 `json:"current_bs_b"`
	CurrentReserves float64 `json:"current_reserves_b"`

	// Margin to breakeven (positive = still profitable)
	MarginToBreakevenPP float64 `json:"margin_to_breakeven_pp"`

	// Summary stats
	FeasibleCells int     `json:"feasible_cells"`
	TotalCells    int     `json:"total_cells"`
	FeasiblePct   float64 `json:"feasible_pct"`
}

// BuildChartData assembles ChartData from module results and feasibility grid.
func BuildChartData(
	soma SOMASummary,
	eslrFloorB float64,
	grid []FeasibilityPoint,
	feasibleCount int,
	iorbAxis, bsAxis []float64,
) ChartData {

	// Build 2D feasible matrix [iorb_idx][bs_idx]
	ni, nj := len(iorbAxis), len(bsAxis)
	matrix := make([][]bool, ni)
	for i := range matrix {
		matrix[i] = make([]bool, nj)
		for j := range matrix[i] {
			matrix[i][j] = grid[i*nj+j].AllSatisfied
		}
	}

	somaCurve := buildSOMACurve(soma, bsAxis)

	totalCells := ni * nj
	feasiblePct := 0.0
	if totalCells > 0 {
		feasiblePct = float64(feasibleCount) / float64(totalCells) * 100
	}

	// Minimum BS to keep reserves above eSLR floor
	reserveFraction := soma.ReservesB / soma.SOMABalanceB
	eslrMinBS := eslrFloorB / reserveFraction

	// Margin from current IORB to the breakeven (positive = still profitable)
	marginToBreakeven := soma.BreakevenIORBPct - soma.IORBRate

	return ChartData{
		IORBAxis:            iorbAxis,
		BSAxis:              bsAxis,
		FeasibleMatrix:      matrix,
		SOMACurve:           somaCurve,
		ESLRMinBS:           eslrMinBS,
		ESLRReserveFloor:    eslrFloorB,
		FiscalWarningIORB:   soma.BreakevenIORBPct, // horizontal warning line
		CurrentIORB:         soma.IORBRate,
		CurrentBS:           soma.SOMABalanceB + 500,
		CurrentReserves:     soma.ReservesB,
		MarginToBreakevenPP: marginToBreakeven,
		FeasibleCells:       feasibleCount,
		TotalCells:          totalCells,
		FeasiblePct:         feasiblePct,
	}
}

// buildSOMACurve computes the SOMA carry breakeven IORB for each balance sheet size.
//
// MODEL: reserves held FIXED at the current live level; SOMA scales with BS.
// SOMA(BS) ≈ BS − $500B (non-SOMA assets on Fed balance sheet).
//
// BreakevenIORB(BS) = (somaYield × SOMA(BS) − onrrpCost − opExB) / Reserves × 100
//
// Upward-sloping: larger BS → more SOMA income → Fed tolerates higher IORB.
// Parameters sourced from soma_carry module output — no hardcoded magic numbers.
func buildSOMACurve(soma SOMASummary, bsAxis []float64) [][2]float64 {
	somaYield := soma.SOMAWeightedYieldPct / 100.0
	opExB := soma.OperatingExpensesB
	fixedReserves := soma.ReservesB
	onrrpCost := (soma.ONRRPRate / 100.0) * soma.ONRRPBalanceB

	curve := make([][2]float64, len(bsAxis))
	for i, bs := range bsAxis {
		estSOMA := math.Max(0, bs-500)
		var iorb float64
		if fixedReserves > 0 {
			iorb = (somaYield*estSOMA - onrrpCost - opExB) / fixedReserves * 100
		} else {
			iorb = math.NaN()
		}
		curve[i] = [2]float64{iorb, bs}
	}
	return curve
}
