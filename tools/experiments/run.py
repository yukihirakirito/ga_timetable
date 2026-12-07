"""Chạy thực nghiệm M6, tuần tự, mỗi lần chạy ghi một file JSON. Xem docs/plan-m6.md.

    uv run --project solver python tools/experiments/run.py smoke            # small, 10 s, 2 seed: thử cả chuỗi
    uv run --project solver python tools/experiments/run.py exp1 --dry-run   # in danh sách lần chạy + tổng thời gian
    uv run --project solver python tools/experiments/run.py exp1
    uv run --project solver python tools/experiments/run.py exp2
    uv run --project solver python tools/experiments/run.py exp1 --rerun 1 --datasets medium --seeds 1-6

Kết quả: tools/experiments/results/<thí nghiệm>/<bộ>/<cấu hình>_s<seed>.json. File đã có thì bỏ qua, nên dừng
giữa chừng (Ctrl+C) rồi chạy lại là chạy tiếp. Mọi cấu hình chạy hết ngân sách thời gian: GA không dừng theo số
thế hệ hay "không cải thiện" (đặt rất lớn), ILS chỉ dừng theo thời gian.

Chạy tuần tự, lúc máy rảnh: các con số so theo thời gian thực.

--rerun N (1 hoặc 2): chạy lại các seed bị máy chậm làm nhiễm (quy tắc ở docs/plan-m6.md, analyze.py tự áp dụng),
ghi vào results/<thí nghiệm>-rerunN/, không đụng bản gốc. Chạy lại mọi cấu hình của seed, giữ đúng thứ tự luân
phiên như lần đầu.
"""

from __future__ import annotations

import os

# Trước khi nạp NumPy: một luồng cho BLAS/OpenMP, để thời gian ít phụ thuộc tải máy.
for _var in ("OMP_NUM_THREADS", "OPENBLAS_NUM_THREADS", "MKL_NUM_THREADS"):
    os.environ.setdefault(_var, "1")

import argparse
import json
import platform
import subprocess
import sys
import time
from dataclasses import dataclass, field
from datetime import datetime
from pathlib import Path

import numpy as np

from solver.evaluate import Weights
from solver.ga import GAParams, run_ga
from solver.ils import ILSParams, run_ils
from solver.localsearch import WALK_PROB
from solver.problem import load_snapshot

REPO = Path(__file__).resolve().parents[2]
SEEDS_DIR = REPO / "db" / "seeds"
RESULTS = Path(__file__).resolve().parent / "results"
MAX_RERUN = 2     # trần chốt trước: lượt thứ hai vẫn nhiễm thì báo cáo như vậy, không chạy lượt ba
NEVER = 10**9   # "không giới hạn" cho số thế hệ và stagnation của GA

BUDGET = {"small": 60.0, "medium": 90.0, "large": 120.0}   # giây, chốt trong docs/plan-m6.md


@dataclass(frozen=True)
class Config:
    name: str
    algorithm: str                    # ga | ils
    ga: dict = field(default_factory=dict)       # ghi đè GAParams
    ils_mode: str = "perturb"
    walk_prob: float = WALK_PROB
    note: str = ""


CONFIGS = {c.name: c for c in [
    Config("ga", "ga", note="GA memetic đầy đủ: quần thể 30, lai ghép 0,8"),
    Config("ga_nox", "ga", {"crossover_rate": 0.0}, note="quần thể 30, không lai ghép"),
    Config("ils", "ils", ils_mode="perturb", note="ILS: quần thể 1, không lai ghép, đi tiếp từ lời giải hiện tại"),
    Config("restart", "ils", ils_mode="restart", note="khởi động lại từ lịch ngẫu nhiên, giữ tốt nhất"),
    Config("ga_nols", "ga", {"local_search": False}, note="GA không tìm kiếm cục bộ"),
    Config("ga_nowalk", "ga", walk_prob=0.0, note="GA, min-conflicts không có bước đi ngẫu nhiên"),
    Config("ga_nodsatur", "ga", {"seed_dsatur": 0},
           note="GA, quần thể ban đầu toàn ngẫu nhiên (không trả thời gian DSatur)"),
]}


@dataclass(frozen=True)
class Experiment:
    configs: tuple[str, ...]
    datasets: tuple[str, ...]
    seeds: tuple[int, ...]
    budget: dict


EXPERIMENTS = {
    # Cùng ngân sách: ba dòng trên một trục (lai ghép, quần thể) + khởi động lại
    "exp1": Experiment(("ga", "ga_nox", "ils", "restart"), ("small", "medium", "large"), tuple(range(10)), BUDGET),
    # Ablation: GA đầy đủ và bỏ lai ghép lấy từ exp1, seed 0-4
    "exp2": Experiment(("ga_nols", "ga_nowalk", "ga_nodsatur"), ("medium", "large"), tuple(range(5)), BUDGET),
    "smoke": Experiment(tuple(CONFIGS), ("small",), (0, 1), {"small": 10.0}),
}


def git_state() -> dict:
    def git(*args: str) -> str:
        return subprocess.run(["git", *args], cwd=REPO, capture_output=True, text=True).stdout.strip()
    return {"commit": git("rev-parse", "HEAD"), "dirty": bool(git("status", "--porcelain", "--untracked-files=no"))}


def machine() -> dict:
    return {"platform": platform.platform(), "processor": platform.processor(), "cpu_count": os.cpu_count(),
            "python": platform.python_version(), "numpy": np.__version__,
            "threads": {v: os.environ.get(v) for v in ("OMP_NUM_THREADS", "OPENBLAS_NUM_THREADS", "MKL_NUM_THREADS")}}


def thin(history: list[dict]) -> list[dict]:
    """Giữ dòng đầu, dòng cuối và các dòng mà điểm tốt nhất đổi: đủ để dựng lại đường 'tốt nhất theo thời gian /
    theo số lần chấm' (hàm bậc thang). ILS có hàng nghìn vòng mỗi lần chạy, ghi hết thì file phình to vô ích."""
    keep = [row for i, row in enumerate(history)
            if i == 0 or i == len(history) - 1 or row["best_fitness"] != history[i - 1]["best_fitness"]]
    return keep


def run_one(problem, dataset: str, cfg: Config, seed: int, budget: float) -> dict:
    w = Weights()
    t_start = datetime.now().astimezone().isoformat(timespec="seconds")
    if cfg.algorithm == "ga":
        params = GAParams(**{"generations": NEVER, "stagnation": NEVER, **cfg.ga, "seed": seed, "time_limit": budget})
        res = run_ga(problem, params, w, walk_prob=cfg.walk_prob)
        steps = {"generations": res.generations}
        history = res.history
    else:
        params = ILSParams(mode=cfg.ils_mode, time_limit=budget, seed=seed)
        res = run_ils(problem, params, w, walk_prob=cfg.walk_prob)
        steps = {"iterations": res.iterations, "accepted": res.accepted}
        history = thin(res.history)
    ev = res.best.evaluation
    return {
        "dataset": dataset, "config": cfg.name, "algorithm": cfg.algorithm, "note": cfg.note, "seed": seed,
        "budget_s": budget, "params": params.to_dict(), "walk_prob": cfg.walk_prob, "weights": w.to_dict(),
        "fitness": float(res.best.fitness), "hard_total": int(ev.hard_total), "soft_penalty": float(ev.soft_penalty),
        "hard": {k: int(v) for k, v in ev.hard.items()}, "soft": {k: float(v) for k, v in ev.soft.items()},
        "elapsed_s": res.elapsed, "stop_reason": res.stop_reason, **steps,
        "evals": res.evals, "moves": res.moves, "dsatur_calls": res.dsatur_calls, "dsatur_s": res.dsatur_s,
        "started_at": t_start, "history": history,
    }


def keep_awake() -> bool:
    """Windows: xin hệ điều hành không cho máy ngủ khi tiến trình này còn chạy (chạy qua đêm, không ai dùng máy).
    Máy ngủ giữa một lần chạy thì thời gian đo của lần đó sai. Hết tác dụng khi tiến trình kết thúc, không đổi
    cài đặt nguồn của máy. Không tắt được màn hình khoá hay khởi động lại do Windows Update."""
    if sys.platform != "win32":
        return False
    import ctypes
    ES_CONTINUOUS, ES_SYSTEM_REQUIRED = 0x80000000, 0x00000001
    return bool(ctypes.windll.kernel32.SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED))


def on_ac() -> bool | None:
    """Máy có đang cắm điện không (None: không biết). Laptop chuyển sang pin thì Windows hạ tần số CPU, nên lần chạy
    nào có on_ac false ở đầu hoặc cuối thì thời gian đo không so được với các lần khác."""
    if sys.platform != "win32":
        return None
    import ctypes

    class SYSTEM_POWER_STATUS(ctypes.Structure):
        _fields_ = [("ACLineStatus", ctypes.c_ubyte), ("BatteryFlag", ctypes.c_ubyte),
                    ("BatteryLifePercent", ctypes.c_ubyte), ("SystemStatusFlag", ctypes.c_ubyte),
                    ("BatteryLifeTime", ctypes.c_ulong), ("BatteryFullLifeTime", ctypes.c_ulong)]

    st = SYSTEM_POWER_STATUS()
    if not ctypes.windll.kernel32.GetSystemPowerStatus(ctypes.byref(st)):
        return None
    return {0: False, 1: True}.get(st.ACLineStatus)


def plan(exp: Experiment, only: set[str] | None):
    """Cấu hình luân phiên ở từng lần chạy, không chạy theo khối: tải nền của máy (antivirus, máy nóng dần) thay đổi
    theo thời gian, chạy theo khối thì trôi dạt đó dồn hết vào một cấu hình. Thứ tự cấu hình còn được xoay theo seed
    để không cấu hình nào luôn chạy đầu tiên."""
    configs = [c for c in exp.configs if not only or c in only]
    for dataset in exp.datasets:
        for i, seed in enumerate(exp.seeds):
            k = i % len(configs)
            for cfg in configs[k:] + configs[:k]:
                yield dataset, CONFIGS[cfg], seed, exp.budget[dataset]


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("experiment", choices=EXPERIMENTS)
    ap.add_argument("--only", help="chỉ chạy các cấu hình này, phân tách bằng dấu phẩy")
    ap.add_argument("--dry-run", action="store_true", help="chỉ in danh sách lần chạy")
    ap.add_argument("--rerun", type=int, choices=range(1, MAX_RERUN + 1),
                    help="lượt chạy lại các seed bị nhiễm máy chậm, ghi vào results/<thí nghiệm>-rerunN/")
    ap.add_argument("--datasets", help="chỉ chạy các bộ này, phân tách bằng dấu phẩy")
    ap.add_argument("--seeds", help="chỉ chạy các seed này, ví dụ 1-6 hoặc 1,3,5")
    ap.add_argument("--allow-dirty", action="store_true", help="cho chạy khi code chưa commit (mặc định chặn)")
    args = ap.parse_args()
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding="utf-8")

    exp = EXPERIMENTS[args.experiment]
    only = set(args.only.split(",")) if args.only else None
    if only and (bad := only - set(exp.configs)):
        ap.error(f"{args.experiment} không có cấu hình {sorted(bad)}")
    datasets = set(args.datasets.split(",")) if args.datasets else set(exp.datasets)
    if bad := datasets - set(exp.datasets):
        ap.error(f"{args.experiment} không có bộ {sorted(bad)}")
    seeds = set(exp.seeds)
    if args.seeds:
        seeds = set()
        for part in args.seeds.split(","):
            lo, _, hi = part.partition("-")
            seeds |= set(range(int(lo), int(hi or lo) + 1))
    if args.rerun and not (args.datasets and args.seeds):
        ap.error("--rerun cần --datasets và --seeds: chỉ chạy lại các seed bị nhiễm")
    name = f"{args.experiment}-rerun{args.rerun}" if args.rerun else args.experiment
    out_dir = RESULTS / name
    todo = [(d, c, s, b) for d, c, s, b in plan(exp, only) if d in datasets and s in seeds and not (out_dir / d / f"{c.name}_s{s}.json").exists()]
    total = sum(b for *_, b in todo)
    print(f"{name}: {len(todo)} lần chạy còn lại, ngân sách cộng lại {total / 60:.0f} phút "
          f"(chưa tính nạp dữ liệu và ghi file)")
    if args.dry_run:
        for d, c, s, b in todo:
            print(f"  {d:<7} {c.name:<12} seed {s}  {b:.0f} s")
        return 0

    git = git_state()
    if git["dirty"] and args.experiment != "smoke" and not args.allow_dirty:
        print("Code có thay đổi chưa commit: commit trước để kết quả gắn với một commit cụ thể "
              "(hoặc --allow-dirty).", file=sys.stderr)
        return 1
    env = {"git": git, "machine": machine()}
    print(f"giữ máy thức: {'có' if keep_awake() else 'không'}", flush=True)

    problems = {}
    t0 = time.perf_counter()
    for i, (dataset, cfg, seed, budget) in enumerate(todo, 1):
        if dataset not in problems:
            problems[dataset] = load_snapshot(SEEDS_DIR / f"{dataset}.snapshot.json")
        ac_start = on_ac()
        rec = {**run_one(problems[dataset], dataset, cfg, seed, budget), **env,
               "on_ac": {"start": ac_start, "end": on_ac()}}
        path = out_dir / dataset / f"{cfg.name}_s{seed}.json"
        path.parent.mkdir(parents=True, exist_ok=True)
        tmp = path.with_suffix(".tmp")
        tmp.write_text(json.dumps(rec, ensure_ascii=False, indent=1), encoding="utf-8")
        tmp.replace(path)
        steps = rec.get("generations", rec.get("iterations"))
        print(f"[{i}/{len(todo)}] {dataset:<7} {cfg.name:<12} seed {seed}: fitness {rec['fitness']:>9.1f} "
              f"(cứng {rec['hard_total']}), {steps} bước, {rec['evals']} lần chấm, {rec['elapsed_s']:.1f} s; "
              f"đã chạy {(time.perf_counter() - t0) / 60:.1f} phút", flush=True)
        if False in rec["on_ac"].values():
            print("  CẢNH BÁO: lần chạy này có lúc máy chạy bằng pin, thời gian đo không so được", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
