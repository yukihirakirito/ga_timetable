# Đặc tả bài toán & các quyết định đã chốt

Tài liệu gốc của project. Mọi thay đổi về bài toán phải cập nhật ở đây trước khi code.

## 1. Bài toán

University Course Timetabling (NP-hard, quy về tô màu đồ thị). Xếp lịch một **học kỳ** cho Khoa CNTT:
GA quyết định **giảng viên** cho từng lớp-môn và **thời điểm** cho từng buổi học; phòng được gán khi decode.

## 2. Thuật ngữ

| Thuật ngữ | Nghĩa |
|---|---|
| Học kỳ (`semester`) | Khoảng thời gian thật, 18 tuần = 15 tuần học + 3 tuần thi |
| Kỳ đào tạo (`term_no`) | Lớp đang ở kỳ thứ mấy của chương trình (1..6) |
| Tiết | 45 phút, đơn vị thời gian nhỏ nhất, 12 tiết/ngày |
| Ca | Khung giờ của TKB: ca sáng (tiết 1–6), ca chiều (tiết 7–12) |
| Buổi học | n tiết liền kề (2 ≤ n ≤ 5) của một lớp-môn, nằm trọn trong một ca |
| Lớp-môn (`course_section`) | Một lớp sinh viên học một môn trong học kỳ |
| Sinh viên (`student`) | Thuộc đúng một lớp; học **toàn bộ** lớp-môn của lớp mình trong học kỳ (không miễn môn) |
| Học thêm (`extra_enrollment`) | Sinh viên đăng ký thêm lớp-môn của **lớp khác** (học lại môn kỳ trước, học ghép) |
| Sĩ số lớp-môn | Số sinh viên của lớp + số sinh viên học thêm lớp-môn đó |
| Nhóm sinh viên | Các sinh viên có cùng tập lớp-môn (lớp mình + phần học thêm). Chỉ sinh viên có học thêm mới tạo nhóm riêng |

## 3. Thời gian

- Ngày bắt đầu, ngày kết thúc học kỳ và danh sách ngày lễ: chọn trên giao diện.
  Ngày bắt đầu phải là **Thứ 2**; khoảng thời gian phải đủ 18 tuần (DB kiểm tra bằng CHECK).
- Học 6 ngày/tuần (Thứ 2 – Thứ 7). 3 tuần thi: **chưa xử lý**, chỉ chừa trống.
- Tiết 45', nghỉ 5' giữa các tiết.

| Tiết | Giờ | Tiết | Giờ |
|---|---|---|---|
| 1 | 07:00 – 07:45 | 7 | 12:30 – 13:15 |
| 2 | 07:50 – 08:35 | 8 | 13:20 – 14:05 |
| 3 | 08:40 – 09:25 | 9 | 14:10 – 14:55 |
| 4 | 09:30 – 10:15 | 10 | 15:00 – 15:45 |
| 5 | 10:20 – 11:05 | 11 | 15:50 – 16:35 |
| 6 | 11:10 – 11:55 | 12 | 16:40 – 17:25 |

## 4. Tín chỉ → lịch học

1 TC = 15 tiết. Bảng quy đổi là **cấu hình** (`credit_rules`), mặc định:

| TC | Tổng tiết | Tiết/buổi | Số buổi | Buổi/tuần | Số tuần học |
|---|---|---|---|---|---|
| 1 | 15 | 3 | 5 | 1 | 5 |
| 2 | 30 | 3 | 10 | 1 | 10 |
| 3 | 45 | 3 | 15 | 2 | 8 |
| 4 | 60 | 4 | 15 | 2 | 8 |
| 5 | 75 | 5 | 15 | 2 | 8 |

Quy tắc kiểm tra: tiết/buổi ∈ [2, 5]; TC ≥ 4 ⇒ tiết/buổi ≥ 3; `số buổi = ceil(tổng tiết / tiết_mỗi_buổi)`,
buổi cuối nếu ngắn hơn vẫn phải ≥ 2 tiết.

**Cách A:** mỗi lớp-môn có số buổi/tuần nguyên, học từ tuần 1 theo đúng tuần mẫu cho đến khi đủ số buổi thì dừng.
Hệ quả đã chấp nhận: lịch dồn về nửa đầu kỳ.

## 5. Ràng buộc (danh sách chính thức)

**Cứng**

| Mã | Nội dung |
|---|---|
| H1 | Một lớp sinh viên không học 2 buổi chồng tiết |
| H2 | Một giảng viên không dạy 2 buổi chồng tiết |
| H3 | Một phòng không chứa 2 buổi chồng tiết |
| H4 | Phòng đúng loại và đủ sức chứa (theo **sĩ số lớp-môn**, tính cả sinh viên học thêm) |
| H5 | Không xếp vào khung giờ giảng viên bận (`UNAVAILABLE`) |
| H6 | Các buổi trong tuần của cùng một lớp-môn ở các ngày khác nhau |
| H7 | Giảng viên đúng chuyên môn (đảm bảo bằng miền giá trị của gen) |
| H8 | Buổi học nằm trọn trong một ca, không vắt qua giờ nghỉ trưa |
| H9 | Lớp-môn học đủ số buổi trước hết tuần 15 (tính cả học bù) |
| H10 | Một sinh viên không học 2 buổi chồng tiết (gồm cả lớp-môn học thêm). *Chốt 2026-11-16, cài ở M8b* |

**Mềm** (có trọng số)

| Mã | Nội dung |
|---|---|
| S1 | Lịch sinh viên gọn: ít khoảng trống trong ca, ít ngày phải lên trường |
| S2 | Các buổi trong tuần của một môn rải đều (cách nhau ≥ 1 ngày) |
| ~~S3~~ | *Đã bỏ* (lớp học cả sáng lẫn chiều trong ngày không bị phạt). Các mã khác giữ nguyên số |
| S4 | Giảm số ngày giảng viên phải lên trường |
| S5 | Tôn trọng khung giờ ưu tiên của giảng viên (`PREFERRED`) |
| S6 | Cân bằng tải giữa các giảng viên |
| S7 | Một lớp-môn học cố định một phòng |
| S8 | Không vượt số tiết tối đa/tuần của giảng viên |

Lớp sinh viên **không** bị cố định học sáng hoặc chiều.

**Cách đo** (cài đặt ở `solver/src/solver/evaluate.py`; trọng số mặc định trong ngoặc)

Chỉ dùng điểm phạt: `fitness = 10 000 × Σ vi phạm cứng + Σ wᵢ × vi phạm mềmᵢ`, càng nhỏ càng tốt, 0 là hoàn hảo.
Phạt cứng 10 000 do người dùng chốt; nếu tổng phạt mềm của một lịch vượt 10 000 thì một lịch có
1 vi phạm cứng có thể thắng lịch hợp lệ, cần theo dõi khi chạy GA.

| Mã | Đơn vị đo |
|---|---|
| H1, H2 | Số tiết bị trùng (một tiết có k buổi tính k − 1) |
| H3 | Số buổi không gán được phòng (bước gán phòng không bao giờ xếp chồng) |
| H4 | Luôn 0 do gán phòng đã lọc loại và sức chứa; giữ để kiểm tra chéo |
| H5 | Số tiết dạy rơi vào giờ bận |
| H6 | Số buổi thừa trong cùng một ngày của một lớp-môn |
| H10 | Σ trên các nhóm sinh viên: số tiết bị trùng giữa các buổi của nhóm mà ít nhất một buổi thuộc lớp-môn học thêm (trùng giữa hai buổi cùng lớp đã tính ở H1). **Không** nhân số sinh viên trong nhóm |
| S1 (1) | Tiết trống kẹp giữa các buổi trong cùng ca + số ngày lớp phải lên trường |
| S2 (5) | Số cặp ngày liền kề có buổi của cùng lớp-môn |
| S4 (1) | Số (giảng viên, ngày) có dạy |
| S5 (1) | Số tiết ưu tiên của giảng viên không được xếp dạy |
| S6 (0.5) | Σ \|tải − tải mục tiêu\|, mục tiêu = tải tối đa × (tổng tải ÷ tổng tải tối đa) |
| S7 (1) | Σ (số phòng khác nhau của lớp-môn − 1) |
| S8 (5) | Σ số tiết vượt tải tối đa |

## 6. Thuật toán

**Giai đoạn 1: GA xếp tuần mẫu**

- Nhiễm sắc thể: `[ giảng viên[lớp-môn] | (thứ, tiết bắt đầu)[buổi] ]`.
  Độ dài buổi suy ra từ TC, không do GA chọn. Miền giá trị đã loại sẵn vị trí vi phạm H7, H8.
- Phòng không mã hoá: gán khi decode theo từng ngày (`solver/src/solver/rooms.py`):
  1. tham lam kiểu interval partitioning: buổi **ít phòng dùng được nhất** trước, cùng mức thì theo giờ bắt đầu;
     giữ phòng cũ của lớp-môn nếu rảnh (S7), không thì phòng nhỏ nhất đủ chỗ (best-fit); kiểm tra rảnh bằng `owner[phòng][tiết]`;
  2. kẹt thì **tìm đường tăng** (như ghép cặp hai phía): đẩy buổi đang chặn sang phòng khác, sâu 2 tầng, tối đa 5 lần đẩy.
  Bản đầu (chỉ xếp theo giờ bắt đầu) phạt oan lịch có cách xếp phòng: DSatur giữ được phòng cho mọi buổi
  nhưng chấm điểm vẫn báo H3 > 0. Buổi không có phòng bị phạt ở H3.
- Fitness: `W_hard · Σ vi phạm cứng + Σ wᵢ · vi phạm mềmᵢ`.
- Đánh giá delta (`solver/src/solver/localsearch.py`, lớp `Workspace`): mảng đếm theo ô cho lớp, giảng viên,
  nhóm phòng; dời một buổi chỉ cập nhật ≤ 5 ô. Thiếu phòng ước lượng bằng **điều kiện Hall** trên các nhóm
  phòng lồng nhau (nhóm = tập phòng đủ chỗ cho lớp-môn). Chi phí delta chỉ để định hướng; fitness thật
  luôn tính lại bằng `evaluate()`.
- Tìm kiếm cục bộ (memetic, bật mặc định): **min-conflicts** (chọn ngẫu nhiên buổi đang xung đột, dời tới vị trí
  rẻ nhất hoặc đổi giảng viên) rồi cải thiện mềm `ls_steps` bước.
- Toán tử (`solver/src/solver/ga.py`): tournament k = 3; lai ghép **theo khối lớp** (mỗi lớp lấy nguyên lịch +
  giảng viên từ một bố/mẹ) với xác suất 0,8; đột biến 1–3 thao tác (dời buổi / đổi chỗ hai buổi cùng lớp cùng
  độ dài / đổi giảng viên); thay thế theo thế hệ, giữ 2 cá thể tốt nhất (elitism).
- Khởi tạo: 1 cá thể từ DSatur, còn lại ngẫu nhiên rồi sửa bằng min-conflicts (đa dạng hơn, vẫn hợp lệ).
- Mặc định: quần thể 30, 200 thế hệ, dừng nếu 60 thế hệ không cải thiện.
- Kết quả M4 (100 thế hệ, 3 seed, phạt mềm trung bình ± độ lệch; mọi lịch GA đều 0 vi phạm cứng):

  | Bộ | DSatur | GA memetic | Giảm | Thời gian GA | GA thuần (không tìm kiếm cục bộ, seed 0) |
  |---|---|---|---|---|---|
  | small | 218 ± 6 | **137 ± 3** | 37% | 43 s | 14 vi phạm cứng, mềm 345 |
  | medium | 724 ± 12 | **490 ± 7** | 32% | 48 s | 113 vi phạm cứng, mềm 1 791 |
  | large | 1 271 ± 16 | **994 ± 9** | 22% | 65 s | 394 vi phạm cứng, mềm 3 188 |

  GA thuần không về được lịch hợp lệ sau 100 thế hệ: tìm kiếm cục bộ là thành phần bắt buộc.
  Câu hỏi còn mở cho M6: phần lai ghép đóng góp bao nhiêu so với chỉ chạy tìm kiếm cục bộ nhiều lần
  cùng thời gian (ablation).
- Baseline so sánh: greedy DSatur (`solver/src/solver/dsatur.py`): chọn buổi còn ít lựa chọn hợp lệ nhất
  (tính cả phòng), gán giá trị có chi phí mềm ước lượng thấp nhất + **bám mép** (least-constraining value:
  buổi chạm mép ca hoặc buổi đã xếp, tránh để lại khoảng lẻ). Kết quả 10 seed:

  | Bộ | Lịch hợp lệ | Phạt mềm (TB ± độ lệch) | Tốt nhất | Thời gian |
  |---|---|---|---|---|
  | small | 10/10 | 227 ± 24 | 187 | 0,1 s |
  | medium | 10/10 | 725 ± 12 | 705 | 1,5 s |
  | large | 10/10 | 1 303 ± 40 | 1 257 | 7,9 s |

  GA phải cho phạt mềm thấp hơn các con số này (vi phạm cứng đã về 0 ngay từ baseline).
- Tiền kiểm tra khả thi trước khi chạy (cận dưới về phòng, lớp, giảng viên).

**Sinh viên học thêm (H10, M8b)**

- Mỗi buổi thuộc một lớp và có thể thuộc thêm các **nhóm sinh viên** (nhóm g = lớp `group_class[g]` + lớp-môn học thêm).
  Tính sẵn trong `Problem`: `class_groups[c]`, `sec_extra_groups[s]`, `sec_linked[s]` (lớp-môn của lớp khác bị nối qua H10).
- `evaluate`: mảng `extra_cnt[nhóm, ô]` + công thức `(k_lớp + k_thêm − 1)⁺ − (k_lớp − 1)⁺`, vector hoá, 124 nhóm × 72 ô.
- Delta (`Workspace.gx_cnt`): dời buổi chỉ cập nhật nhóm liên quan; phần H10 trong chi phí dời buổi bằng **đúng** mức thay
  đổi H10 của `evaluate()` (có test so khớp). DSatur chặn thêm ô nhóm bận; học bù kiểm tra nhóm rảnh.
- **Bước đi ngẫu nhiên trong min-conflicts** (`repair(walk_prob=0.5)`): H10 nối nhiều lớp, sinh nhiều cực tiểu địa phương
  mà không buổi nào dời một mình được (đã kiểm tra: buổi kẹt không có vị trí nào 0 vi phạm). Khi buổi xung đột không có chỗ
  tốt hơn, với xác suất 0,5 vẫn ép dời sang vị trí tốt nhất khác chỗ cũ (kiểu WalkSAT). Từ lịch ngẫu nhiên `large`,
  5000 bước: không có bước này 0/10 lịch về 0 vi phạm cứng; 0,2 → 7/10; 0,3 → 8/10; 0,5 → 9/10. "Dời ngang" (chỉ dời khi
  chi phí bằng) không giúp được gì.
- Lai ghép vẫn **theo lớp**: các lớp bị nối qua sinh viên học lại gần như là một khối duy nhất (large: 73/76 lớp, medium:
  40/40), lai ghép theo khối khi đó vô nghĩa. Trùng H10 do lai ghép sinh ra được min-conflicts sửa.
- S1 (lịch gọn) vẫn chỉ tính theo lớp, không tính cho nhóm học lại.
- Tối ưu sau khi profile: thay `np.logical_or.at` (ufunc.at rất chậm) bằng `np.bincount`; gộp (nhóm, ô) theo lớp bằng
  bincount trên chỉ số phẳng (nhân ma trận số nguyên của NumPy không dùng BLAS, chậm hơn); DSatur tính mặt nạ "sinh viên bận"
  một lần cho mọi giảng viên ứng viên. GA `large` 10 thế hệ: 39,9 s → 33,3 s (profile), kết quả không đổi.
- Kết quả (cùng thiết lập với M4/M3; dữ liệu có 5% sinh viên học lại):

  | Bộ | Bỏ qua H10 thì trùng (DSatur / GA 30 thế hệ) | DSatur hợp lệ | DSatur mềm | GA 100 thế hệ mềm (3 seed) | so với trước M8b | Thời gian GA |
  |---|---|---|---|---|---|---|
  | small | 64 / 42 tiết | 10/10 | 237 ± 15 | **141 ± 3** | +3% (137) | 50 s (43 s) |
  | medium | 278 / 292 tiết | 8/10 | 742 ± 33 | **535 ± 3** | +9% (490) | 62 s (48 s) |
  | large | 453 / 461 tiết | 2/10 | 1 330 ± 36 | **1 060 ± 13** | +7% (994) | 82 s (65 s) |

  Mọi lịch GA: **0 vi phạm cứng, tính cả H10**. DSatur tham lam không quay lui nên trên `large` thường kẹt 1–5 vi phạm;
  GA (khởi tạo từ DSatur + min-conflicts) sửa hết. Phạt mềm tăng 3–9% vì ràng buộc chặt hơn.
  Worker trên `large` (150 thế hệ): DONE, 0 vi phạm cứng; kiểm tra độc lập bằng SQL (dựng lịch từng sinh viên từ
  `students` + `extra_enrollments`): **0 cặp trùng trên 191 410 buổi-sinh viên**.
  *Ghi chú (M6):* các bảng thời gian/kết quả ở trên (M3, M4, M8b) đo trong điều kiện tải máy **không ghi lại**, có
  thể song song với việc khác; đừng so trực tiếp với số đo M6 bên dưới.

**Giai đoạn 2: trải ra lịch thật**

Cài đặt ở `solver/src/solver/calendar.py`, mất vài ms cho bộ `large`.

- Duyệt từ ngày bắt đầu học kỳ, sinh buổi học có ngày cụ thể từ tuần mẫu cho tới khi đủ số buổi;
  buổi cuối dài phần tiết còn lại.
- Buổi rơi vào ngày lễ: bỏ qua, pattern chạy tiếp sang tuần sau ("lùi"), không cần tìm chỗ mới.
- Hết tuần học mà vẫn thiếu buổi: tìm chỗ **học bù** (ngày sớm nhất, ưu tiên cùng tiết và cùng phòng như tuần mẫu;
  lớp, giảng viên, phòng rảnh; không vào giờ bận; lớp-môn chưa có buổi ngày đó). Lớp-môn ít chỗ bù nhất xếp trước.
  Tham lam, **không quay lui** (khác kế hoạch ban đầu): chỉ những môn kín đủ 15 tuần mới có thể cần bù.
- Vẫn thiếu sau khi bù: vi phạm H9.
- Với bảng quy đổi mặc định, môn dài nhất (2 TC) chỉ học 10 tuần, nên luôn còn ≥ 5 tuần đệm: ngày lễ chỉ làm
  lịch lùi lại, chưa bao giờ cần học bù. Ngày 20/11 trong dữ liệu mẫu rơi vào tuần 11, khi mọi môn đã học xong
  (kết thúc muộn nhất 14/11), nên không ảnh hưởng. Học bù và H9 được kiểm chứng bằng test với môn kín 15 tuần.

**Thực nghiệm:** nhiều seed (trung bình ± độ lệch), đường hội tụ, so với DSatur, ablation (memetic, đánh giá delta).

**Kết quả M6 (2026-12-07)** — cách làm và phân tích chốt trước khi đo ở [plan-m6.md](plan-m6.md), báo cáo đầy đủ ở
`tools/experiments/results/report/report.md`.

- Câu hỏi: phần di truyền của GA (quần thể 30, lai ghép theo khối lớp, chọn lọc) có hơn chính phần tìm kiếm cục bộ của
  nó chạy lặp lại trong **cùng ngân sách thời gian** không? Baseline: ILS = GA quần thể 1 không lai ghép (đột biến →
  min-conflicts → cải thiện mềm 150 bước → min-conflicts, nhận nếu không tệ hơn), xuất phát từ đúng cá thể DSatur của
  GA cùng seed. Thêm `ils.py` và lệnh `solver ils`.
- Điều kiện đo: chạy tuần tự qua đêm trên một laptop cắm điện, BLAS 1 luồng, cấu hình luân phiên theo seed, mọi cấu
  hình tham số mặc định, ngân sách 60 / 90 / 120 s (small / medium / large), 10 seed; kết quả cắt tại T theo lịch sử.
  Một đoạn máy chậm 34 phút làm nhiễm 21 lần chạy `medium`; chạy lại theo quy tắc chốt trước (thời gian DSatur
  > 1,3 × trung vị), bản gốc giữ ở phụ lục.
- Phạt tại T, trung vị 10 seed (mọi lần chạy 0 vi phạm cứng):

  | Bộ | GA đầy đủ | GA không lai ghép | ILS | Khởi động lại | GA vs ILS: GA thắng, p Holm | Kết luận |
  |---|---|---|---|---|---|---|
  | small | 141,1 | 142,1 | 141,6 | 172,6 | 5/10, 0,85 | không phân biệt được |
  | medium | 524,7 | 523,7 | 500,6 | 661,3 | 1/10, 0,029 | ILS tốt hơn (mong manh) |
  | large | 1 025,4 | 1 035,9 | 1 017,9 | 1 255,9 | 4/10, 0,39 | không phân biệt được |

  Wilcoxon signed-rank chính xác, bắt cặp theo seed, Holm trên 3 bộ. Loạt gốc của `medium` (trước khi chạy lại) cho
  1/10, p Holm 0,082, tức "không phân biệt được": cùng chiều, cùng độ lớn, chỉ khác việc qua ngưỡng, vì với một seed
  GA thắng duy nhất thì p chỉ tuỳ hạng của seed đó. Bảng theo số lần chấm fitness (không phụ thuộc máy) cho cùng
  bức tranh.
- **Trả lời:** không. **GA không hơn ILS ở bộ nào**: GA thắng 5/10, 1/10, 4/10 seed, không bộ nào hơn mức tung
  đồng xu; mệnh đề này không dựa vào giá trị p nào và đúng ở cả loạt gốc lẫn bản chạy lại. "ILS tốt hơn trên
  `medium`" chỉ là mệnh đề phụ: hiệu ứng cỡ một độ lệch chuẩn, 10 seed là sát ngưỡng, nên p treo trên hạng của một
  seed; không thêm seed sau khi đã thấy p, muốn chắc thì làm thực nghiệm mới chốt trước cỡ mẫu. Lai ghép có giúp chút ít trong
  GA (`large`: 8/10 seed tốt hơn GA không lai ghép), nhưng quần thể 30 tốn ngân sách nhiều hơn phần đó bù lại (GA
  không lai ghép thua ILS 9/10 và 8/10 seed ở `medium`, `large`; GA mất 5–13 s chỉ để khởi tạo quần thể). Chất lượng
  của GA memetic đến từ tìm kiếm cục bộ và điểm xuất phát DSatur: bỏ tìm kiếm cục bộ thì phạt tăng 17% (`medium`)
  và 16% (`large`); khởi động lại từ lịch ngẫu nhiên kém xa đi tiếp từ lời giải hiện tại (ILS thắng 30/30).
- Ablation (5 seed): `walk_prob` = 0 chậm hơn (ít thế hệ hơn 30–40%) và tệ hơn trên `large`; bỏ DSatur thì xuất phát tệ
  hơn nhiều nhưng cuối cùng `medium` ngang, `large` tệ hơn ~1,5%.
- Không đổi mặc định của solver/worker vì kết quả này: GA vẫn là thuật toán của hệ thống. Thay bằng ILS hay không là
  việc của chủ repo, không làm trong M6.

## 7. Dữ liệu

- Khoa CNTT, **12 ngành**, mỗi ngành 5–8 lớp → khoảng **80 lớp**, mỗi lớp 25–40 sinh viên.
- Chương trình 6 kỳ đào tạo, mỗi kỳ 5–6 môn (15–18 TC). Không có môn tiên quyết, không phân biệt môn chuyên ngành.
- Môn chung (Tiếng Anh, Chính trị...) dùng chung giữa các ngành, do bộ môn riêng dạy.
- Môn **không** tách tín chỉ lý thuyết/thực hành: mỗi môn có một tổng TC và một loại phòng (THEORY / LAB / STUDIO).
- Giảng viên dạy 2–5 môn trong cùng bộ môn.
- **Sinh viên thật** (chốt 2026-11-16, cài ở M8): bảng `students` (thuộc một lớp) và `extra_enrollments`
  (học thêm lớp-môn của lớp khác). **Sĩ số lớp đếm từ bảng sinh viên**, bỏ cột `student_classes.size`.
  Dữ liệu mẫu: **5%** sinh viên (từ kỳ 2 trở lên) học lại 1–2 môn kỳ dưới theo chương trình ngành mình, ở một lớp
  bất kỳ đang học môn đó trong học kỳ (kể cả lớp ngành khác nếu là môn chung).
- Snapshot **không** chứa từng sinh viên: Go gom thành nhóm sinh viên (tập lớp-môn + số sinh viên) và tính sẵn
  sĩ số từng lớp-môn. Đổi định dạng nên `schema_version` lên **2.0** (solver cũ không được âm thầm bỏ qua H10).
- 3 bộ dữ liệu: `small` (11 lớp), `medium` (40 lớp), `large` (76 lớp).
  Bộ sinh dữ liệu tự cân số phòng/giảng viên: tải phòng ≤ 75%, giảng viên trung bình ~16 tiết/tuần.
  Bộ `large` cần ~148 giảng viên (không phải ~80 như ước lượng ban đầu) vì Cách A dồn lịch về đầu kỳ.
  Chi tiết: [tools/datagen/README.md](../tools/datagen/README.md).

## 8. Kiến trúc

- **Go** (`admin/`): CRUD danh mục (gồm sinh viên, học thêm), cấu hình học kỳ, tạo job, xem lịch. Không phân quyền,
  **không xuất file**. Công nghệ đã chốt (2026-11-16):
  - **Giao diện:** render phía server bằng `html/template` + **htmx** (gửi form, nút huỷ, thay một mảnh trang). Không SPA, không Node.
    CSS bằng **Tailwind** (standalone CLI, không cần Node); biểu đồ hội tụ bằng **Chart.js**. htmx và Chart.js nhúng vào
    binary (`go:embed`), không dùng CDN.
  - **Tiến độ:** handler SSE đọc `run_progress` mỗi giây (theo `generation` lớn nhất đã gửi); không dùng LISTEN/NOTIFY.
    Trang tiến độ mở **một `EventSource` thuần**: mỗi tick nhận một JSON (trạng thái run + các thế hệ mới), JS thêm
    điểm vào Chart.js và cập nhật `textContent`. **Không** dùng htmx SSE extension: dữ liệu tiến độ là số để vẽ biểu
    đồ chứ không phải HTML, đi qua JSON thì không phải lo escape và chỉ cần một kết nối (G3, 2026-12-03).
  - **Danh mục:** tám danh mục phẳng (khoa, ngành, môn, phòng, giảng viên, lớp, sinh viên, quy đổi tín chỉ)
    dùng **một khung chung** trong `internal/catalog`: mỗi danh mục được mô tả bằng dữ liệu (danh sách cột,
    danh sách ô nhập, năm hàm nhỏ bọc code sqlc), phần handler/danh sách/form/xoá viết một lần.
    Bốn màn hình quan hệ (môn giảng viên dạy được, khung giờ bận/ưu tiên, chương trình đào tạo, học thêm)
    **không** dùng khung đó: chúng sửa bảng nối khoá kép nên viết tay. `room_types` chỉ xem (mã mang ngữ nghĩa).
    Danh sách **không** có cột "đang dùng bao nhiêu": tốn thêm truy vấn mà xoá vẫn phải bắt lỗi (G4, 2026-12-04).
  - **Lỗi DB thành câu dễ hiểu:** `internal/dberr` tra theo **tên ràng buộc** (`PgError.ConstraintName`),
    không dò chuỗi thông báo (thông báo đổi theo `lc_messages`). Hướng của lỗi khoá ngoại do bên gọi cho biết
    (`Save` hay `Delete`) vì cùng một ràng buộc có hai nghĩa trái nhau, và `table_name` lúc xoá lại là bảng con
    nên không suy được. Ràng buộc nào chưa có trong bảng thì rơi về thông báo theo SQLSTATE kèm tên ràng buộc.
    Test gây **từng** lỗi một trên PostgreSQL thật rồi đối chiếu, nên không có thông báo nào chỉ do người viết
    nghĩ ra (G4, 2026-12-04).
  - **Kiểm tra dữ liệu:** trang `/catalog/check` chạy lại đúng `internal/snapshot` (dựng + JSON Schema +
    kiểm tra ngữ nghĩa) của việc tạo run, thay vì có bộ quy tắc cảnh báo riêng — nhờ vậy không có chuyện
    trang này báo sạch mà tạo run lại bị từ chối, và **G5 không cần làm lại phần cảnh báo thiếu GV/phòng**
    (G4, 2026-12-04).
  - **Cấu hình học kỳ:** xoá một lớp-môn đã nằm trong một lần chạy lịch **bị chặn ở DB**: migration
    `000005` đổi ba khoá ngoại `section_id` của `section_assignments`, `template_sessions` và
    `calendar_sessions` từ `CASCADE` sang `RESTRICT`, rồi `internal/dberr` dịch lỗi đó thành câu dễ hiểu.
    Chặn ở tầng Go thì đếm-rồi-xoá có kẽ hở (giữa hai câu lệnh một run khác kịp ghi vào) và chạy SQL tay
    vẫn xoá sạch lịch mà không báo gì. Đo được: xoá **cả học kỳ** vẫn được, vì các cascade của một câu
    DELETE chạy thành trigger sau câu lệnh, nên `semesters → schedule_runs` đã dọn ba bảng kết quả trước
    khi lượt kiểm tra của RESTRICT tới. `extra_enrollments` giữ `CASCADE`: học thêm là dữ liệu đầu vào
    chứ không phải kết quả, chỉ cần trang xác nhận xoá hiện trước số dòng sẽ mất.
    Nút **sinh lớp-môn** từ `semester_classes` × `curriculum_items` **chỉ thêm cái thiếu**, không tự xoá
    gì; những lớp-môn đang có nhưng không còn trong chương trình đào tạo được liệt kê riêng để người dùng
    tự quyết từng dòng. Bấm lại nhiều lần ra cùng kết quả (G5, 2026-12-04).
  - **Học kỳ và ngày lễ** (`internal/semesters`): ngày kết thúc để trống thì lấy Thứ 7 của tuần thi cuối
    (sớm nhất mà `semesters_length_ck` chấp nhận). Ngày lễ phải nằm trong học kỳ và **không** được là Chủ
    nhật (Chủ nhật vốn không có lịch học, khai báo nghỉ chỉ gây hiểu lầm). Điều kiện "nằm trong học kỳ"
    được kiểm tra cả trong chính câu INSERT ngày lễ và câu UPDATE học kỳ (sửa ngày mà để ngày lễ rơi ra
    ngoài thì bị từ chối, liệt kê các ngày lễ vướng), nên hai thao tác đồng thời không lách được.
    Học kỳ có run **đang công bố** thì không xoá được (câu báo: bỏ công bố trước); G5 chỉ đọc
    `published_run_id`, việc công bố thuộc G6. Trang xác nhận xoá đếm trước những gì mất theo cascade
    (G5, 2026-12-04).
  - **Lớp trong học kỳ:** kỳ đào tạo của lớp phải từ 1 đến kỳ cuối trong chương trình đào tạo của ngành
    (quá kỳ cuối thì lớp không có lớp-môn nào, nên bị từ chối thay vì âm thầm bị bỏ sót). Nút **chép từ
    học kỳ khác, kỳ đào tạo +1**: một câu `INSERT … SELECT … ON CONFLICT DO NOTHING`, lớp đã học hết
    chương trình thì bỏ qua, lớp đã có trong học kỳ giữ nguyên kỳ, bấm lại ra cùng kết quả. Đổi kỳ đào
    tạo không tự sửa lớp-môn. Bỏ một lớp có lớp-môn đã được run xếp: Go đếm trước số run và từ chối bằng
    câu nói về **lớp**; RESTRICT ở DB vẫn là lưới an toàn khi có run ghi xong xen vào giữa, nhưng thông
    báo của nó nói về lớp-môn vì một ràng buộc không biết người dùng đang xoá cha nào (G5, 2026-12-04).
  - **Trang lớp-môn của học kỳ:** so lớp-môn đang có với lớp trong học kỳ × chương trình đào tạo, chia
    ba nhóm: khớp, thiếu (nút sinh thêm), thừa. Chỉ lớp-môn **thừa** xoá được ở đây, điều kiện "không
    còn trong chương trình" nằm ngay trong câu DELETE; lớp-môn còn trong chương trình thì không xoá
    (sinh viên học toàn bộ lớp-môn của lớp mình, và lần sinh sau sẽ thêm lại nó). Lớp-môn thừa đã có run
    xếp lịch thì không có nút xoá, RESTRICT vẫn chặn nếu gửi thẳng. Sĩ số hiển thị = sinh viên của lớp +
    lượt học thêm, như trong snapshot (G5, 2026-12-04).
  - **Xem lịch** (mốc cuối, quan trọng nhất): theo một run, chọn tuần mẫu hoặc tuần 1–15.
    1. Thời khoá biểu một đối tượng (lưới Thứ 2–7 × tiết 1–12): theo lớp, sinh viên, giảng viên, phòng, môn.
    2. Bảng tổng: mỗi hàng một đối tượng, cột 6 ngày × 12 tiết, tô màu theo môn, ô trùng tô đỏ.
    3. So sánh 2–4 đối tượng: đặt cạnh nhau hoặc chồng lên (tô đỏ tiết trùng, hiện tiết cùng rảnh).
    4. Kiểm tra trùng lịch bằng SQL trên dữ liệu thật, độc lập với GA: lớp, sinh viên, giảng viên, phòng.
  - **Kiểm tra trùng lịch** (`/runs/{id}/conflicts`, `internal/timetable`): chỉ đọc `calendar_sessions` (lịch thật
    theo ngày, gồm học bù) và bảng ghi danh, **không** đọc `run_violations`. Hai buổi trùng khi cùng ngày và khoảng
    tiết giao nhau (tiết 1–3 và 4–6 chỉ chạm nhau, không trùng); mỗi cặp buổi đếm một lần. Sinh viên học mọi lớp-môn
    của lớp mình trong học kỳ cộng `extra_enrollments`; trùng sinh viên **gom theo cặp buổi** kèm số sinh viên, nên
    hai lớp-môn của một lớp trùng nhau là một dòng 35 sinh viên chứ không phải 35 dòng. Các loại không loại trừ
    nhau: trùng lớp thì sinh viên của lớp đó cũng hiện ở loại sinh viên. Phòng `NULL` không tính là trùng phòng mà
    đếm riêng thành "buổi chưa gán phòng". Số đếm **khác đơn vị** với `run_violations` (GA đo trên tuần mẫu; H1/H2
    mỗi cặp buổi trong tuần một dòng, H10 chỉ tính cặp có buổi học thêm và không nhân số sinh viên, H3 là số buổi
    không có phòng), nên trang đặt hai số cạnh nhau nhưng chỉ so được ở mức cùng bằng 0 / cùng khác 0. Mỗi loại
    hiện tối đa 200 dòng chi tiết, phần tóm tắt vẫn đếm đủ. Trên `large` (run 34, 191 410 buổi-sinh viên) `EXPLAIN ANALYZE`
    truy vấn sinh viên ~0,6 s (gồm phần đo đạc), tải cả trang ~0,4 s; run 1 và 34 ra 0 ở cả bốn loại (G6, 2026-12-04).
  - **Lưới một đối tượng** (`/runs/{id}/timetable?kind=…&id=…&week=…`): `week=0` là tuần mẫu (`template_sessions`
    + `section_assignments`), tuần 1..N đọc `calendar_sessions` trong khoảng [Thứ 2, Thứ 2 sau), ngoài khoảng thì
    400. N là số lớn hơn giữa `study_weeks` và tuần của buổi thật cuối cùng, để buổi học bù bị đẩy ra sau tuần học
    vẫn có trang hiện nó (bộ chọn ghi "ngoài 15 tuần học"). Hai truy vấn (tuần mẫu, tuần thật) có năm bộ lọc tuỳ chọn trong cùng một câu (lớp, sinh viên,
    giảng viên, phòng, môn); bỏ trống hết thì ra cả run, là nguồn dữ liệu cho bảng tổng (run 34 không lọc: ~3 ms).
    Sinh viên chọn bằng mã (2 477 sinh viên thì không làm select được). Mỗi ngày chia buổi thành cụm chồng nhau,
    mỗi cụm chia làn kiểu interval partitioning; buổi không chồng ai chiếm cả bề rộng ngày. Buổi chồng nhau là
    trùng (viền đỏ) với lớp, sinh viên, giảng viên, phòng, nhưng **không** với môn: nhiều lớp học cùng môn cùng giờ là
    bình thường. Màu theo môn lấy từ bảng class Tailwind viết nguyên văn trong Go (Tailwind không thấy class ghép
    chuỗi). Menu "Xem lịch" (`/timetable`) mở run đang công bố của học kỳ mới nhất **có công bố**, không có thì run
    DONE mới nhất trên mọi học kỳ: học kỳ mới tạo chưa có run không được làm trang này trống (G6, 2026-12-04).
  - **Bảng tổng** (`/runs/{id}/overview?kind=…&week=…`): mỗi hàng một lớp, giảng viên, phòng, hoặc một sinh viên
    của lớp được chọn (`kind=student&class=…`: 2 477 sinh viên không thành hàng được, và trùng lịch theo sinh viên
    H10 chỉ lộ ra ở đây); 72 cột tiết. Không có kiểu xem theo môn vì nhiều lớp học cùng môn cùng giờ là bình thường.
    **Ô đỏ tính theo tiết:** tiết có từ hai buổi trở lên của cùng một hàng; phần không chồng của hai buổi đó giữ màu
    môn. Tiết liền nhau có cùng tập buổi gộp thành một ô (`colspan`), luôn cắt ở tiết 7 để vẽ giờ trưa. Hàng lấy từ
    danh sách đối tượng nên đối tượng không có buổi vẫn hiện hàng trống; buổi của đối tượng ngoài danh sách vẫn có
    hàng, gồm hàng "Chưa có phòng" (không bao giờ đỏ: các buổi đó không dùng chung phòng nào). Nghiệm thu: run 34 và
    36, mọi kiểu xem, tuần mẫu và tuần 1–15, sinh viên của từng lớp: 0 ô đỏ; dời một buổi lên buổi khác (test) thì
    đỏ đúng các tiết chồng và khớp trang kiểm tra trùng lịch (G6, 2026-12-05).
  - **So sánh** (`/runs/{id}/compare?e=class:12&e=lecturer:5&e=student:SV00086&week=…`): 1–4 đối tượng **khác loại**
    được (lớp, sinh viên, giảng viên, phòng), vì câu hỏi thật là "lớp này, giảng viên này, phòng này cùng rảnh lúc
    nào" để xếp buổi học bù hay dời buổi. Mỗi đối tượng một hàng như bảng tổng; **ô đỏ giữ đúng một nghĩa** trên cả
    bốn màn hình: một đối tượng tự có hai buổi cùng tiết. Hai đối tượng khác nhau cùng có tiết chỉ là cùng bận, không
    tô đỏ. Hàng "Cùng rảnh" đếm **số đối tượng bận** ở từng tiết (một đối tượng tính một lần dù có mấy buổi; lớp và
    giảng viên của nó ở cùng một buổi là 2 bận); một tiết cùng rảnh khi không ai bận và ngày đó không phải ngày lễ.
    Danh sách khoảng cùng rảnh gộp tiết liền nhau và tách ở giờ trưa. `e` sai dạng thì 400; quá 4 (đánh dấu thừa ở
    bảng tổng) thì bỏ phần thừa kèm thông báo; 0 đối tượng thì hiện trang trống để thêm (G6, 2026-12-05).
  - **Công bố** (`/runs/{id}/publish`, đặt `semesters.published_run_id`): mỗi học kỳ công bố tối đa một run. Chỉ
    công bố được run **DONE**, solver báo 0 vi phạm cứng, kiểm tra trùng lịch bằng SQL (như `/conflicts`) ra 0 cặp
    và 0 buổi thiếu phòng, và run **phủ hết lớp-môn hiện có** của học kỳ (đếm `template_sessions` so với
    `course_sections`): lớp-môn sinh thêm sau khi chạy không có buổi nào, công bố run đó thì sinh viên của nó không
    có lịch mà không ai biết. Thiếu điều kiện nào thì **chặn hẳn**, không có "vẫn công bố"; trang nêu lý do, liệt kê
    vài lớp-môn thiếu. Trang xác nhận riêng nêu hệ quả và so fitness, vi phạm cứng, số buổi với run đang công bố.
    Ghi bằng so-rồi-đặt (`published_run_id IS NOT DISTINCT FROM` run trang đã thấy): người khác vừa đổi thì 409 và
    hiện lại tình trạng mới, không ghi đè. Bỏ công bố (nút trên trang run, `hx-confirm`) là idempotent: run vốn không
    công bố thì coi như xong. Trang run, danh sách run và bốn màn hình xem lịch ghi "Đang công bố" (G6, 2026-12-07).
  - **Test:** database riêng `timetable_gotest_<package>` (Python dùng `timetable_test`). Mỗi package test
    có database riêng vì `go test ./...` chạy các package song song; dùng chung một database thì package này
    xoá database khi package kia đang dùng dở. Cùng lý do đó giữa các git worktree: mỗi worktree đặt
    `TEST_DB_SUFFIX` nên được `timetable_gotest_<package>_<hậu tố>` (2026-12-04).
  - **Truy cập DB:** **sqlc + pgx/v5**, không dùng ORM. Viết SQL trong `admin/internal/db/queries/*.sql`,
    `sqlc generate` sinh code Go có kiểu từ chính `db/migrations/` (migration là nguồn sự thật duy nhất của schema).
    sqlc chạy qua Docker như golang-migrate, không cài vào máy. Code sinh ra không sửa tay.
    Struct `Queries` do sqlc sinh đóng vai trò repository; service chỉ phụ thuộc interface nhỏ khai báo tại nơi dùng.
  - **Cấu trúc:** chia package theo tính năng trong `admin/internal/` (handler → service → store), nối phụ thuộc tay trong `cmd/admin/main.go`.
- **Python** (`solver/`): worker GA, chỉ đọc `input_snapshot`, không truy vấn bảng danh mục, không migrate.
- **Hợp đồng** (`contracts/`): JSON Schema của `input_snapshot` (v1.0, lên v2.0 ở M8) + `validate.py` kiểm tra chéo,
  và `run_params.schema.json`. Go tính sẵn giá trị suy ra từ tín chỉ; Python không tính lại.
  **Không** có `result.schema.json`: worker ghi thẳng vào DB, Go đọc thẳng từ DB.
- **PostgreSQL**: vừa là DB vừa là hàng đợi (`SELECT … FOR UPDATE SKIP LOCKED`, `heartbeat_at` cho worker chết).
  Không cần Redis/RabbitMQ. Vòng đời một run (`solver/src/solver/worker.py`):
  - `PENDING → RUNNING`: worker nhận job bằng một câu `UPDATE … WHERE id = (SELECT … FOR UPDATE SKIP LOCKED LIMIT 1)`,
    ghi `worker_id`, `started_at`, `heartbeat_at`. Nhiều worker song song không lấy trùng job.
  - Heartbeat: luồng riêng (kết nối riêng) cập nhật `heartbeat_at` mỗi 10 s. Lần cập nhật nào không còn thấy
    `RUNNING` của mình thì báo GA dừng ở thế hệ kế tiếp (hook `should_stop`).
  - `RUNNING → DONE`: ghi `section_assignments`, `template_sessions`, `calendar_sessions` (COPY), `run_violations`
    và cập nhật `schedule_runs` trong **một** transaction. Worker không đụng tới `published_run_id`.
  - `RUNNING → CANCELLED`: admin đổi status; worker dừng, ghi `finished_at`, không ghi kết quả.
  - `RUNNING → FAILED`: snapshot / params lỗi, exception, worker bị tắt (SIGTERM / Ctrl+C), hoặc **job mồ côi**
    (heartbeat quá 60 s, worker nào cũng dọn ở mỗi vòng lặp). Job mồ côi **không** tự chạy lại: một job làm worker
    crash sẽ không lặp vô hạn; admin tạo run mới nếu muốn (nên không cần cột `attempts`).
  - Mọi UPDATE trạng thái đều kèm `status = 'RUNNING' AND worker_id = <mình>`, nên worker không ghi đè job đã bị huỷ
    hoặc bị đánh FAILED; transaction ghi kết quả bị rollback trong trường hợp đó.
  - `params` của run theo `contracts/run_params.schema.json`; thiếu thì lấy mặc định, key lạ thì FAILED.
    Mặc định được khai báo **duy nhất** ở khoá `default` trong schema đó; test `test_schema_defaults_match_dataclasses`
    chốt nó khớp `GAParams` / `Weights` bên Python. Go đọc schema để **sinh form tạo run** (thứ tự trường, nhãn,
    khoảng giá trị, mặc định) và để lưu `params` ở dạng đã điền đủ mặc định, giống `worker.enqueue` - đổi mặc định
    sau này không làm đổi nghĩa run cũ (G3, 2026-12-03).
  - Đo trên bộ `large`, 150 thế hệ: 92 s, 0 vi phạm cứng, ghi 5 805 buổi lịch thật; kiểm tra chéo bằng SQL
    không có trùng phòng / trùng giảng viên, mọi lớp-môn đủ 15 × TC tiết.
- Một học kỳ có nhiều run; `semesters.published_run_id` trỏ tới lịch được công bố.
- Tiến độ GA ghi vào `run_progress`, Go đẩy lên giao diện bằng SSE.
- Schema: `db/migrations/` (golang-migrate, SQL thuần). ERD: 23 bảng (11 + 4 + 6 + 2), chia 4 nhóm:
  danh mục, đầu vào học kỳ, job, kết quả.
  - `000001_master_data`: danh mục; seed sẵn `room_types` và bảng quy đổi `credit_rules` mặc định.
  - `000002_semester_input`: học kỳ, ngày lễ, lớp trong học kỳ, lớp-môn.
  - `000003_runs_and_results`: job, tiến độ, phân công, tuần mẫu, lịch thật, vi phạm.
  - `000004_students`: `students`, `extra_enrollments` (chỉ lưu phần học thêm); bỏ `student_classes.size`.
    "Không học thêm lớp-môn của chính lớp mình" kiểm tra ở tầng ứng dụng và `validate.py` (CHECK không so được hai bảng).
  - `000005_protect_scheduled_sections`: ba bảng kết quả trỏ tới `course_sections` bằng
    `ON DELETE RESTRICT` thay cho `CASCADE`.
  - Ràng buộc nào kiểm tra được trên một dòng thì đặt CHECK ở DB (H8, quy tắc quy đổi TC, ngày học không phải Chủ nhật).
    Ràng buộc chồng giờ (H1–H3) **không** đặt ở DB, vì lịch còn vi phạm vẫn phải lưu được.
