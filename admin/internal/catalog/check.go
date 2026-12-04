package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

type checkStore interface {
	snapshot.Store
	ListSemesters(ctx context.Context) ([]store.Semester, error)
	SubjectsWithoutLecturer(ctx context.Context, semesterID int32) ([]store.SubjectsWithoutLecturerRow, error)
	CountLecturersPerSubject(ctx context.Context) ([]store.CountLecturersPerSubjectRow, error)
}

// checker serves the data check page.
//
// Catalog edits can leave a semester unschedulable: removing the last lecturer of a subject,
// changing a credit rule so a subject runs past 15 weeks, deleting the only room large enough for
// a section. None of these is a single-row problem, so no CHECK constraint can catch them.
//
// Rather than keep its own rules, the page does exactly what creating a run does: build the
// snapshot and validate it. It cannot call data clean that run creation would reject, and its
// errors are the ones the worker would see.
type checker struct {
	store     checkStore
	validator *snapshot.Validator
	renderer  *web.Renderer
	log       *slog.Logger
	now       func() time.Time
}

// NewChecker returns the data check page. v must be the validator run creation uses.
func NewChecker(s checkStore, v *snapshot.Validator, r *web.Renderer, log *slog.Logger) *checker {
	return &checker{store: s, validator: v, renderer: r, log: log, now: time.Now}
}

type checkVM struct {
	pageVM
	Semesters  []Option
	SemesterID string
	Checked    bool
	Errors     []string
	Fragile    []fragileRow
	NoLecturer []fragileRow
	Stats      []stat
}

// fragileRow is a subject that no lecturer, or only one, can teach.
type fragileRow struct {
	Code  string
	Name  string
	Extra string
}

type stat struct {
	Label string
	Value string
}

func (c *checker) page(w http.ResponseWriter, r *http.Request) {
	vm := checkVM{pageVM: page("Kiểm tra dữ liệu")}

	semesters, err := c.store.ListSemesters(r.Context())
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		c.fail(w, vm, err)
		return
	}
	for _, s := range semesters {
		vm.Semesters = append(vm.Semesters, Option{Value: id32(s.ID), Label: s.Name})
	}
	if len(vm.Semesters) == 0 {
		c.renderer.Render(w, http.StatusOK, "catalog_check.html", vm)
		return
	}

	// Default to the latest semester; ListSemesters orders by start_date descending.
	vm.SemesterID = vm.Semesters[0].Value
	if v := r.URL.Query().Get("semester"); v != "" {
		vm.SemesterID = v
	}
	semesterID, err := parseID(vm.SemesterID)
	if err != nil {
		http.Error(w, "tham số semester phải là số", http.StatusBadRequest)
		return
	}

	// The snapshot check reports these too, but this list adds the department code, which makes
	// the most common catalog mistake quicker to fix.
	noLecturer, err := c.store.SubjectsWithoutLecturer(r.Context(), semesterID)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		c.fail(w, vm, err)
		return
	}
	for _, s := range noLecturer {
		vm.NoLecturer = append(vm.NoLecturer, fragileRow{Code: s.Code, Name: s.Name, Extra: "khoa " + s.DepartmentCode})
	}

	// One lecturer is not an error yet, but one more removal makes it one, and H3 (no lecturer
	// in two places at once) gets very tight.
	counts, err := c.store.CountLecturersPerSubject(r.Context())
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		c.fail(w, vm, err)
		return
	}
	for _, row := range counts {
		if row.Lecturers == 1 {
			vm.Fragile = append(vm.Fragile, fragileRow{Code: row.Code, Extra: "1 giảng viên"})
		}
	}

	// The main check: build and validate the snapshot exactly as run creation does.
	snap, err := snapshot.Build(r.Context(), c.store, semesterID, c.now())
	if err != nil {
		vm.Checked = true
		vm.Errors = []string{"không dựng được dữ liệu đầu vào: " + err.Error()}
		c.renderer.Render(w, http.StatusOK, "catalog_check.html", vm)
		return
	}
	vm.Checked = true
	vm.Errors = c.validator.Validate(snap)
	vm.Stats = []stat{
		{Label: "Lớp-môn", Value: strconv.Itoa(len(snap.Sections))},
		{Label: "Giảng viên", Value: strconv.Itoa(len(snap.Lecturers))},
		{Label: "Phòng", Value: strconv.Itoa(len(snap.Rooms))},
		{Label: "Nhóm sinh viên", Value: strconv.Itoa(len(snap.StudentGroups))},
		{Label: "Tổng tiết phải xếp", Value: strconv.Itoa(totalPeriods(snap))},
		{Label: "Tuần học", Value: fmt.Sprintf("%d + %d thi", snap.Semester.StudyWeeks, snap.Semester.ExamWeeks)},
	}

	c.renderer.Render(w, http.StatusOK, "catalog_check.html", vm)
}

func totalPeriods(s *snapshot.Snapshot) int {
	n := 0
	for _, sec := range s.Sections {
		n += sec.TotalPeriods
	}
	return n
}

func (c *checker) fail(w http.ResponseWriter, vm checkVM, err error) {
	c.log.Error("render data check page", "err", err)
	c.renderer.Render(w, http.StatusInternalServerError, "catalog_check.html", vm)
}
