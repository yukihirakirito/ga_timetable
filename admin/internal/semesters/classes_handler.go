package semesters

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

type classesVM struct {
	pageVM
	Semester Semester
	Classes  []Class
	Options  []ClassOption
	Terms    []int // offered by the add form: up to the longest curriculum
	Sources  []SourceOption
	Source   int32 // preselected source semester

	AddClassID  string
	AddTerm     string
	FieldErrors map[string]string
	Message     string // a user mistake
	Notice      string // the outcome of the last action
}

type removeClassVM struct {
	pageVM
	Semester Semester
	ClassID  int32
	Impact   Impact
	Message  string
}

func (h *Handler) classes(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	vm := classesVM{Semester: sem, Notice: copyNotice(r.URL.Query())}
	h.renderClasses(w, r, http.StatusOK, vm)
}

// copyNotice rebuilds the outcome of a copy from the query string of the redirect after it.
func copyNotice(q url.Values) string {
	if q.Get("added") == "" {
		return ""
	}
	n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	msg := fmt.Sprintf("Đã thêm %d lớp, mỗi lớp lên một kỳ đào tạo. Bỏ qua %d lớp đã học hết chương trình đào tạo và %d lớp đã có sẵn trong học kỳ.",
		n("added"), n("finished"), n("existing"))
	if k := n("no_curriculum"); k > 0 {
		msg += fmt.Sprintf(" Còn %d lớp thuộc ngành chưa có chương trình đào tạo nên chưa thêm được: thêm chương trình đào tạo cho ngành rồi chép lại.", k)
	}
	return msg
}

// renderClasses loads the lists and renders the classes page; vm carries the semester and the
// outcome of a form.
func (h *Handler) renderClasses(w http.ResponseWriter, r *http.Request, status int, vm classesVM) {
	vm.pageVM = page("Lớp trong học kỳ " + vm.Semester.Name)
	ctx := r.Context()

	var err error
	if vm.Classes, err = h.service.Classes(ctx, vm.Semester.ID); err == nil {
		if vm.Options, err = h.service.ClassOptions(ctx, vm.Semester.ID); err == nil {
			vm.Sources, vm.Source, err = h.service.Sources(ctx, vm.Semester)
		}
	}
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "semester_classes.html", vm, err)
		return
	}

	longest := 0
	for _, o := range vm.Options {
		longest = max(longest, o.MaxTerm)
	}
	vm.Terms = termRange(longest)
	h.renderer.Render(w, status, "semester_classes.html", vm)
}

// classFormError shows the classes page again with the message of a failed form. System errors
// give 500.
func (h *Handler) classFormError(w http.ResponseWriter, r *http.Request, vm classesVM, err error) {
	var bad *InvalidInput
	if !errors.As(err, &bad) {
		vm.pageVM = page("Lớp trong học kỳ " + vm.Semester.Name)
		vm.Error = err.Error()
		h.fail(w, "semester_classes.html", vm, err)
		return
	}
	vm.FieldErrors = bad.FieldErrors
	if len(bad.Errors) > 0 {
		vm.Message = bad.Errors[0]
	}
	h.renderClasses(w, r, http.StatusUnprocessableEntity, vm)
}

func (h *Handler) addClass(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}
	classID, term := r.PostForm.Get("class_id"), r.PostForm.Get("term_no")
	if err := h.service.AddClass(r.Context(), sem.ID, classID, term); err != nil {
		h.classFormError(w, r, classesVM{Semester: sem, AddClassID: classID, AddTerm: term}, err)
		return
	}
	h.log.Info("class added to semester", "semester_id", sem.ID, "class_id", classID, "term_no", term)
	http.Redirect(w, r, classesPath(sem.ID), http.StatusSeeOther)
}

func (h *Handler) setClassTerm(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	classID, ok := classIDParam(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}
	term := r.PostForm.Get("term_no")
	err := h.service.SetClassTerm(r.Context(), sem.ID, classID, term)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		// The row form has no room for a field message, so the text goes on top. Dropping the
		// field keys stops the add form, whose fields share the names, from lighting up.
		var bad *InvalidInput
		if errors.As(err, &bad) {
			top := &InvalidInput{Errors: bad.Errors}
			for _, m := range bad.FieldErrors {
				top.Errors = append(top.Errors, m)
			}
			err = top
		}
		h.classFormError(w, r, classesVM{Semester: sem}, err)
		return
	}
	h.log.Info("class term changed", "semester_id", sem.ID, "class_id", classID, "term_no", term)
	http.Redirect(w, r, classesPath(sem.ID), http.StatusSeeOther)
}

func (h *Handler) copyClasses(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}
	source := r.PostForm.Get("source_id")
	res, err := h.service.CopyClasses(r.Context(), sem.ID, source)
	if err != nil {
		h.classFormError(w, r, classesVM{Semester: sem}, err)
		return
	}
	h.log.Info("classes copied", "semester_id", sem.ID, "source_id", source,
		"added", res.Added, "finished", res.Finished, "no_curriculum", res.NoCurriculum, "existing", res.Existing)
	q := url.Values{
		"added":         {strconv.FormatInt(res.Added, 10)},
		"finished":      {strconv.FormatInt(res.Finished, 10)},
		"no_curriculum": {strconv.FormatInt(res.NoCurriculum, 10)},
		"existing":      {strconv.FormatInt(res.Existing, 10)},
	}
	http.Redirect(w, r, classesPath(sem.ID)+"?"+q.Encode(), http.StatusSeeOther)
}

func (h *Handler) confirmRemoveClass(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	classID, ok := classIDParam(w, r)
	if !ok {
		return
	}
	vm := removeClassVM{Semester: sem, ClassID: classID}
	imp, err := h.service.ClassImpact(r.Context(), sem.ID, classID)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		vm.pageVM = page("Bỏ lớp khỏi học kỳ")
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "semester_class_remove.html", vm, err)
		return
	}
	vm.pageVM, vm.Impact = page("Bỏ lớp "+imp.Code+" khỏi học kỳ "+sem.Name), imp
	if imp.Runs > 0 {
		vm.Message = ScheduledMessage(imp)
	}
	h.renderer.Render(w, http.StatusOK, "semester_class_remove.html", vm)
}

func (h *Handler) removeClass(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	classID, ok := classIDParam(w, r)
	if !ok {
		return
	}
	err := h.service.RemoveClass(r.Context(), sem.ID, classID)
	if err == nil {
		h.log.Info("class removed from semester", "semester_id", sem.ID, "class_id", classID)
		http.Redirect(w, r, classesPath(sem.ID), http.StatusSeeOther)
		return
	}
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}

	vm := removeClassVM{pageVM: page("Bỏ lớp khỏi học kỳ"), Semester: sem, ClassID: classID}
	var bad *InvalidInput
	if !errors.Is(err, ErrScheduled) && !errors.As(err, &bad) {
		vm.Error = err.Error()
		h.fail(w, "semester_class_remove.html", vm, err)
		return
	}
	imp, impErr := h.service.ClassImpact(r.Context(), sem.ID, classID)
	if impErr != nil {
		vm.Error = impErr.Error()
		h.fail(w, "semester_class_remove.html", vm, impErr)
		return
	}
	vm.pageVM, vm.Impact = page("Bỏ lớp "+imp.Code+" khỏi học kỳ "+sem.Name), imp
	vm.Message = ScheduledMessage(imp)
	if bad != nil {
		// The database refused although the count said no run: a run finished in between.
		vm.Message = bad.Errors[0]
	}
	h.log.Info("class removal blocked", "semester_id", sem.ID, "class_id", classID, "reason", vm.Message)
	h.renderer.Render(w, http.StatusConflict, "semester_class_remove.html", vm)
}

func classesPath(semesterID int32) string {
	return "/semesters/" + strconv.Itoa(int(semesterID)) + "/classes"
}

func classIDParam(w http.ResponseWriter, r *http.Request) (int32, bool) {
	n, err := strconv.ParseInt(r.PathValue("class"), 10, 32)
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return int32(n), true
}
