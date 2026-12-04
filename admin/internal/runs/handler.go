package runs

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// listLimit: số run hiện trên trang danh sách.
const listLimit = 50

type Handler struct {
	service  *Service
	renderer *web.Renderer
	log      *slog.Logger
}

func NewHandler(s *Service, r *web.Renderer, log *slog.Logger) *Handler {
	return &Handler{service: s, renderer: r, log: log}
}

// Routes: phần định tuyến của riêng tính năng này (xem internal/dashboard).
// Mẫu đường dẫn của net/http chọn mẫu cụ thể hơn, nên "GET /runs/new" thắng "GET /runs/{id}".
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /runs", h.list)
	mux.HandleFunc("GET /runs/new", h.newForm)
	mux.HandleFunc("POST /runs", h.create)
	mux.HandleFunc("GET /runs/{id}", h.detail)
	mux.HandleFunc("GET /runs/{id}/progress", h.progress)
	mux.HandleFunc("POST /runs/{id}/cancel", h.cancel)
}

// pageVM là phần layout cần ở mọi trang.
type pageVM struct {
	Title    string
	Nav      string
	DBOnline bool
	Error    string
}

type listVM struct {
	pageVM
	Semesters  []Semester
	SemesterID int32 // 0: tất cả học kỳ
	Runs       []Row
}

type formVM struct {
	pageVM
	Semesters  []Semester
	SemesterID int32
	Sections   []Section
	Errors     []string
}

// Detail không nhúng thẳng vào detailVM: cả hai đều có trường Error (một là lỗi hệ thống của
// trang, một là lỗi do worker ghi lại), nhúng vào thì template không biết chọn cái nào.
type detailVM struct {
	pageVM
	Run Detail
}

func page(title, nav string) pageVM {
	return pageVM{Title: title, Nav: nav, DBOnline: true}
}

// fail ghi log lỗi hệ thống rồi render trang kèm thông báo, thay vì để trang trắng.
func (h *Handler) fail(w http.ResponseWriter, page string, vm any, err error) {
	h.log.Error("lỗi khi xử lý trang chạy xếp lịch", "page", page, "err", err)
	h.renderer.Render(w, http.StatusInternalServerError, page, vm)
}

// --- danh sách -----------------------------------------------------------------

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

// --- tạo run -------------------------------------------------------------------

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
			// Lỗi người dùng: trả lại form kèm đúng thứ vừa nhập, không mất dữ liệu.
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

	h.log.Info("đã tạo run", "run_id", id, "semester_id", semesterID)
	// 303 để trình duyệt chuyển sang GET: bấm F5 ở trang tiến độ không tạo thêm run.
	http.Redirect(w, r, "/runs/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// --- chi tiết ------------------------------------------------------------------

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

// --- huỷ -----------------------------------------------------------------------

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
		h.log.Error("huỷ run thất bại", "run_id", id, "err", err)
		http.Error(w, "không huỷ được: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.log.Info("đã huỷ run", "run_id", id)

	target := "/runs/" + strconv.FormatInt(id, 10)
	if web.IsHTMX(r) {
		// htmx tự tải lại trang để lấy trạng thái mới (badge, nút, thời điểm kết thúc).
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
