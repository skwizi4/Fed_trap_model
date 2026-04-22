package main

import (
	"math"
	"testing"
	"time"

	"fed_structural_trap/shared"
)

// seedDate is after seedDateStr so test points get processed by DeferredAssetTimeSeries.
var afterSeed = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// makeCarry returns n monthly data points with the given annualised carry value.
func makeCarry(annualisedB float64, n int) []shared.DataPoint {
	pts := make([]shared.DataPoint, n)
	for i := range pts {
		pts[i] = shared.DataPoint{
			Date:  afterSeed.AddDate(0, i, 0),
			Value: annualisedB,
		}
	}
	return pts
}

// ---- BreakevenIORB ----------------------------------------------------------

func TestBreakevenIORB_AtBreakevenNetCarryIsZero(t *testing.T) {
	s := Snapshot{
		SOMABalance:  6700,
		Reserves:     3300,
		ONRRPBalance: 100,
		ONRRPRate:    4.30,
	}
	be := BreakevenIORB(s)
	s.IORBRate = be
	nc := NetCarryAnnual(s)
	if math.Abs(nc) > 0.01 { // $10M tolerance
		t.Errorf("NetCarry at breakeven = %.4fB (want ~0); breakeven=%.4f%%", nc, be)
	}
}

func TestBreakevenIORB_ZeroReservesReturnsNaN(t *testing.T) {
	s := Snapshot{SOMABalance: 6700, Reserves: 0, ONRRPBalance: 100, ONRRPRate: 4.30}
	if !math.IsNaN(BreakevenIORB(s)) {
		t.Error("BreakevenIORB with zero reserves should return NaN")
	}
}

func TestBreakevenIORB_LargerSOMAIncreasesBreakeven(t *testing.T) {
	// More SOMA income → Fed tolerates higher IORB before losing money.
	base := Snapshot{SOMABalance: 5000, Reserves: 3000, ONRRPBalance: 100, ONRRPRate: 4.30}
	large := base
	large.SOMABalance = 8000

	if BreakevenIORB(large) <= BreakevenIORB(base) {
		t.Errorf("larger SOMA should raise breakeven: base=%.3f%% large=%.3f%%",
			BreakevenIORB(base), BreakevenIORB(large))
	}
}

// ---- NetCarryAnnual ---------------------------------------------------------

func TestNetCarryAnnual_SignFlipAroundBreakeven(t *testing.T) {
	s := Snapshot{SOMABalance: 6700, Reserves: 3300, ONRRPBalance: 100, ONRRPRate: 4.30}
	be := BreakevenIORB(s)

	below := s; below.IORBRate = be - 0.5
	above := s; above.IORBRate = be + 0.5

	if NetCarryAnnual(below) <= 0 {
		t.Errorf("IORB below breakeven should give positive carry; got %.2fB", NetCarryAnnual(below))
	}
	if NetCarryAnnual(above) >= 0 {
		t.Errorf("IORB above breakeven should give negative carry; got %.2fB", NetCarryAnnual(above))
	}
}

func TestNetCarryAnnual_IncludesOperatingExpenses(t *testing.T) {
	// With zero reserves + zero ONRRP + zero IORB: carry = somaIncome − opEx
	s := Snapshot{SOMABalance: 6700, Reserves: 0, ONRRPBalance: 0, ONRRPRate: 0, IORBRate: 0}
	nc := NetCarryAnnual(s)
	want := SOMAWeightedYield*s.SOMABalance - OperatingExpensesB
	if math.Abs(nc-want) > 0.001 {
		t.Errorf("NetCarry = %.4f; want %.4f (somaIncome − opEx)", nc, want)
	}
}

// ---- DeferredAssetTimeSeries -----------------------------------------------

func TestDeferredAsset_GrowsUnderLosses(t *testing.T) {
	pts := makeCarry(-12.0, 12) // −$12B/yr annualised (losing money)
	result := DeferredAssetTimeSeries(pts)
	if len(result) == 0 {
		t.Fatal("empty result")
	}
	if result[len(result)-1].Value <= DeferredAssetSeedQ4_2025 {
		t.Errorf("deferred asset should grow under losses: end=%.1fB seed=%.1fB",
			result[len(result)-1].Value, DeferredAssetSeedQ4_2025)
	}
}

func TestDeferredAsset_ShrinksUnderGains(t *testing.T) {
	pts := makeCarry(3600.0, 12) // huge gain — repays in first month
	result := DeferredAssetTimeSeries(pts)
	if len(result) == 0 {
		t.Fatal("empty result")
	}
	if result[len(result)-1].Value >= DeferredAssetSeedQ4_2025 {
		t.Errorf("deferred asset should shrink under gains: end=%.1fB seed=%.1fB",
			result[len(result)-1].Value, DeferredAssetSeedQ4_2025)
	}
}

func TestDeferredAsset_NeverBelowZero(t *testing.T) {
	pts := makeCarry(9999999.0, 36) // enormous gains — floor at zero
	result := DeferredAssetTimeSeries(pts)
	for _, p := range result {
		if p.Value < 0 {
			t.Errorf("deferred asset went below zero: %.2fB at %s", p.Value, p.Date)
		}
	}
}
