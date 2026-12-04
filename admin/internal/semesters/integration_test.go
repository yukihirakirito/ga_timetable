package semesters_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/semesters"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// These tests go the way a browser does (HTTP form, handler, database) and read the result back
// with SQL. The small seed has one semester, Fall 2026 (id 1); every test removes the semesters
// earlier tests created, so test order does not matter.

type env struct {
	mux  *http.ServeMux
	pool *pgxpool.Pool
}

func setup(t *testing.T) env {
	t.Helper()
	pool := testdb.Pool(t, testdb.SeedSmall)
	if _, err := pool.Exec(context.Background(), `UPDATE semesters SET published_run_id = NULL WHERE id <> 1`); err != nil {
		t.Fatalf("unpublish test semesters: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM semesters WHERE id <> 1`); err != nil {
		t.Fatalf("delete test semesters: %v", err)
	}

	renderer, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	semesters.NewHandler(semesters.NewService(store.New(pool)), renderer, log).Routes(mux)
	return env{mux: mux, pool: pool}
}

func (e env) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func (e env) post(t *testing.T, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	return w
}

// create adds a semester starting on Monday 2027-01-25 through the form and returns its path.
func (e env) create(t *testing.T, name string) string {
	t.Helper()
	w := e.post(t, "/semesters", url.Values{
		"name": {name}, "start_date": {"2027-01-25"}, "end_date": {""},
		"study_weeks": {"15"}, "exam_weeks": {"3"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("create %q: status = %d, want 303. Body: %s", name, w.Code, w.Body.String())
	}
	return w.Header().Get("Location")
}

func (e env) semesterID(t *testing.T, name string) int32 {
	t.Helper()
	var id int32
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM semesters WHERE name = $1`, name).Scan(&id); err != nil {
		t.Fatalf("find semester %q: %v", name, err)
	}
	return id
}

func wantBody(t *testing.T, w *httptest.ResponseRecorder, status int, texts ...string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d. Body: %s", w.Code, status, w.Body.String())
	}
	for _, s := range texts {
		if !strings.Contains(w.Body.String(), s) {
			t.Errorf("body does not contain %q", s)
		}
	}
}

// An empty end date becomes the Saturday of the last exam week: 18 weeks minus Sunday.
func TestCreateSemesterFillsEndDate(t *testing.T) {
	e := setup(t)
	path := e.create(t, "ZZ Spring")

	var end time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT end_date FROM semesters WHERE name = 'ZZ Spring'`).Scan(&end); err != nil {
		t.Fatal(err)
	}
	if got := end.Format("2006-01-02"); got != "2027-05-29" {
		t.Errorf("end_date = %s, want 2027-05-29", got)
	}
	if end.Weekday() != time.Saturday {
		t.Errorf("end_date is a %s, want Saturday", end.Weekday())
	}

	wantBody(t, e.get(t, path), http.StatusOK, "ZZ Spring", "29/05/2027")
	wantBody(t, e.get(t, "/semesters"), http.StatusOK, "ZZ Spring", "Fall 2026")
}

func TestCreateSemesterRejectsBadInput(t *testing.T) {
	e := setup(t)
	cases := []struct {
		name string
		form url.Values
		want string
	}{
		{"empty name", url.Values{"name": {" "}, "start_date": {"2027-01-25"}, "study_weeks": {"15"}, "exam_weeks": {"3"}},
			"Chưa nhập tên học kỳ"},
		{"bad date", url.Values{"name": {"ZZ"}, "start_date": {"25/01/2027"}, "study_weeks": {"15"}, "exam_weeks": {"3"}},
			"Ngày bắt đầu không hợp lệ"},
		{"not a number", url.Values{"name": {"ZZ"}, "start_date": {"2027-01-25"}, "study_weeks": {"x"}, "exam_weeks": {"3"}},
			"Số tuần học phải là số nguyên"},
		// the rest come from CHECK and UNIQUE constraints, translated by dberr
		{"tuesday start", url.Values{"name": {"ZZ"}, "start_date": {"2027-01-26"}, "study_weeks": {"15"}, "exam_weeks": {"3"}},
			"Học kỳ phải bắt đầu vào Thứ 2"},
		{"too short", url.Values{"name": {"ZZ"}, "start_date": {"2027-01-25"}, "end_date": {"2027-03-01"}, "study_weeks": {"15"}, "exam_weeks": {"3"}},
			"Khoảng ngày của học kỳ quá ngắn"},
		{"zero study weeks", url.Values{"name": {"ZZ"}, "start_date": {"2027-01-25"}, "study_weeks": {"0"}, "exam_weeks": {"3"}},
			"Số tuần học phải lớn hơn 0"},
		{"duplicate name", url.Values{"name": {"Fall 2026"}, "start_date": {"2027-01-25"}, "study_weeks": {"15"}, "exam_weeks": {"3"}},
			"Tên học kỳ này đã có"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantBody(t, e.post(t, "/semesters", tc.form), http.StatusUnprocessableEntity, tc.want)
		})
	}

	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM semesters`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d semesters after rejected forms, want 1", n)
	}
}

func TestHolidayRules(t *testing.T) {
	e := setup(t)
	path := e.create(t, "ZZ Holidays")
	add := func(date, name string) *httptest.ResponseRecorder {
		return e.post(t, path+"/holidays", url.Values{"date": {date}, "name": {name}})
	}

	wantBody(t, add("2027-01-31", "Chủ nhật"), http.StatusUnprocessableEntity, "Chủ nhật vốn không có lịch học")
	wantBody(t, add("2027-01-22", "Trước học kỳ"), http.StatusUnprocessableEntity, "Ngày lễ phải nằm trong học kỳ")
	wantBody(t, add("2027-06-01", "Sau học kỳ"), http.StatusUnprocessableEntity, "Ngày lễ phải nằm trong học kỳ")
	wantBody(t, add("2027-02-05", " "), http.StatusUnprocessableEntity, "Chưa nhập tên ngày lễ")
	wantBody(t, add("2027-02-05", "T\xeat"), http.StatusUnprocessableEntity, "không phải UTF-8") // Latin-1 "Têt"

	if w := add("2027-02-05", "Tết"); w.Code != http.StatusSeeOther {
		t.Fatalf("add holiday: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	wantBody(t, add("2027-02-05", "Tết lần nữa"), http.StatusUnprocessableEntity, "Ngày lễ này đã có trong học kỳ")

	// 2027-02-05 is the Friday of the second week.
	wantBody(t, e.get(t, path), http.StatusOK, "Thứ 6, 05/02/2027", "Tết", "tuần 2")

	if w := e.post(t, path+"/holidays/remove", url.Values{"date": {"2027-02-05"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("remove holiday: status = %d, want 303", w.Code)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM semester_holidays WHERE semester_id = $1`, e.semesterID(t, "ZZ Holidays")).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d holidays after removing the only one, want 0", n)
	}
}

// Moving the dates past a holiday is refused and names the holiday; nothing is saved.
func TestUpdateRefusesHolidayOutside(t *testing.T) {
	e := setup(t)
	path := e.create(t, "ZZ Update")
	if w := e.post(t, path+"/holidays", url.Values{"date": {"2027-01-26"}, "name": {"Ngày đầu"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("add holiday: status = %d. Body: %s", w.Code, w.Body.String())
	}

	moved := url.Values{"name": {"ZZ Update"}, "start_date": {"2027-02-01"}, "study_weeks": {"15"}, "exam_weeks": {"3"}}
	wantBody(t, e.post(t, path, moved), http.StatusUnprocessableEntity, "Ngày lễ 26/01/2027 (Ngày đầu) nằm ngoài khoảng ngày mới")

	var start time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT start_date FROM semesters WHERE name = 'ZZ Update'`).Scan(&start); err != nil {
		t.Fatal(err)
	}
	if got := start.Format("2006-01-02"); got != "2027-01-25" {
		t.Errorf("start_date = %s after a refused update, want 2027-01-25", got)
	}

	renamed := url.Values{"name": {"ZZ Renamed"}, "start_date": {"2027-01-25"}, "end_date": {"2027-06-30"},
		"study_weeks": {"15"}, "exam_weeks": {"3"}}
	if w := e.post(t, path, renamed); w.Code != http.StatusSeeOther {
		t.Fatalf("update: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	e.semesterID(t, "ZZ Renamed")

	wantBody(t, e.post(t, "/semesters/999999", renamed), http.StatusNotFound)
}

func TestDeleteSemester(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	path := e.create(t, "ZZ Delete")
	id := e.semesterID(t, "ZZ Delete")

	// One class with one section and one run, so the confirmation has something to count.
	for _, stmt := range []string{
		`INSERT INTO semester_classes (semester_id, class_id, term_no) SELECT $1, id, 1 FROM student_classes ORDER BY id LIMIT 1`,
		`INSERT INTO course_sections (semester_id, class_id, subject_id)
		 SELECT sc.semester_id, sc.class_id, s.id FROM semester_classes sc, subjects s WHERE sc.semester_id = $1 LIMIT 1`,
		`INSERT INTO schedule_runs (semester_id, status, input_snapshot) VALUES ($1, 'CANCELLED', '{}')`,
	} {
		if _, err := e.pool.Exec(ctx, stmt, id); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	wantBody(t, e.get(t, path+"/delete"), http.StatusOK, "1 lớp trong học kỳ", "1 lớp-môn", "1 lần chạy xếp lịch")

	if w := e.post(t, path+"/delete", nil); w.Code != http.StatusSeeOther {
		t.Fatalf("delete: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM course_sections WHERE semester_id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d sections left after deleting the semester, want 0", n)
	}
	wantBody(t, e.get(t, path), http.StatusNotFound)
}

// A semester whose schedule is published stays; the page says to unpublish first.
func TestDeletePublishedSemesterIsRefused(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	path := e.create(t, "ZZ Published")
	id := e.semesterID(t, "ZZ Published")

	var runID int64
	if err := e.pool.QueryRow(ctx,
		`INSERT INTO schedule_runs (semester_id, status, input_snapshot, started_at, finished_at)
		 VALUES ($1, 'DONE', '{}', now(), now()) RETURNING id`, id).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE semesters SET published_run_id = $2 WHERE id = $1`, id, runID); err != nil {
		t.Fatal(err)
	}

	wantBody(t, e.get(t, path+"/delete"), http.StatusOK, "Bỏ công bố trước")
	wantBody(t, e.post(t, path+"/delete", nil), http.StatusConflict, "Bỏ công bố trước")
	e.semesterID(t, "ZZ Published")
}
