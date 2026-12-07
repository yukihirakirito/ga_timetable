"""Phân tích kết quả M6: bảng, kiểm định, biểu đồ. Cách phân tích chốt ở docs/plan-m6.md, mục "Cách phân tích"
(commit trước khi có số liệu); file này là bản thực thi của mục đó, đừng sửa sau khi đã thấy kết quả.

    uv run --project solver python tools/experiments/analyze.py          # exp1 + exp2 -> results/report/
    uv run --project solver python tools/experiments/analyze.py smoke    # thử trên dữ liệu chạy thử

Mọi so sánh lấy kết quả **cắt tại ngân sách T** từ lịch sử từng lần chạy (điểm tốt nhất của dòng lịch sử cuối cùng có
elapsed <= T), vì GA chỉ kiểm giờ sau mỗi thế hệ nên thường chạy lố.
"""

from __future__ import annotations

import csv
import itertools
import json
import statistics
import sys
import warnings
from dataclasses import asdict, dataclass
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
warnings.filterwarnings("ignore", message="All-NaN slice")
import matplotlib.pyplot as plt
import numpy as np

HERE = Path(__file__).resolve().parent
RESULTS = HERE / "results"
ALPHA = 0.05
HARD = 10_000

# Thứ tự cố định, màu đi theo cấu hình (bảng màu đã kiểm tra mù màu, xem dataviz/palette.md)
TRIO = ("ga", "ga_nox", "ils")                       # một trục: lai ghép (ga vs ga_nox), quần thể (ga_nox vs ils)
EXP1 = (*TRIO, "restart")
ABLATION = ("ga", "ga_nox", "ga_nols", "ga_nowalk", "ga_nodsatur")
COLOR = {"ga": "#257de0", "ga_nox": "#f47230", "ils": "#00b894", "restart": "#f2a600"}
STYLE = {"ga": "-", "ga_nox": "--", "ils": "-.", "restart": ":"}
LABEL = {"ga": "GA đầy đủ", "ga_nox": "GA không lai ghép", "ils": "ILS", "restart": "Khởi động lại",
         "ga_nols": "GA không tìm kiếm cục bộ", "ga_nowalk": "GA, walk_prob = 0", "ga_nodsatur": "GA không DSatur"}
TEXT, TEXT2, GRID = "#191919", "#666666", "#e6e6e6"
DATASETS = ("small", "medium", "large")


# --- đọc và cắt ----------------------------------------------------------------

@dataclass
class Run:
    dataset: str
    config: str
    seed: int
    budget: float
    fit_T: float          # tốt nhất trong ngân sách (cắt theo lịch sử)
    hard_T: int
    fit_final: float      # tốt nhất của cả lần chạy (GA có thể lố tới một thế hệ)
    cut_gap_s: float      # T - elapsed của dòng lịch sử cuối cùng trong ngân sách
    cut_loss: float       # fit_T - fit_final: phần GA mất vì bị cắt
    gen0: float           # tốt nhất lúc khởi tạo (thế hệ 0 / vòng 0)
    steps: int            # số thế hệ (GA) hoặc số vòng (ILS) của cả lần chạy
    evals: int            # của cả lần chạy
    moves: int
    dsatur_s: float
    elapsed_s: float
    started_at: str
    on_battery: bool      # run.py ghi máy chạy bằng pin ở đầu hoặc cuối lần chạy
    history: list

    def row(self) -> dict:
        d = asdict(self)
        d.pop("history")
        return d


def cut(history: list[dict], key: str, limit: float) -> dict | None:
    """Dòng lịch sử cuối cùng có history[key] <= limit (lịch sử ILS đã lọc vẫn đúng: điểm tốt nhất là hàm bậc thang)."""
    last = None
    for row in history:
        if row[key] > limit:
            break
        last = row
    return last


def load(dirs: list[Path]) -> list[Run]:
    runs = {}
    for d in dirs:
        for path in sorted(p for ds in DATASETS for p in (d / ds).glob("*.json")):
            r = json.loads(path.read_text(encoding="utf-8"))
            h = r["history"]
            for row in h:
                row["t"] = row["elapsed_ms"] / 1000
            T = r["budget_s"]
            c = cut(h, "t", T) or h[0]
            runs[(r["dataset"], r["config"], r["seed"])] = Run(
                r["dataset"], r["config"], r["seed"], T, c["best_fitness"], c["hard_violations"], r["fitness"],
                T - c["t"], c["best_fitness"] - r["fitness"], h[0]["best_fitness"],
                r.get("generations", r.get("iterations")), r["evals"], r["moves"], r["dsatur_s"], r["elapsed_s"], r["started_at"],
                False in r.get("on_ac", {}).values(), h)
    return list(runs.values())


def pick(runs: list[Run], dataset: str, config: str, seeds=None) -> list[Run]:
    out = [r for r in runs if r.dataset == dataset and r.config == config and (seeds is None or r.seed in seeds)]
    return sorted(out, key=lambda r: r.seed)


# --- thống kê --------------------------------------------------------------------

def wilcoxon_exact(d: list[float]) -> tuple[float, int]:
    """Wilcoxon signed-rank hai phía, chính xác (liệt kê 2^n cách gán dấu). Bỏ hiệu bằng 0, hạng trung bình khi hoà.
    Trả về (p, n đã dùng)."""
    d = [x for x in d if x != 0]
    n = len(d)
    if n == 0:
        return 1.0, 0
    a = np.abs(d)
    order = np.argsort(a, kind="stable")
    ranks = np.empty(n)
    i = 0
    while i < n:                                        # hạng trung bình cho các |d| bằng nhau
        j = i
        while j + 1 < n and a[order[j + 1]] == a[order[i]]:
            j += 1
        ranks[order[i: j + 1]] = (i + j) / 2 + 1
        i = j + 1
    obs = abs(float(np.sum(np.sign(d) * ranks)))
    signs = np.array(list(itertools.product((-1, 1), repeat=n)))
    null = np.abs(signs @ ranks)
    return float(np.mean(null >= obs - 1e-9)), n


def holm(ps: list[float]) -> list[float]:
    m = len(ps)
    order = sorted(range(m), key=lambda i: ps[i])
    out, running = [0.0] * m, 0.0
    for k, i in enumerate(order):
        running = max(running, min(1.0, (m - k) * ps[i]))
        out[i] = running
    return out


def fmt(x: float, digits: int = 1) -> str:
    return f"{x:,.{digits}f}".replace(",", " ")


def describe(vals: list[float]) -> dict:
    return {"n": len(vals), "median": statistics.median(vals), "mean": statistics.fmean(vals),
            "sd": statistics.stdev(vals) if len(vals) > 1 else 0.0, "best": min(vals), "worst": max(vals)}


# --- bảng ----------------------------------------------------------------------------

def table(header: list[str], rows: list[list[str]]) -> str:
    lines = ["| " + " | ".join(header) + " |", "|" + "|".join("---" for _ in header) + "|"]
    lines += ["| " + " | ".join(r) + " |" for r in rows]
    return "\n".join(lines)


def exp1_tables(runs: list[Run]) -> tuple[list[str], list[dict]]:
    md, tests = [], []
    datasets = [d for d in DATASETS if pick(runs, d, "ga")]
    md.append("## Thực nghiệm 1: cùng ngân sách thời gian\n")
    md.append("Phạt (fitness, càng nhỏ càng tốt) **cắt tại ngân sách T**. "
              "`cứng` = số lần chạy còn vi phạm cứng tại T. `bước` = số thế hệ (GA) hoặc số vòng (ILS), trung vị. "
              "`lần chấm` = số lần gọi evaluate(), trung vị. `khởi tạo xong` = lúc có điểm đầu tiên (GA: cả quần "
              "thể ban đầu; ILS: lời giải xuất phát), trung vị.\n")
    for ds in datasets:
        rows = []
        for cfg in EXP1:
            rs = pick(runs, ds, cfg)
            if not rs:
                continue
            s = describe([r.fit_T for r in rs])
            rows.append([LABEL[cfg], str(s["n"]), fmt(s["median"]), f"{fmt(s['mean'])} ± {fmt(s['sd'])}",
                         fmt(s["best"]), fmt(s["worst"]), str(sum(r.hard_T > 0 for r in rs)),
                         str(int(statistics.median(r.steps for r in rs))),
                         str(int(statistics.median(r.evals for r in rs))),
                         fmt(statistics.median(r.dsatur_s for r in rs)) + " s",
                         fmt(statistics.median(r.history[0]["t"] for r in rs)) + " s"])
        md.append(f"### {ds} (T = {pick(runs, ds, 'ga')[0].budget:.0f} s)\n")
        md.append(table(["cấu hình", "n", "trung vị", "TB ± độ lệch", "tốt nhất", "tệ nhất", "cứng", "bước",
                         "lần chấm", "DSatur", "khởi tạo xong"], rows) + "\n")

    # So sánh chính: GA vs ILS, bắt cặp theo seed, một kiểm định mỗi bộ, Holm trên các bộ
    for ds in datasets:
        ga, ils = pick(runs, ds, "ga"), pick(runs, ds, "ils")
        seeds = sorted({r.seed for r in ga} & {r.seed for r in ils})
        g = {r.seed: r for r in ga}
        i = {r.seed: r for r in ils}
        d_strict = [g[s].fit_T - i[s].fit_T for s in seeds]
        d_generous = [g[s].fit_final - i[s].fit_T for s in seeds]
        p1, n1 = wilcoxon_exact(d_strict)
        p2, _ = wilcoxon_exact(d_generous)
        tests.append({"dataset": ds, "n": len(seeds), "n_nonzero": n1,
                      "ga_wins": sum(x < 0 for x in d_strict), "ties": sum(x == 0 for x in d_strict),
                      "median_diff": statistics.median(d_strict), "p": p1,
                      "median_diff_generous": statistics.median(d_generous), "p_generous": p2,
                      "cut_gap_s": statistics.median(g[s].cut_gap_s for s in seeds),
                      "cut_loss": statistics.median(g[s].cut_loss for s in seeds)})
    for key in ("p", "p_generous"):
        for t, ph in zip(tests, holm([t[key] for t in tests])):
            t[key + "_holm"] = ph
    for t in tests:
        t["verdict"] = verdict(t)

    md.append("### So sánh chính: GA đầy đủ vs ILS (khai báo trước)\n")
    md.append("Hiệu = GA − ILS theo từng seed (âm: GA tốt hơn). Wilcoxon signed-rank chính xác, hai phía, "
              "bắt cặp theo seed; p hiệu chỉnh Holm trên 3 bộ. `nới cho GA`: GA lấy kết quả cả lần chạy "
              "(lố tới một thế hệ) thay vì cắt tại T. `GA mất vì cắt`: trung vị khoảng thời gian và mức phạt GA "
              "bị cắt mất.\n")
    md.append(table(["bộ", "GA thắng", "trung vị hiệu", "p (Holm)", "trung vị hiệu, nới cho GA",
                     "p nới (Holm)", "GA mất vì cắt", "kết luận"],
                    [[t["dataset"], f"{t['ga_wins']}/{t['n']}" + (f" ({t['ties']} hoà)" if t["ties"] else ""),
                      fmt(t["median_diff"]), f"{t['p_holm']:.4f}", fmt(t["median_diff_generous"]),
                      f"{t['p_generous_holm']:.4f}", f"{t['cut_gap_s']:.1f} s / {fmt(t['cut_loss'])}",
                      t["verdict"]] for t in tests]) + "\n")

    # Mô tả, không kiểm định: hai bước trên trục lai ghép / quần thể, và khởi động lại
    md.append("### Mô tả (không kiểm định): từng bước trên trục\n")
    md.append("Thắng x/n = số seed cấu hình bên trái có phạt tại T nhỏ hơn bên phải. Chỉ để mô tả: "
              "phép so sánh có kiểm định duy nhất là GA vs ILS ở trên.\n")
    rows = []
    for ds in datasets:
        for a, b, what in (("ga", "ga_nox", "lai ghép"), ("ga_nox", "ils", "quần thể"), ("ils", "restart", "đi tiếp")):
            ra, rb = {r.seed: r for r in pick(runs, ds, a)}, {r.seed: r for r in pick(runs, ds, b)}
            seeds = sorted(ra.keys() & rb.keys())
            if not seeds:
                continue
            d = [ra[s].fit_T - rb[s].fit_T for s in seeds]
            rows.append([ds, f"{LABEL[a]} vs {LABEL[b]}", what, f"{sum(x < 0 for x in d)}/{len(d)}",
                         fmt(statistics.median(d))])
    md.append(table(["bộ", "so", "công của", "thắng", "trung vị hiệu"], rows) + "\n")
    restart = [r for r in runs if r.config == "restart"]
    if restart:
        beat = sum(r.fit_T < r.gen0 - 1e-9 for r in restart)
        md.append(f"Khởi động lại: {beat}/{len(restart)} lần chạy có một lần khởi động lại nào đó tốt hơn điểm "
                  f"xuất phát DSatur.\n")
    return md, tests


def verdict(t: dict) -> str:
    """Luật chốt trước (docs/plan-m6.md): GA thắng chỉ cần kiểm định chặt (cắt tại T, bất lợi cho GA);
    ILS thắng phải đạt cả kiểm định chặt lẫn bản nới cho GA. Còn lại: không phân biệt được."""
    if t["p_holm"] < ALPHA and t["median_diff"] < 0:
        return "GA tốt hơn"
    if t["p_holm"] < ALPHA and t["median_diff"] > 0 and t["p_generous_holm"] < ALPHA and t["median_diff_generous"] > 0:
        return "ILS tốt hơn"
    return "không phân biệt được"


def evals_table(runs: list[Run]) -> tuple[list[str], dict]:
    md = ["## Theo số lần chấm (không phụ thuộc máy)\n",
          "Cắt mọi lần chạy tại E = số lần chấm nhỏ nhất mà mọi lần chạy GA, GA không lai ghép, ILS của bộ đó đều "
          "đạt tới. Khởi động lại không có trong bảng: mỗi vòng của nó tốn 500 bước cải thiện thay vì 150, nên "
          "một lần chấm của nó không cùng cỡ công sức. `lần dời thử` = Workspace.moves tại E, trung vị.\n"]
    rows, E_by = [], {}
    for ds in DATASETS:
        rs = [r for cfg in TRIO for r in pick(runs, ds, cfg)]
        if not rs:
            continue
        E = min(r.evals for r in rs)
        E_by[ds] = E
        for cfg in TRIO:
            cr = pick(runs, ds, cfg)
            cuts = [cut(r.history, "evals", E) for r in cr]
            s = describe([c["best_fitness"] for c in cuts])
            rows.append([ds, str(E), LABEL[cfg], fmt(s["median"]), f"{fmt(s['mean'])} ± {fmt(s['sd'])}",
                         str(int(statistics.median(c["moves"] for c in cuts)))])
    md.append(table(["bộ", "E", "cấu hình", "trung vị", "TB ± độ lệch", "lần dời thử"], rows) + "\n")
    return md, E_by


def ablation_table(runs: list[Run]) -> list[str]:
    md = ["## Thực nghiệm 2: ablation (mô tả, 5 seed)\n",
          "GA đầy đủ và GA không lai ghép lấy seed 0–4 của thực nghiệm 1. `khởi tạo` = tốt nhất ở thế hệ 0; "
          "`không cải thiện` = số lần chạy kết thúc đúng bằng điểm khởi tạo. Biến thể không DSatur không trả "
          "thời gian DSatur (cột DSatur), nên có thêm chừng ấy giây tìm kiếm trong cùng ngân sách.\n"]
    rows = []
    for ds in DATASETS:
        if not pick(runs, ds, "ga_nols"):
            continue
        for cfg in ABLATION:
            rs = pick(runs, ds, cfg, seeds=range(5))
            if not rs:
                continue
            s = describe([r.fit_T for r in rs])
            rows.append([ds, LABEL[cfg], fmt(s["median"]), f"{fmt(s['mean'])} ± {fmt(s['sd'])}",
                         str(sum(r.hard_T > 0 for r in rs)), fmt(statistics.median(r.gen0 for r in rs)),
                         f"{sum(abs(r.fit_T - r.gen0) < 1e-9 for r in rs)}/{len(rs)}",
                         str(int(statistics.median(r.steps for r in rs))),
                         str(int(statistics.median(r.evals for r in rs))),
                         fmt(statistics.median(r.dsatur_s for r in rs)) + " s"])
    if not rows:
        return []
    md.append(table(["bộ", "biến thể", "trung vị", "TB ± độ lệch", "cứng", "khởi tạo", "không cải thiện",
                     "thế hệ", "lần chấm", "DSatur"], rows) + "\n")
    return md


# --- biểu đồ --------------------------------------------------------------------------

def style(ax, title: str, xlabel: str, ylabel: str) -> None:
    ax.set_title(title, color=TEXT, fontsize=11, loc="left")
    ax.set_xlabel(xlabel, color=TEXT2)
    ax.set_ylabel(ylabel, color=TEXT2)
    ax.grid(True, color=GRID, linewidth=0.8)
    ax.set_axisbelow(True)
    for side in ("top", "right"):
        ax.spines[side].set_visible(False)
    for side in ("left", "bottom"):
        ax.spines[side].set_color(GRID)
    ax.tick_params(colors=TEXT2)


def step_values(history: list[dict], key: str, xs: np.ndarray) -> np.ndarray:
    k = np.array([row[key] for row in history], dtype=float)
    v = np.array([row["best_fitness"] for row in history], dtype=float)
    idx = np.searchsorted(k, xs, side="right") - 1
    return np.where(idx >= 0, v[np.maximum(idx, 0)], np.nan)


def convergence(runs: list[Run], ds: str, key: str, limit: float, configs, path: Path, xlabel: str) -> None:
    xs = np.linspace(0, limit, 300)
    fig, ax = plt.subplots(figsize=(7.5, 4.2), dpi=150)
    tops, bottoms, ends = [], [], []
    for cfg in configs:
        rs = pick(runs, ds, cfg)
        if not rs:
            continue
        Y = np.array([step_values(r.history, key, xs) for r in rs])
        # Chỉ vẽ khi mọi seed đã có điểm: nếu không, một seed khởi tạo xong muộn (điểm cao) làm trung vị đi lên
        ok = ~np.isnan(Y).any(axis=0)
        with np.errstate(all="ignore"):
            med = np.where(ok, np.nanmedian(Y, axis=0), np.nan)
            q1 = np.where(ok, np.nanpercentile(Y, 25, axis=0), np.nan)
            q3 = np.where(ok, np.nanpercentile(Y, 75, axis=0), np.nan)
        ax.fill_between(xs, q1, q3, color=COLOR[cfg], alpha=0.15, linewidth=0)
        ax.plot(xs, med, STYLE[cfg], color=COLOR[cfg], linewidth=2, label=LABEL[cfg])
        valid = med[~np.isnan(med)]
        if len(valid):
            feasible = valid[valid < HARD]
            if len(feasible):
                tops.append(np.percentile(feasible, 90) if cfg != "restart" else feasible[0])
            bottoms.append(np.nanmin(q1))
            ends.append((valid[-1], cfg))
    if tops:
        lo, hi = min(bottoms), max(tops)
        pad = (hi - lo) * 0.08
        ax.set_ylim(lo - pad, hi + pad)
    # Nhãn trực tiếp ở cuối đường (chữ màu chữ, không màu series); giãn ra nếu chồng nhau
    ends.sort()
    y0, y1 = ax.get_ylim()
    min_gap, last = (y1 - y0) * 0.06, -np.inf
    for v, cfg in ends:
        y = max(min(v, y1), last + min_gap)
        last = y
        ax.annotate(LABEL[cfg], (xs[-1], y), xytext=(6, 0), textcoords="offset points", va="center",
                    fontsize=8.5, color=TEXT, annotation_clip=False)
    style(ax, f"{ds}: phạt tốt nhất (trung vị, dải 25–75%, {len(pick(runs, ds, configs[0]))} seed)",
          xlabel, "phạt (càng nhỏ càng tốt)")
    ax.legend(frameon=False, fontsize=8.5, loc="upper right", labelcolor=TEXT)
    fig.tight_layout()
    fig.savefig(path)
    plt.close(fig)


def ablation_plot(runs: list[Run], ds: str, path: Path) -> None:
    cfgs = [c for c in ABLATION if pick(runs, ds, c, seeds=range(5))]
    fig, ax = plt.subplots(figsize=(7.5, 0.6 * len(cfgs) + 1.2), dpi=150)
    feasible = [r.fit_T for c in cfgs for r in pick(runs, ds, c, seeds=range(5)) if r.hard_T == 0]
    if not feasible:
        plt.close(fig)
        return
    lo, hi = min(feasible), max(feasible)
    pad = (hi - lo) * 0.1 or 1
    clip = hi + pad
    for y, cfg in enumerate(reversed(cfgs)):
        rs = pick(runs, ds, cfg, seeds=range(5))
        xs = [min(r.fit_T, clip) for r in rs]
        ax.scatter(xs, [y] * len(xs), s=36, color="#257de0", edgecolor="white", linewidth=1.5, zorder=3)
        ax.plot([statistics.median(r.fit_T for r in rs)] * 2, [y - 0.25, y + 0.25], color=TEXT, linewidth=2)
        n_hard = sum(r.hard_T > 0 for r in rs)
        if n_hard:
            ax.annotate(f"{n_hard} lần còn vi phạm cứng (≥ {HARD:,})".replace(",", " "), (clip, y),
                        xytext=(-4, 10), textcoords="offset points", ha="right", fontsize=8, color=TEXT2)
    ax.set_yticks(range(len(cfgs)), [LABEL[c] for c in reversed(cfgs)])
    ax.set_xlim(lo - pad, clip + pad * 0.3)
    n = len(pick(runs, ds, cfgs[0], seeds=range(5)))
    style(ax, f"{ds}: ablation, phạt tại T ({n} seed, vạch = trung vị)", "phạt (càng nhỏ càng tốt)", "")
    fig.tight_layout()
    fig.savefig(path)
    plt.close(fig)


def drift(runs: list[Run], path: Path) -> list[str]:
    """Chẩn đoán máy (không phải kết quả): tốc độ của từng lần chạy = số lần chấm / số lần chấm trung vị của cùng
    (bộ, cấu hình), vẽ theo thứ tự chạy. Máy chậm dần (nóng, antivirus) sẽ hiện thành xu hướng đi xuống.
    Biến thể không tìm kiếm cục bộ bị loại: số lần chấm của nó phụ thuộc tiến trình tìm kiếm nhiều hơn tốc độ máy."""
    rs = sorted((r for r in runs if r.config != "ga_nols"), key=lambda r: r.started_at)
    if len(rs) < 6:
        return []
    med = {}
    for r in rs:
        med.setdefault((r.dataset, r.config), []).append(r.evals)
    ratio = np.array([r.evals / statistics.median(med[(r.dataset, r.config)]) for r in rs])
    fig, ax = plt.subplots(figsize=(7.5, 3.2), dpi=150)
    ax.axhline(1, color=TEXT2, linewidth=1)
    ax.scatter(range(1, len(rs) + 1), ratio, s=16, color="#257de0", edgecolor="white", linewidth=1, zorder=3)
    style(ax, "Chẩn đoán máy: tốc độ từng lần chạy so với trung vị cùng bộ, cùng cấu hình",
          "thứ tự chạy", "số lần chấm / trung vị")
    fig.tight_layout()
    fig.savefig(path)
    plt.close(fig)
    third = len(rs) // 3
    first, last = statistics.median(ratio[:third]), statistics.median(ratio[-third:])
    rho = float(np.corrcoef(np.argsort(np.argsort(ratio)), np.arange(len(rs)))[0, 1])
    return ["## Chẩn đoán máy (không phải kết quả)\n",
            f"Tốc độ (số lần chấm / trung vị cùng bộ, cùng cấu hình) theo thứ tự chạy, {len(rs)} lần chạy: "
            f"một phần ba đầu {first:.3f}, một phần ba cuối {last:.3f}, tương quan hạng với thứ tự chạy "
            f"{rho:+.2f}. Cấu hình chạy luân phiên từng lần (run.py), nên trôi dạt nếu có cũng rải đều lên mọi "
            f"cấu hình. Lần chạy có lúc máy chạy bằng pin: "
            f"{', '.join(f'{r.dataset}/{r.config}/s{r.seed}' for r in runs if r.on_battery) or 'không có'}.\n"]


# --- main ------------------------------------------------------------------------------

def main() -> int:
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding="utf-8")
    source = sys.argv[1] if len(sys.argv) > 1 else "real"
    if source == "smoke":
        dirs, out = [RESULTS / "smoke"], RESULTS / "smoke" / "report"
    else:
        dirs, out = [RESULTS / "exp1", RESULTS / "exp2"], RESULTS / "report"
    runs = load([d for d in dirs if d.exists()])
    if not runs:
        print("Không có kết quả nào.", file=sys.stderr)
        return 1
    (out / "fig").mkdir(parents=True, exist_ok=True)

    with (out / "runs.csv").open("w", newline="", encoding="utf-8") as f:
        rows = [r.row() for r in sorted(runs, key=lambda r: (r.dataset, r.config, r.seed))]
        w = csv.DictWriter(f, fieldnames=list(rows[0]))
        w.writeheader()
        w.writerows(rows)

    md = [f"# Kết quả M6 ({source})\n", f"{len(runs)} lần chạy. Sinh bởi tools/experiments/analyze.py.\n"]
    part, tests = exp1_tables(runs)
    md += part
    part, E_by = evals_table(runs)
    md += part
    md += ablation_table(runs)
    (out / "tests.json").write_text(json.dumps(tests, ensure_ascii=False, indent=1), encoding="utf-8")

    for ds in DATASETS:
        if pick(runs, ds, "ga"):
            T = pick(runs, ds, "ga")[0].budget
            convergence(runs, ds, "t", T, EXP1, out / "fig" / f"time_{ds}.png", "thời gian (s)")
            if ds in E_by:
                convergence(runs, ds, "evals", E_by[ds], TRIO, out / "fig" / f"evals_{ds}.png",
                            "số lần chấm fitness")
        if pick(runs, ds, "ga_nols"):
            ablation_plot(runs, ds, out / "fig" / f"ablation_{ds}.png")
    md += drift(runs, out / "fig" / "drift.png")
    md.append("## Biểu đồ\n")
    md += [f"![{p.stem}](fig/{p.name})\n" for p in sorted((out / "fig").glob("*.png"))]
    (out / "report.md").write_text("\n".join(md), encoding="utf-8")
    print(f"Đã ghi {out / 'report.md'}, runs.csv, tests.json, {len(list((out / 'fig').glob('*.png')))} biểu đồ")
    return 0


if __name__ == "__main__":
    sys.exit(main())
