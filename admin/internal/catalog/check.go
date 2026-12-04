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

// Trang kiểm tra dữ liệu.
//
// Sửa danh mục là có thể làm dữ liệu không xếp lịch được: bỏ hết giảng viên dạy được một môn, đổi
// bảng quy đổi thành môn học quá 15 tuần, xoá phòng to nhất trong khi có lớp-môn đông hơn mọi
// phòng còn lại. Những lỗi đó **không** phải lỗi của một dòng nên không CHECK được ở DB.
//
// Thay vì viết một bộ quy tắc cảnh báo riêng, trang này chạy lại đúng hai thứ mà việc tạo run sẽ
// chạy: internal/snapshot dựng input_snapshot rồi kiểm tra bằng JSON Schema + kiểm tra ngữ nghĩa
// (bản Go của contracts/validate.py). Nhờ vậy không có chuyện trang này nói "sạch" mà bấm tạo run
// lại báo lỗi, và danh sách lỗi đúng bằng danh sách mà worker Python sẽ thấy.

type checkStore interface {
	snapshot.Store
	ListSemesters(ctx context.Context) ([]store.Semester, error)
	SubjectsWithoutLecturer(ctx context.Context, semesterID int32) ([]store.SubjectsWithoutLecturerRow, error)
	CountLecturersPerSubject(ctx context.Context) ([]store.CountLecturersPerSubjectRow, error)
}

type checker struct {
	store     checkStore
	validator *snapshot.Validator
	renderer  *web.Renderer
	log       *slog.Logger
	now       func() time.Time
}

// NewChecker dựng trang kiểm tra. validator là cùng một bản dùng cho việc tạo run.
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

// fragileRow là một môn đáng chú ý: không ai dạy được, hoặc chỉ còn một người dạy được.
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

	// Mặc định kiểm tra học kỳ mới nhất (ListSemesters sắp theo start_date giảm dần).
	vm.SemesterID = vm.Semesters[0].Value
	if v := r.URL.Query().Get("semester"); v != "" {
		vm.SemesterID = v
	}
	semesterID, err := parseID(vm.SemesterID)
	if err != nil {
		http.Error(w, "tham số semester phải là số", http.StatusBadRequest)
		return
	}

	// Môn không có giảng viên nào dạy được: lỗi hay gặp nhất sau khi sửa danh mục, và snapshot
	// cũng báo - nhưng ở đây có thêm mã khoa để sửa cho nhanh.
	noLecturer, err := c.store.SubjectsWithoutLecturer(r.Context(), semesterID)
	if err != nil {
		vm.DBOnline, vm.Error = false, err.Error()
		c.fail(w, vm, err)
		return
	}
	for _, s := range noLecturer {
		vm.NoLecturer = append(vm.NoLecturer, fragileRow{Code: s.Code, Name: s.Name, Extra: "khoa " + s.DepartmentCode})
	}

	// Môn chỉ còn đúng một giảng viên dạy được: chưa phải lỗi, nhưng bỏ một dòng nữa là lỗi, và
	// H3 (một giảng viên không dạy hai lớp cùng giờ) sẽ rất chặt.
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

	// Phần chính: dựng snapshot rồi kiểm tra đúng như lúc tạo run.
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
	c.log.Error("lỗi trang kiểm tra dữ liệu", "err", err)
	c.renderer.Render(w, http.StatusInternalServerError, "catalog_check.html", vm)
}
