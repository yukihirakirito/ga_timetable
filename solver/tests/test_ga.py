from pathlib import Path

import numpy as np
import pytest

from solver.ga import GA, GAParams, run_ga
from solver.problem import load_snapshot
from solver.schedule import domain_errors, random_schedule

SEEDS = Path(__file__).resolve().parents[2] / "db" / "seeds"
FAST = dict(pop_size=6, generations=4, ls_steps=30, init_ls_steps=100, seed_dsatur=1)


@pytest.fixture(scope="module")
def small():
    return load_snapshot(SEEDS / "small.snapshot.json")


def test_crossover_keeps_whole_classes(small):
    p = small
    ga = GA(p, GAParams(seed=0))
    a, b = random_schedule(p, np.random.default_rng(1)), random_schedule(p, np.random.default_rng(2))
    child = ga.crossover(a, b)
    for c in range(p.n_classes):
        ev = p.ev_class == c
        sec = p.sec_class == c
        from_a = np.array_equal(child.start[ev], a.start[ev]) and np.array_equal(child.lecturer[sec], a.lecturer[sec])
        from_b = np.array_equal(child.start[ev], b.start[ev]) and np.array_equal(child.lecturer[sec], b.lecturer[sec])
        assert from_a or from_b, f"lớp {c} bị trộn giữa hai bố mẹ"


def test_mutation_stays_in_domain(small):
    ga = GA(small, GAParams(seed=0, mutation_max=5))
    s = random_schedule(small, np.random.default_rng(0))
    for _ in range(100):
        s = ga.mutate(s)
    assert domain_errors(small, s) == []


def test_ga_result_is_valid_and_best_never_gets_worse(small):
    res = run_ga(small, GAParams(seed=0, **FAST))
    assert domain_errors(small, res.best.schedule) == []
    assert res.best.evaluation.hard_total == 0
    best = [row["best_fitness"] for row in res.history]
    assert all(x >= y for x, y in zip(best, best[1:])), "elitism: cá thể tốt nhất không được tệ đi"
    assert [row["generation"] for row in res.history] == list(range(res.generations + 1))


def test_ga_is_deterministic_for_same_seed(small):
    a = run_ga(small, GAParams(seed=5, **FAST))
    b = run_ga(small, GAParams(seed=5, **FAST))
    assert a.best.fitness == b.best.fitness
    assert np.array_equal(a.best.schedule.start, b.best.schedule.start)


def test_pure_ga_without_local_search_runs(small):
    res = run_ga(small, GAParams(seed=0, local_search=False, pop_size=8, generations=5, seed_dsatur=0))
    assert domain_errors(small, res.best.schedule) == []
    assert res.generations == 5


def test_stops_on_stagnation(small):
    res = run_ga(small, GAParams(seed=0, pop_size=4, generations=500, ls_steps=0, init_ls_steps=0,
                                 seed_dsatur=0, stagnation=3, local_search=False))
    assert res.generations < 500
    assert "không cải thiện" in res.stop_reason


def test_counts_evaluations_and_moves(small):
    prm = GAParams(seed=0, **FAST)
    res = run_ga(small, prm)
    # Mỗi cá thể ban đầu và mỗi con (trừ elite giữ nguyên) chấm đúng một lần
    assert res.evals == prm.pop_size + res.generations * (prm.pop_size - prm.elite)
    assert res.moves > 0
    evals = [row["evals"] for row in res.history]
    moves = [row["moves"] for row in res.history]
    assert evals[0] == prm.pop_size and evals[-1] == res.evals and moves[-1] == res.moves
    assert all(a < b for a, b in zip(evals, evals[1:])) and all(a <= b for a, b in zip(moves, moves[1:]))


def test_no_local_search_makes_no_moves(small):
    res = run_ga(small, GAParams(seed=0, local_search=False, pop_size=8, generations=3, seed_dsatur=0))
    assert res.moves == 0 and res.evals == 8 + 3 * 6


def test_crossover_rate_zero_never_crosses(small, monkeypatch):
    ga = GA(small, GAParams(seed=0, crossover_rate=0.0, **FAST))
    monkeypatch.setattr(ga, "crossover", lambda a, b: pytest.fail("crossover_rate=0 mà vẫn lai ghép"))
    assert ga.run().generations == FAST["generations"]


def test_walk_prob_reaches_repair(small, monkeypatch):
    import solver.ga as ga_mod
    seen = set()
    real = ga_mod.repair

    def spy(ws, rng, max_steps=200, lecturer_prob=0.3, walk_prob=0.5):
        seen.add(walk_prob)
        return real(ws, rng, max_steps=max_steps, lecturer_prob=lecturer_prob, walk_prob=walk_prob)

    monkeypatch.setattr(ga_mod, "repair", spy)
    run_ga(small, GAParams(seed=0, **FAST), walk_prob=0.0)
    assert seen == {0.0}


def test_records_dsatur_separately(small):
    res = run_ga(small, GAParams(seed=0, **FAST))
    assert res.dsatur_calls == 1 and res.dsatur_s > 0
    res = run_ga(small, GAParams(seed=0, **{**FAST, "seed_dsatur": 0}))
    assert res.dsatur_calls == 0 and res.dsatur_s == 0
