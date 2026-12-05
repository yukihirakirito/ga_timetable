# M6 — thực nghiệm: phần "di truyền" có đóng góp gì không?

Bản giao việc cho phiên làm ở worktree `D:\project\ga_timetable-g7` (nhánh `g7`).
Đọc [CLAUDE.md](../CLAUDE.md) và [decisions.md](decisions.md) §6 trước.

## Câu hỏi

Chương trình hiện có hai bộ máy chồng lên nhau:

1. **Tìm kiếm cục bộ** — min-conflicts + cải thiện mềm (`localsearch.py`).
2. **Bộ khung di truyền** — quần thể 30, lai ghép theo khối lớp, đột biến, chọn lọc (`ga.py`).

Bộ máy 1 **đã được chứng minh là bắt buộc**: tắt đi thì `large` còn 394 vi phạm cứng.
Bộ máy 2 **chưa ai đo**. Có thể tìm kiếm cục bộ làm hết việc còn lai ghép chỉ tiêu CPU.

M6 trả lời đúng câu đó, không trả lời câu "GA có phải phương pháp tốt nhất cho bài toán xếp
lịch không" — câu đó cần ITC-2007 và vài phương pháp khác, chủ repo đã bỏ (2026-11-16).

Bảng ở §6 so GA (82 s) với DSatur (7,9 s) nên **chưa công bằng**. Baseline đúng là **ILS**:
bộ máy 1 chạy một mình, khởi động lại nhiều lần, **cùng ngân sách thời gian** với GA.

## Ba thí nghiệm

1. **Cùng ngân sách.** GA vs ILS, 10 seed, cả 3 bộ. Trung bình ± độ lệch, giá trị tốt nhất,
   và một kiểm định hạng (Mann–Whitney U) để biết chênh lệch có thật hay là nhiễu.
2. **Ablation.** Mỗi biến thể 5 seed: đủ / bỏ lai ghép / bỏ tìm kiếm cục bộ / bỏ `walk_prob` /
   bỏ khởi tạo DSatur. Bỏ tìm kiếm cục bộ đã biết là hỏng, chạy lại để có số trong cùng bảng.
3. **Đường hội tụ.** `run_ga(...).history` đã ghi sẵn, chỉ cần vẽ.

## Đã có sẵn, dùng lại chứ đừng viết lại

- Cờ CLI: `--time-limit`, `--no-local-search`, `--ls-steps`, `--pop`, `--seed-dsatur`, `--stagnation`.
- `solver ga --out` ghi `history`, `fitness`, `hard`, `soft`, `elapsed_s`, `generations`.
- `random_schedule` (`schedule.py`), `repair`, `improve`, `Workspace` (`localsearch.py`) đều công khai.
- Số DSatur 10 seed đã đo, giữ nguyên trong bảng để đối chiếu.

## Còn phải làm

1. `solver ils` — vòng lặp: `random_schedule` → `repair` → `improve`, giữ lời giải tốt nhất,
   dừng theo `--time-limit` hoặc `--restarts`. Khoảng 60 dòng, kèm test.
2. Cờ tắt lai ghép cho GA (`--crossover-prob 0` hoặc `--no-crossover`).
3. **Đếm số lần chấm fitness** trong cả GA lẫn ILS, ghi ra cùng kết quả.
4. Script chạy thí nghiệm ở `tools/experiments/`, xuất CSV; chạy lại được, ghi rõ seed.
5. Vẽ biểu đồ bằng `matplotlib` (đã có trong nhóm `dev` của `solver/`, chủ repo duyệt 2026-12-05).
6. Viết kết quả vào `decisions.md` §6 và bảng trong CLAUDE.md.

## Luật của thí nghiệm này

- **Chạy tuần tự, lúc máy rảnh.** So sánh theo thời gian thực sẽ sai nếu chạy song song với
  việc nặng (docker, build Go, phiên Claude khác). Báo trước cho phiên điều phối khi bắt đầu
  một loạt dài.
- **Báo cáo thêm bảng theo số lần chấm fitness**, không phụ thuộc máy: ai chạy lại cũng ra như vậy.
- **Không tinh chỉnh một bên.** Nếu chỉnh tham số cho GA thì phải cho ILS cùng một ngân sách
  tinh chỉnh, và ghi rõ đã chỉnh gì.
- **Kết quả bất lợi vẫn công bố.** Nếu ILS thắng thì viết đúng như đo được; chỉnh đến khi GA
  thắng rồi mới công bố là nguỵ tạo kết quả.
- Không đụng `admin/` (Go), không migration, không ghi vào DB `timetable`. M6 chỉ là Python
  và file trong `tools/`, `docs/`.
