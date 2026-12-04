package semesters

import (
	"errors"
	"net/http"
	"strconv"
)

type sectionsVM struct {
	pageVM
	Semester Semester
	Overview SectionOverview
	Message  string // a user mistake
	Notice   string // the outcome of the last action
}

func (h *Handler) sections(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	vm := sectionsVM{Semester: sem}
	if v := r.URL.Query().Get("added"); v != "" {
		n, _ := strconv.Atoi(v)
		vm.Notice = "Đã thêm " + strconv.Itoa(n) + " lớp-môn."
		if n == 0 {
			vm.Notice = "Không có lớp-môn nào cần thêm: học kỳ đã đủ lớp-môn theo chương trình đào tạo."
		}
	}
	h.renderSections(w, r, http.StatusOK, vm)
}

func (h *Handler) renderSections(w http.ResponseWriter, r *http.Request, status int, vm sectionsVM) {
	vm.pageVM = page("Lớp-môn học kỳ " + vm.Semester.Name)
	ov, err := h.service.Sections(r.Context(), vm.Semester.ID)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		h.fail(w, "semester_sections.html", vm, err)
		return
	}
	vm.Overview = ov
	h.renderer.Render(w, status, "semester_sections.html", vm)
}

func (h *Handler) generateSections(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	n, err := h.service.GenerateSections(r.Context(), sem.ID)
	if err != nil {
		vm := sectionsVM{pageVM: page("Lớp-môn học kỳ " + sem.Name), Semester: sem}
		vm.Error = err.Error()
		h.fail(w, "semester_sections.html", vm, err)
		return
	}
	h.log.Info("sections generated", "semester_id", sem.ID, "added", n)
	http.Redirect(w, r, sectionsPath(sem.ID)+"?added="+strconv.FormatInt(n, 10), http.StatusSeeOther)
}

func (h *Handler) deleteSection(w http.ResponseWriter, r *http.Request) {
	sem, ok := h.semester(w, r)
	if !ok {
		return
	}
	n, err := strconv.ParseInt(r.PathValue("section"), 10, 32)
	if err != nil || n <= 0 {
		http.NotFound(w, r)
		return
	}
	err = h.service.DeleteStraySection(r.Context(), sem.ID, int32(n))
	var bad *InvalidInput
	switch {
	case err == nil:
		h.log.Info("stray section deleted", "semester_id", sem.ID, "section_id", n)
		http.Redirect(w, r, sectionsPath(sem.ID), http.StatusSeeOther)
	case errors.Is(err, ErrNotFound):
		http.NotFound(w, r)
	case errors.Is(err, ErrInCurriculum):
		h.renderSections(w, r, http.StatusConflict, sectionsVM{Semester: sem,
			Message: "Lớp-môn này vẫn nằm trong chương trình đào tạo của lớp nên không xoá ở đây: sinh viên học toàn bộ lớp-môn của lớp mình."})
	case errors.As(err, &bad):
		h.log.Info("section delete blocked", "semester_id", sem.ID, "section_id", n, "reason", bad.Errors[0])
		h.renderSections(w, r, http.StatusConflict, sectionsVM{Semester: sem, Message: bad.Errors[0]})
	default:
		vm := sectionsVM{pageVM: page("Lớp-môn học kỳ " + sem.Name), Semester: sem}
		vm.Error = err.Error()
		h.fail(w, "semester_sections.html", vm, err)
	}
}

func sectionsPath(semesterID int32) string {
	return "/semesters/" + strconv.Itoa(int(semesterID)) + "/sections"
}
