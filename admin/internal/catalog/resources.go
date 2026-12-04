package catalog

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// ErrNotFound: không có dòng với id đó (hoặc vừa bị người khác xoá).
var ErrNotFound = errors.New("không tìm thấy dòng dữ liệu")

// Store gom đúng các truy vấn package này cần; struct Queries do sqlc sinh ra thoả mãn nó.
// Khai báo tại nơi dùng (không phải cạnh code sqlc) để thấy ngay package này đụng tới những gì.
type Store interface {
	// khoa
	ListDepartments(ctx context.Context) ([]store.Department, error)
	GetDepartment(ctx context.Context, id int32) (store.Department, error)
	CreateDepartment(ctx context.Context, arg store.CreateDepartmentParams) (int32, error)
	UpdateDepartment(ctx context.Context, arg store.UpdateDepartmentParams) (int64, error)
	DeleteDepartment(ctx context.Context, id int32) (int64, error)
	// ngành
	ListMajors(ctx context.Context) ([]store.ListMajorsRow, error)
	GetMajor(ctx context.Context, id int32) (store.Major, error)
	CreateMajor(ctx context.Context, arg store.CreateMajorParams) (int32, error)
	UpdateMajor(ctx context.Context, arg store.UpdateMajorParams) (int64, error)
	DeleteMajor(ctx context.Context, id int32) (int64, error)
	// môn học
	ListSubjects(ctx context.Context, departmentID *int32) ([]store.ListSubjectsRow, error)
	GetSubject(ctx context.Context, id int32) (store.Subject, error)
	CreateSubject(ctx context.Context, arg store.CreateSubjectParams) (int32, error)
	UpdateSubject(ctx context.Context, arg store.UpdateSubjectParams) (int64, error)
	DeleteSubject(ctx context.Context, id int32) (int64, error)
	// phòng
	ListRoomsCatalog(ctx context.Context) ([]store.ListRoomsCatalogRow, error)
	GetRoom(ctx context.Context, id int32) (store.Room, error)
	CreateRoom(ctx context.Context, arg store.CreateRoomParams) (int32, error)
	UpdateRoom(ctx context.Context, arg store.UpdateRoomParams) (int64, error)
	DeleteRoom(ctx context.Context, id int32) (int64, error)
	// giảng viên
	ListLecturers(ctx context.Context, departmentID *int32) ([]store.ListLecturersRow, error)
	GetLecturer(ctx context.Context, id int32) (store.Lecturer, error)
	CreateLecturer(ctx context.Context, arg store.CreateLecturerParams) (int32, error)
	UpdateLecturer(ctx context.Context, arg store.UpdateLecturerParams) (int64, error)
	DeleteLecturer(ctx context.Context, id int32) (int64, error)
	// lớp
	ListStudentClasses(ctx context.Context) ([]store.ListStudentClassesRow, error)
	GetStudentClass(ctx context.Context, id int32) (store.StudentClass, error)
	CreateStudentClass(ctx context.Context, arg store.CreateStudentClassParams) (int32, error)
	UpdateStudentClass(ctx context.Context, arg store.UpdateStudentClassParams) (int64, error)
	DeleteStudentClass(ctx context.Context, id int32) (int64, error)
	// sinh viên
	ListStudents(ctx context.Context, arg store.ListStudentsParams) ([]store.ListStudentsRow, error)
	CountStudents(ctx context.Context, arg store.CountStudentsParams) (int32, error)
	GetStudent(ctx context.Context, id int32) (store.Student, error)
	CreateStudent(ctx context.Context, arg store.CreateStudentParams) (int32, error)
	UpdateStudent(ctx context.Context, arg store.UpdateStudentParams) (int64, error)
	DeleteStudent(ctx context.Context, id int32) (int64, error)
	// bảng quy đổi tín chỉ
	ListCreditRules(ctx context.Context) ([]store.ListCreditRulesRow, error)
	GetCreditRule(ctx context.Context, credits int16) (store.CreditRule, error)
	CreateCreditRule(ctx context.Context, arg store.CreateCreditRuleParams) (int16, error)
	UpdateCreditRule(ctx context.Context, arg store.UpdateCreditRuleParams) (int64, error)
	DeleteCreditRule(ctx context.Context, credits int16) (int64, error)
	// loại phòng (chỉ xem)
	ListRoomTypes(ctx context.Context) ([]store.ListRoomTypesRow, error)

	// danh sách đổ vào ô chọn
	OptionsDepartments(ctx context.Context) ([]store.OptionsDepartmentsRow, error)
	OptionsMajors(ctx context.Context) ([]store.OptionsMajorsRow, error)
	OptionsRoomTypes(ctx context.Context) ([]store.OptionsRoomTypesRow, error)
	OptionsCredits(ctx context.Context) ([]store.OptionsCreditsRow, error)
	OptionsStudentClasses(ctx context.Context) ([]store.OptionsStudentClassesRow, error)

	relationStore
}

// Resources dựng mô tả của mọi danh mục, theo đúng thứ tự hiện trên trang /catalog.
// Thứ tự xếp theo chiều phụ thuộc: khoa/ngành trước (những thứ khác trỏ tới), sinh viên sau.
func Resources(s Store) []*Resource {
	return []*Resource{
		departments(s),
		majors(s),
		subjects(s),
		rooms(s),
		lecturers(s),
		classes(s),
		students(s),
		creditRules(s),
		roomTypes(s),
	}
}

// --- khoa ----------------------------------------------------------------------

func departments(s Store) *Resource {
	r := &Resource{
		Slug:   "departments",
		Title:  "khoa",
		Plural: "Khoa",
		Note:   "Môn học và giảng viên đều thuộc một khoa.",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Tên"},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã khoa", Kind: KindText, Required: true, Hint: "ví dụ CS, EE"},
			{Name: "name", Label: "Tên khoa", Kind: KindText, Required: true},
		},
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListDepartments(ctx)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, d := range rows {
			out = append(out, Row{ID: id32(d.ID), Cells: []Cell{Key(d.Code), Txt(d.Name)}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		d, err := s.GetDepartment(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		return Values{"code": d.Code, "name": d.Name}, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateDepartmentParams{Code: p.Text("code"), Name: p.Text("name")}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateDepartment(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateDepartmentParams{ID: n, Code: p.Text("code"), Name: p.Text("name")}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateDepartment(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteDepartment(ctx, n))
	}
	return r
}

// --- ngành ---------------------------------------------------------------------

func majors(s Store) *Resource {
	r := &Resource{
		Slug:   "majors",
		Title:  "ngành",
		Plural: "Ngành",
		Note:   "Mỗi ngành có một chương trình đào tạo: kỳ nào học môn nào.",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Tên"},
			{Title: "Môn trong CTĐT", Num: true},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã ngành", Kind: KindText, Required: true, Hint: "ví dụ SE, IT"},
			{Name: "name", Label: "Tên ngành", Kind: KindText, Required: true},
		},
		Related: []Related{{
			Label: "Chương trình đào tạo",
			Path:  "/catalog/majors/{id}/curriculum",
			Note:  "kỳ nào học môn nào — lớp-môn của học kỳ sinh ra từ đây",
		}},
		DeleteNote: "Xoá ngành sẽ xoá luôn chương trình đào tạo của ngành.",
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListMajors(ctx)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, m := range rows {
			out = append(out, Row{ID: id32(m.ID), Cells: []Cell{
				Key(m.Code), Txt(m.Name), NumOrDash(m.CurriculumItems),
			}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		m, err := s.GetMajor(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		return Values{"code": m.Code, "name": m.Name}, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateMajorParams{Code: p.Text("code"), Name: p.Text("name")}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateMajor(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateMajorParams{ID: n, Code: p.Text("code"), Name: p.Text("name")}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateMajor(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteMajor(ctx, n))
	}
	return r
}

// --- môn học -------------------------------------------------------------------

func subjects(s Store) *Resource {
	r := &Resource{
		Slug:   "subjects",
		Title:  "môn học",
		Plural: "Môn học",
		Note: "Số tín chỉ quyết định lịch học qua bảng quy đổi: 1 TC = 15 tiết, " +
			"Go tính sẵn tổng tiết và số buổi rồi đưa vào snapshot.",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Tên"},
			{Title: "TC", Num: true},
			{Title: "Lịch học"},
			{Title: "Loại phòng"},
			{Title: "Khoa"},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã môn", Kind: KindText, Required: true},
			{Name: "name", Label: "Tên môn", Kind: KindText, Required: true},
			{Name: "credits", Label: "Số tín chỉ", Kind: KindSelect, Required: true, Options: "credits",
				Hint: "lấy từ bảng quy đổi tín chỉ"},
			{Name: "room_type", Label: "Loại phòng", Kind: KindSelect, Required: true, Options: "room_types",
				Hint: "ràng buộc cứng H4: môn chỉ học được ở đúng loại phòng"},
			{Name: "department_id", Label: "Khoa", Kind: KindSelect, Required: true, Options: "departments"},
		},
		DeleteNote: "Xoá môn sẽ xoá luôn danh sách giảng viên dạy được môn này.",
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListSubjects(ctx, nil)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, sub := range rows {
			schedule := fmt.Sprintf("%d buổi × %d tiết", sub.SessionsPerWeek, sub.PeriodsPerSession)
			out = append(out, Row{ID: id32(sub.ID), Cells: []Cell{
				Key(sub.Code), Txt(sub.Name), Num(sub.Credits), Txt(schedule),
				Txt(sub.RoomTypeName), Txt(sub.DepartmentCode),
			}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		sub, err := s.GetSubject(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		v := Values{"code": sub.Code, "name": sub.Name, "room_type": sub.RoomType}
		v.Set("credits", sub.Credits)
		v.Set("department_id", sub.DepartmentID)
		return v, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateSubjectParams{
			Code:         p.Text("code"),
			Name:         p.Text("name"),
			Credits:      p.Int16("credits"),
			RoomType:     p.Text("room_type"),
			DepartmentID: p.Int32("department_id"),
		}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateSubject(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateSubjectParams{
			ID:           n,
			Code:         p.Text("code"),
			Name:         p.Text("name"),
			Credits:      p.Int16("credits"),
			RoomType:     p.Text("room_type"),
			DepartmentID: p.Int32("department_id"),
		}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateSubject(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteSubject(ctx, n))
	}
	return r
}

// --- phòng ---------------------------------------------------------------------

func rooms(s Store) *Resource {
	r := &Resource{
		Slug:   "rooms",
		Title:  "phòng",
		Plural: "Phòng học",
		Note:   "Sức chứa phải đủ cho sĩ số lớp-môn (H6) và loại phòng phải khớp môn (H4).",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Loại"},
			{Title: "Sức chứa", Num: true},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã phòng", Kind: KindText, Required: true, Hint: "ví dụ A101"},
			{Name: "room_type", Label: "Loại phòng", Kind: KindSelect, Required: true, Options: "room_types"},
			{Name: "capacity", Label: "Sức chứa", Kind: KindInt, Required: true, Min: "1", Hint: "số sinh viên"},
		},
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListRoomsCatalog(ctx)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, rm := range rows {
			out = append(out, Row{ID: id32(rm.ID), Cells: []Cell{
				Key(rm.Code), Txt(rm.RoomTypeName), Num(rm.Capacity),
			}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		rm, err := s.GetRoom(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		v := Values{"code": rm.Code, "room_type": rm.RoomType}
		v.Set("capacity", rm.Capacity)
		return v, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateRoomParams{
			Code:     p.Text("code"),
			RoomType: p.Text("room_type"),
			Capacity: p.Int32("capacity"),
		}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateRoom(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateRoomParams{
			ID:       n,
			Code:     p.Text("code"),
			RoomType: p.Text("room_type"),
			Capacity: p.Int32("capacity"),
		}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateRoom(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteRoom(ctx, n))
	}
	return r
}

// --- giảng viên ----------------------------------------------------------------

func lecturers(s Store) *Resource {
	r := &Resource{
		Slug:   "lecturers",
		Title:  "giảng viên",
		Plural: "Giảng viên",
		Note: "Hai thứ quan trọng nhất của giảng viên nằm ở hai màn hình riêng: môn dạy được " +
			"(miền giá trị gen giảng viên, H7) và khung giờ bận / ưu tiên (H5 và S5).",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Tên"},
			{Title: "Khoa"},
			{Title: "Tải tối đa", Num: true},
			{Title: "Môn dạy được", Num: true},
			{Title: "Khung giờ", Num: true},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã giảng viên", Kind: KindText, Required: true},
			{Name: "name", Label: "Tên giảng viên", Kind: KindText, Required: true},
			{Name: "department_id", Label: "Khoa", Kind: KindSelect, Required: true, Options: "departments"},
			{Name: "max_periods_per_week", Label: "Tải tối đa mỗi tuần", Kind: KindInt, Required: true,
				Min: "1", Max: "72", Hint: "số tiết; vượt là vi phạm mềm S8"},
		},
		Related: []Related{
			{Label: "Môn dạy được", Path: "/catalog/lecturers/{id}/subjects",
				Note: "H7: GA chỉ được phân công giảng viên dạy được môn đó"},
			{Label: "Khung giờ bận / ưu tiên", Path: "/catalog/lecturers/{id}/slots",
				Note: "H5: không xếp vào giờ bận. S5: ưu tiên xếp vào giờ mong muốn"},
		},
		DeleteNote: "Xoá giảng viên sẽ xoá luôn môn dạy được và khung giờ của giảng viên.",
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListLecturers(ctx, nil)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, l := range rows {
			out = append(out, Row{ID: id32(l.ID), Cells: []Cell{
				Key(l.Code), Txt(l.Name), Txt(l.DepartmentCode),
				Num(l.MaxPeriodsPerWeek), NumOrDash(l.Subjects), NumOrDash(l.Slots),
			}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		l, err := s.GetLecturer(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		v := Values{"code": l.Code, "name": l.Name}
		v.Set("department_id", l.DepartmentID)
		v.Set("max_periods_per_week", l.MaxPeriodsPerWeek)
		return v, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateLecturerParams{
			Code:              p.Text("code"),
			Name:              p.Text("name"),
			DepartmentID:      p.Int32("department_id"),
			MaxPeriodsPerWeek: p.Int16("max_periods_per_week"),
		}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateLecturer(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateLecturerParams{
			ID:                n,
			Code:              p.Text("code"),
			Name:              p.Text("name"),
			DepartmentID:      p.Int32("department_id"),
			MaxPeriodsPerWeek: p.Int16("max_periods_per_week"),
		}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateLecturer(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteLecturer(ctx, n))
	}
	return r
}

// --- lớp -----------------------------------------------------------------------

func classes(s Store) *Resource {
	r := &Resource{
		Slug:   "classes",
		Title:  "lớp",
		Plural: "Lớp",
		Note: "Sĩ số không nhập tay: nó là số sinh viên của lớp (migration 000004 bỏ cột size " +
			"để chỉ có một nguồn sự thật).",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Ngành"},
			{Title: "Sĩ số", Num: true},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã lớp", Kind: KindText, Required: true, Hint: "ví dụ SE-K2-01"},
			{Name: "major_id", Label: "Ngành", Kind: KindSelect, Required: true, Options: "majors"},
		},
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListStudentClasses(ctx)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, c := range rows {
			out = append(out, Row{ID: id32(c.ID), Cells: []Cell{
				Key(c.Code), Txt(c.MajorCode), NumOrDash(c.Students),
			}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		c, err := s.GetStudentClass(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		v := Values{"code": c.Code}
		v.Set("major_id", c.MajorID)
		return v, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateStudentClassParams{Code: p.Text("code"), MajorID: p.Int32("major_id")}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateStudentClass(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateStudentClassParams{ID: n, Code: p.Text("code"), MajorID: p.Int32("major_id")}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateStudentClass(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteStudentClass(ctx, n))
	}
	return r
}

// --- sinh viên -----------------------------------------------------------------

func students(s Store) *Resource {
	r := &Resource{
		Slug:   "students",
		Title:  "sinh viên",
		Plural: "Sinh viên",
		Note: "Sinh viên học toàn bộ lớp-môn của lớp mình; phần học thêm ở lớp khác khai riêng " +
			"và là đầu vào của ràng buộc cứng H10 (không trùng lịch theo sinh viên).",
		Paged: true,
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Tên"},
			{Title: "Lớp"},
			{Title: "Học thêm", Num: true},
		},
		Fields: []Field{
			{Name: "code", Label: "Mã sinh viên", Kind: KindText, Required: true},
			{Name: "name", Label: "Họ tên", Kind: KindText, Required: true},
			{Name: "class_id", Label: "Lớp", Kind: KindSelect, Required: true, Options: "classes"},
		},
		Related: []Related{{
			Label: "Lớp-môn học thêm",
			Path:  "/catalog/students/{id}/extras",
			Note:  "học lại hoặc học ghép ở lớp khác — H10 chống trùng lịch theo từng sinh viên",
		}},
		DeleteNote: "Xoá sinh viên sẽ xoá luôn các lớp-môn học thêm của sinh viên.",
	}
	r.List = func(ctx context.Context, q ListQuery) (Page, error) {
		var search *string
		if q.Search != "" {
			search = &q.Search
		}
		total, err := s.CountStudents(ctx, store.CountStudentsParams{Q: search})
		if err != nil {
			return Page{}, err
		}
		rows, err := s.ListStudents(ctx, store.ListStudentsParams{
			Q:   search,
			Lim: int32(q.PerPage),
			Off: int32((q.Page - 1) * q.PerPage),
		})
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, st := range rows {
			out = append(out, Row{ID: id32(st.ID), Cells: []Cell{
				Key(st.Code), Txt(st.Name), Txt(st.ClassCode), NumOrDash(st.Extras),
			}})
		}
		return Page{Rows: out, Total: int(total), Page: q.Page, PerPage: q.PerPage}, nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := parseID(id)
		if err != nil {
			return nil, ErrNotFound
		}
		st, err := s.GetStudent(ctx, n)
		if err != nil {
			return nil, notFound(err)
		}
		v := Values{"code": st.Code, "name": st.Name}
		v.Set("class_id", st.ClassID)
		return v, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateStudentParams{
			Code:    p.Text("code"),
			Name:    p.Text("name"),
			ClassID: p.Int32("class_id"),
		}
		if err := p.Err(); err != nil {
			return "", err
		}
		newID, err := s.CreateStudent(ctx, arg)
		return id32(newID), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateStudentParams{
			ID:      n,
			Code:    p.Text("code"),
			Name:    p.Text("name"),
			ClassID: p.Int32("class_id"),
		}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateStudent(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := parseID(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteStudent(ctx, n))
	}
	return r
}

// --- bảng quy đổi tín chỉ ------------------------------------------------------

func creditRules(s Store) *Resource {
	r := &Resource{
		Slug:   "credit-rules",
		Title:  "dòng quy đổi",
		Plural: "Quy đổi tín chỉ",
		Note: "1 TC = 15 tiết. Bảng này quyết định lịch học của **mọi** môn, nên sửa xong phải " +
			"tạo lần chạy mới; lần chạy cũ không đổi vì input_snapshot đã đóng băng.",
		Columns: []Column{
			{Title: "TC", Num: true},
			{Title: "Tiết / buổi", Num: true},
			{Title: "Buổi / tuần", Num: true},
			{Title: "Tổng tiết", Num: true},
			{Title: "Tổng buổi", Num: true},
			{Title: "Số tuần", Num: true},
			{Title: "Môn đang dùng", Num: true},
		},
		Fields: []Field{
			{Name: "credits", Label: "Số tín chỉ", Kind: KindInt, Required: true, Min: "1", Max: "5",
				FixedOnCreate: true, Hint: "khoá chính của bảng, không sửa được sau khi tạo"},
			{Name: "periods_per_session", Label: "Số tiết mỗi buổi", Kind: KindInt, Required: true,
				Min: "2", Max: "5", Hint: "môn từ 4 TC phải từ 3 tiết"},
			{Name: "sessions_per_week", Label: "Số buổi mỗi tuần", Kind: KindInt, Required: true,
				Min: "1", Max: "6", Hint: "phải học hết trong 15 tuần"},
		},
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListCreditRules(ctx)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, cr := range rows {
			out = append(out, Row{ID: strconv.Itoa(int(cr.Credits)), Cells: []Cell{
				Num(cr.Credits), Num(cr.PeriodsPerSession), Num(cr.SessionsPerWeek),
				Num(cr.TotalPeriods), Num(cr.TotalSessions), Num(cr.Weeks), NumOrDash(cr.Subjects),
			}})
		}
		return all(out), nil
	}
	r.Get = func(ctx context.Context, id string) (Values, error) {
		n, err := strconv.Atoi(id)
		if err != nil {
			return nil, ErrNotFound
		}
		cr, err := s.GetCreditRule(ctx, int16(n))
		if err != nil {
			return nil, notFound(err)
		}
		v := Values{}
		v.Set("credits", cr.Credits)
		v.Set("periods_per_session", cr.PeriodsPerSession)
		v.Set("sessions_per_week", cr.SessionsPerWeek)
		return v, nil
	}
	r.Create = func(ctx context.Context, v Values) (string, error) {
		p := NewParser(r, v)
		arg := store.CreateCreditRuleParams{
			Credits:           p.Int16("credits"),
			PeriodsPerSession: p.Int16("periods_per_session"),
			SessionsPerWeek:   p.Int16("sessions_per_week"),
		}
		if err := p.Err(); err != nil {
			return "", err
		}
		credits, err := s.CreateCreditRule(ctx, arg)
		return strconv.Itoa(int(credits)), err
	}
	r.Update = func(ctx context.Context, id string, v Values) error {
		n, err := strconv.Atoi(id)
		if err != nil {
			return ErrNotFound
		}
		p := NewParser(r, v)
		arg := store.UpdateCreditRuleParams{
			Credits:           int16(n),
			PeriodsPerSession: p.Int16("periods_per_session"),
			SessionsPerWeek:   p.Int16("sessions_per_week"),
		}
		if err := p.Err(); err != nil {
			return err
		}
		return affected(s.UpdateCreditRule(ctx, arg))
	}
	r.Remove = func(ctx context.Context, id string) error {
		n, err := strconv.Atoi(id)
		if err != nil {
			return ErrNotFound
		}
		return affected(s.DeleteCreditRule(ctx, int16(n)))
	}
	return r
}

// --- loại phòng (chỉ xem) ------------------------------------------------------

func roomTypes(s Store) *Resource {
	r := &Resource{
		Slug:     "room-types",
		Title:    "loại phòng",
		Plural:   "Loại phòng",
		ReadOnly: true,
		Note: "Chỉ xem: ba mã THEORY / LAB / STUDIO mang ngữ nghĩa và được seed sẵn trong " +
			"migration, thêm mã mới thì bộ sinh dữ liệu và ràng buộc H4 không biết dùng làm gì.",
		Columns: []Column{
			{Title: "Mã"},
			{Title: "Tên"},
			{Title: "Số phòng", Num: true},
			{Title: "Số môn cần", Num: true},
		},
	}
	r.List = func(ctx context.Context, _ ListQuery) (Page, error) {
		rows, err := s.ListRoomTypes(ctx)
		if err != nil {
			return Page{}, err
		}
		out := make([]Row, 0, len(rows))
		for _, rt := range rows {
			out = append(out, Row{ID: rt.Code, Cells: []Cell{
				Key(rt.Code), Txt(rt.Name), NumOrDash(rt.Rooms), NumOrDash(rt.Subjects),
			}})
		}
		return all(out), nil
	}
	return r
}

// --- dùng chung ----------------------------------------------------------------

func id32(n int32) string { return strconv.Itoa(int(n)) }

// all gói danh sách đã lấy hết thành một "trang" duy nhất.
func all(rows []Row) Page {
	return Page{Rows: rows, Total: len(rows), Page: 1, PerPage: len(rows)}
}

// notFound đổi pgx.ErrNoRows thành ErrNotFound để handler trả 404; lỗi khác giữ nguyên.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
