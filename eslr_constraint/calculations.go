// Package main — eSLR Constraint Module
//
// eSLR MECHANICS (important — read before editing):
//
// Formula:  SLR = Tier1_Capital / Total_Leverage_Exposure  ≥ 5.0%
//
// TLE (Total Leverage Exposure) = avg on-balance-sheet assets + off-balance-sheet items.
// Reserves held at the Fed ARE on-balance-sheet → they ARE in the TLE denominator.
//
// Direction of effect when reserves DECREASE (QT):
//
//	↓ Reserves → ↓ TLE → ↑ SLR  (ratio improves)
//	BUT: below ~$3T, banks become reluctant to lend in repo
//	(they can't absorb more reserve-like assets without consuming SLR capacity).
//	Sept 2019 analog: reserves fell to $1.5T → repo rate spiked to 10%.
//
// Absorption capacity per bank = max additional TLE the bank can absorb
// before SLR breaches the 5.0% regulatory floor:
//
//	ΔR_max = Tier1 / 0.05 - current_TLE
//
// Example (JPM Q4 2024): $294.9B / 0.05 - $4,837.6B = $5,898B - $4,837.6B = $1,060B
//
// ── CRITICAL LIMITATION OF TLEAbsorptionCapacity ────────────────────────────
//
// The function assumes a WORST-CASE scenario: all new reserves arrive via
// non-bank sellers (e.g., money market funds), which inflates the bank's TLE.
//
// In reality, QE routing matters:
//
//   Scenario A — Fed buys from a BANK directly:
//     Bank sells bond → receives reserves. Both are on-balance-sheet.
//     Bond exits TLE, reserves enter TLE. NET CHANGE IN TLE = 0.
//     SLR is UNAFFECTED. Bank can absorb unlimited such transactions.
//
//   Scenario B — Fed buys from a FUND (non-bank seller):
//     Fund sells bond → Fed pays reserves to fund's custodian bank.
//     Bank now has: +Reserves (asset) and +Client Deposit (liability).
//     BOTH enter TLE → TLE grows by 100% of the purchase amount.
//     SLR deteriorates proportionally to the purchase.
//
// Therefore:
//   TLEAbsorptionCapacity = MAX capacity assuming 100% Scenario B (all via funds).
//   True remaining capacity = somewhere between 0% and this maximum,
//   depending on the actual mix of bank vs non-bank sellers during QE.
//
// The function provides a CONSERVATIVE (worst-case) upper bound, not a forecast.
//
// ── DYNAMIC RESERVE FLOOR ────────────────────────────────────────────────────
//
// SystemReserveFloor() is now computed dynamically from the sum of all G-SIB
// Total Leverage Exposure values, multiplied by a 12% consensus threshold.
//
// Rationale: The reserve floor scales with bank balance sheet sizes.
// As banks grow (through organic growth or M&A), the amount of reserves
// needed to maintain smooth repo market function grows proportionally.
//
// The 12% factor (revised from the old 15% Sept-2019 analog) reflects:
//   1. Post-2019 repo stress analysis → banks need ~10-12% of TLE in reserves
//   2. Standing Repo Facility (SRF, 2021): acts as backstop, reduces floor slightly
//   3. Current FRBNY research consensus: 10-13% range, mid = 12%
//
// Reference: FRBNY Staff Report, "Reserves Were Not So Ample After All" (2022)
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
)

// ---- Data structures --------------------------------------------------------

// GSIBData mirrors the JSON file structure.
type GSIBData struct {
	MinimumRequiredPct float64   `json:"minimum_required_pct"`
	Banks              []Bank    `json:"banks"`
	Calibration        CalibData `json:"calibration"` // kept for backwards-compat / reference
}

type Bank struct {
	Name                   string  `json:"name"`
	Ticker                 string  `json:"ticker"`
	SLRPct                 float64 `json:"slr_pct"`                   // actual SLR from 10-K filing
	Tier1CapitalB          float64 `json:"tier1_capital_b"`           // Tier 1 Capital, $billions
	TotalLeverageExposureB float64 `json:"total_leverage_exposure_b"` // TLE, $billions
}

type CalibData struct {
	Sept2019ReservesB   float64 `json:"sept_2019_reserves_b"`
	TotalGSIBTleB       float64 `json:"total_gsib_tle_b"`
	EstimatedFloorLowB  float64 `json:"estimated_reserve_floor_low_b"`
	EstimatedFloorHighB float64 `json:"estimated_reserve_floor_high_b"`
}

// ---- Load data --------------------------------------------------------------

func loadGSIBData(path string) (GSIBData, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return GSIBData{}, fmt.Errorf("read gsib data: %w", err)
	}
	var d GSIBData
	if err := json.Unmarshal(b, &d); err != nil {
		return GSIBData{}, fmt.Errorf("parse gsib data: %w", err)
	}
	return d, nil
}

// ---- SLR Math ---------------------------------------------------------------

// Buffer returns a bank's SLR buffer above the regulatory minimum (percentage points).
func (b Bank) Buffer(minRequired float64) float64 {
	return b.SLRPct - minRequired
}

// TLEAbsorptionCapacity returns the maximum additional Total Leverage Exposure
// the bank can absorb before SLR breaches the minimum floor.
//
// Formula:
//
//	SLR = Tier1 / TLE ≥ min
//	After absorbing ΔR:  Tier1 / (TLE + ΔR) = min
//	→ ΔR_max = Tier1 / min - TLE
//
// ⚠ IMPORTANT LIMITATION: This assumes the WORST CASE — all new TLE arrives
// via non-bank QE (Scenario B above). For QE via bank direct sales (Scenario A),
// TLE doesn't change and real capacity is effectively unlimited.
// Use this figure as a conservative (minimum) capacity estimate only.
func (b Bank) TLEAbsorptionCapacity(minRequired float64) float64 {
	minDec := minRequired / 100.0
	capacity := (b.Tier1CapitalB / minDec) - b.TotalLeverageExposureB
	return math.Max(0, capacity)
}

// ---- System reserve floor ---------------------------------------------------

// SystemReserveFloor returns the estimated low/mid/high range for the aggregate
// reserve level below which repo market stress is expected.
//
// METHOD (dynamic, updated from Sept-2019 analog):
//
//	floor_mid = Σ(bank.TotalLeverageExposureB) × 0.12
//
// The 12% threshold reflects FRBNY research on "ample reserves" regime:
//   - Banks need ~10-13% of their TLE in reserves to operate smoothly
//   - SRF backstop (2021) allows using the lower end of that range
//   - Mid = 12%; Low = mid - $200B; High = mid + $200B
//
// This is computed DYNAMICALLY from the bank data, not from hardcoded calibration.
func SystemReserveFloor(data GSIBData) (low, mid, high float64) {
	// Sum total TLE across all G-SIBs
	totalTLE := 0.0
	for _, b := range data.Banks {
		totalTLE += b.TotalLeverageExposureB
	}

	// 12% of total G-SIB TLE = minimum reserve floor estimate
	mid = totalTLE * 0.12

	// Provide a ±$200B range around the midpoint
	low = mid - 200.0
	high = mid + 200.0

	return low, mid, high
}

// TotalGSIBTLE computes the sum of TotalLeverageExposureB across all banks.
func TotalGSIBTLE(data GSIBData) float64 {
	total := 0.0
	for _, b := range data.Banks {
		total += b.TotalLeverageExposureB
	}
	return total
}

// ReserveFloorCurve returns (BS, floor) pairs for the feasibility chart.
// The floor is approximately fixed across BS sizes (driven by bank capital,
// not Fed balance sheet size directly).
func ReserveFloorCurve(floorMid float64) [][2]float64 {
	points := make([][2]float64, 0, 25)
	for bsSize := 4000.0; bsSize <= 10000.0; bsSize += 250 {
		points = append(points, [2]float64{bsSize, floorMid})
	}
	return points
}

// ---- Output type ------------------------------------------------------------

// SLRResult holds per-bank analysis output.
type SLRResult struct {
	Bank              string  `json:"bank"`
	SLRPct            float64 `json:"slr_pct"`
	Tier1B            float64 `json:"tier1_b"`
	TlEB              float64 `json:"tle_b"`
	BufferPP          float64 `json:"buffer_pp"`
	TLECapacityB      float64 `json:"tle_capacity_b"`                // worst-case max TLE headroom
	CapitalShortfallB float64 `json:"capital_needed_to_reach_min_b"` // Tier1 deficit vs min (0 if above)
}

// AnalyseBanks runs the full per-bank analysis.
func AnalyseBanks(data GSIBData) []SLRResult {
	results := make([]SLRResult, 0, len(data.Banks))
	for _, b := range data.Banks {
		buf := b.Buffer(data.MinimumRequiredPct)
		cap := b.TLEAbsorptionCapacity(data.MinimumRequiredPct)
		shortfall := 0.0
		if buf < 0 {
			shortfall = -buf / 100.0 * b.TotalLeverageExposureB
		}
		results = append(results, SLRResult{
			Bank:              b.Name,
			SLRPct:            b.SLRPct,
			Tier1B:            b.Tier1CapitalB,
			TlEB:              b.TotalLeverageExposureB,
			BufferPP:          buf,
			TLECapacityB:      cap,
			CapitalShortfallB: shortfall,
		})
	}
	return results
}
