# Fed Structural Trap Model

A quantitative multi-module model demonstrating that the Federal Reserve faces a structural conflict between three simultaneous constraints — leaving no conventional exit path from its current policy regime under present calibration.

## The Thesis

The Fed cannot simultaneously achieve:
- **Small balance sheet** — needed for monetary normalisation
- **Low IORB** — needed to avoid remittance losses on reserves
- **Stable money markets** — requires reserves above the eSLR regulatory floor

This is the **Balance Sheet Trilemma** (FEDS Notes, Jan 2026), confirmed by the model's feasibility zone calculation. Under current calibration the feasibility zone shrinks toward zero, leaving no conventional exit path without regulatory or structural adjustment.

## Architecture

```
models/
├── shared/                  # Shared utilities (FRED client, Linspace, AverageValue)
├── soma_carry/              # Module 1 — SOMA Carry Engine
├── eslr_constraint/         # Module 2 — eSLR Reserve Floor
├── fiscal_sustainability/   # Module 3 — Fiscal Sustainability (r−g framework)
├── scenario_engine/         # Orchestrator — feasibility grid + master chart
└── results/                 # Output JSONs and PNGs (git-tracked as empty dir)
```

### Module 1 — SOMA Carry Engine

Computes the Fed's net interest income/loss position.

**Core equation:**
```
NetCarry = (SOMA_yield × SOMA_balance)
         − (IORB × Reserves)
         − (ONRRP_rate × ONRRP_balance)
         − OperatingExpenses
```

Key parameters (2025 Fed Annual Report):
- SOMA weighted yield: **2.15%** (old low-coupon bonds dominate)
- IORB: **live from FRED** (currently ~4.30%)
- Operating expenses: **$10B/yr**
- Deferred Asset seed: **$250B** (estimated year-end 2025)

Outputs: `results/soma_carry_results.json`, `results/soma_carry_chart.png`

### Module 2 — eSLR Reserve Floor

Computes the minimum Fed balance sheet size below which bank reserves fall beneath the regulatory floor (eSLR — Enhanced Supplementary Leverage Ratio). Below this floor, repo market stress risk rises sharply.

Outputs: `results/eslr_results.json`, `results/eslr_chart.png`

### Module 3 — Fiscal Sustainability

Analyses US federal debt trajectory under the **r−g framework** (Blanchard, IMF/CBO standard).

**Debt dynamics (IMF/CBO precise discrete-time formula):**
```
Δ(D/Y) = [(r−g)/(1+g)] × (D/Y) − PB/Y/(1+g)
```

**Rate reset model (exponential convergence):**
```
r(t) = r_terminal − (r_terminal − r_initial) × (1 − rollover)^t
```
- Initial blended average: **3.15%** (TreasuryDirect, early 2026)
- Annual rollover fraction: **17%** (~17% of debt matures each year)

**Three 10-year scenarios** anchored to live DGS10:
| Scenario | Terminal Rate | Growth | D/GDP @ 10Y |
|----------|--------------|--------|-------------|
| Bear     | DGS10 + 1pp  | g − 0.3pp | ~155–160% |
| Base     | DGS10        | g      | ~140–145% |
| Bull     | DGS10 − 1pp  | g + 0.3pp | ~130–134% |

Bull scenario matches **CBO Long-Term Budget Outlook 2025** baseline of ~133% by 2035.

Note: fiscal sustainability (r−g framework) is driven by DGS10 (10-year Treasury yield), not by IORB. These are distinct variables with a variable term premium between them. Fiscal sustainability is therefore analysed in its own module with its own chart and is not projected onto the (IORB, Balance Sheet) feasibility plane.

Outputs: `results/fiscal_results.json`, `results/fiscal_chart.png`

### Scenario Engine — Feasibility Zone

Builds a 2D grid over (IORB × Balance Sheet) space and marks each cell as feasible (both hard constraints satisfied simultaneously) or constrained (at least one violated).

**Two hard structural constraints:**
- 🔴 **SOMA Carry** — IORB must be below breakeven curve (red diagonal)
- 🔵 **eSLR Floor** — Balance Sheet must exceed minimum (blue vertical)

**One warning reference:**
- 🟢 **Fiscal Warning** — horizontal line at SOMA breakeven IORB; above this level SOMA losses accelerate and short-term debt costs rise together

Output: `results/chart_data.json`, `results/fed_feasibility_chart.png`

## Setup

### Prerequisites
- Go 1.23+
- Python 3.x with `matplotlib` and `numpy`
- [FRED API key](https://fred.stlouisfed.org/docs/api/api_key.html) (free)

### Installation
```bash
# Option 1: environment variable
export FRED_API_KEY=your_key_here

# Option 2: .env file
echo 'FRED_API_KEY=your_key_here' > .env
```

### Running

```bash
# Full pipeline: fetch live data → compute → 4 charts
make all

# Individual modules
make module1    # SOMA Carry
make module2    # eSLR Constraint
make module3    # Fiscal Sustainability
make engine     # Feasibility chart (requires modules 1–3 first)

# Redraw charts from cached JSON (no FRED calls)
make charts

# Unit tests
make test

# Compile check (no execution)
make build

# Clean outputs
make clean
```

## Data Sources

| Series | Source | Description |
|--------|--------|-------------|
| IORB | FRED | Interest on Reserve Balances, % |
| WRESBAL | FRED | Reserve Balances with Fed, $M |
| WSHOTSL | FRED | SOMA Treasuries held outright, $M |
| WSHOMCB | FRED | SOMA MBS held outright, $M |
| RRPONTSYD | FRED | ON RRP balance, $B |
| RRPONTSYOFFR | FRED | ON RRP offering rate, % |
| DGS10 | FRED | 10-Year Treasury yield, % |
| A191RL1Q225SBEA | FRED | Real GDP growth (SAAR), quarterly, % |
| GFDEGDQ188S | FRED | Federal Debt/GDP ratio, quarterly, % |

Primary balance (−3% GDP, ex-interest): CBO Budget & Economic Outlook FY2025.
SOMA yield (2.15%) and deferred asset ($250B): Fed 2025 Annual Report.

## Model Limitations and Conservative Assumptions

**SOMA yield held constant at 2.15%.** In reality, ongoing QT causes portfolio aging — short-dated low-coupon bonds mature first, so the blended yield drifts slightly upward over time. This means the model modestly overstates SOMA losses and the breakeven IORB, producing a slight conservative (pessimistic) bias. Without the full maturity composition schedule from TreasuryDirect this drift cannot be precisely modelled; the constant-yield assumption is methodologically correct for the available data. A fair characterisation: *"SOMA yield held constant at 2.15%; QT-driven portfolio aging may marginally improve yield as short-dated low-coupon bonds mature first — this creates a slight conservative bias in the model."*

**eSLR floor as a policy variable, not a physical constant.** The eSLR minimum reserve floor is a regulatory parameter, not a law of nature. A rule change — such as permanently exempting Treasuries and reserves from the SLR denominator, as discussed during the COVID period — would shift the blue vertical line left and mechanically expand the feasibility zone. The model treats the current calibration as binding; any regulatory reform would require recalibration. The conclusion is not "exit is permanently impossible" but rather "no conventional exit path exists under current calibration without such adjustment."

**Inflation channel not modelled.** The fiscal sustainability module does not incorporate the inflation channel: higher inflation raises nominal GDP growth g, improving r−g dynamics and mechanically slowing debt accumulation. This is a separate equilibrium mechanism (financial repression, Sargent-Wallace) that requires a joint macro model outside the scope of this framework. The model's debt projections should therefore be read as conditional on inflation remaining near the Fed's 2.5% trend assumption.

## Key References

- Blanchard, O. (2019). "Public Debt and Low Interest Rates." *AER*.
- CBO (2025). *Long-Term Budget Outlook 2025*.
- Federal Reserve FEDS Notes (Jan 2026). *Balance Sheet Trilemma*.
- Miran, S. (Nov 2025). "Regulatory Dominance and the Fed Balance Sheet."
- IMF Fiscal Monitor — debt dynamics methodology.
