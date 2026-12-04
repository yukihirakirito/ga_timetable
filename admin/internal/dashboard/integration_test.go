package dashboard_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yukihirakirito/ga_timetable/admin/internal/dashboard"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// Runs against a test database loaded with the small seed.
func TestOverviewOnRealDatabase(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedSmall)
	svc := dashboard.NewService(store.New(pool))

	out, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}

	byLabel := map[string]int64{}
	for _, c := range out.Cards {
		byLabel[c.Label] = c.Value
	}
	for _, label := range []string{"Học kỳ", "Lớp", "Lớp-môn", "Giảng viên", "Phòng", "Sinh viên"} {
		if byLabel[label] == 0 {
			t.Errorf("%s = 0, the small seed has some", label)
		}
	}
	if byLabel["Lần chạy"] != 0 {
		t.Errorf("fresh test database has %d runs, want 0", byLabel["Lần chạy"])
	}
	if len(out.Semesters) != 1 {
		t.Fatalf("got %d semesters, want 1", len(out.Semesters))
	}
	s := out.Semesters[0]
	if s.StudyWeeks != 15 || s.ExamWeeks != 3 {
		t.Errorf("semester weeks = %d study + %d exam, want 15 + 3", s.StudyWeeks, s.ExamWeeks)
	}
	if !s.EndDate.After(s.StartDate) {
		t.Errorf("end date %v is not after start date %v", s.EndDate, s.StartDate)
	}
	if s.PublishedRunID != nil {
		t.Errorf("published run %d before any run exists", *s.PublishedRunID)
	}
}

func TestOverviewPage(t *testing.T) {
	pool := testdb.Pool(t, testdb.SeedSmall)
	renderer, err := web.NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	mux := http.NewServeMux()
	dashboard.NewHandler(dashboard.NewService(store.New(pool)), renderer).Routes(mux)

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"Tổng quan", "Lớp-môn", "Học kỳ", "Lần chạy gần đây"} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(body, "Không đọc được dữ liệu") {
		t.Error("page shows a database error while the database is up")
	}
}
