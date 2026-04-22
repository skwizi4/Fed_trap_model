// Package main — SOMA Carry Engine
// Calculates the Fed's net interest income/loss position and the
// "breakeven IORB" at which SOMA carry flips from positive to negative.
//
// Core equation:
//
//	NetCarry = (SOMA_yield × SOMA_balance)
//	         - (IORB_rate  × Reserves)
//	         - (ONRRP_rate × ONRRP_balance)
//	         - OperatingExpensesB
//
// When NetCarry < 0, losses accumulate in the Deferred Asset account.
package main

import (
	"math"
	"time"

	"fed_structural_trap/shared"
)

// ---- Constants / calibration values ----------------------------------------

const (
	// SOMAWeightedYield is the weighted average yield on the SOMA portfolio.
	//
	// Derivation from Fed 2025 Annual Report (income statement):
	//   Treasury securities interest:  $106,560M
	//   MBS interest:                  $48,029M
	//   Total SOMA interest income:    $154,589M = $154.6B
	//
	// Average SOMA balance during 2025 (before QT reduced it to $6.37T):
	//   $154.6B / ~$7,190B avg balance ≈ 2.15%
	//
	// This is lower than naive expectation because the portfolio is dominated
	// by old low-coupon bonds issued in 2020-2022 at near-zero rates.
	//
	// Conservative bias note: the yield is held constant at 2.15% throughout
	// projections. In reality, ongoing QT causes portfolio aging — short-dated
	// low-coupon bonds mature first, so the blended yield drifts slightly
	// upward over time. This means the model modestly overstates SOMA losses
	// and the breakeven IORB, creating a slight conservative (pessimistic) bias.
	// Without the full maturity composition schedule this drift cannot be
	// precisely modelled; the constant-yield assumption is the correct choice.
	SOMAWeightedYield = 0.0215

	// OperatingExpensesB is the Fed system's total annual operating cost.
	// Source: Fed 2025 Annual Report income statement — total operating expenses $9,800M.
	// Rounded to $10B for the model. This reduces effective net carry and raises
	// the breakeven IORB.
	OperatingExpensesB = 10.0 // billions USD/year

	// DeferredAssetSeedQ4_2025 is the estimated cumulative Deferred Asset balance
	// as of year-end 2025 (Q4 2025).
	//
	// Derivation:
	//   Q3 2025 confirmed value:   $245.0B  (St. Louis Fed quarterly financials)
	//   Full-year 2025 net loss:    $18.7B  (Fed 2025 Annual Report)
	//   Q4 2025 incremental loss:   ~$4.7B  (approx 1/4 of annual, noting IORB cuts in H2)
	//   Year-end estimate:         ~$250.0B
	//
	// The deferred asset is NOT a FRED series — it must be seeded from official
	// Fed financial statements and propagated forward using our carry model.
	DeferredAssetSeedQ4_2025 = 250.0 // billions USD

	// seedDateStr is the reference date for the seed value above.
	seedDateStr = "2025-12-31"
)

// ---- Data snapshot ----------------------------------------------------------

// Snapshot holds a single point-in-time read of all FRED variables needed.
type Snapshot struct {
	Date         time.Time
	SOMABalance  float64 // billions USD (Treasuries + MBS held outright)
	Reserves     float64 // billions USD (bank reserves at the Fed, WRESBAL)
	IORBRate     float64 // percent (e.g. 3.65)
	ONRRPBalance float64 // billions USD
	ONRRPRate    float64 // percent
}

// ---- SOMA Carry math --------------------------------------------------------

// NetCarryAnnual computes the Fed's annualised net interest income (or loss)
// given a snapshot of balance sheet and rate variables.
//
// Formula:
//
//	NetCarry = SOMA_income - Reserve_cost - ONRRP_cost - OperatingExpenses
//
// Returns billions USD/year; negative = Fed is losing money (accumulates Deferred Asset).
func NetCarryAnnual(s Snapshot) float64 {
	income := SOMAWeightedYield * s.SOMABalance
	costReserves := (s.IORBRate / 100.0) * s.Reserves
	costONRRP := (s.ONRRPRate / 100.0) * s.ONRRPBalance
	return income - costReserves - costONRRP - OperatingExpensesB
}

// BreakevenIORB returns the IORB rate (in percent) at which NetCarry = 0,
// holding SOMA balance, Reserves, ONRRP, and operating expenses fixed.
//
// Derivation (set NetCarry = 0, solve for IORB):
//
//	SOMA_income - IORB × Reserves - ONRRP_cost - OpEx = 0
//	IORB = (SOMA_income - ONRRP_cost - OpEx) / Reserves
func BreakevenIORB(s Snapshot) float64 {
	somaIncome := SOMAWeightedYield * s.SOMABalance
	onrrpCost := (s.ONRRPRate / 100.0) * s.ONRRPBalance
	numerator := somaIncome - onrrpCost - OperatingExpensesB
	if s.Reserves == 0 {
		return math.NaN()
	}
	return (numerator / s.Reserves) * 100.0 // convert back to percent
}

// ---- Deferred Asset accumulation --------------------------------------------

// DeferredAssetTimeSeries projects the cumulative Deferred Asset balance forward
// given a series of monthly NetCarry values (all in billions USD/year).
//
// Seeds from DeferredAssetSeedQ4_2025 (year-end 2025 = $250B) and steps monthly.
// Points before the seed date are skipped.
//
// netCarrySeries: slice of (Date, Value) where Value is annualised net carry.
// Returns []shared.DataPoint of cumulative deferred asset balance over time.
func DeferredAssetTimeSeries(netCarrySeries []shared.DataPoint) []shared.DataPoint {
	seedDate, _ := time.Parse("2006-01-02", seedDateStr)
	balance := DeferredAssetSeedQ4_2025

	result := make([]shared.DataPoint, 0, len(netCarrySeries))
	for _, dp := range netCarrySeries {
		if dp.Date.Before(seedDate) {
			continue
		}
		// Monthly step: annualised carry / 12
		monthly := dp.Value / 12.0
		if monthly < 0 {
			// Losses add to the deferred asset
			balance += -monthly
		}
		if monthly > 0 && balance > 0 {
			// Gains reduce the deferred asset (but never below 0 — repaid to Treasury first)
			balance = math.Max(0, balance-monthly)
		}
		result = append(result, shared.DataPoint{Date: dp.Date, Value: balance})
	}
	return result
}

// ---- Sensitivity surface ----------------------------------------------------

// BreakevenSurface computes BreakevenIORB across a grid of
// (SOMA balance, Reserve balance) pairs, holding ONRRP fixed.
//
// The surface captures how the breakeven IORB CHANGES when both SOMA income
// and reserve costs vary independently (e.g., QE routing scenarios where not
// all new reserves come from non-bank sellers):
//
//   - When reserves are LOW relative to SOMA (QE via bank-to-bank transactions):
//     breakeven IORB is high — Fed needs higher SOMA income relative to reserve cost.
//   - When reserves are HIGH relative to SOMA (QE via non-bank sellers / funds):
//     denominator is large → breakeven is lower.
//
// Returns a 2D slice [somaIdx][reserveIdx] of breakeven IORB values (in percent).
func BreakevenSurface(
	somaRange [2]float64, somaSteps int,
	reserveRange [2]float64, reserveSteps int,
	onrrpBalance, onrrpRate float64,
) (somaAxis, reserveAxis []float64, surface [][]float64) {

	somaAxis = shared.Linspace(somaRange[0], somaRange[1], somaSteps)
	reserveAxis = shared.Linspace(reserveRange[0], reserveRange[1], reserveSteps)
	surface = make([][]float64, somaSteps)

	for i, soma := range somaAxis {
		surface[i] = make([]float64, reserveSteps)
		for j, res := range reserveAxis {
			s := Snapshot{
				SOMABalance:  soma,
				Reserves:     res,
				ONRRPBalance: onrrpBalance,
				ONRRPRate:    onrrpRate,
			}
			surface[i][j] = BreakevenIORB(s)
		}
	}
	return
}

// BreakevenCurveVsBS computes the SOMA carry breakeven IORB as a function of
// total balance sheet size, holding reserves FIXED at the current level.
//
// Economic interpretation:
//   As the Fed's SOMA portfolio grows (QE) or shrinks (QT), income changes.
//   If reserves are "sticky" at current levels (because banks need them for
//   regulatory compliance), the breakeven IORB slopes UPWARD with BS:
//   more assets → more income → Fed can afford higher IORB before losing money.
//
// This produces a non-horizontal curve on the (BS, IORB) chart.
//
// Parameters:
//   bsAxis        — balance sheet sizes to evaluate ($B)
//   fixedReserves — current reserve balance (held constant), $B
//   onrrpBalance  — current ON RRP balance, $B
//   onrrpRate     — current ON RRP rate, %
//
// Returns [][2]float64 where [0]=IORB%, [1]=BS_$B.
func BreakevenCurveVsBS(
	bsAxis []float64,
	fixedReserves, onrrpBalance, onrrpRate float64,
) [][2]float64 {
	curve := make([][2]float64, len(bsAxis))
	for i, bs := range bsAxis {
		// SOMA ≈ total BS minus ~$500B of non-SOMA assets (loans, misc)
		estimatedSOMA := math.Max(0, bs-500)
		s := Snapshot{
			SOMABalance:  estimatedSOMA,
			Reserves:     fixedReserves,
			ONRRPBalance: onrrpBalance,
			ONRRPRate:    onrrpRate,
		}
		curve[i] = [2]float64{BreakevenIORB(s), bs}
	}
	return curve
}

