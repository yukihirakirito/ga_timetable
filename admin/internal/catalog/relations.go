package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/dberr"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// Bốn màn hình quan hệ. Chúng **không** dùng khung Resource vì không phải CRUD một bảng phẳng:
// mỗi cái sửa một bảng nối (hai hoặc ba cột khoá, không có id tự tăng để mà "sửa dòng"), và cái
// người dùng thao tác là "thêm / bỏ một liên kết" chứ không phải "lưu một bản ghi".
//
// Đây đúng là chỗ khung chung phải dừng lại: nhồi chúng vào Resource thì Resource sẽ phải biết
// khoá kép, biết form phụ, biết nhóm theo kỳ đào tạo... tức là khung gánh cả bốn ngoại lệ.
//
// Thứ tự ràng buộc mà bốn màn hình này nuôi:
//   - môn giảng viên dạy được  -> H7 (miền giá trị gen giảng viên)
//   - khung giờ bận / ưu tiên  -> H5 (cứng) và S5 (mềm)
//   - chương trình đào tạo     -> nguồn sinh lớp-môn của học kỳ (mốc G5)
//   - lớp-môn học thêm         -> H10 (không trùng lịch theo sinh viên)

type relationStore interface {
	ListLecturerSubjects(ctx context.Context, lecturerID int32) ([]store.ListLecturerSubjectsRow, error)
	ListSubjectsNotTaughtBy(ctx context.Context, lecturerID int32) ([]store.ListSubjectsNotTaughtByRow, error)
	AddLecturerSubject(ctx context.Context, arg store.AddLecturerSubjectParams) error
	RemoveLecturerSubject(ctx context.Context, arg store.RemoveLecturerSubjectParams) (int64, error)

	ListLecturerSlots(ctx context.Context, lecturerID int32) ([]store.LecturerSlot, error)
	CreateLecturerSlot(ctx context.Context, arg store.CreateLecturerSlotParams) (int32, error)
	DeleteLecturerSlot(ctx context.Context, arg store.DeleteLecturerSlotParams) (int64, error)

	ListCurriculum(ctx context.Context, majorID int32) ([]store.ListCurriculumRow, error)
	AddCurriculumItem(ctx context.Context, arg store.AddCurriculumItemParams) error
	RemoveCurriculumItem(ctx context.Context, arg store.RemoveCurriculumItemParams) (int64, error)
	MaxTermNo(ctx context.Context, majorID int32) (int32, error)

	ListExtraEnrollments(ctx context.Context, studentID int32) ([]store.ListExtraEnrollmentsRow, error)
	ListSectionsForExtra(ctx context.Context, studentID int32) ([]store.ListSectionsForExtraRow, error)
	CheckExtraEnrollment(ctx context.Context, arg store.CheckExtraEnrollmentParams) (store.CheckExtraEnrollmentRow, error)
	AddExtraEnrollment(ctx context.Context, arg store.AddExtraEnrollmentParams) error
	RemoveExtraEnrollment(ctx context.Context, arg store.RemoveExtraEnrollmentParams) (int64, error)
}

type relations struct {
	store    Store
	renderer *web.Renderer
	log      *slog.Logger
}

func (x *relations) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /catalog/lecturers/{id}/subjects", x.lecturerSubjects)
	mux.HandleFunc("POST /catalog/lecturers/{id}/subjects", x.addLecturerSubject)
	mux.HandleFunc("POST /catalog/lecturers/{id}/subjects/remove", x.removeLecturerSubject)

	mux.HandleFunc("GET /catalog/lecturers/{id}/slots", x.lecturerSlots)
	mux.HandleFunc("POST /catalog/lecturers/{id}/slots", x.addLecturerSlot)
	mux.HandleFunc("POST /catalog/lecturers/{id}/slots/remove", x.removeLecturerSlot)

	mux.HandleFunc("GET /catalog/majors/{id}/curriculum", x.curriculum)
	mux.HandleFunc("POST /catalog/majors/{id}/curriculum", x.addCurriculumItem)
	mux.HandleFunc("POST /catalog/majors/{id}/curriculum/remove", x.removeCurriculumItem)

	mux.HandleFunc("GET /catalog/students/{id}/extras", x.extras)
	mux.HandleFunc("POST /catalog/students/{id}/extras", x.addExtra)
	mux.HandleFunc("POST /catalog/students/{id}/extras/remove", x.removeExtra)
}

// --- view model dùng chung cho bốn trang ---------------------------------------

// item là một liên kết đang có, hiện thành một dòng kèm nút bỏ.
type item struct {
	Key   string // giá trị gửi lên khi bỏ liên kết
	Key2  string // khoá thứ hai, dùng cho chương trình đào tạo (kỳ đào tạo)
	Title string
	Note  string
}

// group là một nhóm liên kết (chương trình đào tạo nhóm theo kỳ đào tạo).
type group struct {
	Title string
	Items []item
}

type relationVM struct {
	pageVM
	// Owner là dòng "chủ" (giảng viên / ngành / sinh viên).
	OwnerID    string
	OwnerTitle string
	OwnerBack  string // đường dẫn về form sửa dòng chủ

	Heading string
	Intro   string
	Base    string // đường dẫn của chính trang này

	Groups  []group
	Options []Option // danh sách để chọn thêm
	AddNote string
	Message string // thông báo lỗi do người dùng (không phải lỗi hệ thống)
	// RemoveField là tên ô form mang khoá khi thêm / bỏ một liên kết ("subject_id",
	// "section_id"). Nhờ nó mà hai trang khác bảng dùng chung được một template.
	RemoveField string

	// Dành riêng cho hai trang có form nhiều ô.
	Slots    []slotRow
	ShowSlot bool
	Terms    []Option // kỳ đào tạo chọn được khi thêm vào chương trình đào tạo
}

type slotRow struct {
	ID      string
	Day     string
	Periods string
	Kind    string
	Class   string
}

// --- môn giảng viên dạy được (H7) ----------------------------------------------

func (x *relations) lecturerSubjects(w http.ResponseWriter, r *http.Request) {
	id, lec, ok := x.lecturer(w, r)
	if !ok {
		return
	}
	x.renderLecturerSubjects(w, r, id, lec, "", http.StatusOK)
}

func (x *relations) renderLecturerSubjects(w http.ResponseWriter, r *http.Request, id int32, lec store.Lecturer, message string, status int) {
	vm := relationVM{
		pageVM:     page("Môn dạy được — " + lec.Code),
		OwnerID:    id32(id),
		OwnerTitle: lec.Code + " · " + lec.Name,
		OwnerBack:  "/catalog/lecturers/" + id32(id) + "/edit",
		Heading:    "Môn giảng viên dạy được",
		Intro: "Ràng buộc cứng H7: GA chỉ được phân công giảng viên cho lớp-môn mà giảng viên " +
			"dạy được. Môn không có giảng viên nào dạy được thì không xếp lịch được.",
		Base:        "/catalog/lecturers/" + id32(id) + "/subjects",
		RemoveField: "subject_id",
		AddNote:     "Chọn được cả môn của khoa khác: dạy liên khoa là chuyện có thật.",
		Message:     message,
	}

	assigned, err := x.store.ListLecturerSubjects(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	items := make([]item, 0, len(assigned))
	for _, s := range assigned {
		items = append(items, item{
			Key:   id32(s.SubjectID),
			Title: s.Code + " · " + s.Name,
			Note:  fmt.Sprintf("%d TC", s.Credits),
		})
	}
	vm.Groups = []group{{Title: fmt.Sprintf("Đang dạy được %d môn", len(items)), Items: items}}

	rest, err := x.store.ListSubjectsNotTaughtBy(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	for _, s := range rest {
		vm.Options = append(vm.Options, Option{
			Value: id32(s.ID),
			Label: s.Code + " · " + s.Name + " (" + s.DepartmentCode + ")",
		})
	}
	x.renderer.Render(w, status, "catalog_relation.html", vm)
}

func (x *relations) addLecturerSubject(w http.ResponseWriter, r *http.Request) {
	id, lec, ok := x.lecturer(w, r)
	if !ok {
		return
	}
	subjectID, ok := x.postID(w, r, "subject_id")
	if !ok {
		return
	}
	err := x.store.AddLecturerSubject(r.Context(), store.AddLecturerSubjectParams{
		LecturerID: id, SubjectID: subjectID,
	})
	if err != nil {
		if msg := dberr.Save(err); msg != nil {
			x.renderLecturerSubjects(w, r, id, lec, msg.Text, http.StatusUnprocessableEntity)
			return
		}
		x.fail(w, relationVM{pageVM: page("Môn dạy được")}, err)
		return
	}
	x.log.Info("gán môn cho giảng viên", "lecturer_id", id, "subject_id", subjectID)
	http.Redirect(w, r, "/catalog/lecturers/"+id32(id)+"/subjects", http.StatusSeeOther)
}

func (x *relations) removeLecturerSubject(w http.ResponseWriter, r *http.Request) {
	id, _, ok := x.lecturer(w, r)
	if !ok {
		return
	}
	subjectID, ok := x.postID(w, r, "subject_id")
	if !ok {
		return
	}
	if _, err := x.store.RemoveLecturerSubject(r.Context(), store.RemoveLecturerSubjectParams{
		LecturerID: id, SubjectID: subjectID,
	}); err != nil {
		x.fail(w, relationVM{pageVM: page("Môn dạy được")}, err)
		return
	}
	x.log.Info("bỏ môn của giảng viên", "lecturer_id", id, "subject_id", subjectID)
	http.Redirect(w, r, "/catalog/lecturers/"+id32(id)+"/subjects", http.StatusSeeOther)
}

// --- khung giờ bận (H5) / ưu tiên (S5) -----------------------------------------

var weekdays = []Option{
	{Value: "1", Label: "Thứ 2"},
	{Value: "2", Label: "Thứ 3"},
	{Value: "3", Label: "Thứ 4"},
	{Value: "4", Label: "Thứ 5"},
	{Value: "5", Label: "Thứ 6"},
	{Value: "6", Label: "Thứ 7"},
}

func dayLabel(day int16) string {
	if day >= 1 && int(day) <= len(weekdays) {
		return weekdays[day-1].Label
	}
	return fmt.Sprintf("day %d", day)
}

func (x *relations) lecturerSlots(w http.ResponseWriter, r *http.Request) {
	id, lec, ok := x.lecturer(w, r)
	if !ok {
		return
	}
	x.renderLecturerSlots(w, r, id, lec, "", http.StatusOK)
}

func (x *relations) renderLecturerSlots(w http.ResponseWriter, r *http.Request, id int32, lec store.Lecturer, message string, status int) {
	vm := relationVM{
		pageVM:     page("Khung giờ — " + lec.Code),
		OwnerID:    id32(id),
		OwnerTitle: lec.Code + " · " + lec.Name,
		OwnerBack:  "/catalog/lecturers/" + id32(id) + "/edit",
		Heading:    "Khung giờ bận và giờ ưu tiên",
		Intro: "Giờ bận là ràng buộc cứng H5: không được xếp lịch vào đó. Giờ ưu tiên là ràng " +
			"buộc mềm S5: để trống giờ ưu tiên thì bị trừ điểm, nhưng lịch vẫn hợp lệ. " +
			"Khung giờ theo tuần mẫu, áp dụng cho mọi tuần của học kỳ.",
		Base:     "/catalog/lecturers/" + id32(id) + "/slots",
		ShowSlot: true,
		Message:  message,
	}

	slots, err := x.store.ListLecturerSlots(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	for _, s := range slots {
		row := slotRow{
			ID:      id32(s.ID),
			Day:     dayLabel(s.Day),
			Periods: fmt.Sprintf("tiết %d–%d", s.PeriodFrom, s.PeriodTo),
		}
		if s.Kind == "UNAVAILABLE" {
			row.Kind, row.Class = "Bận (H5)", "bg-rose-50 text-rose-700"
		} else {
			row.Kind, row.Class = "Ưu tiên (S5)", "bg-emerald-50 text-emerald-700"
		}
		vm.Slots = append(vm.Slots, row)
	}
	x.renderer.Render(w, status, "catalog_slots.html", vm)
}

func (x *relations) addLecturerSlot(w http.ResponseWriter, r *http.Request) {
	id, lec, ok := x.lecturer(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return
	}

	arg := store.CreateLecturerSlotParams{LecturerID: id, Kind: r.PostFormValue("kind")}
	var bad []string
	for name, dst := range map[string]*int16{
		"day":         &arg.Day,
		"period_from": &arg.PeriodFrom,
		"period_to":   &arg.PeriodTo,
	} {
		n, err := strconv.Atoi(r.PostFormValue(name))
		if err != nil {
			bad = append(bad, name)
			continue
		}
		*dst = int16(n)
	}
	if len(bad) > 0 {
		x.renderLecturerSlots(w, r, id, lec, "Chưa chọn đủ thứ, hoặc tiết nhập không phải số", http.StatusUnprocessableEntity)
		return
	}

	if _, err := x.store.CreateLecturerSlot(r.Context(), arg); err != nil {
		if msg := dberr.Save(err); msg != nil {
			x.renderLecturerSlots(w, r, id, lec, msg.Text, http.StatusUnprocessableEntity)
			return
		}
		x.fail(w, relationVM{pageVM: page("Khung giờ")}, err)
		return
	}
	x.log.Info("thêm khung giờ giảng viên", "lecturer_id", id, "kind", arg.Kind)
	http.Redirect(w, r, "/catalog/lecturers/"+id32(id)+"/slots", http.StatusSeeOther)
}

func (x *relations) removeLecturerSlot(w http.ResponseWriter, r *http.Request) {
	id, _, ok := x.lecturer(w, r)
	if !ok {
		return
	}
	slotID, ok := x.postID(w, r, "slot_id")
	if !ok {
		return
	}
	// Kèm lecturer_id trong câu DELETE: id khung giờ của giảng viên khác thì không xoá được.
	if _, err := x.store.DeleteLecturerSlot(r.Context(), store.DeleteLecturerSlotParams{
		ID: slotID, LecturerID: id,
	}); err != nil {
		x.fail(w, relationVM{pageVM: page("Khung giờ")}, err)
		return
	}
	x.log.Info("xoá khung giờ giảng viên", "lecturer_id", id, "slot_id", slotID)
	http.Redirect(w, r, "/catalog/lecturers/"+id32(id)+"/slots", http.StatusSeeOther)
}

// --- chương trình đào tạo ------------------------------------------------------

func (x *relations) curriculum(w http.ResponseWriter, r *http.Request) {
	id, major, ok := x.major(w, r)
	if !ok {
		return
	}
	x.renderCurriculum(w, r, id, major, "", http.StatusOK)
}

func (x *relations) renderCurriculum(w http.ResponseWriter, r *http.Request, id int32, major store.Major, message string, status int) {
	vm := relationVM{
		pageVM:     page("Chương trình đào tạo — " + major.Code),
		OwnerID:    id32(id),
		OwnerTitle: major.Code + " · " + major.Name,
		OwnerBack:  "/catalog/majors/" + id32(id) + "/edit",
		Heading:    "Chương trình đào tạo",
		Intro: "Kỳ đào tạo nào học môn nào. Mốc G5 sinh lớp-môn của một học kỳ bằng cách ghép " +
			"bảng này với kỳ đào tạo của từng lớp trong học kỳ đó.",
		Base:    "/catalog/majors/" + id32(id) + "/curriculum",
		Message: message,
	}

	items, err := x.store.ListCurriculum(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	// Nhóm theo kỳ đào tạo, giữ thứ tự tăng dần (câu SQL đã ORDER BY term_no).
	byTerm := map[int16][]item{}
	var terms []int16
	for _, it := range items {
		if _, seen := byTerm[it.TermNo]; !seen {
			terms = append(terms, it.TermNo)
		}
		byTerm[it.TermNo] = append(byTerm[it.TermNo], item{
			Key:   id32(it.SubjectID),
			Key2:  strconv.Itoa(int(it.TermNo)),
			Title: it.Code + " · " + it.Name,
			Note:  fmt.Sprintf("%d TC", it.Credits),
		})
	}
	for _, t := range terms {
		vm.Groups = append(vm.Groups, group{
			Title: fmt.Sprintf("Kỳ %d — %d môn", t, len(byTerm[t])),
			Items: byTerm[t],
		})
	}

	maxTerm, err := x.store.MaxTermNo(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	// Cho thêm vào kỳ kế tiếp để mở rộng chương trình.
	for t := int32(1); t <= maxTerm+1; t++ {
		vm.Terms = append(vm.Terms, Option{Value: strconv.Itoa(int(t)), Label: fmt.Sprintf("Kỳ %d", t)})
	}

	subjects, err := x.store.ListSubjects(r.Context(), nil)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	for _, s := range subjects {
		vm.Options = append(vm.Options, Option{
			Value: id32(s.ID),
			Label: s.Code + " · " + s.Name + fmt.Sprintf(" (%d TC)", s.Credits),
		})
	}
	vm.AddNote = "Một môn có thể nằm ở nhiều ngành, nhưng trong một ngành chỉ ở một kỳ."
	x.renderer.Render(w, status, "catalog_curriculum.html", vm)
}

func (x *relations) addCurriculumItem(w http.ResponseWriter, r *http.Request) {
	id, major, ok := x.major(w, r)
	if !ok {
		return
	}
	subjectID, ok := x.postID(w, r, "subject_id")
	if !ok {
		return
	}
	termNo, err := strconv.Atoi(r.PostFormValue("term_no"))
	if err != nil || termNo < 1 {
		x.renderCurriculum(w, r, id, major, "Kỳ đào tạo phải là số từ 1 trở lên", http.StatusUnprocessableEntity)
		return
	}

	err = x.store.AddCurriculumItem(r.Context(), store.AddCurriculumItemParams{
		MajorID: id, TermNo: int16(termNo), SubjectID: subjectID,
	})
	if err != nil {
		if msg := dberr.Save(err); msg != nil {
			x.renderCurriculum(w, r, id, major, msg.Text, http.StatusUnprocessableEntity)
			return
		}
		x.fail(w, relationVM{pageVM: page("Chương trình đào tạo")}, err)
		return
	}
	x.log.Info("thêm môn vào chương trình đào tạo", "major_id", id, "term_no", termNo, "subject_id", subjectID)
	http.Redirect(w, r, "/catalog/majors/"+id32(id)+"/curriculum", http.StatusSeeOther)
}

func (x *relations) removeCurriculumItem(w http.ResponseWriter, r *http.Request) {
	id, _, ok := x.major(w, r)
	if !ok {
		return
	}
	subjectID, ok := x.postID(w, r, "subject_id")
	if !ok {
		return
	}
	termNo, err := strconv.Atoi(r.PostFormValue("term_no"))
	if err != nil {
		http.Error(w, "kỳ đào tạo không hợp lệ", http.StatusBadRequest)
		return
	}
	if _, err := x.store.RemoveCurriculumItem(r.Context(), store.RemoveCurriculumItemParams{
		MajorID: id, TermNo: int16(termNo), SubjectID: subjectID,
	}); err != nil {
		x.fail(w, relationVM{pageVM: page("Chương trình đào tạo")}, err)
		return
	}
	x.log.Info("bỏ môn khỏi chương trình đào tạo", "major_id", id, "term_no", termNo, "subject_id", subjectID)
	http.Redirect(w, r, "/catalog/majors/"+id32(id)+"/curriculum", http.StatusSeeOther)
}

// --- lớp-môn học thêm (H10) ----------------------------------------------------

func (x *relations) extras(w http.ResponseWriter, r *http.Request) {
	id, st, ok := x.student(w, r)
	if !ok {
		return
	}
	x.renderExtras(w, r, id, st, "", http.StatusOK)
}

func (x *relations) renderExtras(w http.ResponseWriter, r *http.Request, id int32, st store.Student, message string, status int) {
	vm := relationVM{
		pageVM:     page("Học thêm — " + st.Code),
		OwnerID:    id32(id),
		OwnerTitle: st.Code + " · " + st.Name,
		OwnerBack:  "/catalog/students/" + id32(id) + "/edit",
		Heading:    "Lớp-môn học thêm",
		Intro: "Sinh viên học toàn bộ lớp-môn của lớp mình; đây là phần học thêm ở lớp khác " +
			"(học lại, học ghép). Ràng buộc cứng H10 không cho hai buổi của cùng một sinh viên " +
			"trùng giờ, nên mỗi dòng ở đây làm bài toán xếp lịch khó thêm một ít.",
		Base:        "/catalog/students/" + id32(id) + "/extras",
		RemoveField: "section_id",
		Message:     message,
		AddNote:     "Danh sách đã bỏ lớp-môn của chính lớp sinh viên và môn mà lớp đang học ở học kỳ đó.",
	}

	rows, err := x.store.ListExtraEnrollments(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	items := make([]item, 0, len(rows))
	for _, e := range rows {
		items = append(items, item{
			Key:   id32(e.SectionID),
			Title: e.SubjectCode + " · " + e.SubjectName,
			Note:  "học cùng lớp " + e.ClassCode + " — " + e.SemesterName,
		})
	}
	vm.Groups = []group{{Title: fmt.Sprintf("Đang học thêm %d lớp-môn", len(items)), Items: items}}

	options, err := x.store.ListSectionsForExtra(r.Context(), id)
	if err != nil {
		x.fail(w, vm, err)
		return
	}
	for _, o := range options {
		vm.Options = append(vm.Options, Option{
			Value: id32(o.ID),
			Label: o.SubjectCode + " · " + o.SubjectName + " — lớp " + o.ClassCode + " (" + o.SemesterName + ")",
		})
	}
	x.renderer.Render(w, status, "catalog_relation.html", vm)
}

func (x *relations) addExtra(w http.ResponseWriter, r *http.Request) {
	id, st, ok := x.student(w, r)
	if !ok {
		return
	}
	sectionID, ok := x.postID(w, r, "section_id")
	if !ok {
		return
	}

	// Ba điều kiện dưới đây DB không CHECK được (phải so hai bảng), nên kiểm ở tầng ứng dụng
	// đúng như ghi chú trong migration 000004. Không dựa vào việc ô chọn đã lọc sẵn: form cũ
	// trong tab để lâu, hoặc request tự tạo, vẫn gửi được section_id bất kỳ.
	check, err := x.store.CheckExtraEnrollment(r.Context(), store.CheckExtraEnrollmentParams{
		SectionID: sectionID, StudentID: id,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			x.renderExtras(w, r, id, st, "Lớp-môn không tồn tại", http.StatusUnprocessableEntity)
			return
		}
		x.fail(w, relationVM{pageVM: page("Học thêm")}, err)
		return
	}
	switch {
	case check.Already:
		x.renderExtras(w, r, id, st, "Lớp-môn này đã có trong danh sách học thêm", http.StatusUnprocessableEntity)
		return
	case check.OwnClass:
		x.renderExtras(w, r, id, st,
			"Lớp-môn này thuộc chính lớp của sinh viên: sinh viên đã học theo lớp, không khai học thêm",
			http.StatusUnprocessableEntity)
		return
	case check.SameSubject:
		x.renderExtras(w, r, id, st,
			"Lớp của sinh viên cũng học môn "+check.SubjectCode+" trong học kỳ đó: khai học thêm sẽ thành học hai lần một môn",
			http.StatusUnprocessableEntity)
		return
	}

	if err := x.store.AddExtraEnrollment(r.Context(), store.AddExtraEnrollmentParams{
		SectionID: sectionID, StudentID: id,
	}); err != nil {
		if msg := dberr.Save(err); msg != nil {
			x.renderExtras(w, r, id, st, msg.Text, http.StatusUnprocessableEntity)
			return
		}
		x.fail(w, relationVM{pageVM: page("Học thêm")}, err)
		return
	}
	x.log.Info("thêm lớp-môn học thêm", "student_id", id, "section_id", sectionID)
	http.Redirect(w, r, "/catalog/students/"+id32(id)+"/extras", http.StatusSeeOther)
}

func (x *relations) removeExtra(w http.ResponseWriter, r *http.Request) {
	id, _, ok := x.student(w, r)
	if !ok {
		return
	}
	sectionID, ok := x.postID(w, r, "section_id")
	if !ok {
		return
	}
	if _, err := x.store.RemoveExtraEnrollment(r.Context(), store.RemoveExtraEnrollmentParams{
		SectionID: sectionID, StudentID: id,
	}); err != nil {
		x.fail(w, relationVM{pageVM: page("Học thêm")}, err)
		return
	}
	x.log.Info("bỏ lớp-môn học thêm", "student_id", id, "section_id", sectionID)
	http.Redirect(w, r, "/catalog/students/"+id32(id)+"/extras", http.StatusSeeOther)
}

// --- dùng chung ----------------------------------------------------------------

// lecturer / major / student đọc id trên URL rồi nạp dòng chủ; không có thì 404.
func (x *relations) lecturer(w http.ResponseWriter, r *http.Request) (int32, store.Lecturer, bool) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return 0, store.Lecturer{}, false
	}
	lec, err := x.store.GetLecturer(r.Context(), id)
	if err != nil {
		x.notFoundOrFail(w, r, err)
		return 0, store.Lecturer{}, false
	}
	return id, lec, true
}

func (x *relations) major(w http.ResponseWriter, r *http.Request) (int32, store.Major, bool) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return 0, store.Major{}, false
	}
	m, err := x.store.GetMajor(r.Context(), id)
	if err != nil {
		x.notFoundOrFail(w, r, err)
		return 0, store.Major{}, false
	}
	return id, m, true
}

func (x *relations) student(w http.ResponseWriter, r *http.Request) (int32, store.Student, bool) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return 0, store.Student{}, false
	}
	st, err := x.store.GetStudent(r.Context(), id)
	if err != nil {
		x.notFoundOrFail(w, r, err)
		return 0, store.Student{}, false
	}
	return id, st, true
}

// postID đọc một id kiểu số từ form.
func (x *relations) postID(w http.ResponseWriter, r *http.Request, name string) (int32, bool) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "không đọc được form", http.StatusBadRequest)
		return 0, false
	}
	id, err := parseID(r.PostFormValue(name))
	if err != nil {
		http.Error(w, "thiếu "+name, http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func (x *relations) notFoundOrFail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	x.fail(w, relationVM{pageVM: page("Danh mục")}, err)
}

func (x *relations) fail(w http.ResponseWriter, vm relationVM, err error) {
	x.log.Error("lỗi trang quan hệ danh mục", "err", err)
	vm.DBOnline, vm.Error = false, err.Error()
	x.renderer.Render(w, http.StatusInternalServerError, "catalog_relation.html", vm)
}
