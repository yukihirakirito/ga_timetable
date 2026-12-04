package dashboard

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// fakeStore stands in for the database in unit tests.
type fakeStore struct {
	counts    store.DashboardCountsRow
	semesters []store.Semester
	runs      []store.ListRecentRunsRow
	err       error
}

func (f fakeStore) DashboardCounts(context.Context) (store.DashboardCountsRow, error) {
	return f.counts, f.err
}

func (f fakeStore) ListSemesters(context.Context) ([]store.Semester, error) {
	return f.semesters, f.err
}

func (f fakeStore) ListRecentRuns(_ context.Context, limit int32) ([]store.ListRecentRunsRow, error) {
	if f.err != nil {
		return nil, f.err
	}
	if int(limit) < len(f.runs) {
		return f.runs[:limit], nil
	}
	return f.runs, nil
}

func TestOverviewCards(t *testing.T) {
	s := NewService(fakeStore{counts: store.DashboardCountsRow{
		Semesters: 1, Classes: 11, Sections: 64, Lecturers: 23, Rooms: 8, Students: 350, Runs: 2,
	}})

	out, err := s.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if len(out.Cards) != 7 {
		t.Fatalf("got %d cards, want 7", len(out.Cards))
	}
	want := []struct {
		label string
		value int64
	}{{"Học kỳ", 1}, {"Lớp", 11}, {"Lớp-môn", 64}, {"Giảng viên", 23}, {"Phòng", 8}, {"Sinh viên", 350}, {"Lần chạy", 2}}
	for i, w := range want {
		if out.Cards[i].Label != w.label || out.Cards[i].Value != w.value {
			t.Errorf("card %d = %q/%d, want %q/%d", i, out.Cards[i].Label, out.Cards[i].Value, w.label, w.value)
		}
	}
}

func TestOverviewShowsNullAsDash(t *testing.T) {
	now := time.Now()
	s := NewService(fakeStore{runs: []store.ListRecentRunsRow{
		{ID: 7, Status: "PENDING", CreatedAt: now}, // not started: fitness and finished_at are NULL
		{ID: 8, Status: "DONE", CreatedAt: now, BestFitness: ptr(1198.1), HardViolations: ptr(int32(0))},
	}})

	out, err := s.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if out.Runs[0].Fitness != "—" || out.Runs[0].HardViolations != "—" {
		t.Errorf("PENDING run: fitness=%q hard=%q, want both —", out.Runs[0].Fitness, out.Runs[0].HardViolations)
	}
	if !out.Runs[0].FinishedAt.IsZero() {
		t.Error("PENDING run has a FinishedAt")
	}
	if out.Runs[1].Fitness != "1198.1" || out.Runs[1].HardViolations != "0" {
		t.Errorf("DONE run: fitness=%q hard=%q", out.Runs[1].Fitness, out.Runs[1].HardViolations)
	}
}

func TestOverviewStoreError(t *testing.T) {
	s := NewService(fakeStore{err: errors.New("connection lost")})
	if _, err := s.Overview(context.Background()); err == nil {
		t.Fatal("want an error when the store fails")
	}
}

func ptr[T any](v T) *T { return &v }

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
