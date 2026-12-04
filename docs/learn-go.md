# Go cho người quen Laravel: đối chiếu trong repo này

Ghi chú học, không phải tài liệu thiết kế. Mỗi mục: thứ tương đương bên Laravel, chỗ khác, và file để đọc.
Các so sánh này trước đây nằm trong comment code; từ khi có [go-style.md](go-style.md) thì chuyển về đây.

## Khởi động chương trình

**Laravel:** `bootstrap/app.php` + Service Provider + `routes/web.php`, container tự giải phụ thuộc.

**Go:** không có container. Hàm `run()` trong [cmd/admin/main.go](../admin/cmd/admin/main.go) tạo từng thứ theo
thứ tự (config → pool DB → template → schema → service → handler) và truyền tay xuống. Dài hơn, nhưng đọc một
hàm là thấy hết chương trình phụ thuộc vào gì.

## Cấu hình

**Laravel:** `.env` + `config/*.php`, gọi `env()` / `config()` ở bất cứ đâu.

**Go:** [internal/config](../admin/internal/config/config.go) đọc biến môi trường và `.env` vào một struct
`Config`. Không có hàm toàn cục: ai cần giá trị nào thì được truyền giá trị đó.

## Kết nối database

**Laravel:** `config/database.php` + facade `DB`, một kết nối dùng chung toàn cục.

**Go:** [db.Open](../admin/internal/db/db.go) trả về một `*pgxpool.Pool` (pool nhiều kết nối). Pool là một giá
trị bình thường, truyền xuống store, không phải singleton.

## Controller, Service, Repository

| Laravel | Repo này |
|---|---|
| Controller | `handler.go` của mỗi package (`runs`, `dashboard`, `catalog`) |
| Service class | `service.go` |
| Repository | không tự viết: struct `store.Queries` do **sqlc** sinh từ file SQL trong `internal/db/queries` |
| `routes/web.php` | mỗi handler có hàm `Routes(mux)`, `main.go` gọi lần lượt |
| Form Request / `ValidationException` | kiểu lỗi `InvalidInput`, handler bắt bằng `errors.As` rồi trả 422 kèm form |

Laravel tự redirect về form kèm `old()` khi validate lỗi. Ở đây handler tự render lại form với đúng giá trị
người dùng vừa gửi (xem `create` trong [runs/handler.go](../admin/internal/runs/handler.go)).

## Interface nhỏ, đặt ở nơi dùng

Repository interface kiểu Laravel thường khai báo cạnh phần cài đặt và liệt kê mọi phương thức.

Go làm ngược lại: package **dùng** khai báo interface chỉ gồm đúng các phương thức nó cần, ví dụ `Store` trong
[dashboard/service.go](../admin/internal/dashboard/service.go) chỉ có 3 phương thức. `store.Queries` tự thoả
interface đó mà không cần ghi `implements`. Nhờ vậy bản giả trong test chỉ phải cài 3 phương thức
(xem `fakeStore` trong `service_test.go`).

## Lỗi là giá trị, không phải exception

Không có `try/catch`. Hàm trả về `error` như một giá trị thường, bên gọi kiểm tra ngay:

```go
semesters, err := s.store.ListSemesters(ctx)
if err != nil {
	return nil, fmt.Errorf("list semesters: %w", err)
}
```

`%w` gói lỗi gốc vào trong; bên trên dùng `errors.Is(err, ErrNotFound)` hoặc `errors.As(err, &invalid)` để nhận
ra loại lỗi, giống `catch (ModelNotFoundException $e)`.

**Lỗi ràng buộc DB:** Laravel bắt `QueryException` rồi đọc `$e->errorInfo`. Ở đây
[internal/dberr](../admin/internal/dberr/dberr.go) dùng `errors.As` lấy `*pgconn.PgError` và tra theo **tên
ràng buộc** để ra câu tiếng Việt.

## Template

**Laravel:** Blade, `@extends('layout')` + `@section('content')`, `@include` cho mảnh dùng chung.

**Go:** `html/template` trong [internal/web](../admin/internal/web/web.go).

- `layout.html` gọi `{{template "content" .}}`, mỗi trang định nghĩa `{{define "content"}}`: tương đương
  `@extends` + `@section`.
- `templates/partials/*.html` được nạp vào mọi trang: tương đương `@include`.
- Template được nhúng vào file thực thi bằng `//go:embed`, nên chạy binary không cần mang theo thư mục template.
- Mọi trang được parse lúc khởi động: template sai cú pháp thì server không chạy, thay vì lỗi khi có người mở trang.

## Middleware

**Laravel:** `app/Http/Middleware` + đăng ký trong Kernel.

**Go:** middleware là một hàm `func(http.Handler) http.Handler` bọc quanh handler
([web/middleware.go](../admin/internal/web/middleware.go)). Không có kernel; thứ tự được ghép tay bằng `web.Chain`
trong `main.go`.

`Recover` cần thiết vì server Go là **một tiến trình chạy mãi**: một panic không chặn sẽ làm sập cả server.
PHP-FPM thì mỗi request chạy riêng, lỗi một request không ảnh hưởng request khác.

## Khung CRUD danh mục

**Laravel:** Nova hoặc Filament mô tả mỗi resource bằng một class (field, column, action).

**Go:** [catalog.Resource](../admin/internal/catalog/catalog.go) cũng mô tả mỗi bảng bằng dữ liệu (cột, ô nhập,
5 hàm bọc sqlc), và một handler chung phục vụ mọi bảng. Tự viết, chỉ có đúng những gì bài toán cần. Bảng không
vừa khung thì có trang riêng (`relations.go`).
