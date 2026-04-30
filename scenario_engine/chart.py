"""
Fed Structural Trap — Feasibility Chart v3
==========================================
Reads: results/chart_data.json
Writes: results/fed_feasibility_chart.png

TWO hard structural constraints plotted:
  Red curve   — SOMA carry breakeven (above = Fed loses money)
  Blue line   — eSLR minimum BS (left of = reserves below floor)
  Yellow zone — Both hard constraints satisfied simultaneously

One warning reference (NOT a hard constraint on these axes):
  Green dashed horizontal — Breakeven & Fiscal Warning IORB
    At this IORB the Fed hits break-even. Above it: SOMA losses accelerate
    AND short-term debt costs rise together. It is HORIZONTAL because it
    depends only on the SOMA yield/cost structure, not on balance sheet size
    (which is why drawing it as a curve vs BS would be methodologically wrong).

Fiscal sustainability (r-g framework) is analysed in Module 3 separately.
"""

import json, sys, os
import numpy as np
import matplotlib
matplotlib.use("Agg")
matplotlib.rcParams["text.parse_math"] = False  # treat $ as literal, not LaTeX
import matplotlib.pyplot as plt
import matplotlib.patches as mpatches
import matplotlib.ticker
from matplotlib.lines import Line2D

# ── Load data ──────────────────────────────────────────────────────────────────
DATA_PATH = "results/chart_data.json"
OUT_PATH  = "results/fed_feasibility_chart.png"

try:
    with open(DATA_PATH) as f:
        d = json.load(f)
except FileNotFoundError:
    print(f"ERROR: {DATA_PATH} not found.", file=sys.stderr)
    sys.exit(1)

iorb_axis    = np.array(d["iorb_axis"])
bs_axis      = np.array(d["bs_axis_b"])
feasible     = np.array(d["feasible_matrix"])

soma_curve          = np.array(d["soma_curve_iorb_vs_bs"])
eslr_min_bs         = d["eslr_min_bs_b"]
eslr_floor          = d["eslr_reserve_floor_b"]
fiscal_warning_iorb = d["fiscal_warning_iorb_pct"]   # horizontal warning line
margin_to_breakeven = d["margin_to_breakeven_pp"]      # current IORB vs breakeven

current_iorb     = d["current_iorb_pct"]
current_bs       = d["current_bs_b"]
current_reserves = d["current_reserves_b"]
feasible_pct     = d["feasible_pct"]

# ── Figure setup ───────────────────────────────────────────────────────────────
fig, ax = plt.subplots(figsize=(13, 8.5))
fig.patch.set_facecolor("#0d1117")
ax.set_facecolor("#161b22")
for spine in ax.spines.values():
    spine.set_edgecolor("#30363d")
ax.tick_params(colors="#8b949e", labelsize=10)
ax.xaxis.label.set_color("#c9d1d9")
ax.yaxis.label.set_color("#c9d1d9")
ax.title.set_color("#f0f6fc")

# ── Feasibility heatmap ────────────────────────────────────────────────────────
X, Y = np.meshgrid(bs_axis, iorb_axis)
Z    = feasible.astype(float)
cmap = matplotlib.colors.ListedColormap(["#1a2a1a", "#ffd700"])
ax.pcolormesh(X, Y, Z, cmap=cmap, vmin=0, vmax=1, alpha=0.55, zorder=1)

# ── SOMA Carry Breakeven curve (Red diagonal) ─────────────────────────────────
# Above this curve: IORB is too high relative to SOMA income → Fed loses money.
# Upward-sloping because larger BS → more SOMA income → higher IORB is tolerated.
valid = soma_curve[np.isfinite(soma_curve[:, 0])]
if len(valid):
    ax.plot(valid[:, 1], valid[:, 0],
            color="#ff4444", linewidth=2.5, zorder=4,
            label="SOMA Carry Breakeven")
    ax.fill_between(valid[:, 1], valid[:, 0], iorb_axis[-1],
                    color="#ff4444", alpha=0.07, zorder=2)

# ── eSLR Minimum BS (Blue vertical line) ──────────────────────────────────────
# Left of this line: estimated reserves fall below dynamic floor → repo stress.
ax.axvline(x=eslr_min_bs, color="#4da6ff", linewidth=2.5, linestyle="--", zorder=4,
           label=f"eSLR Min BS (reserves >= {eslr_floor/1000:.2f}T)")
ax.axvspan(bs_axis[0], eslr_min_bs, color="#4da6ff", alpha=0.06, zorder=2)

# ── Fiscal Warning — horizontal line (NOT a hard constraint on these axes) ────
# This is the SOMA breakeven IORB: the point where net carry = 0.
# Above this level, SOMA losses accelerate AND short-term debt costs rise.
# It is HORIZONTAL because it is independent of balance sheet size.
# Fiscal sustainability (r-g framework) is a separate long-run analysis
# anchored to 10Y yields, not to IORB — see Module 3.
warn_label = f"IORB = {fiscal_warning_iorb:.2f}% — Breakeven & Fiscal Warning Zone"
ax.axhline(y=fiscal_warning_iorb, color="#3fb950", linewidth=2.0,
           linestyle="--", zorder=4, label=warn_label)

# ── Current Fed position ───────────────────────────────────────────────────────
ax.scatter([current_bs], [current_iorb],
           color="#ffffff", s=140, zorder=7,
           edgecolors="#000000", linewidths=1.5, marker="o")

margin_sign = "profitable" if margin_to_breakeven > 0 else "IN LOSS"
ax.annotate(
    f" Fed Now\n IORB = {current_iorb:.2f}%\n"
    f" BS = {current_bs/1000:.2f}T\n"
    f" Reserves = {current_reserves/1000:.2f}T\n"
    f" Margin to breakeven: {margin_to_breakeven:+.2f}pp\n"
    f" ({margin_sign})",
    xy=(current_bs, current_iorb),
    color="#f0f6fc", fontsize=8.5,
    xytext=(current_bs - 2500, current_iorb + 1.0),
    arrowprops=dict(arrowstyle="->", color="#c9d1d9", lw=1.2),
    bbox=dict(boxstyle="round,pad=0.35", facecolor="#21262d",
              edgecolor="#30363d", alpha=0.90),
    zorder=8,
)

# ── Policy direction arrow ─────────────────────────────────────────────────────
ax.annotate("",
    xy=(current_bs + 280, current_iorb - 0.55),
    xytext=(current_bs, current_iorb),
    arrowprops=dict(arrowstyle="-|>", color="#ffd700", lw=2.2, mutation_scale=18),
    zorder=8)
ax.text(current_bs + 300, current_iorb - 0.62,
        "RMP + rate cuts\n(current trajectory)",
        color="#ffd700", fontsize=8, zorder=8)

# ── eSLR gap annotation ────────────────────────────────────────────────────────
gap_pct = (eslr_min_bs - current_bs) / 1000
# Draw at y=1.5 which is safely inside the grid
ax.annotate("",
    xy=(eslr_min_bs, 1.5),
    xytext=(current_bs, 1.5),
    arrowprops=dict(arrowstyle="<->", color="#ff8800", lw=1.5),
    zorder=5)
ax.text((eslr_min_bs + current_bs) / 2, 1.35,
        f"eSLR gap: {gap_pct:+.2f}T",
        color="#ff8800", fontsize=8, ha="center", zorder=8)

# ── 0% feasibility banner ─────────────────────────────────────────────────────
if feasible_pct == 0:
    ax.text(0.50, 0.52,
            "FEASIBILITY ZONE = 0%\nBoth hard constraints are\nmathematically incompatible",
            transform=ax.transAxes, ha="center", va="center",
            fontsize=13, fontweight="bold", color="#ff4444", alpha=0.35,
            zorder=3)

# ── Formatting ─────────────────────────────────────────────────────────────────
ax.set_xlabel("Fed Balance Sheet Size  ($B)", fontsize=12)
ax.set_ylabel("IORB Rate  (%)", fontsize=12)
ax.set_title(
    "Fed Structural Trap — Policy Feasibility Zone\n"
    "Yellow = Both hard structural constraints satisfied: SOMA Carry + eSLR Floor",
    fontsize=13, fontweight="bold", pad=14)

ax.set_xlim(bs_axis[0], bs_axis[-1])
ax.set_ylim(iorb_axis[0], iorb_axis[-1])

def fmt_T(x, _):
    return f"{x/1000:.1f}T"
ax.xaxis.set_major_formatter(matplotlib.ticker.FuncFormatter(fmt_T))
ax.grid(True, color="#21262d", linewidth=0.8, zorder=0)

# ── Legend ─────────────────────────────────────────────────────────────────────
legend_elements = [
    mpatches.Patch(color="#ffd700", alpha=0.55,
                   label="Feasibility Zone (SOMA + eSLR both satisfied)"),
    Line2D([0],[0], color="#ff4444", lw=2.5,
           label="SOMA Carry Breakeven — above: Fed loses money"),
    Line2D([0],[0], color="#4da6ff", lw=2.5, linestyle="--",
           label=f"eSLR Floor Min BS {eslr_min_bs/1000:.2f}T (reserves >= {eslr_floor/1000:.2f}T)"),
    Line2D([0],[0], color="#3fb950", lw=2.0, linestyle="--",
           label=f"IORB = {fiscal_warning_iorb:.2f}% — Fed in net loss at current balance sheet"),
    Line2D([0],[0], marker="o", color="#ffffff", markersize=8, lw=0,
           label="Current Fed Position"),
]
ax.legend(handles=legend_elements, loc="upper left",
          framealpha=0.25, labelcolor="#c9d1d9",
          facecolor="#161b22", edgecolor="#30363d", fontsize=8.5)

# ── Module 3 note ──────────────────────────────────────────────────────────────
note = ("Fiscal sustainability (r-g framework) analysed separately in Module 3.\n"
        "Depends on 10Y yields, not IORB — cannot be shown on this chart.")
ax.text(0.02, 0.03, note, transform=ax.transAxes,
        ha="left", va="bottom", color="#484f58", fontsize=7.5, style="italic")

# ── Footer ─────────────────────────────────────────────────────────────────────
fig.text(0.5, 0.005,
         "Data: FRED API (WSHOTSL, WSHOMCB, WRESBAL, IORB, RRPONTSYD)  |  "
         "Calibration: 2026  |  Fed Structural Trap Model",
         ha="center", fontsize=7.5, color="#484f58")

ax.text(0.98, 0.04,
        f"Feasible zone: {feasible_pct:.1f}% of ({len(iorb_axis)}x{len(bs_axis)}) grid",
        transform=ax.transAxes, ha="right", va="bottom",
        color="#8b949e", fontsize=8.5)

# ── Save ───────────────────────────────────────────────────────────────────────
os.makedirs("results", exist_ok=True)
plt.tight_layout(rect=[0, 0.02, 1, 1])
plt.savefig(OUT_PATH, dpi=160, bbox_inches="tight", facecolor=fig.get_facecolor())
print(f"Saved: {OUT_PATH}")
