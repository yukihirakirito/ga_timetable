package snapshot_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
)

// Mốc nghiệm thu của G2: snapshot do Go dựng từ DB phải trùng với db/seeds/large.snapshot.json -
// file mà solver Python đang chạy hằng ngày. Trùng ở đây nghĩa là trùng nội dung; thứ tự phần tử
// trong mảng không tính, đúng như hợp đồng nói ("không dựa vào thứ tự, chỉ dựa vào id").
func TestSnapshotDungTuDBKhopVoiLargeSnapshot(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedLarge)
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("gốc repo: %v", err)
	}

	got, err := snapshot.Build(context.Background(), store.New(pool), 1, time.Now())
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := readSnapshot(t, filepath.Join(root, "db", "seeds", "large.snapshot.json"))

	// generated_at là thời điểm sinh ra, đương nhiên khác nhau.
	got.GeneratedAt = ""
	want.GeneratedAt = ""
	normalize(got)
	normalize(want)

	if got.SchemaVersion != want.SchemaVersion {
		t.Errorf("schema_version = %q, muốn %q", got.SchemaVersion, want.SchemaVersion)
	}
	if !reflect.DeepEqual(got.Semester, want.Semester) {
		t.Errorf("semester khác:\n got  %+v\n muốn %+v", got.Semester, want.Semester)
	}
	if !reflect.DeepEqual(got.TimeGrid, want.TimeGrid) {
		t.Errorf("time_grid khác:\n got  %+v\n muốn %+v", got.TimeGrid, want.TimeGrid)
	}
	compare(t, "rooms", got.Rooms, want.Rooms)
	compare(t, "lecturers", got.Lecturers, want.Lecturers)
	compare(t, "subjects", got.Subjects, want.Subjects)
	compare(t, "classes", got.Classes, want.Classes)
	compare(t, "sections", got.Sections, want.Sections)
	compare(t, "student_groups", got.StudentGroups, want.StudentGroups)
}

// Snapshot dựng từ DB phải tự nó hợp lệ theo chính hợp đồng dùng chung với Python.
func TestSnapshotDungTuDBHopLe(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedLarge)
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("gốc repo: %v", err)
	}
	v, err := snapshot.NewValidator(snapshot.SchemaPath(root))
	if err != nil {
		t.Fatalf("NewValidator: %v", err)
	}

	s, err := snapshot.Build(context.Background(), store.New(pool), 1, time.Now())
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if errs := v.Validate(s); len(errs) > 0 {
		t.Fatalf("snapshot không hợp lệ (%d lỗi):\n  %s", len(errs), joinFirst(errs, 10))
	}
}

func TestBuildBaoLoiKhiKhongCoHocKy(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedLarge)
	if _, err := snapshot.Build(context.Background(), store.New(pool), 9999, time.Now()); err == nil {
		t.Fatal("muốn có lỗi khi học kỳ không tồn tại")
	}
}

// --- tiện ích -----------------------------------------------------------------

func readSnapshot(t *testing.T, path string) *snapshot.Snapshot {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("đọc %s: %v", path, err)
	}
	var s snapshot.Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("đọc JSON %s: %v", path, err)
	}
	return &s
}

// normalize sắp xếp mọi mảng về cùng một thứ tự để so sánh không phụ thuộc thứ tự.
func normalize(s *snapshot.Snapshot) {
	sort.Slice(s.Semester.Holidays, func(i, j int) bool { return s.Semester.Holidays[i].Date < s.Semester.Holidays[j].Date })
	sort.Slice(s.TimeGrid.Shifts, func(i, j int) bool { return s.TimeGrid.Shifts[i].FirstPeriod < s.TimeGrid.Shifts[j].FirstPeriod })
	sort.Slice(s.Rooms, func(i, j int) bool { return s.Rooms[i].ID < s.Rooms[j].ID })
	sort.Slice(s.Subjects, func(i, j int) bool { return s.Subjects[i].ID < s.Subjects[j].ID })
	sort.Slice(s.Classes, func(i, j int) bool { return s.Classes[i].ID < s.Classes[j].ID })
	sort.Slice(s.Sections, func(i, j int) bool { return s.Sections[i].ID < s.Sections[j].ID })
	sort.Slice(s.Lecturers, func(i, j int) bool { return s.Lecturers[i].ID < s.Lecturers[j].ID })
	for i := range s.Lecturers {
		l := &s.Lecturers[i]
		sort.Ints(l.SubjectIDs)
		sortRanges(l.Unavailable)
		sortRanges(l.Preferred)
	}
	for i := range s.StudentGroups {
		sort.Ints(s.StudentGroups[i].ExtraSectionIDs)
	}
	sort.Slice(s.StudentGroups, func(i, j int) bool {
		a, b := s.StudentGroups[i], s.StudentGroups[j]
		if a.ClassID != b.ClassID {
			return a.ClassID < b.ClassID
		}
		for k := 0; k < len(a.ExtraSectionIDs) && k < len(b.ExtraSectionIDs); k++ {
			if a.ExtraSectionIDs[k] != b.ExtraSectionIDs[k] {
				return a.ExtraSectionIDs[k] < b.ExtraSectionIDs[k]
			}
		}
		return len(a.ExtraSectionIDs) < len(b.ExtraSectionIDs)
	})
}

func sortRanges(r []snapshot.TimeRange) {
	sort.Slice(r, func(i, j int) bool {
		if r[i].Day != r[j].Day {
			return r[i].Day < r[j].Day
		}
		return r[i].PeriodFrom < r[j].PeriodFrom
	})
}

// compare báo lỗi kèm phần tử đầu tiên khác nhau, để biết ngay sai ở đâu thay vì đổ cả mảng ra màn hình.
func compare[T any](t *testing.T, name string, got, want []T) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: có %d phần tử, muốn %d", name, len(got), len(want))
		return
	}
	diffs := 0
	for i := range got {
		if !reflect.DeepEqual(got[i], want[i]) {
			if diffs < 3 {
				t.Errorf("%s[%d] khác:\n got  %+v\n muốn %+v", name, i, got[i], want[i])
			}
			diffs++
		}
	}
	if diffs > 3 {
		t.Errorf("%s: tổng cộng %d phần tử khác nhau", name, diffs)
	}
}

func joinFirst(items []string, n int) string {
	if len(items) > n {
		items = items[:n]
	}
	out := ""
	for i, s := range items {
		if i > 0 {
			out += "\n  "
		}
		out += s
	}
	return out
}
