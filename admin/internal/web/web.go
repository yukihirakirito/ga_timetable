// Package web lo phần hiển thị: nạp template, render ra HTML, phục vụ file tĩnh.
//
// Tương đương Laravel: Blade (layout + @section) và thư mục public/. Khác ở hai chỗ:
//   - template được nhúng thẳng vào file thực thi bằng go:embed, nên binary chạy một mình không cần
//     kèm thư mục resources/;
//   - mỗi trang được ghép sẵn với layout lúc khởi động, lỗi cú pháp template lộ ra ngay khi chạy
//     chương trình chứ không phải lúc người dùng mở trang.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"time"
)

//go:embed templates static
var files embed.FS

var funcs = template.FuncMap{
	"date": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}
		return t.Format("02/01/2006")
	},
	"datetime": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}
		return t.Format("02/01/2006 15:04")
	},
	"statusclass": StatusClass,
	"navclass":    navClass,
}

// navClass tô đậm mục đang xem trên thanh điều hướng. nav là tên mục của trang hiện tại.
func navClass(nav, want string) string {
	if nav == want {
		return "block rounded-md bg-slate-900 px-3 py-2 font-medium text-white"
	}
	return "block rounded-md px-3 py-2 text-slate-700 hover:bg-slate-100"
}

// StatusClass trả về class Tailwind cho nhãn trạng thái một run. Để ở đây vì cả trang tổng quan
// lẫn trang chạy xếp lịch đều dùng; template gọi qua hàm statusclass.
func StatusClass(status string) string {
	switch status {
	case "DONE":
		return "bg-emerald-50 text-emerald-700"
	case "RUNNING":
		return "bg-sky-50 text-sky-700"
	case "PENDING":
		return "bg-slate-100 text-slate-600"
	case "CANCELLED":
		return "bg-amber-50 text-amber-700"
	default: // FAILED
		return "bg-rose-50 text-rose-700"
	}
}

type Renderer struct {
	pages map[string]*template.Template
}

// NewRenderer ghép từng trang trong templates/pages với layout và các mảnh dùng chung trong
// templates/partials. Trang nào hỏng thì báo lỗi ngay lúc khởi động (fail fast) thay vì để người
// dùng gặp trang trắng.
//
// Mỗi trang là một bộ template riêng, nên hai trang được phép định nghĩa khối cùng tên
// ("content"). Khối nào nhiều trang dùng lại thì đặt trong templates/partials: nó được nạp vào
// mọi bộ, giống @include của Blade.
func NewRenderer() (*Renderer, error) {
	paths, err := fs.Glob(files, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("không tìm thấy template nào trong templates/pages")
	}
	shared, err := fs.Glob(files, "templates/partials/*.html")
	if err != nil {
		return nil, err
	}

	pages := make(map[string]*template.Template, len(paths))
	for _, p := range paths {
		parts := append([]string{"templates/layout.html"}, shared...)
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(files, append(parts, p)...)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", p, err)
		}
		pages[path.Base(p)] = t
	}
	return &Renderer{pages: pages}, nil
}

// Render dựng HTML vào bộ đệm trước rồi mới ghi ra response: nếu template lỗi giữa chừng,
// người dùng nhận trang lỗi đàng hoàng thay vì nửa trang HTML kèm status 200.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data any) {
	t, ok := r.pages[page]
	if !ok {
		http.Error(w, fmt.Sprintf("không có template %q", page), http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		http.Error(w, "lỗi dựng trang: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// RenderPartial render một khối {{define "..."}} riêng lẻ, dùng cho htmx khi chỉ cần thay một mảnh
// của trang thay vì tải lại cả trang.
func (r *Renderer) RenderPartial(w http.ResponseWriter, status int, page, block string, data any) {
	t, ok := r.pages[page]
	if !ok {
		http.Error(w, fmt.Sprintf("không có template %q", page), http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, block, data); err != nil {
		http.Error(w, "lỗi dựng mảnh HTML: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// IsHTMX cho biết request đến từ htmx (để trả mảnh thay vì cả trang).
func IsHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// Static phục vụ CSS/JS nhúng trong binary tại /static/.
func Static() (http.Handler, error) {
	sub, err := fs.Sub(files, "static")
	if err != nil {
		return nil, err
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(sub))), nil
}
