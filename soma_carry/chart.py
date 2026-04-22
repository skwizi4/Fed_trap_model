"""
SOMA Carry Engine — Module 1 Chart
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
    r  = load("results/soma_carry_results.json")
    sc = load("results/soma_carry_scenarios.json")
except FileNotFoundError as e:
    print(f"ERROR: {e}", file=sys.stderr); sys.exit(1)

soma_b     = r["soma_balance_b"]
reserves_b = r["reserves_b"]
onrrp_b    = r["onrrp_balance_b"]
onrrp_rate = r["onrrp_rate_pct"] / 100
soma_yield = r["soma_weighted_yield_pct"] / 100
op_ex      = r["operating_expenses_b"]
iorb_live  = r["iorb_rate_pct"]
breakeven  = r["breakeven_iorb_pct"]
net_carry  = r["net_carry_annual_b"]
deferred   = r["deferred_asset_seed_b"]

BG = "#0d1117"; PANEL = "#161b22"; GRID = "#21262d"
TEXT = "#c9d1d9"; HEAD = "#f0f6fc"
RED = "#ff4444"; GOLD = "#ffd700"; GREEN = "#3fb950"; BLUE = "#4da6ff"

def style_ax(ax):
    ax.set_facecolor(PANEL)
    for sp in ax.spines.values(): sp.set_edgecolor("#30363d")
    ax.tick_params(colors=TEXT, labelsize=10)
    ax.xaxis.label.set_color(TEXT); ax.yaxis.label.set_color(TEXT)
    ax.title.set_color(HEAD)
    ax.grid(True, color=GRID, linewidth=0.6, zorder=0)

fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(16, 7),
                                gridspec_kw={"wspace": 0.10})
fig.patch.set_facecolor(BG)

# ══════════════════════════════════════════════════════════
# LEFT — Breakeven IORB vs Balance Sheet
# ══════════════════════════════════════════════════════════
style_ax(ax1)

bs_axis   = np.linspace(4000, 10000, 400)
onrrp_cost = onrrp_rate * onrrp_b
soma_est  = np.maximum(0, bs_axis - 500)
be_curve  = (soma_yield * soma_est - onrrp_cost - op_ex) / reserves_b * 100

ax1.fill_between(bs_axis, be_curve, 8.5, color=RED,   alpha=0.07)
ax1.fill_between(bs_axis, 0,        be_curve, color=GREEN, alpha=0.05)
ax1.plot(bs_axis, be_curve, color=RED, linewidth=2.5, zorder=4,
         label="Breakeven IORB")

# Horizontal reference lines — with labels on the right edge
current_bs = soma_b + 500
ax1.axhline(breakeven, color=GOLD, linewidth=1.3, linestyle=":", zorder=3)
ax1.axhline(iorb_live, color="#777", linewidth=1.0, linestyle="--", alpha=0.6)

ax1.text(10050, breakeven, f"Breakeven\n{breakeven:.2f}%",
         color=GOLD, fontsize=8.5, va="center")
ax1.text(10050, iorb_live, f"Live IORB\n{iorb_live:.2f}%",
         color="#aaa", fontsize=8.5, va="center")

# Current Fed dot — annotation offset LEFT to keep inside plot
ax1.scatter([current_bs], [iorb_live], color="white", s=130, zorder=7,
            edgecolors="black", linewidths=1.5)
ax1.annotate(
    f"Fed Now\nIORB={iorb_live:.2f}%\nBS={current_bs/1000:.2f}T\nCarry={net_carry:+.1f}B/yr",
    xy=(current_bs, iorb_live), color=HEAD, fontsize=8.5,
    xytext=(current_bs - 2200, iorb_live + 1.8),
    arrowprops=dict(arrowstyle="->", color="#aaa", lw=1.2),
    bbox=dict(boxstyle="round,pad=0.35", facecolor="#21262d",
              edgecolor="#555", alpha=0.92), zorder=8)

# Shaded zone labels (inside zones, no overlap)
ax1.text(4200, (breakeven + 8.5) / 2, "Fed loses money",
         color=RED, alpha=0.7, fontsize=9, va="center")
ax1.text(4200, breakeven / 2, "Fed profitable",
         color=GREEN, alpha=0.7, fontsize=9, va="center")

ax1.set_xlabel("Fed Balance Sheet Size", fontsize=11)
ax1.set_ylabel("IORB Rate  (%)", fontsize=11)
ax1.set_title("SOMA Carry — Breakeven IORB vs Balance Sheet\n"
              "(Reserves fixed at live level; SOMA scales with BS)",
              fontsize=11, fontweight="bold", pad=10)
ax1.set_xlim(4000, 10000)
ax1.set_ylim(0, 8.5)
ax1.xaxis.set_major_formatter(mticker.FuncFormatter(
    lambda x, _: f"{x/1000:.0f}T"))

# Parameter table — bottom left, below the profitable zone
params = (
    f"SOMA Yield:   {soma_yield*100:.2f}%  (2025 Fed financials)\n"
    f"Op Expenses:  {op_ex:.0f}B/yr\n"
    f"Reserves:     {reserves_b:.0f}B  (fixed)\n"
    f"ON RRP:       {onrrp_b:.1f}B"
)
ax1.text(0.02, 0.04, params, transform=ax1.transAxes,
         color=TEXT, fontsize=8, family="monospace",
         bbox=dict(boxstyle="round,pad=0.4", facecolor="#0d1117",
                   edgecolor="#30363d", alpha=0.95), zorder=8,
         va="bottom")

# Legend — top left, above the info box
ax1.legend(loc="upper left", framealpha=0.3, labelcolor=TEXT,
           facecolor=PANEL, edgecolor="#30363d", fontsize=9)

# ══════════════════════════════════════════════════════════
# RIGHT — Deferred Asset Projection
# ══════════════════════════════════════════════════════════
style_ax(ax2)

sc_colors  = [RED, GOLD, GREEN]
sc_end_vals = []

for i, s in enumerate(sc):
    pts  = s["points"]
    if not pts: continue
    vals = [p["Value"] for p in pts]
    ax2.plot(range(len(vals)), vals, color=sc_colors[i],
             linewidth=2.5, zorder=4)
    sc_end_vals.append((i, len(vals)-1, vals[-1], s["label"]))

# End-of-line labels: stagger vertically by 8B to prevent overlap
sc_end_vals.sort(key=lambda x: x[2], reverse=True)
offsets = [0, -12, -24]  # vertical stagger (B)
for rank, (i, xend, yend, lbl) in enumerate(sc_end_vals):
    yoff = offsets[rank]
    ax2.annotate(
        f" {lbl.split('(')[0].strip()}\n {yend:.0f}B",
        xy=(xend, yend), xytext=(xend - 1.0, yend + yoff),
        color=sc_colors[i], fontsize=8.5, va="center",
        arrowprops=dict(arrowstyle="-", color=sc_colors[i], lw=0.8),
        zorder=8)

# ── Y-axis: explicit bounds from all three scenarios ─────────────────────────
# Collect every projected value across all scenarios, then pad ≥45B below
# the minimum so the lowest end-label annotation (-24B stagger) is always
# visible. Same padding applied above for symmetry.
all_proj_vals = []
for s in sc:
    if s.get("points"):
        all_proj_vals.extend([p["Value"] for p in s["points"]])
if all_proj_vals:
    v_min = min(all_proj_vals)
    v_max = max(all_proj_vals)
    pad = max((v_max - v_min) * 0.13, 45)   # ≥45B covers -24B stagger + margin
    ax2.set_ylim(v_min - pad, v_max + pad)

# Seed line
ax2.axhline(deferred, color="#555", linewidth=1.0, linestyle=":",
            alpha=0.8, zorder=2)
ax2.text(0.3, deferred + max(4, (v_max - v_min) * 0.01 if all_proj_vals else 4),
         f"Seed: {deferred:.0f}B (year-end 2025)",
         color="#888", fontsize=8)

# Legend — manually, in upper right
legend_items = [
    Line2D([0],[0], color=sc_colors[j], lw=2.5, label=sc[j]["label"])
    for j in range(min(3, len(sc)))
]
ax2.legend(handles=legend_items, loc="upper right",
           framealpha=0.3, labelcolor=TEXT,
           facecolor=PANEL, edgecolor="#30363d", fontsize=8.5)

ax2.set_xlabel("Months forward (from today)", fontsize=11)
ax2.set_ylabel("Deferred Asset Balance  (B USD)", fontsize=11)
ax2.set_title("Deferred Asset — 12-Month Projection\n"
              "Bear / Base / Bull  (±1pp from live IORB)",
              fontsize=11, fontweight="bold", pad=10)
if sc and sc[0]["points"]:
    ax2.set_xlim(0, len(sc[0]["points"]) - 1)

# Source note — bottom right, small
ax2.text(0.98, 0.03,
         f"IORB={iorb_live:.2f}%  SOMA={soma_b/1000:.2f}T\nBreakeven={breakeven:.2f}%",
         transform=ax2.transAxes, ha="right", va="bottom",
         color="#666", fontsize=7.5)

# ── Shared title & footer ──────────────────────────────────
fig.suptitle("Module 1 — SOMA Carry Engine", fontsize=14,
             fontweight="bold", color=HEAD, y=1.01)
fig.text(0.5, -0.02,
         "Source: FRED (WSHOTSL, WSHOMCB, WRESBAL, IORB, RRPONTSYD)  |  "
         "Yield: Fed 2025 Annual Report  |  Fed Structural Trap Model",
         ha="center", fontsize=7.5, color="#484f58")

plt.savefig("results/soma_carry_chart.png", dpi=160,
            bbox_inches="tight", facecolor=BG)
print("Saved: results/soma_carry_chart.png")
