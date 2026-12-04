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

// Routes registers the overview page on mux.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", h.overview)
}

// viewModel carries what the layout needs (Title, Nav, DBOnline, Error) plus the page data.
type viewModel struct {
	Title    string
	Nav      string // highlighted navigation item
	DBOnline bool
	Error    string
	Overview
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	vm := viewModel{Title: "Tổng quan", Nav: "home", DBOnline: true}

	data, err := h.service.Overview(r.Context())
	if err != nil {
		// Still render the layout, with the error on the page, rather than a blank page.
		vm.DBOnline = false
		vm.Error = err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "dashboard.html", vm)
		return
	}
	vm.Overview = data
	h.renderer.Render(w, http.StatusOK, "dashboard.html", vm)
}
