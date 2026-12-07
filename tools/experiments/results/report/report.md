# Kết quả M6 (real)

150 lần chạy. Sinh bởi tools/experiments/analyze.py.

Chạy lại do máy chậm (quy tắc chốt trước, xem docs/plan-m6.md):

- exp1 medium seed 1: nhiễm (ga_nox 1.9x, ils 1.8x), thay bằng lượt chạy lại 1
- exp1 medium seed 2: nhiễm (ga_nox 3.2x, ga 3.2x, ils 1.9x, restart 3.1x), thay bằng lượt chạy lại 1
- exp1 medium seed 3: nhiễm (ga_nox 3.1x, ga 3.2x, ils 3.1x, restart 3.1x), thay bằng lượt chạy lại 1
- exp1 medium seed 4: nhiễm (ga_nox 3.2x, ga 3.2x, ils 3.1x, restart 3.1x), thay bằng lượt chạy lại 1
- exp1 medium seed 5: nhiễm (ga_nox 3.2x, ga 3.3x, ils 3.3x, restart 3.5x), thay bằng lượt chạy lại 1
- exp1 medium seed 6: nhiễm (ga 3.3x, ils 3.3x, restart 3.2x), thay bằng lượt chạy lại 1

## Thực nghiệm 1: cùng ngân sách thời gian

Phạt (fitness, càng nhỏ càng tốt) **cắt tại ngân sách T**. `cứng` = số lần chạy còn vi phạm cứng tại T. `bước` = số thế hệ (GA) hoặc số vòng (ILS), trung vị. `lần chấm` = số lần gọi evaluate(), trung vị. `khởi tạo xong` = lúc có điểm đầu tiên (GA: cả quần thể ban đầu; ILS: lời giải xuất phát), trung vị.

### small (T = 60 s)

| cấu hình | n | trung vị | TB ± độ lệch | tốt nhất | tệ nhất | cứng | bước | lần chấm | DSatur | khởi tạo xong |
|---|---|---|---|---|---|---|---|---|---|---|
| GA đầy đủ | 10 | 141.1 | 142.1 ± 4.9 | 135.6 | 149.6 | 0 | 141 | 3978 | 0.1 s | 2.0 s |
| GA không lai ghép | 10 | 142.1 | 141.9 ± 3.7 | 133.6 | 146.6 | 0 | 143 | 4034 | 0.1 s | 2.0 s |
| ILS | 10 | 141.6 | 141.7 ± 4.8 | 134.6 | 150.7 | 0 | 4059 | 4060 | 0.1 s | 0.2 s |
| Khởi động lại | 10 | 172.6 | 174.4 ± 4.6 | 169.6 | 182.6 | 0 | 978 | 979 | 0.1 s | 0.2 s |

### medium (T = 90 s)

| cấu hình | n | trung vị | TB ± độ lệch | tốt nhất | tệ nhất | cứng | bước | lần chấm | DSatur | khởi tạo xong |
|---|---|---|---|---|---|---|---|---|---|---|
| GA đầy đủ | 10 | 524.7 | 520.8 ± 13.1 | 499.3 | 535.0 | 0 | 177 | 4986 | 1.4 s | 5.2 s |
| GA không lai ghép | 10 | 523.7 | 520.1 ± 10.8 | 503.0 | 532.1 | 0 | 186 | 5252 | 1.4 s | 5.1 s |
| ILS | 10 | 500.6 | 499.7 ± 10.9 | 482.2 | 519.2 | 0 | 5447 | 5448 | 1.5 s | 1.5 s |
| Khởi động lại | 10 | 661.3 | 666.0 ± 33.4 | 618.4 | 746.2 | 0 | 697 | 698 | 1.4 s | 1.5 s |

### large (T = 120 s)

| cấu hình | n | trung vị | TB ± độ lệch | tốt nhất | tệ nhất | cứng | bước | lần chấm | DSatur | khởi tạo xong |
|---|---|---|---|---|---|---|---|---|---|---|
| GA đầy đủ | 10 | 1 025.4 | 1 028.4 ± 12.3 | 1 013.8 | 1 055.0 | 0 | 187 | 5280 | 7.2 s | 13.2 s |
| GA không lai ghép | 10 | 1 035.9 | 1 044.8 ± 22.3 | 1 022.1 | 1 097.7 | 0 | 204 | 5742 | 7.1 s | 13.1 s |
| ILS | 10 | 1 017.9 | 1 019.1 ± 17.9 | 988.9 | 1 060.6 | 0 | 6054 | 6055 | 7.2 s | 7.3 s |
| Khởi động lại | 10 | 1 255.9 | 1 323.3 ± 210.8 | 1 199.5 | 1 910.4 | 0 | 553 | 554 | 7.2 s | 7.2 s |

### So sánh chính: GA đầy đủ vs ILS (khai báo trước)

Hiệu = GA − ILS theo từng seed (âm: GA tốt hơn). Wilcoxon signed-rank chính xác, hai phía, bắt cặp theo seed; p hiệu chỉnh Holm trên 3 bộ. `nới cho GA`: GA lấy kết quả cả lần chạy (lố tới một thế hệ) thay vì cắt tại T. `GA mất vì cắt`: trung vị khoảng thời gian và mức phạt GA bị cắt mất.

| bộ | GA thắng | trung vị hiệu | p (Holm) | trung vị hiệu, nới cho GA | p nới (Holm) | GA mất vì cắt | kết luận |
|---|---|---|---|---|---|---|---|
| small | 5/10 | 0.5 | 0.8457 | 0.5 | 0.8457 | 0.3 s / 0.0 | không phân biệt được |
| medium | 1/10 | 22.4 | 0.0293 | 22.4 | 0.0293 | 0.2 s / 0.0 | ILS tốt hơn |
| large | 4/10 | 12.4 | 0.3867 | 12.4 | 0.3867 | 0.2 s / 0.0 | không phân biệt được |

### Mô tả (không kiểm định): từng bước trên trục

Thắng x/n = số seed cấu hình bên trái có phạt tại T nhỏ hơn bên phải. Chỉ để mô tả: phép so sánh có kiểm định duy nhất là GA vs ILS ở trên.

| bộ | so | công của | thắng | trung vị hiệu |
|---|---|---|---|---|
| small | GA đầy đủ vs GA không lai ghép | lai ghép | 5/10 | 0.5 |
| small | GA không lai ghép vs ILS | quần thể | 5/10 | 1.0 |
| small | ILS vs Khởi động lại | đi tiếp | 10/10 | -33.5 |
| medium | GA đầy đủ vs GA không lai ghép | lai ghép | 6/10 | -0.7 |
| medium | GA không lai ghép vs ILS | quần thể | 1/10 | 25.1 |
| medium | ILS vs Khởi động lại | đi tiếp | 10/10 | -164.4 |
| large | GA đầy đủ vs GA không lai ghép | lai ghép | 8/10 | -11.1 |
| large | GA không lai ghép vs ILS | quần thể | 2/10 | 22.9 |
| large | ILS vs Khởi động lại | đi tiếp | 10/10 | -235.1 |

Khởi động lại: 12/30 lần chạy có một lần khởi động lại nào đó tốt hơn điểm xuất phát DSatur.

## Theo số lần chấm (không phụ thuộc máy)

Cắt mọi lần chạy tại E = số lần chấm nhỏ nhất mà mọi lần chạy GA, GA không lai ghép, ILS của bộ đó đều đạt tới. Khởi động lại không có trong bảng: mỗi vòng của nó tốn 500 bước cải thiện thay vì 150, nên một lần chấm của nó không cùng cỡ công sức. `lần dời thử` = Workspace.moves tại E, trung vị.

| bộ | E | cấu hình | trung vị | TB ± độ lệch | lần dời thử |
|---|---|---|---|---|---|
| small | 3922 | GA đầy đủ | 141.1 | 142.1 ± 4.9 | 743891 |
| small | 3922 | GA không lai ghép | 142.1 | 141.9 ± 3.7 | 736075 |
| small | 3922 | ILS | 141.6 | 141.9 ± 4.9 | 611690 |
| medium | 4538 | GA đầy đủ | 525.6 | 522.0 ± 14.3 | 893092 |
| medium | 4538 | GA không lai ghép | 524.2 | 521.1 ± 10.5 | 873467 |
| medium | 4538 | ILS | 504.0 | 503.2 ± 11.0 | 820305 |
| large | 5042 | GA đầy đủ | 1 025.7 | 1 029.8 ± 13.4 | 1006884 |
| large | 5042 | GA không lai ghép | 1 041.4 | 1 047.8 ± 21.6 | 967546 |
| large | 5042 | ILS | 1 023.4 | 1 022.1 ± 17.5 | 882388 |

## Thực nghiệm 2: ablation (mô tả, 5 seed)

GA đầy đủ và GA không lai ghép lấy seed 0–4 của thực nghiệm 1. `khởi tạo` = tốt nhất ở thế hệ 0; `không cải thiện` = số lần chạy kết thúc đúng bằng điểm khởi tạo. Biến thể không DSatur không trả thời gian DSatur (cột DSatur), nên có thêm chừng ấy giây tìm kiếm trong cùng ngân sách.

| bộ | biến thể | trung vị | TB ± độ lệch | cứng | khởi tạo | không cải thiện | thế hệ | lần chấm | DSatur |
|---|---|---|---|---|---|---|---|---|---|
| medium | GA đầy đủ | 526.2 | 527.6 ± 5.7 | 0 | 653.9 | 0/5 | 180 | 5070 | 1.4 s |
| medium | GA không lai ghép | 524.4 | 525.0 ± 3.7 | 0 | 653.9 | 0/5 | 189 | 5322 | 1.4 s |
| medium | GA không tìm kiếm cục bộ | 613.9 | 611.9 ± 25.2 | 0 | 708.9 | 0/5 | 2865 | 80250 | 1.5 s |
| medium | GA, walk_prob = 0 | 528.2 | 527.8 ± 13.1 | 0 | 653.9 | 0/5 | 108 | 3054 | 1.5 s |
| medium | GA không DSatur | 525.1 | 520.3 ± 13.9 | 0 | 809.5 | 0/5 | 165 | 4650 | 0.0 s |
| large | GA đầy đủ | 1 035.4 | 1 035.7 ± 13.4 | 0 | 1 271.8 | 0/5 | 185 | 5210 | 7.2 s |
| large | GA không lai ghép | 1 034.6 | 1 051.4 ± 31.0 | 0 | 1 271.8 | 0/5 | 198 | 5574 | 7.1 s |
| large | GA không tìm kiếm cục bộ | 1 200.6 | 1 183.5 ± 34.0 | 0 | 1 336.1 | 0/5 | 1505 | 42170 | 7.1 s |
| large | GA, walk_prob = 0 | 1 056.0 | 1 054.0 ± 30.3 | 0 | 1 295.6 | 0/5 | 128 | 3614 | 7.1 s |
| large | GA không DSatur | 1 050.0 | 1 059.4 ± 16.5 | 0 | 1 963.5 | 0/5 | 201 | 5658 | 0.0 s |

## Phụ lục: loạt gốc, trước khi chạy lại

Cùng bảng và cùng kiểm định như trên, tính trên loạt gốc (kể cả các lần chạy bị nhiễm).

### Thực nghiệm 1: cùng ngân sách thời gian

Phạt (fitness, càng nhỏ càng tốt) **cắt tại ngân sách T**. `cứng` = số lần chạy còn vi phạm cứng tại T. `bước` = số thế hệ (GA) hoặc số vòng (ILS), trung vị. `lần chấm` = số lần gọi evaluate(), trung vị. `khởi tạo xong` = lúc có điểm đầu tiên (GA: cả quần thể ban đầu; ILS: lời giải xuất phát), trung vị.

### small (T = 60 s)

| cấu hình | n | trung vị | TB ± độ lệch | tốt nhất | tệ nhất | cứng | bước | lần chấm | DSatur | khởi tạo xong |
|---|---|---|---|---|---|---|---|---|---|---|
| GA đầy đủ | 10 | 141.1 | 142.1 ± 4.9 | 135.6 | 149.6 | 0 | 141 | 3978 | 0.1 s | 2.0 s |
| GA không lai ghép | 10 | 142.1 | 141.9 ± 3.7 | 133.6 | 146.6 | 0 | 143 | 4034 | 0.1 s | 2.0 s |
| ILS | 10 | 141.6 | 141.7 ± 4.8 | 134.6 | 150.7 | 0 | 4059 | 4060 | 0.1 s | 0.2 s |
| Khởi động lại | 10 | 172.6 | 174.4 ± 4.6 | 169.6 | 182.6 | 0 | 978 | 979 | 0.1 s | 0.2 s |

### medium (T = 90 s)

| cấu hình | n | trung vị | TB ± độ lệch | tốt nhất | tệ nhất | cứng | bước | lần chấm | DSatur | khởi tạo xong |
|---|---|---|---|---|---|---|---|---|---|---|
| GA đầy đủ | 10 | 529.6 | 537.4 ± 26.1 | 501.8 | 576.3 | 0 | 96 | 2718 | 3.6 s | 12.8 s |
| GA không lai ghép | 10 | 528.8 | 538.3 ± 29.4 | 503.0 | 584.6 | 0 | 129 | 3642 | 2.5 s | 8.3 s |
| ILS | 10 | 523.4 | 521.1 ± 25.0 | 486.7 | 555.9 | 0 | 2731 | 2732 | 3.3 s | 3.4 s |
| Khởi động lại | 10 | 661.3 | 666.0 ± 33.4 | 618.4 | 746.2 | 0 | 359 | 360 | 3.8 s | 3.9 s |

### large (T = 120 s)

| cấu hình | n | trung vị | TB ± độ lệch | tốt nhất | tệ nhất | cứng | bước | lần chấm | DSatur | khởi tạo xong |
|---|---|---|---|---|---|---|---|---|---|---|
| GA đầy đủ | 10 | 1 025.4 | 1 028.4 ± 12.3 | 1 013.8 | 1 055.0 | 0 | 187 | 5280 | 7.2 s | 13.2 s |
| GA không lai ghép | 10 | 1 035.9 | 1 044.8 ± 22.3 | 1 022.1 | 1 097.7 | 0 | 204 | 5742 | 7.1 s | 13.1 s |
| ILS | 10 | 1 017.9 | 1 019.1 ± 17.9 | 988.9 | 1 060.6 | 0 | 6054 | 6055 | 7.2 s | 7.3 s |
| Khởi động lại | 10 | 1 255.9 | 1 323.3 ± 210.8 | 1 199.5 | 1 910.4 | 0 | 553 | 554 | 7.2 s | 7.2 s |

### So sánh chính: GA đầy đủ vs ILS (khai báo trước)

Hiệu = GA − ILS theo từng seed (âm: GA tốt hơn). Wilcoxon signed-rank chính xác, hai phía, bắt cặp theo seed; p hiệu chỉnh Holm trên 3 bộ. `nới cho GA`: GA lấy kết quả cả lần chạy (lố tới một thế hệ) thay vì cắt tại T. `GA mất vì cắt`: trung vị khoảng thời gian và mức phạt GA bị cắt mất.

| bộ | GA thắng | trung vị hiệu | p (Holm) | trung vị hiệu, nới cho GA | p nới (Holm) | GA mất vì cắt | kết luận |
|---|---|---|---|---|---|---|---|
| small | 5/10 | 0.5 | 0.8457 | 0.5 | 0.8457 | 0.3 s / 0.0 | không phân biệt được |
| medium | 1/10 | 20.1 | 0.0820 | 19.6 | 0.0820 | 0.3 s / 0.0 | không phân biệt được |
| large | 4/10 | 12.4 | 0.3867 | 12.4 | 0.3867 | 0.2 s / 0.0 | không phân biệt được |

### Mô tả (không kiểm định): từng bước trên trục

Thắng x/n = số seed cấu hình bên trái có phạt tại T nhỏ hơn bên phải. Chỉ để mô tả: phép so sánh có kiểm định duy nhất là GA vs ILS ở trên.

| bộ | so | công của | thắng | trung vị hiệu |
|---|---|---|---|---|
| small | GA đầy đủ vs GA không lai ghép | lai ghép | 5/10 | 0.5 |
| small | GA không lai ghép vs ILS | quần thể | 5/10 | 1.0 |
| small | ILS vs Khởi động lại | đi tiếp | 10/10 | -33.5 |
| medium | GA đầy đủ vs GA không lai ghép | lai ghép | 7/10 | -2.5 |
| medium | GA không lai ghép vs ILS | quần thể | 1/10 | 20.9 |
| medium | ILS vs Khởi động lại | đi tiếp | 10/10 | -134.6 |
| large | GA đầy đủ vs GA không lai ghép | lai ghép | 8/10 | -11.1 |
| large | GA không lai ghép vs ILS | quần thể | 2/10 | 22.9 |
| large | ILS vs Khởi động lại | đi tiếp | 10/10 | -235.1 |

Khởi động lại: 12/30 lần chạy có một lần khởi động lại nào đó tốt hơn điểm xuất phát DSatur.

## Chẩn đoán máy (không phải kết quả)

Lần chạy nhiễm máy chậm (thời gian DSatur > 1.3x trung vị của bộ), cả loạt gốc lẫn lượt chạy lại: exp1 medium ga_nox s1 (1.9x, 18:26); exp1 medium ils s1 (1.8x, 18:28); exp1 medium ils s2 (1.9x, 18:32); exp1 medium restart s2 (3.1x, 18:34); exp1 medium ga s2 (3.2x, 18:35); exp1 medium ga_nox s2 (3.2x, 18:37); exp1 medium restart s3 (3.1x, 18:38); exp1 medium ga s3 (3.2x, 18:40); exp1 medium ga_nox s3 (3.1x, 18:41); exp1 medium ils s3 (3.1x, 18:43); exp1 medium ga s4 (3.2x, 18:44); exp1 medium ga_nox s4 (3.2x, 18:46); exp1 medium ils s4 (3.1x, 18:47); exp1 medium restart s4 (3.1x, 18:49); exp1 medium ga_nox s5 (3.2x, 18:50); exp1 medium ils s5 (3.3x, 18:52); exp1 medium restart s5 (3.5x, 18:53); exp1 medium ga s5 (3.3x, 18:55); exp1 medium ils s6 (3.3x, 18:56); exp1 medium restart s6 (3.2x, 18:58); exp1 medium ga s6 (3.3x, 18:59).

Hai con số tổng hợp dưới đây (trung vị một phần ba đầu/cuối, tương quan hạng) không phát hiện được đoạn nhiễm cục bộ: chúng chỉ thấy xu hướng kéo dài cả loạt. Danh sách trên mới là phép kiểm tra.

Tốc độ (số lần chấm / trung vị cùng bộ, cùng cấu hình) theo thứ tự chạy, 164 lần chạy: một phần ba đầu 1.000, một phần ba cuối 1.015, tương quan hạng với thứ tự chạy +0.40. Cấu hình chạy luân phiên từng lần (run.py), nên trôi dạt nếu có cũng rải đều lên mọi cấu hình. Lần chạy có lúc máy chạy bằng pin: không có.

## Biểu đồ

![ablation_large](fig/ablation_large.png)

![ablation_medium](fig/ablation_medium.png)

![drift](fig/drift.png)

![evals_large](fig/evals_large.png)

![evals_medium](fig/evals_medium.png)

![evals_small](fig/evals_small.png)

![time_large](fig/time_large.png)

![time_medium](fig/time_medium.png)

![time_small](fig/time_small.png)
