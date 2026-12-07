"""Tìm kiếm cục bộ lặp (ILS): baseline của M6 cho câu hỏi "phần di truyền của GA có đóng góp gì không".

ILS là đúng phần tìm kiếm cục bộ của GA chạy một mình, nên mọi bước đều mượn từ một đối tượng `GA`
(quần thể 1, không lai ghép) thay vì viết lại:

    khởi đầu   GA.dsatur_individual(0): cùng seed thì cùng lời giải xuất phát với cá thể DSatur của GA
    mỗi vòng   perturb : GA.mutate(lời giải hiện tại) -> GA._finish (repair, improve ls_steps, repair, evaluate)
               restart : GA.random_individual()       (lịch ngẫu nhiên -> repair, improve init_ls_steps, repair)
    chấp nhận  perturb : nhận nếu không tệ hơn (bằng cũng nhận, để đi được trên vùng phẳng)
               restart : giữ lời giải tốt nhất

Vì dùng chung `_finish`, `evals` và `moves` được đếm ở đúng một chỗ với GA: mỗi vòng = 1 lần evaluate().
Không có điều kiện "không cải thiện thì dừng": chỉ dừng theo số vòng, thời gian hoặc should_stop().
"""

from __future__ import annotations

import time
from dataclasses import asdict, dataclass, field

from .evaluate import Weights
from .ga import GA, STOPPED, GAParams, Individual, ProgressFn, StopFn
from .localsearch import WALK_PROB
from .problem import Problem

MODES = ("perturb", "restart")


@dataclass
class ILSParams:
    mode: str = "perturb"
    max_iters: int | None = None
    time_limit: float | None = None   # giây
    seed: int = 0
    # Giống hệt mặc định của GAParams: không tinh chỉnh riêng cho ILS
    mutation_max: int = GAParams.mutation_max
    ls_steps: int = GAParams.ls_steps
    repair_steps: int = GAParams.repair_steps
    init_ls_steps: int = GAParams.init_ls_steps

    def __post_init__(self) -> None:
        if self.mode not in MODES:
            raise ValueError(f"mode phải là một trong {MODES}, nhận {self.mode!r}")
        if self.max_iters is None and self.time_limit is None:
            raise ValueError("ILS cần max_iters hoặc time_limit")

    def to_dict(self) -> dict:
        return asdict(self)

    def ga_params(self) -> GAParams:
        return GAParams(pop_size=1, elite=0, tournament_k=1, crossover_rate=0.0, mutation_max=self.mutation_max,
                        ls_steps=self.ls_steps, repair_steps=self.repair_steps, init_ls_steps=self.init_ls_steps,
                        seed_dsatur=1, seed=self.seed)


@dataclass
class ILSResult:
    best: Individual
    history: list[dict] = field(default_factory=list)   # mỗi vòng: iteration, best, current, hard, elapsed_ms, evals, moves
    iterations: int = 0
    accepted: int = 0   # perturb: số vòng lời giải mới được nhận; restart: số lần tìm được lời giải tốt hơn
    elapsed: float = 0.0
    stop_reason: str = ""
    evals: int = 0
    moves: int = 0
    dsatur_calls: int = 0
    dsatur_s: float = 0.0


def run_ils(problem: Problem, params: ILSParams, weights: Weights | None = None,
            on_progress: ProgressFn | None = None, should_stop: StopFn | None = None,
            walk_prob: float = WALK_PROB) -> ILSResult:
    t0 = time.perf_counter()
    ga = GA(problem, params.ga_params(), weights, walk_prob)
    current = best = ga.dsatur_individual(0)
    result = ILSResult(best=best)

    def record(it: int) -> None:
        row = {"iteration": it, "best_fitness": float(best.fitness), "current_fitness": float(current.fitness),
               "hard_violations": int(best.evaluation.hard_total),
               "elapsed_ms": int((time.perf_counter() - t0) * 1000), "evals": ga.evals, "moves": ga.moves}
        result.history.append(row)
        if on_progress:
            on_progress(row)

    record(0)
    it = 0
    while True:
        if params.max_iters is not None and it >= params.max_iters:
            result.stop_reason = "đủ số vòng"
            break
        if params.time_limit is not None and time.perf_counter() - t0 >= params.time_limit:
            result.stop_reason = "hết thời gian"
            break
        if should_stop and should_stop():
            result.stop_reason = STOPPED
            break
        it += 1
        if params.mode == "perturb":
            cand = ga._finish(ga.mutate(current.schedule), params.ls_steps)
            if cand.fitness <= current.fitness:
                current = cand
                result.accepted += 1
        else:
            cand = current = ga.random_individual()
        if cand.fitness < best.fitness - 1e-9:
            best = cand
            if params.mode == "restart":
                result.accepted += 1
        record(it)

    result.best = best
    result.iterations = it
    result.elapsed = time.perf_counter() - t0
    result.evals, result.moves = ga.evals, ga.moves
    result.dsatur_calls, result.dsatur_s = ga.dsatur_calls, ga.dsatur_s
    return result
