package timetable_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/timetable"
)

// seedTimetable writes a template week and two real weeks for a new run:
//
//	template: x1 Mon 1-3 (l1, r1), x2 Mon 3-5 (l2, r2), y1 Wed 7-9 (l1, r1)
//	week 1:   x1 Sat 1-3 (l1, r1), y1 Mon 7-9 make-up (l1, r2); Wednesday is a holiday
//	week 2:   x2 Mon 1-3 (l2, r1)
func seedTimetable(t *testing.T, pool *pgxpool.Pool) (world, int64) {
	t.Helper()
	w := pickWorld(t, pool)
	run := newRun(t, pool, w.semester)

	for _, a := range []struct{ section, lecturer int32 }{{w.x1, w.l1}, {w.x2, w.l2}, {w.y1, w.l1}} {
		mustExec(t, pool, "INSERT INTO section_assignments (run_id, section_id, lecturer_id) VALUES ($1, $2, $3)",
			run, a.section, a.lecturer)
	}
	for _, s := range []struct {
		section            int32
		day, start, length int
		room               int32
	}{{w.x1, 1, 1, 3, w.r1}, {w.x2, 1, 3, 3, w.r2}, {w.y1, 3, 7, 3, w.r1}} {
		mustExec(t, pool, `INSERT INTO template_sessions (run_id, section_id, idx, day, start_period, length, room_id)
		                   VALUES ($1, $2, 0, $3, $4, $5, $6)`, run, s.section, s.day, s.start, s.length, s.room)
	}
	for i, s := range []struct {
		section, lecturer, room int32
		offset, start           int
		makeup                  bool
	}{{w.x1, w.l1, w.r1, 5, 1, false}, {w.y1, w.l1, w.r2, 0, 7, true}, {w.x2, w.l2, w.r1, 7, 1, false}} {
		mustExec(t, pool, `INSERT INTO calendar_sessions
		                     (run_id, section_id, seq_no, date, start_period, length, room_id, lecturer_id, is_makeup)
		                   VALUES ($1, $2, $3, $4, $5, 3, $6, $7, $8)`,
			run, s.section, i+1, w.start.AddDate(0, 0, s.offset), s.start, s.room, s.lecturer, s.makeup)
	}
	mustExec(t, pool, `INSERT INTO semester_holidays (semester_id, date, name) VALUES ($1, $2, 'Lễ thử')
	                   ON CONFLICT (semester_id, date) DO UPDATE SET name = excluded.name`,
		w.semester, w.start.AddDate(0, 0, 2))
	return w, run
}

// sections lists the section IDs of a grid, day by day.
func sections(g timetable.Grid) []int32 {
	var out []int32
	for _, d := range g.Days {
		for _, b := range d.Blocks {
			out = append(out, b.SectionID)
		}
	}
	return out
}

func TestTimetableFilters(t *testing.T) {
	pool, svc, _ := setup(t)
	w, run := seedTimetable(t, pool)
	ctx := context.Background()

	cases := []struct {
		name    string
		q       timetable.Query
		want    []int32
		clashes int
	}{
		{"class X, template", timetable.Query{Kind: "class", ID: w.classX}, []int32{w.x1, w.x2}, 2},
		{"class Y, template", timetable.Query{Kind: "class", ID: w.classY}, []int32{w.y1}, 0},
		{"student T has their class and the extra section", timetable.Query{Kind: "student", Code: w.codeT},
			[]int32{w.x1, w.y1}, 0},
		{"lecturer l1", timetable.Query{Kind: "lecturer", ID: w.l1}, []int32{w.x1, w.y1}, 0},
		{"room r2", timetable.Query{Kind: "room", ID: w.r2}, []int32{w.x2}, 0},
		{"class X, week 1 ends on Saturday", timetable.Query{Kind: "class", ID: w.classX, Week: 1}, []int32{w.x1}, 0},
		{"class X, week 2 starts on Monday", timetable.Query{Kind: "class", ID: w.classX, Week: 2}, []int32{w.x2}, 0},
		{"class Y, week 2 is empty", timetable.Query{Kind: "class", ID: w.classY, Week: 2}, nil, 0},
		{"room r2, week 1 has the make-up room", timetable.Query{Kind: "room", ID: w.r2, Week: 1}, []int32{w.y1}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, err := svc.Timetable(ctx, run, c.q)
			if err != nil {
				t.Fatalf("Timetable: %v", err)
			}
			if v.Missing != "" {
				t.Fatalf("missing: %s", v.Missing)
			}
			if got := sections(v.Grid); fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("sections %v, want %v", got, c.want)
			}
			if v.Grid.Clashes != c.clashes {
				t.Errorf("clashes %d, want %d", v.Grid.Clashes, c.clashes)
			}
		})
	}

	// A subject's grid holds every section of it, and never marks overlaps.
	var subject int32
	if err := pool.QueryRow(ctx, "SELECT subject_id FROM course_sections WHERE id = $1", w.x1).Scan(&subject); err != nil {
		t.Fatal(err)
	}
	v, err := svc.Timetable(ctx, run, timetable.Query{Kind: "subject", ID: subject})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range v.Grid.Days {
		for _, b := range d.Blocks {
			if b.SubjectID != subject || b.Clash {
				t.Errorf("subject grid has %+v", b)
			}
		}
	}

	// Week 1: dates in the headings, the holiday on Wednesday, the make-up flag on Monday.
	v, err = svc.Timetable(ctx, run, timetable.Query{Kind: "class", ID: w.classY, Week: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !v.Grid.Days[0].Date.Equal(w.start) || v.Grid.Days[2].Holiday != "Lễ thử" || v.Grid.Days[0].Holiday != "" {
		t.Errorf("week 1 days = %+v", v.Grid.Days[:3])
	}
	if b := v.Grid.Days[0].Blocks; len(b) != 1 || !b[0].Makeup || b[0].Room == "" {
		t.Errorf("Monday of week 1 = %+v, want the make-up session of y1", b)
	}

	// No ID picks the first class of the semester.
	v, err = svc.Timetable(ctx, run, timetable.Query{})
	if err != nil || v.Query.Kind != "class" || v.Query.ID == 0 || !strings.HasPrefix(v.Subject, "Lớp ") {
		t.Errorf("default view: kind %q, id %d, subject %q, err %v", v.Query.Kind, v.Query.ID, v.Subject, err)
	}
}

func TestTimetableMissingAndBadQueries(t *testing.T) {
	pool, svc, _ := setup(t)
	_, run := seedTimetable(t, pool)
	ctx := context.Background()

	for _, q := range []timetable.Query{
		{Kind: "student"},
		{Kind: "student", Code: "NO-SUCH-STUDENT"},
		{Kind: "class", ID: 999999},
		{Kind: "room", ID: 999999},
	} {
		v, err := svc.Timetable(ctx, run, q)
		if err != nil || v.Missing == "" || v.Sessions != 0 {
			t.Errorf("%+v: missing %q, sessions %d, err %v; want a message", q, v.Missing, v.Sessions, err)
		}
	}

	var bad *timetable.BadQuery
	for _, q := range []timetable.Query{{Kind: "class", Week: 16}, {Kind: "class", Week: -1}, {Kind: "teacher"}} {
		if _, err := svc.Timetable(ctx, run, q); !errors.As(err, &bad) {
			t.Errorf("%+v: err %v, want BadQuery", q, err)
		}
	}
	if _, err := svc.Timetable(ctx, 999999, timetable.Query{}); !errors.Is(err, timetable.ErrNotFound) {
		t.Errorf("unknown run: err %v, want ErrNotFound", err)
	}
}

func TestTimetablePageRendersHTML(t *testing.T) {
	pool, _, mux := setup(t)
	w, run := seedTimetable(t, pool)
	base := fmt.Sprintf("/runs/%d/timetable", run)

	cases := []struct {
		path string
		code int
		want []string
	}{
		// html/template filters CSS in style attributes; a rejected value would show as ZgotmplZ.
		{fmt.Sprintf("%s?kind=class&id=%d", base, w.classX), http.StatusOK, []string{
			"Lớp " + w.codeX, "grid-row: 1 / span 3", "grid-row: 3 / span 3", "ring-rose-500",
			"2 buổi chồng giờ nhau", "Tuần mẫu",
		}},
		{fmt.Sprintf("%s?kind=class&id=%d&week=1", base, w.classY), http.StatusOK, []string{
			"grid-row: 8 / span 3", "học bù", "Nghỉ lễ: Lễ thử", "Tuần sau", "Tuần trước",
		}},
		{fmt.Sprintf("%s?kind=student&code=%s", base, w.codeT), http.StatusOK, []string{
			"Sinh viên " + w.codeT, `<datalist id="classmates">`,
		}},
		{base + "?kind=student&code=NO-SUCH", http.StatusOK, []string{"Không có sinh viên mã NO-SUCH"}},
		{base + "?week=16", http.StatusBadRequest, nil},
		{base + "?week=abc", http.StatusBadRequest, nil},
		{base + "?kind=teacher", http.StatusBadRequest, nil},
		{base + "?id=abc", http.StatusBadRequest, nil},
		{"/runs/999999/timetable", http.StatusNotFound, nil},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
			if rec.Code != c.code {
				t.Fatalf("status = %d, want %d", rec.Code, c.code)
			}
			body := rec.Body.String()
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("page is missing %q", want)
				}
			}
			if strings.Contains(body, "ZgotmplZ") {
				t.Error("html/template rejected a value in the page")
			}
		})
	}
}

// /timetable opens the published run of the latest semester that has one, else the latest DONE
// run of any semester, even when a newer semester has no run yet.
func TestTimetableMenuPicksRun(t *testing.T) {
	pool, _, mux := setup(t)
	w := pickWorld(t, pool)
	mustExec(t, pool, `INSERT INTO semesters (name, start_date, end_date)
	                   VALUES ('Học kỳ thử chưa có run', $1, $2) ON CONFLICT (name) DO NOTHING`,
		w.start.AddDate(0, 0, 26*7), w.start.AddDate(0, 0, 26*7+130))

	open := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/timetable", nil))
		return rec
	}
	expect := func(run int64) {
		t.Helper()
		rec := open()
		want := fmt.Sprintf("/runs/%d/timetable", run)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf("/timetable: %d to %q, want 303 to %q", rec.Code, rec.Header().Get("Location"), want)
		}
	}

	if rec := open(); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Chưa có lần chạy nào xong") {
		t.Errorf("no run: status %d, want 200 with a message", rec.Code)
	}
	older := newRun(t, pool, w.semester)
	expect(older)
	newer := newRun(t, pool, w.semester)
	expect(newer)
	mustExec(t, pool, "UPDATE semesters SET published_run_id = $1 WHERE id = $2", older, w.semester)
	expect(older)
}
