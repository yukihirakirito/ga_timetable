package timetable

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

type Handler struct {
	service  *Service
	renderer *web.Renderer
	log      *slog.Logger
}

func NewHandler(s *Service, r *web.Renderer, log *slog.Logger) *Handler {
	return &Handler{service: s, renderer: r, log: log}
}

// Routes registers the timetable pages on mux. They hang off a run because every timetable is
// the result of one run.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /runs/{id}/conflicts", h.conflicts)
}

// pageVM holds what the layout needs on every page.
type pageVM struct {
	Title    string
	Nav      string
	DBOnline bool
	Error    string
}

type conflictsVM struct {
	pageVM
	Report  Report
	MaxRows int
}

func (h *Handler) conflicts(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	vm := conflictsVM{
		pageVM:  pageVM{Title: "Kiểm tra trùng lịch · lần chạy #" + strconv.FormatInt(id, 10), Nav: "runs", DBOnline: true},
		MaxRows: MaxRows,
	}

	rep, err := h.service.Conflicts(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		h.log.Error("check conflicts", "run_id", id, "err", err)
		vm.DBOnline, vm.Error = false, err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "run_conflicts.html", vm)
		return
	}
	vm.Report = rep
	h.renderer.Render(w, http.StatusOK, "run_conflicts.html", vm)
}
