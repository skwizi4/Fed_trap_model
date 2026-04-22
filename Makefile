GO     := /opt/homebrew/bin/go
PYTHON := python3

# ── API key: read from .env if not already in environment ─────────────────────
-include .env
export FRED_API_KEY

.PHONY: all module1 module2 module3 engine charts chart1 chart2 chart3 clean deps check-key build test

# ── Guard: fail early with a clear message if key is missing ──────────────────
check-key:
	@if [ -z "$(FRED_API_KEY)" ]; then \
		echo ""; \
		echo "  ERROR: FRED_API_KEY is not set."; \
		echo ""; \
		echo "  Option 1 — set in shell:"; \
		echo "    export FRED_API_KEY=your_key_here"; \
		echo "    make all"; \
		echo ""; \
		echo "  Option 2 — create .env file (run once):"; \
		echo "    echo 'FRED_API_KEY=your_key_here' > .env"; \
		echo "    make all"; \
		echo ""; \
		exit 1; \
	fi
	@echo "  FRED_API_KEY: set ($(shell echo $(FRED_API_KEY) | cut -c1-4)...)"

# ── Main targets ───────────────────────────────────────────────────────────────

## Run everything: fetch data → compute → all 4 charts
all: deps check-key module1 module2 module3 engine

deps:
	$(GO) mod tidy

## Module 1: SOMA Carry — FRED fetch + chart
module1: check-key
	@echo "\n=== Module 1: SOMA Carry ==="
	FRED_API_KEY=$(FRED_API_KEY) $(GO) run ./soma_carry/
	@echo "  Drawing Module 1 chart..."
	$(PYTHON) soma_carry/chart.py

## Module 2: eSLR Constraint — 10-K data + live FRED + chart
module2: check-key
	@echo "\n=== Module 2: eSLR Constraint ==="
	FRED_API_KEY=$(FRED_API_KEY) $(GO) run ./eslr_constraint/
	@echo "  Drawing Module 2 chart..."
	$(PYTHON) eslr_constraint/chart.py

## Module 3: Fiscal Sustainability — FRED fetch + chart
module3: check-key
	@echo "\n=== Module 3: Fiscal Sustainability ==="
	FRED_API_KEY=$(FRED_API_KEY) $(GO) run ./fiscal_sustainability/
	@echo "  Drawing Module 3 chart..."
	$(PYTHON) fiscal_sustainability/chart.py

## Scenario engine: feasibility grid → combined chart
engine:
	@echo "\n=== Scenario Engine + Chart ==="
	$(GO) run ./scenario_engine/

## Redraw all charts from cached JSON (no FRED calls)
charts: chart1 chart2 chart3 chart4

chart1:
	@mkdir -p results
	$(PYTHON) soma_carry/chart.py

chart2:
	@mkdir -p results
	$(PYTHON) eslr_constraint/chart.py

chart3:
	@mkdir -p results
	$(PYTHON) fiscal_sustainability/chart.py

chart4:
	@mkdir -p results
	$(PYTHON) scenario_engine/chart.py

## Compile check — all four modules
build:
	$(GO) build -o /tmp/soma_carry_bin        ./soma_carry/
	$(GO) build -o /tmp/eslr_constraint_bin   ./eslr_constraint/
	$(GO) build -o /tmp/fiscal_sust_bin       ./fiscal_sustainability/
	$(GO) build -o /tmp/scenario_engine_bin   ./scenario_engine/
	@echo "All modules compiled OK"

## Run all Go unit tests
test:
	$(GO) test ./soma_carry/ ./fiscal_sustainability/ ./shared/ -v

clean:
	rm -f results/*.json results/*.png
	@echo "Cleaned results/"
