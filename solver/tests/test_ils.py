import json
from pathlib import Path

import numpy as np
import pytest

from solver.cli import main
from solver.ga import GA, GAParams
from solver.ils import ILSParams, run_ils
from solver.problem import load_snapshot
from solver.schedule import domain_errors

SEEDS = Path(__file__).resolve().parents[2] / "db" / "seeds"
FAST = dict(ls_steps=30, init_ls_steps=100)


@pytest.fixture(scope="module")
def small():
    return load_snapshot(SEEDS / "small.snapshot.json")


def test_needs_a_limit_and_a_known_mode():
    with pytest.raises(ValueError):
        ILSParams()
    with pytest.raises(ValueError):
        ILSParams(mode="tabu", max_iters=1)


@pytest.mark.parametrize("mode", ["perturb", "restart"])
def test_result_is_valid_and_best_never_gets_worse(small, mode):
    res = run_ils(small, ILSParams(mode=mode, max_iters=8, seed=0, **FAST))
    assert res.iterations == 8 and res.stop_reason == "đủ số vòng"
    assert domain_errors(small, res.best.schedule) == []
    assert res.best.evaluation.hard_total == 0
    best = [row["best_fitness"] for row in res.history]
    assert all(x >= y for x, y in zip(best, best[1:]))
    assert [row["iteration"] for row in res.history] == list(range(9))
    assert res.best.fitness == best[-1]


def test_perturb_current_never_gets_worse(small):
    res = run_ils(small, ILSParams(max_iters=10, seed=1, **FAST))
    cur = [row["current_fitness"] for row in res.history]
    assert all(x >= y for x, y in zip(cur, cur[1:])), "chỉ nhận lời giải không tệ hơn"


def test_counts_one_evaluation_per_iteration(small):
    res = run_ils(small, ILSParams(max_iters=5, seed=0, **FAST))
    assert res.evals == 1 + 5
    assert [row["evals"] for row in res.history] == list(range(1, 7))
    assert res.moves == res.history[-1]["moves"] > 0
    assert res.dsatur_calls == 1 and res.dsatur_s > 0


def test_starts_from_same_individual_as_ga(small):
    """Cùng seed: điểm xuất phát của ILS là đúng cá thể DSatur của GA, để so sánh theo cặp seed."""
    ils = run_ils(small, ILSParams(max_iters=0, seed=3, **FAST))
    ga_first = GA(small, GAParams(seed=3, **FAST)).initial_population()[0]
    assert ils.history[0]["best_fitness"] == ga_first.fitness
    assert np.array_equal(ils.best.schedule.start, ga_first.schedule.start)


def test_is_deterministic_for_same_seed(small):
    a = run_ils(small, ILSParams(max_iters=6, seed=5, **FAST))
    b = run_ils(small, ILSParams(max_iters=6, seed=5, **FAST))
    assert a.best.fitness == b.best.fitness and a.moves == b.moves
    assert np.array_equal(a.best.schedule.start, b.best.schedule.start)


def test_stops_on_time_limit_and_external_stop(small):
    res = run_ils(small, ILSParams(time_limit=0.5, seed=0, **FAST))
    assert res.stop_reason == "hết thời gian" and res.iterations >= 1
    calls = iter([False, False, True])
    res = run_ils(small, ILSParams(max_iters=100, seed=0, **FAST), should_stop=lambda: next(calls))
    assert res.iterations == 2


def test_cli_writes_out_file(tmp_path):
    out = tmp_path / "ils.json"
    assert main(["ils", str(SEEDS / "small.snapshot.json"), "--max-iters", "3", "--ls-steps", "20",
                 "--out", str(out)]) == 0
    d = json.loads(out.read_text(encoding="utf-8"))
    assert d["algorithm"] == "ils" and d["iterations"] == 3 and d["evals"] == 4
    assert len(d["history"]) == 4 and d["hard"] and "schedule" in d
