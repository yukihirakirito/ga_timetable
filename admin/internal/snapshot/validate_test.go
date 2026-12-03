package snapshot_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
)

// Các test này không cần database: đọc snapshot mẫu trong repo rồi bẻ từng chỗ một.

func validator(t *testing.T) (*snapshot.Validator, string) {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("gốc repo: %v", err)
	}
	v, err := snapshot.NewValidator(snapshot.SchemaPath(root))
	if err != nil {
		t.Fatalf("NewValidator: %v", err)
	}
	return v, root
}

func tiny(t *testing.T, root string) *snapshot.Snapshot {
	t.Helper()
	return readSnapshot(t, filepath.Join(root, "contracts", "examples", "input_snapshot.tiny.json"))
}

// Hai snapshot mẫu đang dùng thật phải hợp lệ, nếu không là bản Go lệch bản Python.
func TestSnapshotMauTrongRepoHopLe(t *testing.T) {
	v, root := validator(t)
	for _, name := range []string{
		filepath.Join("contracts", "examples", "input_snapshot.tiny.json"),
		filepath.Join("db", "seeds", "small.snapshot.json"),
		filepath.Join("db", "seeds", "medium.snapshot.json"),
		filepath.Join("db", "seeds", "large.snapshot.json"),
	} {
		t.Run(name, func(t *testing.T) {
			s := readSnapshot(t, filepath.Join(root, name))
			if errs := v.Validate(s); len(errs) > 0 {
				t.Fatalf("%d lỗi:\n  %s", len(errs), joinFirst(errs, 10))
			}
		})
	}
}

func TestSchemaBatCauTrucSai(t *testing.T) {
	v, root := validator(t)
	cases := []struct {
		name string
		bend func(*snapshot.Snapshot)
		want string
	}{
		{"sai schema_version", func(s *snapshot.Snapshot) { s.SchemaVersion = "1.0" }, "schema"},
		{"buổi dài 9 tiết", func(s *snapshot.Snapshot) { s.Sections[0].PeriodsPerSession = 9 }, "schema"},
		{"sĩ số lớp bằng 0", func(s *snapshot.Snapshot) { s.Classes[0].Size = 0 }, "schema"},
		{"thiếu phòng", func(s *snapshot.Snapshot) { s.Rooms = nil }, "schema"},
		{"ngày lễ sai định dạng", func(s *snapshot.Snapshot) { s.Semester.Holidays[0].Date = "01/01/2027" }, "schema"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := tiny(t, root)
			c.bend(s)
			errs := v.Validate(s)
			if len(errs) == 0 {
				t.Fatal("muốn có lỗi")
			}
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Errorf("lỗi không chứa %q: %v", c.want, errs)
			}
		})
	}
}

func TestKiemTraCheoBatLoiNguNghia(t *testing.T) {
	v, root := validator(t)
	cases := []struct {
		name string
		bend func(*snapshot.Snapshot)
		want string
	}{
		{"học kỳ không bắt đầu Thứ 2", func(s *snapshot.Snapshot) {
			s.Semester.StartDate = "2026-09-08"
		}, "start_date phải là Thứ 2"},

		{"học kỳ quá ngắn", func(s *snapshot.Snapshot) {
			s.Semester.EndDate = "2026-10-01"
		}, "end_date phải >="},

		{"ngày lễ ngoài học kỳ", func(s *snapshot.Snapshot) {
			s.Semester.Holidays[0].Date = "2027-06-01"
		}, "nằm ngoài học kỳ"},

		{"hai ca chồng nhau", func(s *snapshot.Snapshot) {
			s.TimeGrid.Shifts[1].FirstPeriod = 5
		}, "chồng ca"},

		{"trùng id phòng", func(s *snapshot.Snapshot) {
			s.Rooms[1].ID = s.Rooms[0].ID
		}, "trùng id"},

		{"trùng code lớp", func(s *snapshot.Snapshot) {
			s.Classes[1].Code = s.Classes[0].Code
		}, "trùng code"},

		{"giảng viên dạy môn không tồn tại", func(s *snapshot.Snapshot) {
			s.Lecturers[0].SubjectIDs = []int{999}
		}, "subject_id 999 không tồn tại"},

		{"khung giờ ngược", func(s *snapshot.Snapshot) {
			s.Lecturers[0].Unavailable[0].PeriodFrom = 9
			s.Lecturers[0].Unavailable[0].PeriodTo = 2
		}, "period_from > period_to"},

		{"total_periods không khớp tín chỉ", func(s *snapshot.Snapshot) {
			s.Sections[0].TotalPeriods = 31
		}, "total_periods"},

		{"total_sessions sai", func(s *snapshot.Snapshot) {
			s.Sections[0].TotalSessions = 3
		}, "total_sessions phải"},

		{"lớp học một môn hai lần", func(s *snapshot.Snapshot) {
			s.Sections[1].SubjectID = s.Sections[0].SubjectID
		}, "hai lần"},

		{"không giảng viên nào dạy được", func(s *snapshot.Snapshot) {
			for i := range s.Lecturers {
				s.Lecturers[i].SubjectIDs = []int{s.Sections[0].SubjectID}
			}
		}, "không giảng viên nào dạy được"},

		{"không phòng nào chứa nổi", func(s *snapshot.Snapshot) {
			for i := range s.Rooms {
				s.Rooms[i].Capacity = 1
			}
		}, "không có phòng"},

		{"học quá số tuần (H9)", func(s *snapshot.Snapshot) {
			s.Semester.StudyWeeks = 2
		}, "tuần học (H9)"},

		{"sĩ số lớp-môn không khớp", func(s *snapshot.Snapshot) {
			s.Sections[0].Size = s.Sections[0].Size + 7
		}, "SV học thêm"},

		{"học thêm lớp-môn của chính lớp mình", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Sections[0].ClassID, ExtraSectionIDs: []int{s.Sections[0].ID}, Students: 1},
			}
		}, "thuộc chính lớp của nhóm"},

		{"học thêm môn lớp đang học", func(s *snapshot.Snapshot) {
			// section[3] thuộc lớp khác nhưng cùng môn mà lớp của nhóm đang học
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Sections[0].ClassID, ExtraSectionIDs: []int{s.Sections[3].ID}, Students: 1},
			}
		}, "mà lớp đang học"},

		{"hai nhóm trùng nhau", func(s *snapshot.Snapshot) {
			g := snapshot.StudentGroup{ClassID: s.Sections[0].ClassID, ExtraSectionIDs: []int{s.Sections[3].ID}, Students: 1}
			s.StudentGroups = []snapshot.StudentGroup{g, g}
		}, "phải gộp lại"},

		{"số SV học thêm vượt sĩ số lớp", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Classes[0].ID, ExtraSectionIDs: []int{s.Sections[3].ID}, Students: s.Classes[0].Size + 1},
			}
		}, "> sĩ số lớp"},

		{"nhóm trỏ tới lớp không tồn tại", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: 999, ExtraSectionIDs: []int{s.Sections[0].ID}, Students: 1},
			}
		}, "class_id 999 không tồn tại"},

		{"nhóm trỏ tới lớp-môn không tồn tại", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Classes[0].ID, ExtraSectionIDs: []int{999}, Students: 1},
			}
		}, "lớp-môn học thêm 999 không tồn tại"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := tiny(t, root)
			c.bend(s)
			errs := v.Validate(s)
			if len(errs) == 0 {
				t.Fatal("muốn có lỗi, nhưng snapshot được coi là hợp lệ")
			}
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Errorf("lỗi không chứa %q:\n  %s", c.want, joinFirst(errs, 5))
			}
		})
	}
}

// Snapshot đúng thì không được báo lỗi nào - chặn kiểu "validator bắt nhầm".
func TestKhongBaoLoiOanTrenSnapshotDung(t *testing.T) {
	v, root := validator(t)
	s := tiny(t, root)
	if errs := snapshot.SemanticErrors(s); len(errs) > 0 {
		t.Fatalf("kiểm tra chéo báo oan %d lỗi: %v", len(errs), errs)
	}
	if errs := v.Validate(s); len(errs) > 0 {
		t.Fatalf("báo oan %d lỗi: %v", len(errs), errs)
	}
}

// JSON sinh ra phải đọc lại được thành đúng cấu trúc cũ (vòng JSON khép kín).
func TestSnapshotDiQuaJSONKhongDoi(t *testing.T) {
	_, root := validator(t)
	s := tiny(t, root)
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var back snapshot.Snapshot
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	again, err := json.Marshal(&back)
	if err != nil {
		t.Fatalf("Marshal lần 2: %v", err)
	}
	if string(raw) != string(again) {
		t.Error("JSON không ổn định qua một vòng mã hoá/giải mã")
	}
}

func TestNewValidatorBaoLoiKhiThieuSchema(t *testing.T) {
	if _, err := snapshot.NewValidator(filepath.Join(os.TempDir(), "khong-co-file-nay.json")); err == nil {
		t.Fatal("muốn có lỗi khi thiếu file schema")
	}
}
