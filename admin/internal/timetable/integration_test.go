package timetable_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
	"github.com/yukihirakirito/ga_timetable/admin/internal/timetable"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// world is the part of the small seed the fixtures use: two classes X and Y of the first
// semester, sections x1 and x2 of X and y1 of Y, two lecturers, two rooms, and student T of Y,
// who also takes x1 as an extra enrolment.
type world struct {
	semester       int32
	start          time.Time // Monday of week 1
	classX, classY int32
	codeX, codeY   string
	nX             int // students of class X
	x1, x2, y1     int32
	l1, l2, r1, r2 int32
	studentT       int32
	codeT          string
}

// fixture is a DONE run on the small seed whose calendar sessions are written by hand, one
// scenario per date, so that each check has exactly the conflicts listed in TestConflictCounts.
type fixture struct {
	runID    int64
	classX   string // class with sections x1 and x2
	studentT string // student of class Y who also takes x1
	nX       int    // students of class X
}

func setup(t *testing.T) (*pgxpool.Pool, *timetable.Service, *http.ServeMux) {
	t.Helper()
	pool := testdb.Pool(t, testdb.SeedSmall)
	if _, err := pool.Exec(context.Background(), "DELETE FROM schedule_runs"); err != nil {
		t.Fatalf("empty schedule_runs: %v", err)
	}
	renderer, err := web.NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	svc := timetable.NewService(store.New(pool))
	mux := http.NewServeMux()
	timetable.NewHandler(svc, renderer, slog.New(slog.NewTextHandler(io.Discard, nil))).Routes(mux)
	return pool, svc, mux
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func pickWorld(t *testing.T, pool *pgxpool.Pool) world {
	t.Helper()
	ctx := context.Background()
	q := func(sql string, args ...any) pgx.Row { return pool.QueryRow(ctx, sql, args...) }

	var w world
	if err := q("SELECT id, start_date FROM semesters ORDER BY id LIMIT 1").Scan(&w.semester, &w.start); err != nil {
		t.Fatalf("semester: %v", err)
	}
	if err := q(`SELECT min(class_id), max(class_id) FROM (
	               SELECT class_id FROM course_sections WHERE semester_id = $1
	               GROUP BY class_id HAVING count(*) >= 2 ORDER BY class_id LIMIT 2) c`, w.semester).
		Scan(&w.classX, &w.classY); err != nil {
		t.Fatalf("classes: %v", err)
	}
	if err := q(`SELECT min(id), max(id) FROM (
	               SELECT id FROM course_sections WHERE semester_id = $1 AND class_id = $2 ORDER BY id LIMIT 2) s`,
		w.semester, w.classX).Scan(&w.x1, &w.x2); err != nil {
		t.Fatalf("sections of X: %v", err)
	}
	if err := q("SELECT min(id) FROM course_sections WHERE semester_id = $1 AND class_id = $2", w.semester, w.classY).
		Scan(&w.y1); err != nil {
		t.Fatalf("section of Y: %v", err)
	}
	if err := q("SELECT min(id), max(id) FROM (SELECT id FROM lecturers ORDER BY id LIMIT 2) l").Scan(&w.l1, &w.l2); err != nil {
		t.Fatalf("lecturers: %v", err)
	}
	if err := q("SELECT min(id), max(id) FROM (SELECT id FROM rooms ORDER BY id LIMIT 2) r").Scan(&w.r1, &w.r2); err != nil {
		t.Fatalf("rooms: %v", err)
	}
	if err := q("SELECT id, code FROM students WHERE class_id = $1 ORDER BY id LIMIT 1", w.classY).
		Scan(&w.studentT, &w.codeT); err != nil {
		t.Fatalf("student of Y: %v", err)
	}
	if err := q("SELECT code, (SELECT count(*) FROM students WHERE class_id = $1)::int FROM student_classes WHERE id = $1",
		w.classX).Scan(&w.codeX, &w.nX); err != nil {
		t.Fatalf("class X: %v", err)
	}
	if err := q("SELECT code FROM student_classes WHERE id = $1", w.classY).Scan(&w.codeY); err != nil {
		t.Fatalf("class Y: %v", err)
	}

	// Only the fixture's own extra enrolment may link these sections, whatever the seed has.
	mustExec(t, pool, "DELETE FROM extra_enrollments WHERE section_id IN ($1, $2, $3)", w.x1, w.x2, w.y1)
	mustExec(t, pool, "INSERT INTO extra_enrollments (section_id, student_id) VALUES ($1, $2)", w.x1, w.studentT)
	return w
}

// newRun inserts a finished run with no results yet.
func newRun(t *testing.T, pool *pgxpool.Pool, semester int32) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO schedule_runs (semester_id, status, input_snapshot, started_at, finished_at)
		 VALUES ($1, 'DONE', '{}', now(), clock_timestamp()) RETURNING id`, semester).Scan(&id); err != nil {
		t.Fatalf("insert run: %v", err)
	}
	return id
}

func seedFixture(t *testing.T, pool *pgxpool.Pool) fixture {
	t.Helper()
	w := pickWorld(t, pool)
	f := fixture{runID: newRun(t, pool, w.semester), classX: w.codeX, studentT: w.codeT, nX: w.nX}
	start, x1, x2, y1, l1, l2, r1, r2 := w.start, w.x1, w.x2, w.y1, w.l1, w.l2, w.r1, w.r2
	exec := func(sql string, args ...any) { t.Helper(); mustExec(t, pool, sql, args...) }

	exec(`INSERT INTO run_violations (run_id, code, severity) VALUES ($1, 'H1', 'HARD'), ($1, 'H3', 'HARD')`, f.runID)

	day := func(n int) time.Time { return start.AddDate(0, 0, n) } // start is a Monday; 0-5 and 7-9 are weekdays
	seq := map[int32]int{}
	add := func(date time.Time, section int32, from, length int, room *int32, lecturer int32) {
		t.Helper()
		seq[section]++
		exec(`INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, room_id, lecturer_id)
		      VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, f.runID, section, seq[section], date, from, length, room, lecturer)
	}

	// Class X clash: periods 1-3 and 2-4 share 2-3. Every student of X has both sessions.
	add(day(0), x1, 1, 3, &r1, l1)
	add(day(0), x2, 2, 3, &r2, l2)
	// Touching: 1-3 then 4-6, same class, room and lecturer. No conflict of any kind.
	add(day(1), x1, 1, 3, &r1, l1)
	add(day(1), x2, 4, 3, &r1, l1)
	// Across the lunch break: 4-6 then 7-9. No conflict.
	add(day(2), x1, 4, 3, &r1, l1)
	add(day(2), x2, 7, 3, &r1, l1)
	// Lecturer clash: 7-9 and 9-10 share period 9. Different classes and rooms, no common student.
	add(day(3), x2, 7, 3, &r1, l1)
	add(day(3), y1, 9, 2, &r2, l1)
	// Room clash: 1-2 and 2-4 share period 2.
	add(day(4), x2, 1, 2, &r1, l1)
	add(day(4), y1, 2, 3, &r1, l2)
	// Student clash only: student T (class Y) also takes x1. 7-9 and 8-10 share 8-9.
	add(day(5), x1, 7, 3, &r1, l1)
	add(day(5), y1, 8, 3, &r2, l2)
	// Same periods on different dates. No conflict.
	add(day(7), x1, 1, 3, &r1, l1)
	add(day(8), x2, 1, 3, &r1, l1)
	// Two sessions without a room at the same time: not a room clash, but both counted as roomless.
	add(day(9), x2, 1, 3, nil, l1)
	add(day(9), y1, 1, 3, nil, l2)
	return f
}

func TestConflictCounts(t *testing.T) {
	pool, svc, _ := setup(t)
	f := seedFixture(t, pool)

	rep, err := svc.Conflicts(context.Background(), f.runID)
	if err != nil {
		t.Fatalf("Conflicts: %v", err)
	}
	if rep.Status != "DONE" || rep.Sessions != 16 {
		t.Errorf("status %s, %d sessions; want DONE, 16", rep.Status, rep.Sessions)
	}

	want := map[string]struct{ pairs, periods, affected, ga int }{
		"class":    {1, 2, 1, 1},
		"student":  {2, 4, f.nX + 1, 0},
		"lecturer": {1, 1, 1, 0},
		"room":     {1, 1, 1, 0},
	}
	if len(rep.Checks) != len(want) {
		t.Fatalf("%d checks, want %d", len(rep.Checks), len(want))
	}
	for _, c := range rep.Checks {
		w := want[c.Key]
		if c.Pairs != w.pairs || c.Periods != w.periods || c.Affected != w.affected || c.GACount != w.ga {
			t.Errorf("%s: pairs %d, periods %d, affected %d, GA %d; want %d, %d, %d, %d",
				c.Key, c.Pairs, c.Periods, c.Affected, c.GACount, w.pairs, w.periods, w.affected, w.ga)
		}
		if len(c.Rows) != c.Pairs || c.Hidden() != 0 {
			t.Errorf("%s: %d rows listed, %d hidden; want all %d listed", c.Key, len(c.Rows), c.Hidden(), c.Pairs)
		}
	}
	if rep.NoRoom != 2 || rep.GANoRoom != 1 {
		t.Errorf("no room: %d (GA %d), want 2 (GA 1)", rep.NoRoom, rep.GANoRoom)
	}
	if rep.Clean() {
		t.Error("report with conflicts says clean")
	}

	class := rep.Checks[0].Rows[0]
	if class.Who != f.classX || class.From != 2 || class.To != 3 || class.A.From != 1 || class.B.To != 4 {
		t.Errorf("class conflict = %+v", class)
	}
	students := rep.Checks[1].Rows
	if students[0].Students != f.nX {
		t.Errorf("class clash should catch all %d students of the class, got %d", f.nX, students[0].Students)
	}
	last := students[1]
	if last.Students != 1 || len(last.StudentCodes) != 1 || last.StudentCodes[0] != f.studentT ||
		last.From != 8 || last.To != 9 {
		t.Errorf("extra-enrolment conflict = %+v, want student %s in periods 8-9", last, f.studentT)
	}
}

func TestConflictsUnknownRun(t *testing.T) {
	_, svc, _ := setup(t)
	if _, err := svc.Conflicts(context.Background(), 999999); !errors.Is(err, timetable.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestConflictPageRendersHTML(t *testing.T) {
	pool, _, mux := setup(t)
	f := seedFixture(t, pool)

	var pending int64
	if err := pool.QueryRow(context.Background(),
		"INSERT INTO schedule_runs (semester_id, input_snapshot) SELECT id, '{}' FROM semesters ORDER BY id LIMIT 1 RETURNING id").
		Scan(&pending); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path string
		code int
		want []string
	}{
		{"/runs/" + strconv.FormatInt(f.runID, 10) + "/conflicts", http.StatusOK, []string{
			"Tóm tắt", "Trùng lịch theo Lớp", "Trùng lịch theo Sinh viên", "Trùng lịch theo Giảng viên",
			"Trùng lịch theo Phòng", f.classX, f.studentT, "Buổi chưa gán phòng", "tuần mẫu",
		}},
		{"/runs/" + strconv.FormatInt(pending, 10) + "/conflicts", http.StatusOK, []string{"chưa có lịch thật"}},
		{"/runs/999999/conflicts", http.StatusNotFound, nil},
		{"/runs/abc/conflicts", http.StatusNotFound, nil},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
			if w.Code != c.code {
				t.Fatalf("status = %d, want %d", w.Code, c.code)
			}
			body := w.Body.String()
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("page is missing %q", want)
				}
			}
			if strings.Contains(body, "Không đọc được dữ liệu") {
				t.Error("page shows a database error while the database is up")
			}
		})
	}
}
