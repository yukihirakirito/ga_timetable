package timetable

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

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
	mux.HandleFunc("GET /runs/{id}/timetable", h.timetable)
	mux.HandleFunc("GET /runs/{id}/overview", h.overview)
	mux.HandleFunc("GET /runs/{id}/compare", h.compare)
	mux.HandleFunc("GET /timetable", h.pickRun)
	mux.HandleFunc("GET /runs/{id}/publish", h.publishForm)
	mux.HandleFunc("POST /runs/{id}/publish", h.publish)
	mux.HandleFunc("POST /runs/{id}/unpublish", h.unpublish)
}

// pageVM holds what the layout needs on every page.
type pageVM struct {
	Title    string
	Nav      string
	DBOnline bool
	Error    string
}

type timetableVM struct {
	pageVM
	View  View
	Kinds []KindOption
}

type overviewVM struct {
	pageVM
	Overview Overview
	Kinds    []KindOption
}

type compareVM struct {
	pageVM
	Compare Compare
	Kinds   []KindOption
}

type publishVM struct {
	pageVM
	Publish Publish
	Message string // why the last attempt did not publish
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

// pickRun is the "Xem lịch" menu entry: it opens the timetable of the run people most likely
// want, see PickTimetableRun.
func (h *Handler) pickRun(w http.ResponseWriter, r *http.Request) {
	id, err := h.service.PickRun(r.Context())
	if err == nil {
		http.Redirect(w, r, "/runs/"+strconv.FormatInt(id, 10)+"/timetable", http.StatusSeeOther)
		return
	}
	vm := timetableVM{pageVM: pageVM{Title: "Xem lịch", Nav: "timetable", DBOnline: true}, Kinds: Kinds}
	if errors.Is(err, ErrNotFound) {
		vm.View.Missing = "Chưa có lần chạy nào xong (DONE), nên chưa có lịch để xem."
		h.renderer.Render(w, http.StatusOK, "run_timetable.html", vm)
		return
	}
	h.log.Error("pick timetable run", "err", err)
	vm.DBOnline, vm.Error = false, err.Error()
	h.renderer.Render(w, http.StatusInternalServerError, "run_timetable.html", vm)
}

func (h *Handler) timetable(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	q := Query{Kind: r.URL.Query().Get("kind"), Code: strings.TrimSpace(r.URL.Query().Get("code"))}
	if v := r.URL.Query().Get("week"); v != "" {
		if q.Week, err = strconv.Atoi(v); err != nil {
			http.Error(w, "tham số week phải là số", http.StatusBadRequest)
			return
		}
	}
	if v := r.URL.Query().Get("id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			http.Error(w, "tham số id phải là số", http.StatusBadRequest)
			return
		}
		q.ID = int32(n)
	}

	vm := timetableVM{
		pageVM: pageVM{Title: "Xem lịch · lần chạy #" + strconv.FormatInt(id, 10), Nav: "timetable", DBOnline: true},
		Kinds:  Kinds,
	}
	view, err := h.service.Timetable(r.Context(), id, q)
	var bad *BadQuery
	switch {
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &bad):
		http.Error(w, "yêu cầu không hợp lệ: "+bad.Reason, http.StatusBadRequest)
		return
	case err != nil:
		h.log.Error("load timetable", "run_id", id, "err", err)
		vm.DBOnline, vm.Error = false, err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "run_timetable.html", vm)
		return
	}
	vm.View = view
	h.renderer.Render(w, http.StatusOK, "run_timetable.html", vm)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	form := r.URL.Query()
	q := OverviewQuery{Kind: form.Get("kind"), OnlyClash: form.Get("only") == "clash"}
	if v := form.Get("week"); v != "" {
		if q.Week, err = strconv.Atoi(v); err != nil {
			http.Error(w, "tham số week phải là số", http.StatusBadRequest)
			return
		}
	}
	if v := form.Get("class"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil {
			http.Error(w, "tham số class phải là số", http.StatusBadRequest)
			return
		}
		q.ClassID = int32(n)
	}

	vm := overviewVM{
		pageVM: pageVM{Title: "Bảng tổng · lần chạy #" + strconv.FormatInt(id, 10), Nav: "timetable", DBOnline: true},
		Kinds:  OverviewKinds,
	}
	o, err := h.service.Overview(r.Context(), id, q)
	var bad *BadQuery
	switch {
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &bad):
		http.Error(w, "yêu cầu không hợp lệ: "+bad.Reason, http.StatusBadRequest)
		return
	case err != nil:
		h.log.Error("load overview", "run_id", id, "err", err)
		vm.DBOnline, vm.Error = false, err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "run_overview.html", vm)
		return
	}
	vm.Overview = o
	h.renderer.Render(w, http.StatusOK, "run_overview.html", vm)
}

// compare reads the entities from repeated e parameters ("kind:id", "student:code"). The add
// form sends its pick as one more e, or a student code as student; an empty pick is ignored,
// so pressing a button with nothing chosen just shows the page again.
func (h *Handler) compare(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	form := r.URL.Query()
	q := CompareQuery{AddKind: form.Get("add")}
	tokens := form["e"]
	if code := strings.TrimSpace(form.Get("student")); code != "" {
		tokens = append(tokens, "student:"+code)
	}
	for _, t := range tokens {
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		e, err := ParseEntity(t)
		if err != nil {
			http.Error(w, "yêu cầu không hợp lệ: "+err.(*BadQuery).Reason, http.StatusBadRequest)
			return
		}
		q.Entities = append(q.Entities, e)
	}
	if v := form.Get("week"); v != "" {
		if q.Week, err = strconv.Atoi(v); err != nil {
			http.Error(w, "tham số week phải là số", http.StatusBadRequest)
			return
		}
	}

	vm := compareVM{
		pageVM: pageVM{Title: "So sánh lịch · lần chạy #" + strconv.FormatInt(id, 10), Nav: "timetable", DBOnline: true},
		Kinds:  CompareKinds,
	}
	c, err := h.service.Compare(r.Context(), id, q)
	var bad *BadQuery
	switch {
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &bad):
		http.Error(w, "yêu cầu không hợp lệ: "+bad.Reason, http.StatusBadRequest)
		return
	case err != nil:
		h.log.Error("load compare", "run_id", id, "err", err)
		vm.DBOnline, vm.Error = false, err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "run_compare.html", vm)
		return
	}
	vm.Compare = c
	h.renderer.Render(w, http.StatusOK, "run_compare.html", vm)
}

func pathRunID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// renderPublish shows the confirmation page with the state as it is now.
func (h *Handler) renderPublish(w http.ResponseWriter, r *http.Request, id int64, status int, message string) {
	vm := publishVM{
		pageVM:  pageVM{Title: "Công bố lần chạy #" + strconv.FormatInt(id, 10), Nav: "runs", DBOnline: true},
		Message: message,
	}
	p, err := h.service.PublishState(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.log.Error("publish state", "run_id", id, "err", err)
		vm.DBOnline, vm.Error = false, err.Error()
		h.renderer.Render(w, http.StatusInternalServerError, "run_publish.html", vm)
		return
	}
	vm.Publish = p
	h.renderer.Render(w, status, "run_publish.html", vm)
}

func (h *Handler) publishForm(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathRunID(w, r); ok {
		h.renderPublish(w, r, id, http.StatusOK, "")
	}
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRunID(w, r)
	if !ok {
		return
	}
	var previous *int64
	if v := r.PostFormValue("previous"); v != "" {
		p, err := strconv.ParseInt(v, 10, 64)
		if err != nil || p <= 0 {
			http.Error(w, "tham số previous phải là mã lần chạy", http.StatusBadRequest)
			return
		}
		previous = &p
	}

	var refused *NotPublishable
	err := h.service.Publish(r.Context(), id, previous)
	switch {
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.As(err, &refused):
		h.renderPublish(w, r, id, http.StatusConflict, "Không công bố được lần chạy này.")
		return
	case errors.Is(err, ErrPublishChanged):
		h.renderPublish(w, r, id, http.StatusConflict,
			"Lịch công bố của học kỳ vừa thay đổi sau khi bạn mở trang này. Xem lại tình trạng mới bên dưới rồi quyết định.")
		return
	case err != nil:
		h.log.Error("publish run", "run_id", id, "err", err)
		http.Error(w, "không công bố được: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.log.Info("run published", "run_id", id, "previous", previous)
	redirectToRun(w, r, id)
}

func (h *Handler) unpublish(w http.ResponseWriter, r *http.Request) {
	id, ok := pathRunID(w, r)
	if !ok {
		return
	}
	err := h.service.Unpublish(r.Context(), id)
	switch {
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	case err != nil:
		h.log.Error("unpublish run", "run_id", id, "err", err)
		http.Error(w, "không bỏ công bố được: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.log.Info("run unpublished", "run_id", id)
	redirectToRun(w, r, id)
}

func redirectToRun(w http.ResponseWriter, r *http.Request, id int64) {
	target := "/runs/" + strconv.FormatInt(id, 10)
	if web.IsHTMX(r) {
		w.Header().Set("HX-Redirect", target)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
