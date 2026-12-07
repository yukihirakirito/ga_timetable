# CLAUDE.md

Bàn giao ngữ cảnh cho mọi phiên Claude Code làm việc trên repo này.
Đặc tả bài toán đầy đủ nằm ở [docs/decisions.md](docs/decisions.md): đọc file đó trước khi đổi bất cứ gì về bài toán.

## Bối cảnh

- Chủ repo trước đây làm chức năng xếp thời khoá biểu bằng giải thuật di truyền (GA) ở một trường cao đẳng.
  Bản cũ "làm không chuẩn GA lắm". Repo này **làm lại cho đúng, ở quy mô nhỏ, để đưa vào CV**.
- Trọng tâm là **giải thuật** (GA memetic, cấu trúc dữ liệu, hiệu năng). Dữ liệu chỉ cần hợp lý, không cần chi tiết
  (không có môn tiên quyết, không có ngữ nghĩa riêng của từng ngành).
- Bài toán có **sinh viên thật** (chốt 2026-11-16): sinh viên học toàn bộ lớp-môn của lớp mình, cộng lớp-môn học thêm
  ở lớp khác; ràng buộc cứng H10 chống trùng lịch theo sinh viên.
- Kiến trúc: **Python** (`solver/`) chạy GA; **Go** (`admin/`) làm web quản trị (chưa làm);
  **PostgreSQL** vừa là DB vừa là hàng đợi job. Ranh giới Go ↔ Python là `input_snapshot`
  (xem [contracts/README.md](contracts/README.md)).

## Cách làm việc với chủ repo

- Trao đổi bằng **tiếng Việt**.
- Làm **từng bước**. Trước mỗi mốc, giải thích kế hoạch (làm gì, vì sao, cần chốt gì), rồi **chờ duyệt**.
  Chủ repo thường hỏi "Bước Mx làm những gì", sau đó mới nói "Làm Mx".
- Những gì không giúp ích cho code hoặc cho bài toán thì hoãn lại (ví dụ M6).
- Hỏi trước khi cài phần mềm hoặc thêm thư viện (máy chưa có Go).
- Chủ repo xem DB bằng **Navicat** (`localhost:5432`, user/pass/db đều là `timetable`).
  Sau khi chạy gì ghi vào DB thì nói rõ nên xem bảng nào.
- Chủ repo **chưa code Go bao giờ**, quen PHP/Laravel (repository pattern...). Khi làm `admin/`, giải thích kỹ hơn
  bình thường và đối chiếu với khái niệm tương đương trong Laravel, nhưng **trong chat** (cần giữ lâu thì ghi vào
  `docs/learn-go.md`), **không** viết vào file `.go`.
- Code Go theo [docs/go-style.md](docs/go-style.md): comment và lỗi nội bộ **tiếng Anh**, chữ người dùng thấy
  tiếng Việt; comment giải thích vì sao, không kể lại code; không vạch chia phần, không nhắc mốc G/M trong code.
  Tên hàm test cũng tiếng Anh (`TestCreateRunRejectsBadParams`). Toàn bộ `admin/` đã theo quy tắc này.
- **Git:** repo cá nhân `git@github.com:yukihirakirito/ga_timetable.git`.
  Phải dùng tài khoản cá nhân (`yukihirakirito`), **không bao giờ** dùng tài khoản công ty `mor-dont`.
  Mỗi máy cần đặt riêng cho repo này `user.name`/`user.email` cá nhân và `core.sshCommand` trỏ tới SSH key cá nhân.
  Phiên điều phối **không phải hỏi trước khi commit, merge hay push**, và được tự bảo phiên worktree commit
  vào nhánh của nó (chủ repo giao 2026-12-07; quyền merge từ 2026-12-04). Phiên worktree vẫn **không** merge
  vào `main` và **không** push.

## Làm song song (git worktree)

Nhiều phiên Claude Code chạy cùng lúc, mỗi phiên một thư mục (git worktree) và một nhánh. Các worktree
dùng chung lịch sử `.git`, chung PostgreSQL và DB `timetable`.

| Thư mục | Nhánh | `ADMIN_ADDR` | `TEST_DB_SUFFIX` | Phiên |
|---|---|---|---|---|
| `D:\project\ga_timetable` | `main` | `:8080` | (không đặt) | điều phối: rà soát, merge, CLAUDE.md, chạy `pytest` |
| `D:\project\ga_timetable-g7` | `g7` | `:8087` | `g7` | M6 (thực nghiệm, chỉ Python) |

Luật cho phiên trong worktree:
- **Chỉ commit vào nhánh của mình**, khi chủ repo **hoặc phiên điều phối** bảo. **Không ghi vào `main`**
  (không merge vào `main`, không push). Chỉ phiên điều phối merge vào `main` và push, chủ repo đã giao toàn
  quyền việc này (merge 2026-12-04, push và bảo commit 2026-12-07); nó rà soát, merge, giải xung đột và chạy
  lại test ở đó.
- **Kéo `main` về nhánh mình** (`git merge main`) thì được, khi chủ repo hoặc phiên điều phối bảo, thường
  là ngay sau khi nhánh kia vừa được merge. Không cần `git fetch`: các worktree dùng chung `.git`.
  Không dùng `git rebase`.
- **Không chạy migration trên DB `timetable`.** Docker Compose coi worktree là một project khác, nên
  `docker compose run --rm migrate up` hay `up -d db` ở worktree báo trùng cổng 5432: đó là chốt an toàn,
  đừng "sửa" nó. Cần migration mới thì báo phiên điều phối để giữ số thứ tự; migration của nhánh chỉ chạy
  trên DB test. `docker compose run --rm sqlc generate` vẫn chạy bình thường.
- Xem DB chung từ worktree: `docker compose -p ga_timetable exec -T db psql -U timetable -d timetable`.
- File dùng chung, sửa ít nhất có thể: `cmd/admin/main.go` (một dòng nối handler), `layout.html` (một link
  nav), `funcs` trong `internal/web/web.go`, CLAUDE.md (chỉ dòng mốc của mình), `docs/decisions.md` (chỉ
  thêm bullet). `app.css` và `internal/db/store/*` là file sinh ra: xung đột thì sinh lại, không sửa tay.
- G5 thử trên **một học kỳ mới**, không đụng học kỳ 1 (run 1 và 34 có lịch ở đó, G6 dùng để thử).

Tạo lại một worktree (từ thư mục chính, ví dụ cho `g7`):

```bash
git worktree add -b g7 ../ga_timetable-g7 main
cp .env ../ga_timetable-g7/.env           # rồi thêm TEST_DB_SUFFIX=g7 và ADMIN_ADDR=:8087
cp admin/bin/tailwindcss.exe ../ga_timetable-g7/admin/bin/
```

Xoá sau khi đã merge: `git worktree remove ../ga_timetable-g7 && git branch -d g7`.

## Trạng thái (cập nhật 2026-12-07)

| Mốc | Nội dung | Trạng thái |
|---|---|---|
| Thiết kế | Đặc tả, ERD 23 bảng, DDL (4 migration), JSON contract, bộ sinh dữ liệu small/medium/large | ✅ |
| M1 | `problem.py`: nạp snapshot, tính sẵn miền giá trị (H7, H8) | ✅ |
| M2 | `evaluate.py` + `rooms.py`: chấm H1–H6, S1–S8, gán phòng khi decode | ✅ |
| M3 | `dsatur.py`: baseline tham lam | ✅ |
| M4 | `ga.py` + `localsearch.py`: GA memetic, đánh giá delta | ✅ |
| M5 | `calendar.py`: trải tuần mẫu ra ngày thật, ngày lễ, học bù, H9 | ✅ |
| M6 | Thực nghiệm: GA so với ILS trong **cùng ngân sách thời gian**, ablation, đường hội tụ, biểu đồ. Kế hoạch phân tích chốt trước khi đo; 150 lần chạy qua đêm | ✅ Trả lời: **GA không hơn ILS ở bộ nào** |
| M7 | `worker.py` + `params.py`: hàng đợi Postgres (SKIP LOCKED), heartbeat, huỷ, job mồ côi → FAILED, ghi kết quả trong 1 transaction | ✅ |
| M8a | Sinh viên thật: đặc tả H10, migration `000004` (`students`, `extra_enrollments`, bỏ `student_classes.size`), bộ sinh dữ liệu (5% SV học lại), snapshot **2.0** (`sections[].size`, `student_groups`) + `validate.py`, `problem.py` nạp nhóm (`group_class`, `group_extra`, `group_students`) | ✅ |
| M8b | Solver hỗ trợ H10: `evaluate` + `violations()`, delta `Workspace.gx_cnt`, DSatur, học bù, bước đi ngẫu nhiên trong min-conflicts (`walk_prob=0.5`). Mọi lịch GA 0 vi phạm cứng kể cả H10; SQL độc lập: 0 SV trùng lịch | ✅ |
| G1 | Go: khung project (go.mod, main.go, config, pgxpool, sqlc, layout + htmx + Tailwind, middleware, test với `timetable_gotest`) | ✅ |
| G2 | Go: tạo snapshot 2.0 từ DB + kiểm tra (JSON Schema + kiểm tra ngữ nghĩa như `validate.py`). Xong khi khớp `db/seeds/large.snapshot.json` | ✅ |
| G3 | Go: tạo run (form sinh từ `run_params.schema.json`), trang tiến độ SSE + Chart.js, huỷ run | ✅ |
| G4 | Go: CRUD danh mục (khung chung `internal/catalog` cho 8 danh mục phẳng + 4 màn hình quan hệ), `internal/dberr` đổi lỗi DB thành thông báo dễ hiểu, trang kiểm tra dữ liệu | ✅ |
| G5 | Go: cấu hình học kỳ (`internal/semesters`: học kỳ + ngày lễ, lớp + `term_no` kèm chép từ học kỳ trước với kỳ +1, sinh lớp-môn từ chương trình đào tạo). Thử thật: học kỳ 2 "Spring 2027" (64 lớp, 373 lớp-môn, nghỉ Tết tuần 2–3), run 36: 0 vi phạm cứng, 0 trùng lịch, 5 035 buổi, 149 s; Tết chỉ làm lịch lùi lại (muộn nhất tuần 11), không sinh học bù | ✅ |
| **G6** | Go: **xem lịch** (mốc cuối, quan trọng nhất): 4 màn hình + kiểm tra trùng lịch lớp/SV/GV/phòng, công bố run. Thứ tự: kiểm tra trùng bằng SQL (✅ `/runs/{id}/conflicts`) → lưới một đối tượng (✅ `/runs/{id}/timetable`, menu `/timetable`) → bảng tổng (✅ `/runs/{id}/overview`) → so sánh (✅ `/runs/{id}/compare`) → công bố (✅ `/runs/{id}/publish`: chỉ run DONE, 0 trùng lịch, phủ hết lớp-môn). Xem [docs/decisions.md](docs/decisions.md) §8 | ✅ |
| G7 | Đóng gói (tuỳ chọn): Dockerfile, compose cả hệ thống, GitHub Actions, README có ảnh | ⏳ |

Test: **127 passed** (`cd solver && uv run pytest`), trong đó 11 test worker cần Postgres, không có thì tự skip.
**318 passed** cho Go (`cd admin && go test ./...`: 106 hàm test, phần còn lại là subtest), trong đó các test
tích hợp dùng `timetable_gotest_<package>`, không có DB thì tự skip. Riêng `internal/dberr` có 71 ca: mỗi
thông báo lỗi DB phải do PostgreSQL thật sinh ra mới được tính.

Kết quả đã đo, dữ liệu có 5% sinh viên học lại (phạt mềm, càng nhỏ càng tốt; mọi lịch GA đều 0 vi phạm cứng kể cả H10;
chi tiết và số trước khi có sinh viên ở [docs/decisions.md](docs/decisions.md) §6):

| Bộ | DSatur (10 seed): hợp lệ, mềm | GA 100 thế hệ (3 seed) | Thời gian GA | Bỏ qua H10 thì trùng |
|---|---|---|---|---|
| small | 10/10, 237 ± 15 | 141 ± 3 | 50 s | 64 tiết |
| medium | 8/10, 742 ± 33 | 535 ± 3 | 62 s | 278 tiết |
| large | 2/10, 1330 ± 36 | 1060 ± 13 | 82 s | 453 tiết |

Worker trên `large`, 150 thế hệ: 116 s, 0 vi phạm cứng, 5 805 buổi lịch thật, SQL độc lập: 0 sinh viên trùng lịch.
GA không có tìm kiếm cục bộ thì thất bại. Min-conflicts cần bước đi ngẫu nhiên (`walk_prob`) để thoát kẹt do H10.

Bảng trên đo trong điều kiện tải **không ghi lại**, nên **không trộn với bảng M6** dưới đây. M6 (2026-12-07) cho GA,
GA không lai ghép, ILS và khởi động lại **cùng ngân sách** 60 / 90 / 120 s, 10 seed, phạt tại T (trung vị, mọi lần
chạy 0 vi phạm cứng), đo tuần tự qua đêm trên laptop cắm điện, BLAS 1 luồng, cấu hình luân phiên theo seed:

| Bộ | GA đầy đủ | GA không lai ghép | ILS | Khởi động lại | GA vs ILS: GA thắng, p Holm |
|---|---|---|---|---|---|
| small | 141,1 | 142,1 | 141,6 | 172,6 | 5/10, 0,85 |
| medium | 524,7 | 523,7 | 500,6 | 661,3 | 1/10, 0,029 (mong manh) |
| large | 1 025,4 | 1 035,9 | 1 017,9 | 1 255,9 | 4/10, 0,39 |

Việc còn để ngỏ:
- Công nghệ Go đã chốt (chi tiết [docs/decisions.md](docs/decisions.md) §8): `html/template` + htmx, Tailwind
  (standalone CLI), Chart.js, sqlc + pgx/v5, santhosh-tekuri/jsonschema/v6, SSE đọc `run_progress` mỗi giây.
  **Không** xuất file lịch, **không** có `result.schema.json`. htmx/Chart.js/Tailwind đã tải về ở G1.
  Trang tiến độ dùng một `EventSource` thuần (JSON → Chart.js), **không** dùng htmx SSE extension (G3).
  Danh mục dùng một khung chung mô tả bằng dữ liệu, bốn màn hình quan hệ viết tay; lỗi DB dịch theo **tên
  ràng buộc** chứ không dò chuỗi thông báo, hướng lỗi khoá ngoại do bên gọi cho biết (G4).
- M6 đã trả lời (2026-12-07; chi tiết [docs/decisions.md](docs/decisions.md) §6, báo cáo đầy đủ ở
  `tools/experiments/results/report/report.md`, cách làm ở [docs/plan-m6.md](docs/plan-m6.md)): **GA không hơn ILS
  trong cùng ngân sách thời gian ở bộ nào** (GA thắng 5/10, 1/10, 4/10 seed); mệnh đề này không dựa vào giá trị p
  nào. "ILS tốt hơn trên `medium`" chỉ là mệnh đề phụ và **mong manh** (hiệu ứng cỡ một độ lệch chuẩn, 10 seed là
  sát ngưỡng). Chất lượng của GA memetic đến từ **tìm kiếm cục bộ** và điểm xuất phát DSatur. **Không đổi mặc định
  của solver**: GA vẫn là thuật toán của hệ thống. `matplotlib` ở nhóm `dev` của `solver/` để vẽ biểu đồ.
- Bộ sinh dữ liệu đã phủ **mọi** môn trong chương trình đào tạo: mỗi môn có ít nhất 2 giảng viên dạy được
  (`_cover_curriculum` trong `tools/datagen/generate.py`), nên chép lớp sang kỳ sau rồi sinh lớp-môn không
  còn gặp môn không ai dạy (trước là SE401, SE402, AI501, AI502, UX301 — sửa 2026-12-05). Bước phủ dùng bộ
  số ngẫu nhiên riêng và chỉ thêm `lecturer_subjects` của môn **ngoài** học kỳ được sinh ra; snapshot thì
  lọc theo môn có lớp-môn, nên cả ba `*.snapshot.json` **không đổi một byte** và mọi số đo ở bảng trên vẫn
  còn giá trị. DB `timetable` không nạp lại (còn run 1/34/36); 5 môn đó đã gán tay ở đó từ 2026-12-04.
- Đã bỏ hẳn (2026-11-16, chủ repo quyết định), không đề xuất lại: lịch thi, chia kỳ làm 2 nửa (Cách B),
  cho GA chọn độ dài buổi, benchmark ITC-2007.

## Dựng môi trường trên máy mới

```bash
cp .env.example .env
docker compose up -d db
docker compose run --rm migrate up
docker compose exec -T db psql -U timetable -d timetable -v ON_ERROR_STOP=1 < db/seeds/large.sql
cd solver && uv sync && uv run pytest
cd ../admin && go test ./... && go run ./cmd/admin     # http://localhost:8080
```

`admin/bin/tailwindcss.exe` (bản standalone, ~111 MB) **không được commit**: máy mới tải lại từ
https://github.com/tailwindlabs/tailwindcss/releases/latest rồi build CSS, xem [admin/README.md](admin/README.md).

Cần Docker, [uv](https://docs.astral.sh/uv/) và Go. Trên máy cũ, uv nằm ở `~/.local/bin/uv` và có thể không có
trong PATH của phiên Claude; khi đó gọi bằng đường dẫn đầy đủ.

Cài Go (không cần sudo): tải bản linux-amd64 mới nhất từ https://go.dev/dl/, kiểm tra sha256, giải nén vào `~/.local`
(được `~/.local/go`), thêm `$HOME/.local/go/bin` và `$HOME/go/bin` vào PATH. Máy cũ đang dùng go1.27.4.
**Không cần đúng phiên bản:** `admin/go.mod` khai báo phiên bản Go khá mới (hiện là 1.26) và cơ chế toolchain
tự tải bản phù hợp, nên một bản Go cũ hơn (đã thử go1.22.4 trên Windows) vẫn build được, chỉ cần đủ chỗ trống trên đĩa.
VSCode cần extension "Go" (Go Team at Google), extension sẽ đề nghị cài `gopls`.
sqlc không cài vào máy: chạy qua Docker bằng `docker compose run --rm sqlc generate` (image `sqlc/sqlc:1.31.1`).

## Lệnh thường dùng (trong `solver/`)

```bash
uv run solver info ../db/seeds/large.snapshot.json
uv run solver dsatur ../db/seeds/large.snapshot.json --seeds 10
uv run solver ga ../db/seeds/large.snapshot.json --generations 100 --out ga.json
uv run solver calendar ../db/seeds/large.snapshot.json --schedule ga.json --show-class SE-K2-01 --week 3
uv run solver enqueue ../db/seeds/large.snapshot.json --params '{"ga":{"generations":150}}'
uv run solver worker --once
```

Sinh lại dữ liệu mẫu: `python3 tools/datagen/generate.py [small|medium|large]` (Python hệ thống, cần `pyyaml`;
`uv run` trong `solver/` không có `yaml`).

## Quy ước và những chỗ dễ sai

- **Fitness chỉ có điểm phạt:** `10 000 × Σ vi phạm cứng + Σ wᵢ × vi phạm mềmᵢ`, càng nhỏ càng tốt.
  Trọng số do chủ repo chốt: hard 10 000, S2 = 5, S8 = 5. Phạt mềm của một lịch phải luôn nhỏ hơn 10 000
  (lịch tốt hiện khoảng 1 000–1 300).
- **S3 đã bị bỏ, nhưng không đánh số lại** các mã còn lại: S1, S2, S4…S8.
- **Ô thời gian:** `cell = day * 12 + period`, đếm từ 0 (day 0 = Thứ 2). Trong DB thì `day` và `start_period` đếm từ 1.
- **Python không tự tính lại** giá trị suy ra từ tín chỉ (`total_periods`, `total_sessions`…): Go tính sẵn và đưa vào snapshot.
- Vector `Workspace` (delta) chỉ dùng để dẫn hướng tìm kiếm cục bộ; fitness thật luôn lấy từ `evaluate()`.
- Lịch còn vi phạm vẫn phải lưu được, nên DB **không** có ràng buộc chống chồng giờ (H1–H3).
- **Không dùng `TRUNCATE schedule_runs CASCADE`:** `semesters.published_run_id` có khoá ngoại trỏ tới `schedule_runs`,
  nên CASCADE sẽ xoá luôn học kỳ và lớp-môn. Muốn xoá các run thì dùng `DELETE FROM schedule_runs`.
- Test worker dùng database riêng `timetable_test` (tạo lại mỗi lần chạy) để không đụng vào DB `timetable` đang xem trong Navicat.
- `db/seeds/*` do `tools/datagen/generate.py` sinh ra, chạy lại luôn ra cùng kết quả: **không sửa tay**.
  Id trong `*.snapshot.json` trùng với id trong DB.
- Với bảng quy đổi mặc định, môn dài nhất chỉ học 10 tuần, nên ngày lễ 20/11 (tuần 11) không ảnh hưởng dữ liệu mẫu,
  và học bù chưa từng xảy ra trên dữ liệu mẫu. Học bù và H9 chỉ được kiểm chứng bằng test; muốn thử thì dùng `--holiday`.
- `.gitattributes` buộc LF cho cả working tree. Không có nó thì `core.autocrlf=true` trên Windows đổi mọi
  file lấy về qua checkout/merge thành CRLF và `gofmt -l` tố cả chục file ngay sau mỗi lần merge dù nội
  dung không sai. Thấy `gofmt -l` kêu một loạt file mình không sửa thì kiểm `git ls-files --eol` trước.
- Mọi thay đổi về bài toán: sửa [docs/decisions.md](docs/decisions.md) trước rồi mới sửa code.
