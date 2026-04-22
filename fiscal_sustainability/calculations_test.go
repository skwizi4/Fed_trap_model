package main

import (
	"math"
	"testing"
)

// ---- StabilityThreshold -----------------------------------------------------

func TestStabilityThreshold_PrimaryDeficit(t *testing.T) {
	// With PB/Y = −3% and D/Y = 122.5%, threshold = −3%/122.5% = −2.449%
	threshold := StabilityThreshold(-0.030, 1.225)
	want := -0.030 / 1.225
	if math.Abs(threshold-want) > 1e-9 {
		t.Errorf("StabilityThreshold = %.6f; want %.6f", threshold, want)
	}
}

func TestStabilityThreshold_PrimarySurplus(t *testing.T) {
	// With PB/Y = +1%, threshold is positive → easier to stabilise.
	threshold := StabilityThreshold(0.010, 1.225)
	if threshold <= 0 {
		t.Errorf("StabilityThreshold with surplus should be positive; got %.4f", threshold)
	}
}

// ---- RMinusG ----------------------------------------------------------------

func TestRMinusG_Basic(t *testing.T) {
	rg := RMinusG(0.043, 0.045)
	if math.Abs(rg-(-0.002)) > 1e-10 {
		t.Errorf("RMinusG(4.3%%, 4.5%%) = %.6f; want −0.002", rg)
	}
}

// ---- DebtGDPChange (IMF/CBO precise discrete-time formula) ------------------
//
//	Δd = (r−g)/(1+g) × d − pb/(1+g)
//
// Key property: Δd_precise = Δd_simplified / (1+g)
// where Δd_simplified = (r−g)×d − pb.

func TestDebtGDPChange_PreciseVsSimplified(t *testing.T) {
	rg := 0.005  // r−g = +0.5pp
	g := 0.045   // nominal growth 4.5%
	d := 1.225   // D/Y = 122.5%
	pb := -0.030 // primary deficit 3% of GDP

	precise := DebtGDPChange(rg, g, d, pb)
	simplified := rg*d - pb

	// Precise formula gives less Δd than simplified (both terms divided by 1+g)
	ratio := precise / simplified
	wantRatio := 1.0 / (1 + g)
	if math.Abs(ratio-wantRatio) > 1e-9 {
		t.Errorf("precise/simplified ratio = %.6f; want 1/(1+g) = %.6f", ratio, wantRatio)
	}
}

func TestDebtGDPChange_StableWithRGBelowThreshold(t *testing.T) {
	// If r−g is well below the stability threshold, Δd should be negative
	// (debt/GDP falling).
	threshold := StabilityThreshold(-0.030, 1.225) // ≈ −2.45%
	rgWellBelow := threshold - 0.02                // r−g is 2pp below threshold

	delta := DebtGDPChange(rgWellBelow, 0.045, 1.225, -0.030)
	if delta >= 0 {
		t.Errorf("Δd should be negative when r−g << threshold; got %.4f", delta)
	}
}

func TestDebtGDPChange_DivergingWithHighRG(t *testing.T) {
	// When r−g is positive and large, Δd should be positive (debt rising).
	delta := DebtGDPChange(0.03, 0.045, 1.225, -0.030)
	if delta <= 0 {
		t.Errorf("Δd should be positive when r−g = 3%% with 3%% primary deficit; got %.4f", delta)
	}
}

// ---- RateAtYear (exponential convergence) -----------------------------------

func TestRateAtYear_AtZeroReturnsInitial(t *testing.T) {
	if RateAtYear(0.050, 0) != RateResetInitial {
		t.Errorf("RateAtYear at t=0 should be RateResetInitial=%.4f; got %.4f",
			RateResetInitial, RateAtYear(0.050, 0))
	}
}

func TestRateAtYear_MonotonicallyConvergesUp(t *testing.T) {
	terminal := 0.050 // terminal > initial (3.15%)
	prev := RateAtYear(terminal, 0)
	for y := 1; y <= 20; y++ {
		cur := RateAtYear(terminal, y)
		if cur <= prev {
			t.Errorf("RateAtYear not increasing at y=%d: %.5f <= %.5f", y, cur, prev)
		}
		if cur > terminal {
			t.Errorf("RateAtYear exceeded terminal at y=%d: %.5f > %.5f", y, cur, terminal)
		}
		prev = cur
	}
}

func TestRateAtYear_MonotonicallyConvergesDown(t *testing.T) {
	terminal := 0.015 // terminal < initial (3.15%)
	prev := RateAtYear(terminal, 0)
	for y := 1; y <= 20; y++ {
		cur := RateAtYear(terminal, y)
		if cur >= prev {
			t.Errorf("RateAtYear not decreasing at y=%d: %.5f >= %.5f", y, cur, prev)
		}
		if cur < terminal {
			t.Errorf("RateAtYear went below terminal at y=%d: %.5f < %.5f", y, cur, terminal)
		}
		prev = cur
	}
}

func TestRateAtYear_NearlyConvergedAt30Years(t *testing.T) {
	terminal := 0.043
	r30 := RateAtYear(terminal, 30)
	gap := math.Abs(r30 - terminal)
	if gap > 0.001 { // within 0.1pp after 30 years
		t.Errorf("rate not converged after 30y: r30=%.5f terminal=%.5f gap=%.5f",
			r30, terminal, gap)
	}
}

// ---- DynamicScenarios -------------------------------------------------------

func TestDynamicScenarios_ThreeScenarios(t *testing.T) {
	sc := DynamicScenarios(0.043, 0.020, 0.025, 1.225, -0.030)
	if len(sc) != 3 {
		t.Fatalf("DynamicScenarios should return 3 scenarios; got %d", len(sc))
	}
}

func TestDynamicScenarios_BearHigherThanBase(t *testing.T) {
	sc := DynamicScenarios(0.043, 0.020, 0.025, 1.225, -0.030)
	bearPts := sc[0].Project(10)
	basePts := sc[1].Project(10)
	bearEnd := bearPts[len(bearPts)-1].Value
	baseEnd := basePts[len(basePts)-1].Value
	if bearEnd <= baseEnd {
		t.Errorf("Bear D/GDP should exceed Base at 10Y: Bear=%.1f%% Base=%.1f%%",
			bearEnd, baseEnd)
	}
}

func TestDynamicScenarios_BullLowerThanBase(t *testing.T) {
	sc := DynamicScenarios(0.043, 0.020, 0.025, 1.225, -0.030)
	basePts := sc[1].Project(10)
	bullPts := sc[2].Project(10)
	baseEnd := basePts[len(basePts)-1].Value
	bullEnd := bullPts[len(bullPts)-1].Value
	if bullEnd >= baseEnd {
		t.Errorf("Bull D/GDP should be below Base at 10Y: Bull=%.1f%% Base=%.1f%%",
			bullEnd, baseEnd)
	}
}

func TestDynamicScenarios_BullApproximatesCBOBaseline(t *testing.T) {
	// CBO Long-Term Budget Outlook 2025 Baseline: ~133% D/GDP by 2035.
	// Bull scenario (optimistic) should land near this range.
	sc := DynamicScenarios(0.043, 0.020, 0.025, 1.225, -0.030)
	bullPts := sc[2].Project(10)
	bullEnd := bullPts[len(bullPts)-1].Value
	// Accept 125–140% as matching CBO baseline range.
	if bullEnd < 120 || bullEnd > 145 {
		t.Errorf("Bull scenario %.1f%% outside CBO-consistent range 120–145%%", bullEnd)
	}
}

// ---- FiscalScenario.Project ------------------------------------------------

func TestProject_StartsAtInitialDebt(t *testing.T) {
	s := FiscalScenario{
		InitialDebtGDP:    1.225,
		PrimaryBalanceGDP: -0.030,
		RTerminal:         0.043,
		G:                 0.045,
	}
	pts := s.Project(5)
	if math.Abs(pts[0].Value-122.5) > 0.01 {
		t.Errorf("Project[0] = %.2f%%; want 122.50%%", pts[0].Value)
	}
}

func TestProject_LengthIsYearsPlusOne(t *testing.T) {
	s := FiscalScenario{InitialDebtGDP: 1.225, PrimaryBalanceGDP: -0.030, RTerminal: 0.043, G: 0.045}
	for _, n := range []int{1, 5, 10, 20} {
		pts := s.Project(n)
		if len(pts) != n+1 {
			t.Errorf("Project(%d) returned %d points; want %d", n, len(pts), n+1)
		}
	}
}
