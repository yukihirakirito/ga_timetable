package dashboard

import (
	"net/http"

	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

type Handler struct {
	service  *Service
	renderer *web.Renderer
}

func NewHandler(s *Service, r *web.Renderer) *Handler {
	return &Handler{service: s, renderer: r}
}

// Routes trả về phần định tuyến của riêng tính năng này; main.go gắn nó vào mux chung.
// Tương đương một file routes/*.php nhỏ thuộc về từng module.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.overview)
}

// viewModel gom mọi thứ layout và trang cần. Layout dùng Title + DBOnline, trang dùng phần còn lại.
type viewModel struct {
	Title    string
	Nav      string // mục đang xem trên thanh điều hướng
	DBOnline bool
	Error    string
	Overview
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	vm := viewModel{Title: "Tổng quan", Nav: "home", DBOnline: true}

	data, err := h.service.Overview(r.Context())
	if err != nil {
		// Lỗi DB không nên làm trang trắng: vẫn render khung, báo lỗi ngay trên trang.
		vm.DBOnline = false
		vm.Error = err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "dashboard.html", vm)
		return
	}
	vm.Overview = data
	h.renderer.Render(w, http.StatusOK, "dashboard.html", vm)
}
