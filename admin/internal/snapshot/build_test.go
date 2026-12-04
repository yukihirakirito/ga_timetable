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

// The snapshot built from the database must match db/seeds/large.snapshot.json, the file the
// solver is tested against. Array order does not count: the contract identifies items by id only.
func TestBuildMatchesLargeSnapshot(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedLarge)
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}

	got, err := snapshot.Build(context.Background(), store.New(pool), 1, time.Now())
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := readSnapshot(t, filepath.Join(root, "db", "seeds", "large.snapshot.json"))

	// generated_at differs by nature.
	got.GeneratedAt = ""
	want.GeneratedAt = ""
	normalize(got)
	normalize(want)

	if got.SchemaVersion != want.SchemaVersion {
		t.Errorf("schema_version = %q, want %q", got.SchemaVersion, want.SchemaVersion)
	}
	if !reflect.DeepEqual(got.Semester, want.Semester) {
		t.Errorf("semester differs:\n got  %+v\n want %+v", got.Semester, want.Semester)
	}
	if !reflect.DeepEqual(got.TimeGrid, want.TimeGrid) {
		t.Errorf("time_grid differs:\n got  %+v\n want %+v", got.TimeGrid, want.TimeGrid)
	}
	compare(t, "rooms", got.Rooms, want.Rooms)
	compare(t, "lecturers", got.Lecturers, want.Lecturers)
	compare(t, "subjects", got.Subjects, want.Subjects)
	compare(t, "classes", got.Classes, want.Classes)
	compare(t, "sections", got.Sections, want.Sections)
	compare(t, "student_groups", got.StudentGroups, want.StudentGroups)
}

// A snapshot built from the database must pass the contract shared with the solver.
func TestBuiltSnapshotIsValid(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedLarge)
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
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
		t.Fatalf("snapshot is invalid (%d errors):\n  %s", len(errs), joinFirst(errs, 10))
	}
}

func TestBuildMissingSemester(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedLarge)
	if _, err := snapshot.Build(context.Background(), store.New(pool), 9999, time.Now()); err == nil {
		t.Fatal("want an error for a missing semester")
	}
}

func readSnapshot(t *testing.T, path string) *snapshot.Snapshot {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s snapshot.Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return &s
}

// normalize sorts every array so comparisons ignore order.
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

// compare reports the first differing elements rather than dumping whole arrays.
func compare[T any](t *testing.T, name string, got, want []T) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: got %d items, want %d", name, len(got), len(want))
		return
	}
	diffs := 0
	for i := range got {
		if !reflect.DeepEqual(got[i], want[i]) {
			if diffs < 3 {
				t.Errorf("%s[%d] differs:\n got  %+v\n want %+v", name, i, got[i], want[i])
			}
			diffs++
		}
	}
	if diffs > 3 {
		t.Errorf("%s: %d items differ in total", name, diffs)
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
