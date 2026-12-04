# admin — web quản trị (Go)

Giao diện quản trị: quản lý danh mục, cấu hình học kỳ, tạo job xếp lịch, xem lịch.
Ranh giới với solver (Python) là `input_snapshot`, xem [contracts/README.md](../contracts/README.md).

Đặc tả và các quyết định công nghệ: [docs/decisions.md](../docs/decisions.md) §8.

## Chạy

```bash
docker compose up -d db          # từ gốc repo
cd admin
go run ./cmd/admin               # mặc định http://localhost:8080
```

Cấu hình lấy từ biến môi trường, thiếu thì lấy từ `.env` ở gốc repo (`DB_USER`, `DB_PASSWORD`,
`DB_HOST`, `DB_PORT`, `DB_NAME`, hoặc `DATABASE_URL`). Đổi cổng bằng `ADMIN_ADDR=:9000`.

## Sinh code từ SQL

Viết câu truy vấn trong `internal/db/queries/*.sql`, rồi:

```bash
docker compose run --rm sqlc generate    # từ gốc repo
```

sqlc đọc schema thẳng từ `db/migrations/` (migration là nguồn sự thật duy nhất) và sinh ra
`internal/db/store/`. **Không sửa tay** file trong thư mục đó.

## CSS

Tailwind chạy bằng bản standalone, không cần Node. Binary nằm ở `admin/bin/tailwindcss.exe`
(không commit, xem `.gitignore`); máy mới tải lại từ
[releases của tailwindcss](https://github.com/tailwindlabs/tailwindcss/releases/latest).

```bash
./bin/tailwindcss.exe -i assets/input.css -o internal/web/static/css/app.css --minify
./bin/tailwindcss.exe -i assets/input.css -o internal/web/static/css/app.css --watch   # khi đang sửa giao diện
```

`assets/input.css` khai báo quét cả `internal/**/*.go`, không chỉ template: một số class nằm trong code Go
(`web.StatusClass`, `navClass`) chứ không nằm trong HTML, thiếu dòng đó thì nhãn trạng thái mất màu.
**Sửa template hay sửa class trong code Go thì phải build lại CSS.**

`app.css`, `htmx.min.js`, `chart.umd.min.js` **được commit** vì `go:embed` cần chúng lúc biên dịch;
nhờ vậy binary chạy một mình, không cần CDN và không cần kèm thư mục tài nguyên.

## Test

```bash
go test ./...
```

Test tích hợp dùng database riêng `timetable_gotest_<package>` (mỗi package một database vì `go test ./...`
chạy song song), tạo lại mỗi lần chạy từ `db/migrations` + một bộ seed, nên không đụng vào database
`timetable` đang xem trong Navicat. Không kết nối được PostgreSQL thì các test đó tự bỏ qua.

Bài nghiệm thu của G2 nằm ở `internal/snapshot/build_test.go`: dựng snapshot từ DB đã nạp `large.sql`
rồi so với `db/seeds/large.snapshot.json` (bỏ qua `generated_at` và thứ tự phần tử trong mảng).
Test của G3 ở `internal/runs/`: `params_test.go` không cần DB (chỉ đọc hợp đồng params),
`integration_test.go` dựng job thật rồi đọc lại bằng SQL, kể cả hai test của luồng SSE.

## Cấu trúc

```
cmd/admin/main.go        nối mọi thứ lại với nhau (cấu hình → pool → store → service → handler → mux)
internal/config          đọc .env + biến môi trường
internal/db              pool pgx; queries/ là SQL nguồn, store/ là code sqlc sinh ra
internal/web             template (go:embed), middleware, file tĩnh
internal/dashboard       một tính năng hoàn chỉnh: service (nghiệp vụ) + handler (HTTP)
internal/contract        phần dùng chung của hai hợp đồng JSON: biên dịch schema, dịch lỗi
internal/snapshot        dựng input_snapshot 2.0 từ DB + kiểm tra (bản Go của contracts/validate.py)
internal/runs            tạo job xếp lịch, trang tiến độ (SSE + Chart.js), huỷ job
internal/testdb          dựng database test
assets/input.css         nguồn của Tailwind
```

Mỗi mốc sau thêm một package tính năng trong `internal/`, theo đúng kiểu `dashboard`:
service chỉ phụ thuộc một interface nhỏ khai báo ngay tại chỗ dùng, handler chỉ lo HTTP,
phụ thuộc được nối tay trong `main.go` (không dùng container DI).

## Chạy xếp lịch (G3)

`/runs` liệt kê các lần chạy, `/runs/new` tạo mới. Form được **sinh ra từ**
[contracts/run_params.schema.json](../contracts/run_params.schema.json): thứ tự trường, nhãn, khoảng giá trị
và giá trị mặc định đều lấy ở đó, nên thêm tham số vào hợp đồng là nó tự hiện trên giao diện.

Go **không** chạy GA. Tạo run chỉ ghi một dòng `PENDING` vào `schedule_runs` kèm hai thứ đóng băng: `params`
(đã điền đủ mặc định) và `input_snapshot`. Phải có worker Python chạy thì job mới được xử lý:

```bash
cd ../solver && uv run solver worker          # hoặc --once để làm đúng một job rồi thoát
```

Trang `/runs/{id}` mở một `EventSource` tới `/runs/{id}/progress`; handler đọc `run_progress` mỗi giây và gửi
JSON (trạng thái + các thế hệ mới), JS thêm điểm vào Chart.js. Run đã kết thúc thì gửi một lần rồi đóng, nên
cùng một đường đó cũng dùng để nạp lại đường hội tụ của run cũ.

Huỷ run: `PENDING` thì Go chốt luôn `finished_at`; `RUNNING` thì Go chỉ đổi trạng thái, worker phát hiện mất
quyền ở nhịp heartbeat kế tiếp (tối đa 10 s) rồi tự dừng và ghi `finished_at`.
