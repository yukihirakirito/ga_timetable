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

## Quy tắc nhiễm máy chậm (thêm 2026-12-07, sau loạt đo, trước khi đọc bảng)

Mục này **không** có trong bản chốt trước khi đo: nó được thêm sau khi loạt qua đêm xong, khi chẩn đoán máy cho thấy
một đoạn máy chậm, nhưng **trước** khi bất kỳ ai đọc bảng kết quả. Quy tắc và code (`run.py --rerun`, `select()` trong
`analyze.py`) được commit trước lượt chạy lại.

**Chuyện xảy ra.** 18:26–19:00, cả máy chậm khoảng 3 lần (nguyên nhân không xác định, xem cuối mục). Đoạn này rơi đúng vào 21 lần chạy
`medium` của exp1, seed 1–6. Ở seed 2–5 GA và ILS cùng chậm, nhưng ở seed 1 GA chạy lúc máy nhanh còn ILS thì chậm,
tức cặp đó lệch **có lợi cho GA**, đúng chiều của kết luận hấp dẫn. Vì vậy chạy lại thay vì chỉ ghi chú.

**Quy tắc.** Một lần chạy bị coi là *nhiễm máy chậm* khi thời gian DSatur của nó > **1,3 ×** trung vị thời gian DSatur
của cùng bộ dữ liệu (tính trên loạt gốc exp1 + exp2, bỏ `ga_nodsatur` vì không chạy DSatur). Khi đó chạy lại **mọi
cấu hình** của seed đó (không chỉ lần chậm), đúng thứ tự luân phiên cũ, vào `results/<thí nghiệm>-rerun1/`, và bảng
chính dùng lượt chạy lại. Lượt chạy lại được xét bằng đúng quy tắc và đúng trung vị tham chiếu đó. Tối đa **2 lượt**:
lượt thứ hai vẫn nhiễm thì dừng, báo cáo dữ liệu như nó có kèm ghi chú, không chạy lượt ba.

**Vì sao quy tắc này không uốn được kết quả.** DSatur làm **gần như cùng một lượng việc** ở mọi cấu hình và mọi seed
(cùng dữ liệu, cùng thuật toán, chỉ khác cách phá hoà theo seed) và chạy **trước** mọi bước tìm kiếm, nên thời gian
của nó đo tốc độ máy và **không biết gì về fitness**. Tiêu chí loại dữ liệu mù với kết quả thì không thể dùng để chọn kết quả đẹp. Chạy lại cả seed (thay vì
chỉ lần chậm) để việc chọn không gắn với cấu hình nào; trần 2 lượt để "chạy lại khi máy chậm" không thành "chạy lại
tới khi vừa ý". Ngưỡng 1,3 tách rõ hai nhóm: trên loạt gốc, mọi lần bình thường nằm trong 0,8–1,2× trung vị (small 0,89–1,11,
medium 0,81–1,21, large 0,97–1,05), các lần nhiễm từ 1,8× trở lên.

**Bản gốc không bị bỏ.** Nó nằm nguyên trong git (commit 8b100f0) và được phân tích lại ở phụ lục của báo cáo với
cùng bảng và cùng kiểm định. Hai bản cùng kết luận là bằng chứng mạnh hơn; khác nhau thì báo cáo nói thẳng ra.

**Bài học về chẩn đoán.** Bản chẩn đoán đã chốt chỉ in hai con số tổng hợp (trung vị một phần ba đầu/cuối: 1,000 và
1,001; tương quan hạng với thứ tự chạy +0,06) và chúng **không phát hiện** đoạn chậm 3 lần kéo dài 34 phút: thống kê
trôi dạt dạng tổng hợp mù với các đoạn nhiễm cục bộ. Đoạn này chỉ thấy được trên biểu đồ. Vì vậy `analyze.py` giờ
liệt kê từng lần chạy vượt ngưỡng.

**Mẫu tính trung vị tham chiếu** (ghi thêm sau lượt chạy lại, quy tắc không đổi): trung vị thời gian DSatur của
**exp1 + exp2 của cùng bộ**, chỉ các lần chạy có gọi DSatur (bỏ `ga_nodsatur`). Với `medium`: n = 50, trung vị
1,76 s, ngưỡng 2,28 s; nhóm sạch 1,42–2,13 s, nhóm bị đánh dấu 3,16–6,17 s, đúng 21 lần, đúng seed 1–6. Nếu chỉ tính
trên exp1 thì trung vị là 3,22 s và quy tắc chỉ đánh dấu 18 lần, sót ba lần ~3,2 s của seed 1 và 6.
Lượt chạy lại: 1,38–1,50 s (0,79–0,85 × trung vị tham chiếu), không lần nào vượt ngưỡng.

**Giới hạn của quy tắc.** 21/50 lần chạy trong mẫu tính trung vị bị nhiễm. Nếu quá nửa mẫu bị nhiễm thì chính trung
vị nằm trong nhóm nhiễm và quy tắc đánh dấu thiếu. Ở đây không vượt quá nửa, nhưng đó là may chứ không phải do thiết
kế; một lần đo sau nên lấy mốc tốc độ máy từ một phép đo riêng (ví dụ chạy DSatur một lần trước mỗi seed) thay vì từ
chính loạt đo. Quy tắc **không** được sửa lại sau khi đã thấy kết quả.

**Nguyên nhân máy chậm: không xác định.** Event Log của Windows trong 18:15–19:05 không có Defender quét hay Windows
Update; sự kiện nguồn của driver đồ hoạ Intel (`igccservice`) có đều cả buổi tối nên không phân biệt được. Riêng
20:50–20:59 máy vào Modern Standby giữa exp2, nhưng các lần chạy trong khoảng đó có thời gian DSatur, số lần chấm và
khoảng cách giữa các thế hệ bình thường: `keep_awake()` đã giữ được tiến trình chạy.

## Kết quả (2026-12-07)

Báo cáo đầy đủ: `tools/experiments/results/report/report.md` (bảng, phụ lục loạt gốc, biểu đồ); số từng lần chạy:
`runs.csv`; kiểm định: `tests.json`, `tests_original.json`. Dữ liệu thô: commit 8b100f0 (loạt gốc) và f954f81 (lượt
chạy lại). Phiên điều phối đã kiểm định lại độc lập bằng code riêng (Wilcoxon chính xác, Holm), khớp cả ba bộ.

**Mệnh đề vững** (không phụ thuộc giá trị p nào, đúng ở cả loạt gốc lẫn bản chạy lại):

- **GA không hơn ILS ở bộ nào**: GA thắng 5/10 (`small`), 1/10 (`medium`), 4/10 (`large`) seed, không bộ nào tốt
  hơn mức tung đồng xu. Riêng điều này đã trả lời câu hỏi của M6.
- ILS thắng khởi động lại từ lịch ngẫu nhiên 10/10 seed ở cả ba bộ.
- Bỏ tìm kiếm cục bộ thì phạt tăng 17% (`medium`) và 16% (`large`).
- GA mất 5 s (`medium`) và 13 s (`large`) chỉ để khởi tạo xong quần thể 30; ILS xuất phát sau 1,5 s và 7,3 s.

**Mệnh đề phụ, mong manh:** trên `medium` ILS tốt hơn có ý nghĩa thống kê (p Holm 0,029), nhưng ở loạt gốc thì không
(0,082); xem giải thích bên dưới.

**So sánh chính, GA đầy đủ vs ILS** (hiệu = GA − ILS cắt tại T, âm là GA tốt hơn):

| bộ | GA thắng | trung vị hiệu | p thô | p Holm | bản nới cho GA | kết luận |
|---|---|---|---|---|---|---|
| small | 5/10 | +0,5 | 0,846 | 0,846 | như bản chặt | không phân biệt được |
| medium | 1/10 | +22,4 | 0,0098 | 0,029 | như bản chặt | **ILS tốt hơn** |
| large | 4/10 | +12,4 | 0,193 | 0,387 | như bản chặt | không phân biệt được |

Cắt tại T không làm GA thiệt: trung vị phần GA mất vì bị cắt là 0 ở cả ba bộ, nên bản nới cho kết quả như bản chặt.

**Loạt gốc và bản chạy lại cho kết luận khác nhau ở `medium`.** Loạt gốc: GA thắng 1/10, trung vị hiệu +20,1 (bản
nới +19,6), p thô 0,027, Holm 0,082 → *không phân biệt được*. Bản chạy lại: 1/10, +22,4, Holm 0,029 → *ILS tốt hơn*.
Chiều và độ lớn gần như không đổi; chỉ việc qua ngưỡng 0,05 là khác. Lý do, nói thẳng: cả hai bản chỉ có **một** hiệu
âm (seed 6), và với 1/10 thì p của Wilcoxon chỉ phụ thuộc hạng của hiệu âm đó: loạt gốc |−22,9| đứng hạng 6 (W⁻ = 6),
bản chạy lại |−19,9| đứng hạng 3 (W⁻ = 3). Hạng tụt chủ yếu vì seed 4 đổi từ +3,2 lên +49,6, một cặp mà GA và ILS
**cùng** chạy chậm. Tức là p đổi vì vài hiệu dao động trong mức bình thường giữa các lần chạy, **không** phải vì sửa
một cặp bị lệch có hệ thống: cặp seed 1 (GA chạy nhanh, ILS chạy chậm), lý do chính để chạy lại, lại dịch về phía có
lợi cho GA (+18,7 → +13,7), ngược với dự đoán. Độ lệch chuẩn của hiệu không giảm (18,4 → 19,3). Độ lệch chuẩn của
**mức** phạt thì giảm (GA 25,9 → 13,1; ILS 25,0 → 10,9), nhưng đó chỉ là dấu hiệu máy chậm làm bẩn mức phạt, không
phải lý do p đổi. Kết luận "ILS tốt hơn trên `medium`" vì vậy **mong manh**; điều chắc chắn ở cả hai bản là GA không
tốt hơn ILS ở bộ nào (GA thắng 5/10, 1/10, 4/10).

**Máy chậm thêm nhiễu, không đẩy kết quả theo một chiều đoán được.** Trước khi chạy lại, cả hai phiên đều đoán máy
chậm sẽ lệch có hệ thống: ngân sách hiệu dụng ngắn đi thì phần khởi tạo quần thể chiếm tỉ lệ lớn hơn nên GA phải tệ
đi, và ở seed 1 (chỉ ILS chạy chậm) thì ILS phải tệ đi. Số đo bác cả hai: seed 4 chậm **cả hai bên** mà hiệu đổi từ
+3,2 lên +49,6 khi máy nhanh lại; seed 1 dịch ngược chiều dự đoán (+18,7 → +13,7). Vì vậy lý do đúng của việc chạy
lại là **loại một tác nhân gây nhiễu đã biết** (máy chậm, phát hiện bằng một thước đo mù với fitness), chứ không phải
**sửa một chiều lệch đã biết**: lý do thứ nhất không cần ai đoán trước kết quả sẽ đổi theo hướng nào.

**Cỡ mẫu.** Hiệu GA − ILS trên `medium` có trung vị ≈ +22 và độ lệch chuẩn ≈ 19, tức hiệu ứng chỉ cỡ một độ lệch
chuẩn; 10 seed là thiết kế sát ngưỡng, và đó là lý do p treo trên hạng của một seed. **Không** thêm seed sau khi đã
thấy p: làm vậy là đúng cái bẫy mà phần chốt trước dựng ra để tránh. Muốn chắc về `medium` thì cần một thực nghiệm
mới, chốt trước cỡ mẫu (ví dụ 30 seed), ghi ở mục việc còn để ngỏ.

**Từng bước trên trục** (mô tả, không kiểm định; thắng = bên trái tốt hơn, trung vị hiệu = trái − phải):

| bộ | lai ghép: GA vs GA không lai ghép | quần thể: GA không lai ghép vs ILS | đi tiếp: ILS vs khởi động lại |
|---|---|---|---|
| small | 5/10, +0,5 | 5/10, +1,0 | 10/10, −33,5 |
| medium | 6/10, −0,7 | 1/10, +25,1 | 10/10, −164,4 |
| large | 8/10, −11,1 | 2/10, +22,9 | 10/10, −235,1 |

Lai ghép có giúp một chút trên `large`; quần thể 30 tốn ngân sách nhiều hơn phần lai ghép bù lại được. GA cần 2 s /
5 s / 13 s để khởi tạo xong quần thể (ILS: 0,2 / 1,5 / 7,3 s), và trên đường hội tụ theo thời gian ILS dẫn suốt cả
ngân sách. Theo **số lần chấm** (không phụ thuộc máy) bức tranh như vậy: tại E = 3 922 / 4 538 / 5 042 lần chấm, trung
vị GA 141,1 / 525,6 / 1 025,7, ILS 141,6 / 504,0 / 1 023,4. Khởi động lại từ lịch ngẫu nhiên kém xa: chỉ 12/30 lần chạy
có lần khởi động lại nào vượt được điểm xuất phát DSatur (trên `medium` 9/10 seed kết thúc đúng bằng điểm đó).

**Ablation** (5 seed, trung vị phạt tại T, `medium` / `large`): GA đầy đủ 526 / 1 035; không tìm kiếm cục bộ 614 /
1 201; `walk_prob` = 0 528 / 1 056 (ít thế hệ hơn: 108 / 128 so với 180 / 185); không DSatur 525 / 1 050 (xuất phát
810 / 1 964 thay vì 654 / 1 272). Mọi biến thể 0 vi phạm cứng tại T. Riêng biến thể không tìm kiếm cục bộ (không có cả
min-conflicts) có 0 vi phạm cứng chỉ vì cá thể DSatur ban đầu đã hợp lệ ở các seed này (điểm khởi tạo < 10 000) và
elitism giữ nó; nó là "DSatur + đột biến/lai ghép", không tự sửa được vi phạm cứng nào.

**Trả lời câu hỏi của M6.** Trong cùng ngân sách thời gian, phần di truyền của GA (quần thể 30, lai ghép theo khối
lớp, chọn lọc) **không** cho lịch tốt hơn chính phần tìm kiếm cục bộ của nó chạy lặp lại (ILS) trên bộ nào. (Trên
`medium` ILS có thể còn tốt hơn, nhưng kết luận đó mong manh, xem trên.) Chất lượng của GA memetic đến từ phần tìm kiếm cục bộ
(min-conflicts có bước đi ngẫu nhiên + cải thiện mềm) và từ điểm xuất phát DSatur; bỏ tìm kiếm cục bộ thì kết quả tệ
hẳn. Kết quả này không được tinh chỉnh bên nào; ILS mượn nguyên tham số đột biến và `ls_steps` của GA.

**Việc còn để ngỏ.** (1) Muốn biết chắc ILS có tốt hơn GA trên `medium` không: thực nghiệm mới, chốt trước cỡ mẫu
(khoảng 30 seed), không gộp với 10 seed này. (2) Mốc tốc độ máy cho quy tắc nhiễm nên đo riêng, không lấy từ chính
loạt đo (xem "Giới hạn của quy tắc").
