package runs

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// listLimit is how many runs the list page shows.
const listLimit = 50

type Handler struct {
	service  *Service
	renderer *web.Renderer
	log      *slog.Logger
}

func NewHandler(s *Service, r *web.Renderer, log *slog.Logger) *Handler {
	return &Handler{service: s, renderer: r, log: log}
}

// Routes registers the run pages on mux. ServeMux prefers the more specific pattern, so
// "GET /runs/new" wins over "GET /runs/{id}".
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /runs", h.list)
	mux.HandleFunc("GET /runs/new", h.newForm)
	mux.HandleFunc("POST /runs", h.create)
	mux.HandleFunc("GET /runs/{id}", h.detail)
	mux.HandleFunc("GET /runs/{id}/progress", h.progress)
	mux.HandleFunc("POST /runs/{id}/cancel", h.cancel)
}

// pageVM holds what the layout needs on every page.
type pageVM struct {
	Title    string
	Nav      string
	DBOnline bool
	Error    string
}

type listVM struct {
	pageVM
	Semesters  []Semester
	SemesterID int32 // 0 means all semesters
	Runs       []Row
}

type formVM struct {
	pageVM
	Semesters  []Semester
	SemesterID int32
	Sections   []Section
	Errors     []string
}

// Detail is a named field rather than embedded: both it and pageVM have an Error field (the
// worker's error and the page's own), and embedding both would make .Error ambiguous.
type detailVM struct {
	pageVM
	Run Detail
}

func page(title, nav string) pageVM {
	return pageVM{Title: title, Nav: nav, DBOnline: true}
}

// fail logs err and renders the page with the error shown, rather than a blank page.
func (h *Handler) fail(w http.ResponseWriter, page string, vm any, err error) {
	h.log.Error("render runs page", "page", page, "err", err)
	h.renderer.Render(w, http.StatusInternalServerError, page, vm)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	vm := listVM{pageVM: page("Chạy xếp lịch", "runs")}

	var filter *int32
	if v := r.URL.Query().Get("semester"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			http.Error(w, "tham số semester phải là số", http.StatusBadRequest)
			return
		}
		id := int32(n)
		filter, vm.SemesterID = &id, id
	}

	semesters, err := h.service.Semesters(r.Context())
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "runs.html", vm, err)
		return
	}
	vm.Semesters = semesters

	runs, err := h.service.List(r.Context(), filter, listLimit)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "runs.html", vm, err)
		return
	}
	vm.Runs = runs
	h.renderer.Render(w, http.StatusOK, "runs.html", vm)
}

func (h *Handler) newForm(w http.ResponseWriter, r *http.Request) {
	vm := formVM{pageVM: page("Tạo lần chạy mới", "runs")}
	vm.Sections = h.service.ParamsSchema().Form(nil, nil)

	semesters, err := h.service.Semesters(r.Context())
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "run_new.html", vm, err)
		return
	}
	vm.Semesters = semesters
	if len(semesters) > 0 {
		vm.SemesterID = semesters[0].ID
	}
	h.renderer.Render(w, http.StatusOK, "run_new.html", vm)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}
	values := make(map[string]string, len(r.PostForm))
	for k, v := range r.PostForm {
		if len(v) > 0 {
			values[k] = v[0]
		}
	}

	vm := formVM{pageVM: page("Tạo lần chạy mới", "runs")}
	semesters, err := h.service.Semesters(r.Context())
	if err != nil {
		vm.Sections = h.service.ParamsSchema().Form(values, nil)
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "run_new.html", vm, err)
		return
	}
	vm.Semesters = semesters

	semesterID, err := strconv.Atoi(values["semester_id"])
	if err != nil {
		vm.Sections = h.service.ParamsSchema().Form(values, nil)
		vm.Errors = []string{"chưa chọn học kỳ"}
		h.renderer.Render(w, http.StatusUnprocessableEntity, "run_new.html", vm)
		return
	}
	vm.SemesterID = int32(semesterID)

	id, err := h.service.Create(r.Context(), int32(semesterID), values)
	if err != nil {
		var invalid *InvalidInput
		if errors.As(err, &invalid) {
			// The user's mistake: show the form again with their input intact.
			vm.Sections = h.service.ParamsSchema().Form(values, invalid.FieldErrors)
			vm.Errors = invalid.Errors
			h.renderer.Render(w, http.StatusUnprocessableEntity, "run_new.html", vm)
			return
		}
		vm.Sections = h.service.ParamsSchema().Form(values, nil)
		vm.Error = err.Error()
		h.fail(w, "run_new.html", vm, err)
		return
	}

	h.log.Info("run created", "run_id", id, "semester_id", semesterID)
	// 303 makes the browser follow up with GET, so refreshing the progress page cannot create
	// another run.
	http.Redirect(w, r, "/runs/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	id, ok := h.runID(w, r)
	if !ok {
		return
	}
	vm := detailVM{pageVM: page("Lần chạy #"+strconv.FormatInt(id, 10), "runs")}

	d, err := h.service.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "run.html", vm, err)
		return
	}
	vm.Run = d
	h.renderer.Render(w, http.StatusOK, "run.html", vm)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.runID(w, r)
	if !ok {
		return
	}
	err := h.service.Cancel(r.Context(), id)
	switch {
	case errors.Is(err, ErrCannotCancel):
		http.Error(w, "run đã kết thúc, không huỷ được nữa", http.StatusConflict)
		return
	case err != nil:
		h.log.Error("cancel run", "run_id", id, "err", err)
		http.Error(w, "không huỷ được: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.log.Info("run cancelled", "run_id", id)

	target := "/runs/" + strconv.FormatInt(id, 10)
	if web.IsHTMX(r) {
		// htmx reloads the page, which picks up the new badge, buttons and finish time.
		w.Header().Set("HX-Redirect", target)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *Handler) runID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}
