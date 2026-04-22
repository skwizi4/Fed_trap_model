// scenario_engine/main.go
// Orchestrator — reads module outputs, builds feasibility grid, invokes Python chart.
//
// Run order:
//   1. go run ./soma_carry/          → results/soma_carry_results.json
//   2. go run ./eslr_constraint/     → results/eslr_results.json
//   3. go run ./fiscal_sustainability/ → results/fiscal_results.json
//   4. go run ./scenario_engine/     → results/chart_data.json + calls python chart
//
// Or use the Makefile: make all
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

func main() {
	fmt.Println("=== Scenario Engine — Feasibility Chart ===")
	fmt.Println()

	// ── 1. Load module results ────────────────────────────────────────────────
	var soma SOMASummary
	if err := loadJSON("results/soma_carry_results.json", &soma); err != nil {
		fatalf("Load SOMA results: %v\n(Run `go run ./soma_carry/` first)", err)
	}

	var eslr ESLRResults
	if err := loadJSON("results/eslr_results.json", &eslr); err != nil {
		fatalf("Load eSLR results: %v\n(Run `go run ./eslr_constraint/` first)", err)
	}

	var fiscal FiscalResults
	if err := loadJSON("results/fiscal_results.json", &fiscal); err != nil {
		fatalf("Load fiscal results: %v\n(Run `go run ./fiscal_sustainability/` first)", err)
	}

	fmt.Printf("  SOMA loaded:   IORB=%.2f%%, BS≈$%.0fB, Breakeven=%.2f%%\n",
		soma.IONRBRate, soma.SOMABalanceB, soma.BreakevenIORBPct)
	fmt.Printf("  eSLR loaded:   Reserve floor = $%.0fB\n", eslr.FloorMidB)
	fmt.Printf("  Fiscal loaded: r−g = %+.2f%%, stability threshold = %.2f%%\n",
		fiscal.RMinusG, fiscal.StabilityThreshold)

	// ── 2. Build feasibility grid ─────────────────────────────────────────────
	const iorbSteps = 51
	const bsSteps = 61

	iorbAxis := linspace(1.0, 6.0, iorbSteps)
	bsAxis := linspace(4000, 10000, bsSteps)

	grid, feasibleCount := FeasibilityGrid(
		soma, eslr.FloorMidB,
		[2]float64{1.0, 6.0}, iorbSteps,
		[2]float64{4000, 10000}, bsSteps,
	)

	fmt.Printf("\n  Feasibility zone: %d / %d cells (%.1f%% of space)\n",
		feasibleCount, len(grid),
		float64(feasibleCount)/float64(len(grid))*100)

	if feasibleCount == 0 {
		fmt.Println("\n  *** WARNING: Zero feasibility zone detected! ***")
		fmt.Println("  The three constraints are incompatible at current calibration.")
		fmt.Println("  This IS the thesis — the Fed has no viable exit path.")
		fmt.Println()
	}

	// ── 3. Build chart data ───────────────────────────────────────────────────
	chartData := BuildChartData(
		soma, eslr.FloorMidB,
		grid, feasibleCount, iorbAxis, bsAxis,
	)

	if err := os.MkdirAll("results", 0755); err != nil {
		fatalf("mkdir results: %v", err)
	}

	b, _ := json.MarshalIndent(chartData, "", "  ")
	if err := os.WriteFile("results/chart_data.json", b, 0644); err != nil {
		fatalf("write chart_data.json: %v", err)
	}
	fmt.Println("  Wrote results/chart_data.json")

	// ── 4. Invoke Python matplotlib chart ─────────────────────────────────────
	fmt.Println("\n  Calling Python chart script...")
	if err := runPythonChart(); err != nil {
		fmt.Fprintf(os.Stderr, "  WARN: Python chart failed: %v\n", err)
		fmt.Println("  (Install matplotlib: pip install matplotlib)")
	} else {
		fmt.Println("  Chart saved to results/fed_feasibility_chart.png")
	}

	fmt.Println("\n=== Done ===")
}

// runPythonChart calls the matplotlib script via os/exec.
func runPythonChart() error {
	pythons := []string{"python3", "python", "/Library/Frameworks/Python.framework/Versions/3.13/bin/python3"}
	script := "scenario_engine/chart.py"

	for _, py := range pythons {
		cmd := exec.Command(py, script)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return fmt.Errorf("no working python3 found or script failed")
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "ERROR: "+format+"\n", args...)
	os.Exit(1)
}
