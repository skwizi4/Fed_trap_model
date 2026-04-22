"""
Fiscal Sustainability — Module 3 Chart
"""
import json, sys, os
import numpy as np
import matplotlib
matplotlib.use("Agg")
matplotlib.rcParams["text.parse_math"] = False
import matplotlib.pyplot as plt
import matplotlib.ticker as mticker
from matplotlib.lines import Line2D
import matplotlib.patches as mpatches

def load(path):
    with open(path) as f: return json.load(f)

try:
    d = load("results/fiscal_results.json")
except FileNotFoundError as e:
    print(f"ERROR: {e}", file=sys.stderr); sys.exit(1)

live_r     = d["live_r_pct"]
real_gr    = d["live_real_growth_pct"]
infl       = d["inflation_pct"]
g          = d["g_pct"]
rg         = d["r_minus_g_pct"]
debt_gdp   = d["debt_gdp"]
pb_gdp     = d["primary_balance_gdp_pct"]
threshold  = d["stability_threshold_rg_pct"]
exceedance = d["exceedance_pp"]
annual_chg = d["annual_debt_gdp_change_pp"]
scenarios  = d["scenarios"]

# Rate reset model parameters
rr_initial  = d.get("rate_reset_initial_pct", 3.15)
rr_rollover = d.get("rollover_fraction_pct", 17.0)  # % of debt rolling per year

BG = "#0d1117"; PANEL = "#161b22"; GRID = "#21262d"
TEXT = "#c9d1d9"; HEAD = "#f0f6fc"
RED = "#ff4444"; GOLD = "#ffd700"; GREEN = "#3fb950"
BLUE = "#4da6ff"; ORANGE = "#ff8800"; GRAY = "#6e7681"

def style_ax(ax):
    ax.set_facecolor(PANEL)
    for sp in ax.spines.values(): sp.set_edgecolor("#30363d")
    ax.tick_params(colors=TEXT, labelsize=10)
    ax.xaxis.label.set_color(TEXT); ax.yaxis.label.set_color(TEXT)
    ax.title.set_color(HEAD)
    ax.grid(True, color=GRID, linewidth=0.6, zorder=0)

fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(16, 7),
                                gridspec_kw={"wspace": 0.12})
fig.patch.set_facecolor(BG)

# ══════════════════════════════════════════════════════════
# LEFT — 10-year Debt/GDP projection
# ══════════════════════════════════════════════════════════
style_ax(ax1)

sc_colors = [RED, GOLD, GREEN]
all_projs = []

for i, sc in enumerate(scenarios):
    proj  = sc["debt_gdp_series_pct"]
    years = list(range(len(proj)))
    ax1.plot(years, proj, color=sc_colors[i], linewidth=2.5, zorder=4)
    all_projs.append((proj[-1], sc["label"], sc_colors[i]))

# End labels — staggered right side (collision-avoided)
all_projs.sort(key=lambda x: x[0], reverse=True)
y_used = []
for val, lbl, col in all_projs:
    y_pos = val
    for yu in y_used:
        if abs(y_pos - yu) < 5:
            y_pos = yu - 5
    y_used.append(y_pos)
    short = lbl.split(":")[0]   # "Bear", "Base", "Bull"
    ax1.text(len(scenarios[0]["debt_gdp_series_pct"]) - 0.1,
             y_pos, f" {short}: {val:.1f}%",
             color=col, fontsize=9.5, va="center", zorder=6)

# Today reference line
ax1.axhline(debt_gdp, color=BLUE, linewidth=1.5, linestyle="--", alpha=0.8)
ax1.text(0.15, debt_gdp + 1.2,
         f"Today: {debt_gdp:.1f}%", color=BLUE, fontsize=9)

# CBO Baseline reference — dashed gray at 133% (CBO Long-Term Budget Outlook 2025)
CBO_BASELINE = 133.0
ax1.axhline(CBO_BASELINE, color=GRAY, linewidth=1.5, linestyle=":", alpha=0.75, zorder=3)
ax1.text(0.15, CBO_BASELINE + 1.2,
         f"CBO Baseline ~{CBO_BASELINE:.0f}% (2035)",
         color=GRAY, fontsize=8.5, alpha=0.9)

# Critical zone reference
ax1.axhline(150, color=RED, linewidth=0.9, linestyle=":", alpha=0.5)
ax1.text(0.15, 151.5, "150% critical zone",
         color=RED, alpha=0.7, fontsize=8)

# Legend — upper left, away from projection lines (lines diverge rightward)
legend_el = [Line2D([0],[0], color=sc_colors[i], lw=2.5,
             label=scenarios[i]["label"]) for i in range(len(scenarios))]
legend_el.append(Line2D([0],[0], color=GRAY, lw=1.5, ls=":",
                 label=f"CBO Baseline ~{CBO_BASELINE:.0f}% (2035)"))
ax1.legend(handles=legend_el, loc="upper left",
           framealpha=0.4, labelcolor=TEXT,
           facecolor=PANEL, edgecolor="#30363d", fontsize=8.5)

# Stats box — LOWER RIGHT corner
stats = (
    f"g  = {g:.2f}%  (real {real_gr:.2f}% 4Q-avg + infl {infl:.2f}%)\n"
    f"r  = {rr_initial:.2f}% -> {live_r:.2f}% terminal\n"
    f"    exp. convergence, {rr_rollover:.0f}%/yr rollover\n"
    f"r-g (live DGS10) = {rg:+.2f}%\n"
    f"Stability threshold: r-g < {threshold:.2f}%\n"
    f"Primary balance (ex-interest): {pb_gdp:+.1f}% GDP  [CBO FY2025]\n"
    f"Instant. D/GDP change: {annual_chg:+.2f}pp/yr"
)
ax1.text(0.98, 0.04, stats, transform=ax1.transAxes,
         ha="right", va="bottom", color=TEXT, fontsize=8.0,
         family="monospace",
         bbox=dict(boxstyle="round,pad=0.4", facecolor="#0d1117",
                   edgecolor="#444", alpha=0.95), zorder=8)

# Y-axis bounds: cover all scenario end-points + CBO line + padding
all_end_vals = [p[0] for p in all_projs]
y_min = min(debt_gdp * 0.94, CBO_BASELINE - 5)
y_max = max(all_end_vals) * 1.10
ax1.set_ylim(y_min, y_max)
ax1.set_xlim(-0.2, len(scenarios[0]["debt_gdp_series_pct"]) + 0.8)
ax1.set_xlabel("Years forward from today", fontsize=11)
ax1.set_ylabel("Federal Debt / GDP  (%)", fontsize=11)
ax1.set_title("10-Year Debt/GDP Projection  (Exponential Rate Reset)\n"
              f"r: {rr_initial:.2f}% -> DGS10  ({rr_rollover:.0f}%/yr rollover) | Bear/Bull: rate +/- growth corr.",
              fontsize=11, fontweight="bold", pad=10)

# ══════════════════════════════════════════════════════════
# RIGHT — r-g Decomposition (clean waterfall)
# ══════════════════════════════════════════════════════════
style_ax(ax2)
ax2.grid(True, color=GRID, linewidth=0.6, zorder=0, axis="y")

labels = [
    "Real\ngrowth", "Inflation", "Nominal g\n(total)",
    "10Y yield r\n(DGS10)", "r - g\n(gap)",
    "Stability\nthreshold", "Exceedance\n(gap - thresh)"
]
values = [real_gr, infl, g, live_r, rg, threshold, exceedance]
colors = ["#4a6aaa", "#4a6aaa", "#5a7aba",
          ORANGE, RED if rg > 0 else GREEN,
          BLUE, RED if exceedance > 0 else GREEN]

x = np.arange(len(labels))
bars = ax2.bar(x, values, color=colors, alpha=0.88, width=0.65, zorder=3)

# Value labels — ABOVE positive bars, BELOW negative bars
for xi, v in zip(x, values):
    offset = 0.12 if v >= 0 else -0.22
    va     = "bottom" if v >= 0 else "top"
    ax2.text(xi, v + offset, f"{v:+.2f}%",
             ha="center", va=va, color=TEXT,
             fontsize=10, fontweight="bold", zorder=5)

ax2.axhline(0, color="#555", linewidth=1.0, zorder=2)

# Threshold reference
ax2.axhline(threshold, color=BLUE, linewidth=1.5, linestyle="--", alpha=0.7,
            zorder=3, label=f"Stability threshold {threshold:.2f}%")

ax2.set_xticks(x)
ax2.set_xticklabels(labels, color=TEXT, fontsize=9.5)
ax2.set_ylabel("Rate  (%)", fontsize=11)

y_abs = max(abs(v) for v in values) * 1.4
ax2.set_ylim(-y_abs * 0.35, y_abs * 1.15)

ax2.set_title("r-g Decomposition  (instantaneous, live DGS10)\n"
              "FRED: DGS10 + A191RL1Q225SBEA (4Q avg) + GFDEGDQ188S",
              fontsize=11, fontweight="bold", pad=10)

ax2.legend(loc="upper left", framealpha=0.35, labelcolor=TEXT,
           facecolor=PANEL, edgecolor="#30363d", fontsize=9)

# Debt dynamics equation — bottom right (instantaneous snapshot)
eq = (
    "Debt dynamics: D(D/Y) = (r-g) x (D/Y) - PB/Y\n"
    f"= ({rg:+.2f}% x {debt_gdp:.1f}%) - ({pb_gdp:+.1f}%)\n"
    f"= {annual_chg:+.2f}pp/yr  [live DGS10, instant.]\n"
    f"Reset: {rr_initial:.2f}% -> {live_r:.2f}%  ({rr_rollover:.0f}%/yr rollover)"
)
ax2.text(0.98, 0.04, eq, transform=ax2.transAxes,
         ha="right", va="bottom", color=TEXT, fontsize=8.5,
         family="monospace",
         bbox=dict(boxstyle="round,pad=0.4", facecolor="#0d1117",
                   edgecolor="#444", alpha=0.95), zorder=8)

# ── Shared title & footer ──────────────────────────────────
fig.suptitle("Module 3 — Fiscal Sustainability", fontsize=14,
             fontweight="bold", color=HEAD, y=1.01)
fig.text(0.5, -0.02,
         "Source: FRED (DGS10, A191RL1Q225SBEA, GFDEGDQ188S)  |  "
         "Primary balance (ex-interest): -3.0% GDP, CBO FY2025  |  "
         "CBO Long-Term Budget Outlook 2025  |  Fed Structural Trap Model",
         ha="center", fontsize=7.5, color="#484f58")

plt.savefig("results/fiscal_chart.png", dpi=160,
            bbox_inches="tight", facecolor=BG)
print("Saved: results/fiscal_chart.png")
