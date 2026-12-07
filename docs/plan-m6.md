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

## Cách phân tích (chốt trước khi có số liệu)

Mục này được commit **trước** khi chạy `exp1`/`exp2`; `tools/experiments/analyze.py` là bản thực thi của nó và
không sửa sau khi đã thấy kết quả. Nếu buộc phải sửa (ví dụ lỗi code), ghi rõ ở đây sửa gì, khi nào, vì sao.

**Thay đổi so với bản giao việc ở trên** (chủ repo và phiên điều phối duyệt 2026-12-07):

- ILS chính là **đi tiếp từ lời giải hiện tại** (`perturb`: đột biến của GA → repair → improve 150 → repair, nhận nếu
  không tệ hơn), xuất phát từ đúng cá thể DSatur của GA cùng seed. Bản "sinh ngẫu nhiên lại từ đầu" giữ làm baseline
  phụ (`restart`). Lý do: ILS `perturb` đúng bằng GA quần thể 1, không lai ghép.
- "Bỏ lai ghép" chuyển từ ablation sang thực nghiệm 1, để báo cáo **ba dòng trên một trục**: GA đầy đủ (quần thể 30,
  lai ghép 0,8) → GA không lai ghép (quần thể 30) → ILS (quần thể 1). Cặp đầu tách công của lai ghép, cặp sau tách
  công của quần thể.
- Kiểm định **bắt cặp** (Wilcoxon signed-rank) thay cho Mann–Whitney U: cùng seed thì GA và ILS xuất phát từ cùng một
  lời giải, nên 10 seed là 10 cặp chứ không phải hai mẫu độc lập.

**Dữ liệu.** `tools/experiments/run.py`, chạy tuần tự trên một máy rảnh, BLAS 1 luồng:

| Thí nghiệm | Cấu hình | Bộ | Seed | Ngân sách T |
|---|---|---|---|---|
| exp1 | `ga`, `ga_nox`, `ils`, `restart` | small, medium, large | 0–9 | 60 / 90 / 120 s |
| exp2 | `ga_nols`, `ga_nowalk`, `ga_nodsatur` | medium, large | 0–4 | 90 / 120 s |

**Thứ tự chạy luân phiên**: với mỗi bộ, mỗi seed chạy lần lượt mọi cấu hình, thứ tự cấu hình xoay theo seed. Không
chạy theo khối (10 lần `ga` liền rồi 10 lần `ils`...), vì tải nền của máy (hai antivirus, máy nóng dần sau vài giờ)
thay đổi theo thời gian và khi đó sẽ dồn hết vào một cấu hình. `analyze.py` vẽ thêm **chẩn đoán máy**: tốc độ từng
lần chạy (số lần chấm / trung vị cùng bộ, cùng cấu hình) theo thứ tự chạy; chỉ để phát hiện trôi dạt, không dùng
để kết luận.

Vì sao luân phiên và bắt cặp đi cùng nhau: trên máy này cùng một lần chạy (ILS seed 0, `small`, 10 s) có lúc được
478 vòng, có lúc 645 vòng (+35%) tuỳ tải nền. GA seed i và ILS seed i chạy cách nhau vài phút nên gặp gần như cùng
một cái máy, và hiệu GAᵢ − ILSᵢ khử phần lớn tốc độ máy tại thời điểm đó. Chạy theo khối với hai mẫu độc lập thì
mức xê dịch này rơi thẳng vào kết luận. Quan sát này **không** đổi phép so sánh chính (thời gian thực, bắt cặp);
bảng theo số lần chấm vẫn là chứng cứ bổ trợ.

Số đo M6 đứng trong bảng riêng, tự khai điều kiện đo (tuần tự, qua đêm, BLAS 1 luồng, cắm điện, commit cụ thể),
**không** trộn hay so trực tiếp với các số cũ ở `decisions.md` §6: những số đó đo trong điều kiện tải không ghi lại.

Mọi cấu hình dùng tham số mặc định (`GAParams`, ILS mượn đột biến và `ls_steps` của GA), **không tinh chỉnh bên nào**.
GA chạy với số thế hệ và `stagnation` = 10⁹ nên luôn dùng hết T; ILS chỉ dừng theo thời gian.

**Chỉ số.** Phạt (fitness) tốt nhất **cắt tại T** theo lịch sử từng lần chạy (dòng lịch sử cuối cùng có thời gian ≤ T).
Kèm số lần chạy còn vi phạm cứng.

**So sánh chính, duy nhất có kiểm định:** GA đầy đủ vs ILS, trên từng bộ, tức **3 kiểm định**.

- Hiệu dᵢ = GAᵢ − ILSᵢ theo seed i (âm: GA tốt hơn). Wilcoxon signed-rank **chính xác** (liệt kê 2ⁿ cách gán dấu),
  hai phía, bỏ hiệu bằng 0, hạng trung bình khi hoà. p hiệu chỉnh **Holm** trên 3 bộ, α = 0,05.
- Luôn báo kèm độ lớn: **trung vị của dᵢ** và **GA thắng x/10 seed**.
- Cắt theo lịch sử bất lợi cho GA: GA chỉ kiểm giờ sau mỗi thế hệ (~1 s), ILS sau mỗi vòng (~0,02–0,2 s), nên tại T
  GA mất tới gần một thế hệ công việc. Vì vậy chạy thêm một **bản nới cho GA**: GA lấy kết quả cả lần chạy (lố tới một
  thế hệ), ILS vẫn cắt tại T. Báo kèm trung vị khoảng thời gian và mức phạt GA bị cắt mất.
- **Luật kết luận cho từng bộ:**
  - *GA tốt hơn*: bản chặt (cắt tại T) có p Holm < 0,05 và trung vị dᵢ < 0.
  - *ILS tốt hơn*: **cả** bản chặt **lẫn** bản nới cho GA đều có p Holm < 0,05 và trung vị dᵢ > 0.
  - Còn lại: *không phân biệt được*. Trong đó có trường hợp ILS chỉ hơn ở bản chặt, tức là hơn ít hơn phần GA bị cắt.

**Chỉ mô tả, không kiểm định, không tuyên bố ý nghĩa thống kê:**

- từng bước trên trục: GA vs GA không lai ghép (công của lai ghép), GA không lai ghép vs ILS (công của quần thể),
  ILS vs khởi động lại (công của việc đi tiếp). Báo thắng x/10 và trung vị hiệu;
- bảng theo **số lần chấm**: cắt tại E = số lần chấm nhỏ nhất mà mọi lần chạy `ga`, `ga_nox`, `ils` của bộ đó đạt
  tới; kèm số lần dời thử (`moves`) tại E. Khởi động lại không vào bảng này (mỗi vòng 500 bước cải thiện thay vì 150);
- ablation (5 seed): phạt tại T, số lần còn vi phạm cứng, điểm tốt nhất ở thế hệ 0 và số lần chạy **không cải thiện**
  được so với nó, số thế hệ, số lần chấm. Biến thể không DSatur được chú thích là có thêm `dsatur_s` giây tìm kiếm;
- đường hội tụ: trung vị và dải 25–75% của điểm tốt nhất theo thời gian và theo số lần chấm, chỉ vẽ từ lúc mọi seed đã
  có điểm.

**Kết quả bất lợi.** Công bố đúng như `analyze.py` in ra, kể cả khi ILS tốt hơn hoặc không phân biệt được. Không chạy
lại với tham số khác rồi chọn bản đẹp. Một lần chạy bị lỗi (không phải kết quả xấu) thì chạy lại đúng seed đó và ghi
chú. Muốn thử tinh chỉnh sau khi đã thấy kết quả thì mỗi bên cùng số lần thử, báo cáo thành bảng riêng có nhãn
"tinh chỉnh sau khi đã thấy kết quả", không thay bảng chính.
