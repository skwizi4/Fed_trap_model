"""
eSLR Constraint — Module 2 Chart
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
    d = load("results/eslr_results.json")
except FileNotFoundError as e:
    print(f"ERROR: {e}", file=sys.stderr); sys.exit(1)

banks    = d["banks"]
names    = [b["bank"] for b in banks]
slr_pcts = [b["slr_pct"] for b in banks]
buffers  = [b["buffer_pp"] for b in banks]
tle_cap  = [b["tle_capacity_b"] for b in banks]

floor_low  = d["reserve_floor_low_b"]
floor_mid  = d["reserve_floor_mid_b"]
floor_high = d["reserve_floor_high_b"]
live_res   = d["live_reserves_b"]
live_rrp   = d["live_onrrp_b"]
total_liq  = d["total_liquidity_b"]
total_tle  = d["total_gsib_tle_b"]
threshold  = d["floor_threshold_pct"]
MIN_SLR    = 5.0

BG = "#0d1117"; PANEL = "#161b22"; GRID = "#21262d"
TEXT = "#c9d1d9"; HEAD = "#f0f6fc"
RED = "#ff4444"; GOLD = "#ffd700"; GREEN = "#3fb950"; BLUE = "#4da6ff"

def style_ax(ax):
    ax.set_facecolor(PANEL)
    for sp in ax.spines.values(): sp.set_edgecolor("#30363d")
    ax.tick_params(colors=TEXT, labelsize=10)
    ax.xaxis.label.set_color(TEXT); ax.yaxis.label.set_color(TEXT)
    ax.title.set_color(HEAD)

fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(16, 7),
                                gridspec_kw={"wspace": 0.12})
fig.patch.set_facecolor(BG)

# ══════════════════════════════════════════════════════════
# LEFT — Per-bank SLR bars
# ══════════════════════════════════════════════════════════
style_ax(ax1)
ax1.grid(True, color=GRID, linewidth=0.6, zorder=0, axis="x")

y = np.arange(len(names))
bar_h = 0.6

bar_colors = [GREEN if b >= 1.0 else (GOLD if b >= 0.5 else RED)
              for b in buffers]

# Main SLR bar
ax1.barh(y, slr_pcts, height=bar_h, color=bar_colors, alpha=0.85, zorder=3)

# Minimum floor line
ax1.axvline(MIN_SLR, color=RED, linewidth=2.0, linestyle="--",
            zorder=5, label=f"Regulatory floor {MIN_SLR}%")

# Value + buffer label — positioned to the RIGHT of the bar, outside bar body
for i, (slr, buf) in enumerate(zip(slr_pcts, buffers)):
    ax1.text(slr + 0.08, i, f"{slr:.2f}%  +{buf:.2f}pp",
             va="center", color=TEXT, fontsize=9, zorder=6)

# TLE capacity as a SEPARATE small bar BELOW each main bar (no overlap)
max_cap = max(tle_cap)
for i, cap in enumerate(tle_cap):
    width = (cap / max_cap) * 2.0  # scale to max 2pp width
    ax1.barh(i - 0.34, width, height=bar_h * 0.28,
             left=MIN_SLR + 0.05, color=BLUE, alpha=0.5, zorder=4)
    ax1.text(MIN_SLR + 0.10 + width, i - 0.34,
             f"{cap:.0f}B", color=BLUE, fontsize=7.5, va="center")

ax1.set_yticks(y)
ax1.set_yticklabels(names, color=TEXT, fontsize=10)
ax1.set_xlabel("SLR  (%)", fontsize=11)
ax1.set_xlim(0, 10.5)
ax1.set_ylim(-0.7, len(names) - 0.3)
ax1.set_title("G-SIB eSLR Buffers — Q4 2024 (FY2025 10-K)",
              fontsize=11, fontweight="bold", pad=10)

# Legend — placed below title, no overlap with bars
legend_el = [
    mpatches.Patch(color=GREEN, alpha=0.85, label="Buffer >= 1pp"),
    mpatches.Patch(color=GOLD,  alpha=0.85, label="Buffer 0.5-1pp"),
    mpatches.Patch(color=RED,   alpha=0.85, label="Buffer < 0.5pp"),
    Line2D([0],[0], color=RED, lw=2, ls="--", label=f"Floor {MIN_SLR}%"),
    mpatches.Patch(color=BLUE, alpha=0.6, label="TLE capacity (worst-case)"),
]
ax1.legend(handles=legend_el, loc="lower right",
           bbox_to_anchor=(1.0, 0.0),
           framealpha=0.35, labelcolor=TEXT,
           facecolor=PANEL, edgecolor="#30363d", fontsize=8.5)

# ══════════════════════════════════════════════════════════
# RIGHT — System reserve comparison
# ══════════════════════════════════════════════════════════
style_ax(ax2)
ax2.grid(True, color=GRID, linewidth=0.6, zorder=0, axis="y")

cats   = ["Floor\nLow", "Floor\nMid", "Floor\nHigh",
          "Live\nReserves", "ON RRP", "Total\nLiquidity"]
vals   = [floor_low, floor_mid, floor_high, live_res, live_rrp, total_liq]
colors = ["#2a2a5a", BLUE, "#2a2a5a",
          GREEN if live_res > floor_mid else RED,
          GOLD,
          BLUE if total_liq > floor_mid else RED]

x = np.arange(len(cats))
ax2.bar(x, [v/1000 for v in vals], color=colors, alpha=0.85,
        width=0.65, zorder=3)

# Value labels — above each bar with consistent spacing
for xi, v in zip(x, vals):
    ax2.text(xi, v/1000 + 0.05, f"{v/1000:.2f}T",
             ha="center", va="bottom", color=TEXT,
             fontsize=10, fontweight="bold", zorder=5)

# Floor band
ax2.axhspan(floor_low/1000, floor_high/1000,
            color=BLUE, alpha=0.08, zorder=1)
ax2.axhline(floor_mid/1000, color=BLUE, linewidth=2.0,
            linestyle="--", zorder=4,
            label=f"Floor mid {floor_mid/1000:.2f}T  (TLE x {threshold:.0f}%)")

# Margin annotation — positioned in empty space to the right of bars
margin = live_res - floor_mid
col_m  = GREEN if margin >= 0 else RED
# Double-headed arrow between floor_mid and live_res on bar 3
ax2.annotate("",
    xy=(3, live_res/1000), xytext=(3, floor_mid/1000),
    arrowprops=dict(arrowstyle="<->", color=col_m, lw=2.0))
ax2.text(3.55, (live_res + floor_mid) / 2 / 1000,
         f"Margin\n{margin/1000:+.2f}T",
         ha="left", va="center", color=col_m,
         fontsize=10, fontweight="bold")

ax2.set_xticks(x)
ax2.set_xticklabels(cats, color=TEXT, fontsize=10)
ax2.set_ylabel("Reserve Balance  (Trillions USD)", fontsize=11)
ax2.set_ylim(0, max(vals)/1000 * 1.30)
ax2.set_title(f"System Reserves vs Dynamic Floor\n"
              f"Floor = TLE ({total_tle/1000:.1f}T) x {threshold:.0f}% = "
              f"{floor_mid/1000:.2f}T",
              fontsize=11, fontweight="bold", pad=10)

ax2.legend(loc="upper left", framealpha=0.35, labelcolor=TEXT,
           facecolor=PANEL, edgecolor="#30363d", fontsize=9)

# Methodology note — bottom right corner, small
note = ("12% threshold: post-SRF consensus\n"
        "TLE cap = worst-case (100% non-bank QE)")
ax2.text(0.98, 0.03, note, transform=ax2.transAxes,
         ha="right", va="bottom", color="#666", fontsize=8)

# ── Shared title & footer ──────────────────────────────────
fig.suptitle("Module 2 — eSLR Constraint", fontsize=14,
             fontweight="bold", color=HEAD, y=1.01)
fig.text(0.5, -0.02,
         "Source: FRED (WRESBAL, RRPONTSYD)  |  "
         "Bank SLR: FY2025 10-K filings (Q4 2024)  |  "
         "Fed Structural Trap Model",
         ha="center", fontsize=7.5, color="#484f58")

plt.savefig("results/eslr_chart.png", dpi=160,
            bbox_inches="tight", facecolor=BG)
print("Saved: results/eslr_chart.png")
