# Phong cách code Go (`admin/`)

Mục tiêu: code đọc như do người viết Go lâu năm viết. Gần như mọi quy tắc dưới đây lấy từ
[Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) và
[Google Go Style Guide](https://google.github.io/styleguide/go/guide). File này chỉ chọn ra những điều
hay bị làm sai trong repo và chốt những chỗ các nguồn đó để ngỏ (ngôn ngữ, cách gói lỗi).

Toàn bộ `admin/` đã theo file này. Code sinh ra (`internal/db/store`) không sửa tay: comment của nó lấy từ
`internal/db/queries/*.sql`, nên comment trong file SQL cũng viết tiếng Anh.

## 0. Ngôn ngữ: viết cho người sẽ đọc

| Thứ gì | Ngôn ngữ |
|---|---|
| Comment, doc comment, tên biến/hàm/type, tên hàm test và subtest | Tiếng Anh |
| Log (`slog`), lỗi nội bộ (`errors.New`, `fmt.Errorf`), thông báo của test | Tiếng Anh |
| Chữ người dùng thấy: template, lỗi form, lỗi kiểm tra dữ liệu học kỳ, thông báo trên trang | Tiếng Việt |

Lỗi hệ thống (DB mất kết nối...) hiện lên trang quản trị bằng tiếng Anh cũng được: người đọc là người gỡ lỗi.

Lời giải thích dành cho chủ repo (Go khác Laravel ở đâu, vì sao chọn cách này) **không** viết vào file `.go`.
Nói trong chat. Cần giữ lâu thì ghi vào `docs/learn-go.md`.

## 1. Comment

Comment trả lời câu hỏi **vì sao**. Code đã tự nói **làm gì** thì không comment.

```go
// Tốt: lý do không đọc ra được từ code.
// 303 makes the browser follow up with GET, so refreshing the progress page cannot create another run.
http.Redirect(w, r, target, http.StatusSeeOther)

// Thừa: kể lại đúng dòng bên dưới.
// Parse the run ID from the path.
id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
```

- **Doc comment** là câu hoàn chỉnh, bắt đầu bằng chính tên đó, có dấu chấm.
  `// Create stores a PENDING run and returns its ID.` Không viết kiểu `// Create: ...`.
  Tên exported nên có doc comment khi nó nói thêm được điều gì; constructor `NewXxx` hay type hiển nhiên
  (`Handler`, `Service`) thì bỏ qua được, đừng viết câu lặp lại tên kiểu `// NewHandler creates a new Handler.`
- Comment đặt sát ngay trên khai báo nó mô tả. Một đoạn comment trôi nổi (có dòng trống ngăn cách) thì
  `go doc` không thấy; comment ngay trên `package` thì gộp vào tài liệu của package.
- **Package comment**: một đoạn ngắn ở đầu một file của package, `// Package runs ...`.
- Không có trong file `.go`:
  - vạch chia phần `// --- list ------`: muốn chia thì tách file;
  - markdown (`**đậm**`, tiêu đề tự chế), `NOTE:`/`IMPORTANT:` viết hoa;
  - so sánh với Laravel/PHP, mốc dự án (G3, M8b), ngày tháng, "theo yêu cầu của chủ repo";
  - comment đánh dấu thay đổi kiểu `// changed: ...`, `// new:`; lịch sử nằm ở git.
- Comment không cần đều tay: hàm hiển nhiên thì không có gì ngoài doc comment, chỗ khó thì viết dài.
- `// TODO: ...` chỉ khi việc đó thật sự còn dang dở.

## 2. Đặt tên

- Tên ngắn khi phạm vi ngắn, dài dần khi dùng xa chỗ khai báo: `r`, `w`, `i`, `err`, `ctx`, `n` trong hàm
  nhỏ; tên mô tả cho field, biến package, tham số dùng ở nhiều nơi.
- Không lặp tên package ở nơi gọi: `runs.Service`, `snapshot.Build`, `config.Load`
  (không phải `runs.RunService`, `snapshot.BuildSnapshot`).
- Constructor là `New` hoặc `NewXxx`. Getter không có `Get`: `s.ParamsSchema()`, không phải `s.GetParamsSchema()`.
- Receiver 1–2 chữ, cùng một chữ cho mọi method của một type: `h *Handler`, `s *Service`.
  Không dùng `this`, `self`.
- Viết tắt giữ nguyên hoa/thường: `ID`, `URL`, `HTTP`, `JSON`, `SQL` (`runID`, `DatabaseURL`, `ServeHTTP`).
- Không có package tên `util`, `common`, `helper`, `misc`, `model`, `types`.
- Không đặt tên biến trùng package đang dùng trong hàm dài (`url`, `errors`, `template`).

## 3. Lỗi

Chuỗi lỗi viết thường, không dấu chấm cuối, không "failed to"/"error"/"unable to". Ngữ cảnh là việc
đang làm, `%w` để cuối:

```go
semesters, err := s.store.ListSemesters(ctx)
if err != nil {
	return nil, fmt.Errorf("list semesters: %w", err)
}
```

- **Khi nào gói:** khi hàm gọi nhiều thứ có thể lỗi, hoặc bên gọi không đoán được lỗi đến từ đâu.
  Hàm chỉ bọc đúng một lời gọi thì `return err` là đủ; gói chỉ để nói "có lỗi" là thừa.
- `%w` khi bên gọi cần `errors.Is`/`errors.As` trên lỗi gốc; `%v` khi cố ý giấu lỗi gốc.
- Lỗi sentinel là biến package: `var ErrNotFound = errors.New("run not found")`.
  Lỗi mang dữ liệu là type riêng (như `*InvalidInput`).
- Phân biệt lỗi bằng `errors.Is`/`errors.As`, không bao giờ so chuỗi thông báo.
- **Hoặc log, hoặc trả lên, không làm cả hai.** Service trả lỗi lên; handler là nơi duy nhất log rồi
  chọn status HTTP.
- `panic` chỉ dùng khi khởi động (`main`: template hỏng, schema không nạp được), không dùng cho lỗi lúc chạy.

## 4. Hàm và luồng

- Xử lý lỗi trước rồi `return` sớm; luồng chính nằm sát lề trái, không có `else` sau `return`.
- Không đặt tên kết quả trả về chỉ để `return` trần.
- Slice rỗng: `var out []T`. **Ngoại lệ:** dữ liệu đi ra JSON (snapshot, params) mà hợp đồng cần `[]`
  chứ không phải `null` thì dùng `make([]T, 0, n)`.
- Không tách hàm chỉ để hàm ngắn; tách khi phần tách ra có tên rõ nghĩa hoặc được dùng lại.
- Một chút lặp lại tốt hơn một lớp trừu tượng để tránh lặp.

## 5. Interface, package, phụ thuộc

- Interface khai báo **ở nơi dùng**, chỉ gồm các method nơi đó cần (như `runs.Store`).
  Chỉ tạo khi có ít nhất hai cài đặt thật: bản chạy thật và bản giả trong test cũng tính.
- Hàm nhận interface, trả về type cụ thể. Handler và service là struct, không có interface riêng.
- Package chia theo tính năng (`runs`, `snapshot`, `dashboard`), không theo tầng kỹ thuật
  (`controllers`, `services`). Không có file hàng nghìn dòng, cũng không có hàng chục file vài dòng.
- Dùng ít cơ chế nhất: ngôn ngữ, rồi thư viện chuẩn, rồi mới đến thư viện ngoài (thêm thư viện thì hỏi
  chủ repo trước).

## 6. Test

- Thông báo lỗi dạng `got ..., want ...`, ghi rõ đầu vào:
  `t.Errorf("Parse(%q) = %v, want %v", in, got, want)`.
- Nhiều trường hợp cùng một khuôn thì dùng bảng + `t.Run(tc.name, ...)`.
- Test tích hợp dùng `internal/testdb`, không có Postgres thì tự skip.

## 7. Công cụ

- `gofmt` (hoặc `goimports`) trước khi commit. Import chia 3 nhóm cách nhau một dòng trống:
  thư viện chuẩn, thư viện ngoài, package trong repo.
- `go vet ./...` phải sạch.

## Kiểm tra nhanh trước khi xong một việc

- [ ] Comment nào kể lại code? Xoá.
- [ ] Có vạch chia phần, markdown, Laravel, mốc G/M, comment tiếng Việt trong `.go`?
- [ ] Doc comment của tên exported bắt đầu bằng tên đó?
- [ ] Lỗi có ngữ cảnh ở chỗ cần, viết thường, không "failed to"? Có chỗ nào vừa log vừa trả lỗi?
- [ ] Interface mới có ít nhất hai cài đặt không?
- [ ] Chữ người dùng thấy vẫn là tiếng Việt?
- [ ] `gofmt`, `go vet ./...`, `go test ./...` sạch?

## Nguồn

- [Effective Go](https://go.dev/doc/effective_go)
- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Google Go Style Guide](https://google.github.io/styleguide/go/guide),
  [Decisions](https://google.github.io/styleguide/go/decisions),
  [Best Practices](https://google.github.io/styleguide/go/best-practices)
- [Go Proverbs](https://go-proverbs.github.io/)
- Code thật cùng kiểu (Postgres, không ORM, HTML render phía server): [Miniflux](https://github.com/miniflux/v2),
  xem `internal/storage` và `internal/ui`
