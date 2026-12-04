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

func validator(t *testing.T) (*snapshot.Validator, string) {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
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

// The snapshots in the repo are valid for the Python validator, so they must be valid here too.
func TestRepoSnapshotsAreValid(t *testing.T) {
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
				t.Fatalf("%d errors:\n  %s", len(errs), joinFirst(errs, 10))
			}
		})
	}
}

func TestSchemaErrors(t *testing.T) {
	v, root := validator(t)
	cases := []struct {
		name string
		bend func(*snapshot.Snapshot)
		want string
	}{
		{"wrong schema_version", func(s *snapshot.Snapshot) { s.SchemaVersion = "1.0" }, "schema"},
		{"9-period session", func(s *snapshot.Snapshot) { s.Sections[0].PeriodsPerSession = 9 }, "schema"},
		{"empty class", func(s *snapshot.Snapshot) { s.Classes[0].Size = 0 }, "schema"},
		{"no rooms", func(s *snapshot.Snapshot) { s.Rooms = nil }, "schema"},
		{"bad holiday date format", func(s *snapshot.Snapshot) { s.Semester.Holidays[0].Date = "01/01/2027" }, "schema"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := tiny(t, root)
			c.bend(s)
			errs := v.Validate(s)
			if len(errs) == 0 {
				t.Fatal("want an error")
			}
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Errorf("errors do not mention %q: %v", c.want, errs)
			}
		})
	}
}

func TestSemanticErrors(t *testing.T) {
	v, root := validator(t)
	cases := []struct {
		name string
		bend func(*snapshot.Snapshot)
		want string
	}{
		{"semester not starting on Monday", func(s *snapshot.Snapshot) {
			s.Semester.StartDate = "2026-09-08"
		}, "start_date phải là Thứ 2"},

		{"semester too short", func(s *snapshot.Snapshot) {
			s.Semester.EndDate = "2026-10-01"
		}, "end_date phải >="},

		{"holiday outside semester", func(s *snapshot.Snapshot) {
			s.Semester.Holidays[0].Date = "2027-06-01"
		}, "nằm ngoài học kỳ"},

		{"overlapping shifts", func(s *snapshot.Snapshot) {
			s.TimeGrid.Shifts[1].FirstPeriod = 5
		}, "chồng ca"},

		{"duplicate room id", func(s *snapshot.Snapshot) {
			s.Rooms[1].ID = s.Rooms[0].ID
		}, "trùng id"},

		{"duplicate class code", func(s *snapshot.Snapshot) {
			s.Classes[1].Code = s.Classes[0].Code
		}, "trùng code"},

		{"lecturer teaches unknown subject", func(s *snapshot.Snapshot) {
			s.Lecturers[0].SubjectIDs = []int{999}
		}, "subject_id 999 không tồn tại"},

		{"reversed time range", func(s *snapshot.Snapshot) {
			s.Lecturers[0].Unavailable[0].PeriodFrom = 9
			s.Lecturers[0].Unavailable[0].PeriodTo = 2
		}, "period_from > period_to"},

		{"total_periods does not match credits", func(s *snapshot.Snapshot) {
			s.Sections[0].TotalPeriods = 31
		}, "total_periods"},

		{"wrong total_sessions", func(s *snapshot.Snapshot) {
			s.Sections[0].TotalSessions = 3
		}, "total_sessions phải"},

		{"class takes a subject twice", func(s *snapshot.Snapshot) {
			s.Sections[1].SubjectID = s.Sections[0].SubjectID
		}, "hai lần"},

		{"no lecturer for subject", func(s *snapshot.Snapshot) {
			for i := range s.Lecturers {
				s.Lecturers[i].SubjectIDs = []int{s.Sections[0].SubjectID}
			}
		}, "không giảng viên nào dạy được"},

		{"no room large enough", func(s *snapshot.Snapshot) {
			for i := range s.Rooms {
				s.Rooms[i].Capacity = 1
			}
		}, "không có phòng"},

		{"too many weeks (H9)", func(s *snapshot.Snapshot) {
			s.Semester.StudyWeeks = 2
		}, "tuần học (H9)"},

		{"section size mismatch", func(s *snapshot.Snapshot) {
			s.Sections[0].Size = s.Sections[0].Size + 7
		}, "SV học thêm"},

		{"extra section of own class", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Sections[0].ClassID, ExtraSectionIDs: []int{s.Sections[0].ID}, Students: 1},
			}
		}, "thuộc chính lớp của nhóm"},

		{"extra subject the class already takes", func(s *snapshot.Snapshot) {
			// section[3] belongs to another class but teaches a subject the group's class takes
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Sections[0].ClassID, ExtraSectionIDs: []int{s.Sections[3].ID}, Students: 1},
			}
		}, "mà lớp đang học"},

		{"duplicate groups", func(s *snapshot.Snapshot) {
			g := snapshot.StudentGroup{ClassID: s.Sections[0].ClassID, ExtraSectionIDs: []int{s.Sections[3].ID}, Students: 1}
			s.StudentGroups = []snapshot.StudentGroup{g, g}
		}, "phải gộp lại"},

		{"more extra students than class size", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: s.Classes[0].ID, ExtraSectionIDs: []int{s.Sections[3].ID}, Students: s.Classes[0].Size + 1},
			}
		}, "> sĩ số lớp"},

		{"group with unknown class", func(s *snapshot.Snapshot) {
			s.StudentGroups = []snapshot.StudentGroup{
				{ClassID: 999, ExtraSectionIDs: []int{s.Sections[0].ID}, Students: 1},
			}
		}, "class_id 999 không tồn tại"},

		{"group with unknown section", func(s *snapshot.Snapshot) {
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
				t.Fatal("snapshot passed, want an error")
			}
			if !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Errorf("errors do not mention %q:\n  %s", c.want, joinFirst(errs, 5))
			}
		})
	}
}

// Guards against false positives.
func TestValidSnapshotHasNoErrors(t *testing.T) {
	v, root := validator(t)
	s := tiny(t, root)
	if errs := snapshot.SemanticErrors(s); len(errs) > 0 {
		t.Fatalf("semantic checks report %d false errors: %v", len(errs), errs)
	}
	if errs := v.Validate(s); len(errs) > 0 {
		t.Fatalf("Validate reports %d false errors: %v", len(errs), errs)
	}
}

func TestSnapshotJSONRoundTrip(t *testing.T) {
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
		t.Fatalf("second Marshal: %v", err)
	}
	if string(raw) != string(again) {
		t.Error("JSON changes after a decode/encode round trip")
	}
}

func TestNewValidatorMissingSchema(t *testing.T) {
	if _, err := snapshot.NewValidator(filepath.Join(os.TempDir(), "no-such-schema.json")); err == nil {
		t.Fatal("want an error for a missing schema file")
	}
}
