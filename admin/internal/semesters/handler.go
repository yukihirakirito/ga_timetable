package semesters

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

// Routes registers the semester pages. ServeMux prefers the more specific pattern, so
// "/semesters/new" wins over "/semesters/{id}".
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /semesters", h.list)
	mux.HandleFunc("GET /semesters/new", h.newForm)
	mux.HandleFunc("POST /semesters", h.create)
	mux.HandleFunc("GET /semesters/{id}", h.detail)
	mux.HandleFunc("GET /semesters/{id}/edit", h.editForm)
	mux.HandleFunc("POST /semesters/{id}", h.update)
	mux.HandleFunc("GET /semesters/{id}/delete", h.confirmDelete)
	mux.HandleFunc("POST /semesters/{id}/delete", h.remove)
	mux.HandleFunc("POST /semesters/{id}/holidays", h.addHoliday)
	mux.HandleFunc("POST /semesters/{id}/holidays/remove", h.removeHoliday)

	mux.HandleFunc("GET /semesters/{id}/classes", h.classes)
	mux.HandleFunc("POST /semesters/{id}/classes", h.addClass)
	mux.HandleFunc("POST /semesters/{id}/classes/copy", h.copyClasses)
	mux.HandleFunc("POST /semesters/{id}/classes/{class}/term", h.setClassTerm)
	mux.HandleFunc("GET /semesters/{id}/classes/{class}/remove", h.confirmRemoveClass)
	mux.HandleFunc("POST /semesters/{id}/classes/{class}/remove", h.removeClass)

	mux.HandleFunc("GET /semesters/{id}/sections", h.sections)
	mux.HandleFunc("POST /semesters/{id}/sections/generate", h.generateSections)
	mux.HandleFunc("POST /semesters/{id}/sections/{section}/delete", h.deleteSection)
}

type pageVM struct {
	Title    string
	Nav      string
	DBOnline bool
	Error    string // system error
}

func page(title string) pageVM {
	return pageVM{Title: title, Nav: "semesters", DBOnline: true}
}

type listVM struct {
	pageVM
	Semesters []Semester
}

type formVM struct {
	pageVM
	ID          int32 // 0 for a new semester
	Form        Form
	Errors      []string
	FieldErrors map[string]string
}

// formField is one input of the semester form.
type formField struct {
	Name, Label, Type, Value, Error, Hint string
	Optional, Wide                        bool
}

// Fields lists the inputs in display order, with the values typed and their errors.
func (vm formVM) Fields() []formField {
	f, e := vm.Form, vm.FieldErrors
	return []formField{
		{Name: "name", Label: "Tên học kỳ", Type: "text", Value: f.Name, Error: e["name"],
			Hint: "Ví dụ: Spring 2027", Wide: true},
		{Name: "start_date", Label: "Ngày bắt đầu", Type: "date", Value: f.StartDate, Error: e["start_date"],
			Hint: "Phải là Thứ 2: tuần mẫu của lịch tính từ Thứ 2"},
		{Name: "end_date", Label: "Ngày kết thúc", Type: "date", Value: f.EndDate, Error: e["end_date"],
			Hint: "Để trống thì lấy Thứ 7 của tuần thi cuối cùng", Optional: true},
		{Name: "study_weeks", Label: "Số tuần học", Type: "number", Value: f.StudyWeeks, Error: e["study_weeks"],
			Hint: "Bảng quy đổi tín chỉ tính cho 15 tuần học"},
		{Name: "exam_weeks", Label: "Số tuần thi", Type: "number", Value: f.ExamWeeks, Error: e["exam_weeks"],
			Hint: "Chỉ chừa trống, chưa xếp lịch thi"},
	}
}

type detailVM struct {
	pageVM
	Semester Semester
	Holidays []Holiday

	HolidayForm   HolidayForm
	HolidayErrors map[string]string
	Message       string // a user mistake, not a system error
}

type deleteVM struct {
	pageVM
	Semester Semester
	Message  string
}

func (h *Handler) fail(w http.ResponseWriter, tmpl string, vm any, err error) {
	h.log.Error("render semester page", "template", tmpl, "err", err)
	h.renderer.Render(w, http.StatusInternalServerError, tmpl, vm)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	vm := listVM{pageVM: page("Học kỳ")}
	list, err := h.service.List(r.Context())
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "semesters.html", vm, err)
		return
	}
	vm.Semesters = list
	h.renderer.Render(w, http.StatusOK, "semesters.html", vm)
}

func (h *Handler) newForm(w http.ResponseWriter, r *http.Request) {
	vm := formVM{pageVM: page("Thêm học kỳ"), Form: DefaultForm()}
	h.renderer.Render(w, http.StatusOK, "semester_form.html", vm)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	f, ok := semesterForm(w, r)
	if !ok {
		return
	}
	id, err := h.service.Create(r.Context(), f)
	if err == nil {
		h.log.Info("semester created", "semester_id", id)
		// 303, so refreshing the next page does not submit the form again.
		http.Redirect(w, r, "/semesters/"+strconv.Itoa(int(id)), http.StatusSeeOther)
		return
	}
	h.formError(w, formVM{pageVM: page("Thêm học kỳ"), Form: f}, err)
}

func (h *Handler) editForm(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	vm := formVM{pageVM: page("Sửa học kỳ " + sem.Name), ID: sem.ID, Form: FormOf(sem)}
	h.renderer.Render(w, http.StatusOK, "semester_form.html", vm)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := semesterID(w, r)
	if !ok {
		return
	}
	f, ok := semesterForm(w, r)
	if !ok {
		return
	}
	err := h.service.Update(r.Context(), id, f)
	switch {
	case err == nil:
		h.log.Info("semester updated", "semester_id", id)
		http.Redirect(w, r, "/semesters/"+strconv.Itoa(int(id)), http.StatusSeeOther)
		return
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	}
	h.formError(w, formVM{pageVM: page("Sửa học kỳ"), ID: id, Form: f}, err)
}

// formError shows the form again with the user's input. System errors still give 500.
func (h *Handler) formError(w http.ResponseWriter, vm formVM, err error) {
	var bad *InvalidInput
	if !errors.As(err, &bad) {
		vm.Error = err.Error()
		h.fail(w, "semester_form.html", vm, err)
		return
	}
	vm.Errors, vm.FieldErrors = bad.Errors, bad.FieldErrors
	h.renderer.Render(w, http.StatusUnprocessableEntity, "semester_form.html", vm)
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	h.renderDetail(w, r, http.StatusOK, detailVM{Semester: sem})
}

// renderDetail loads the holidays and renders the detail page; vm carries the semester and any
// message from a failed holiday form.
func (h *Handler) renderDetail(w http.ResponseWriter, r *http.Request, status int, vm detailVM) {
	vm.pageVM = page(vm.Semester.Name)
	holidays, err := h.service.Holidays(r.Context(), vm.Semester)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "semester.html", vm, err)
		return
	}
	vm.Holidays = holidays
	h.renderer.Render(w, status, "semester.html", vm)
}

func (h *Handler) confirmDelete(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	vm := deleteVM{pageVM: page("Xoá học kỳ " + sem.Name), Semester: sem}
	if sem.PublishedID != 0 {
		vm.Message = publishedMessage(sem)
	}
	h.renderer.Render(w, http.StatusOK, "semester_delete.html", vm)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := semesterID(w, r)
	if !ok {
		return
	}
	err := h.service.Delete(r.Context(), id)
	switch {
	case err == nil:
		h.log.Info("semester deleted", "semester_id", id)
		http.Redirect(w, r, "/semesters", http.StatusSeeOther)
		return
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.Is(err, ErrPublished):
		sem, getErr := h.service.Get(r.Context(), id)
		if getErr != nil {
			err = getErr
			break
		}
		h.log.Info("delete blocked", "semester_id", id, "published_run_id", sem.PublishedID)
		vm := deleteVM{pageVM: page("Xoá học kỳ " + sem.Name), Semester: sem, Message: publishedMessage(sem)}
		h.renderer.Render(w, http.StatusConflict, "semester_delete.html", vm)
		return
	}
	vm := deleteVM{pageVM: page("Xoá học kỳ")}
	vm.Error = err.Error()
	h.fail(w, "semester_delete.html", vm, err)
}

func publishedMessage(sem Semester) string {
	return "Không xoá được học kỳ này: lần chạy #" + strconv.FormatInt(sem.PublishedID, 10) +
		" đang được công bố làm lịch chính thức. Bỏ công bố trước rồi mới xoá."
}

func (h *Handler) addHoliday(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}
	f := HolidayForm{Date: r.PostForm.Get("date"), Name: r.PostForm.Get("name")}

	err := h.service.AddHoliday(r.Context(), sem, f)
	if err == nil {
		h.log.Info("holiday added", "semester_id", sem.ID, "date", f.Date)
		http.Redirect(w, r, "/semesters/"+strconv.Itoa(int(sem.ID)), http.StatusSeeOther)
		return
	}
	vm := detailVM{Semester: sem, HolidayForm: f}
	var bad *InvalidInput
	if !errors.As(err, &bad) {
		vm.pageVM = page(sem.Name)
		vm.Error = err.Error()
		h.fail(w, "semester.html", vm, err)
		return
	}
	vm.HolidayErrors = bad.FieldErrors
	if len(bad.Errors) > 0 {
		vm.Message = bad.Errors[0]
	}
	h.renderDetail(w, r, http.StatusUnprocessableEntity, vm)
}

func (h *Handler) removeHoliday(w http.ResponseWriter, r *http.Request) {
	id, ok := semesterID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}
	date := r.PostForm.Get("date")
	if err := h.service.RemoveHoliday(r.Context(), id, date); err != nil {
		var bad *InvalidInput
		if errors.As(err, &bad) {
			http.Error(w, "ngày không hợp lệ", http.StatusBadRequest)
			return
		}
		h.log.Error("remove holiday", "semester_id", id, "err", err)
		http.Error(w, "không xoá được ngày lễ: "+err.Error(), http.StatusInternalServerError)
		return
	}
	h.log.Info("holiday removed", "semester_id", id, "date", date)
	http.Redirect(w, r, "/semesters/"+strconv.Itoa(int(id)), http.StatusSeeOther)
}

// semester loads the semester named in the path. On failure it has already answered: 404 for a
// missing semester, plain 500 otherwise, since every page here needs the semester to render.
func (h *Handler) semester(w http.ResponseWriter, r *http.Request) (Semester, bool) {
	id, ok := semesterID(w, r)
	if !ok {
		return Semester{}, false
	}
	sem, err := h.service.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return Semester{}, false
	}
	if err != nil {
		h.log.Error("load semester", "semester_id", id, "err", err)
		http.Error(w, "không đọc được học kỳ: "+err.Error(), http.StatusInternalServerError)
		return Semester{}, false
	}
	return sem, true
}

func semesterID(w http.ResponseWriter, r *http.Request) (int32, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return int32(n), true
}

func semesterForm(w http.ResponseWriter, r *http.Request) (Form, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return Form{}, false
	}
	return Form{
		Name:       r.PostForm.Get("name"),
		StartDate:  r.PostForm.Get("start_date"),
		EndDate:    r.PostForm.Get("end_date"),
		StudyWeeks: r.PostForm.Get("study_weeks"),
		ExamWeeks:  r.PostForm.Get("exam_weeks"),
	}, true
}
