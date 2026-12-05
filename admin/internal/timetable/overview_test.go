package timetable_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yukihirakirito/ga_timetable/admin/internal/timetable"
)

// rowOf finds the row of an entity, failing the test if it is missing.
func rowOf(t *testing.T, o timetable.Overview, id int32) timetable.OverviewRow {
	t.Helper()
	for _, r := range o.Rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no row %d in the %s overview", id, o.Query.Kind)
	return timetable.OverviewRow{}
}

func overview(t *testing.T, svc *timetable.Service, run int64, q timetable.OverviewQuery) timetable.Overview {
	t.Helper()
	o, err := svc.Overview(context.Background(), run, q)
	if err != nil {
		t.Fatalf("Overview %+v: %v", q, err)
	}
	if o.Missing != "" {
		t.Fatalf("Overview %+v: missing %s", q, o.Missing)
	}
	return o
}

// The template week of seedTimetable has one clash: x1 (Mon 1-3) and x2 (Mon 3-5) of class X
// share period 3.
func TestOverviewRows(t *testing.T) {
	pool, svc, _ := setup(t)
	w, run := seedTimetable(t, pool)

	o := overview(t, svc, run, timetable.OverviewQuery{Kind: "class"})
	if x := rowOf(t, o, w.classX); x.Red != 1 || x.Sessions != 2 {
		t.Errorf("class X: red %d, sessions %d; want 1, 2", x.Red, x.Sessions)
	}
	if y := rowOf(t, o, w.classY); y.Red != 0 || y.Sessions != 1 {
		t.Errorf("class Y: red %d, sessions %d; want 0, 1", y.Red, y.Sessions)
	}
	if o.Red != 1 || o.Clashing != 1 || o.Total != len(o.Rows) || o.Total < 2 {
		t.Errorf("class overview: red %d, clashing %d, total %d, rows %d", o.Red, o.Clashing, o.Total, len(o.Rows))
	}

	only := overview(t, svc, run, timetable.OverviewQuery{Kind: "class", OnlyClash: true})
	if len(only.Rows) != 1 || only.Rows[0].ID != w.classX || only.Total != o.Total {
		t.Errorf("only clashes: %d rows (total %d), want class X alone", len(only.Rows), only.Total)
	}

	o = overview(t, svc, run, timetable.OverviewQuery{Kind: "lecturer"})
	if l1, l2 := rowOf(t, o, w.l1), rowOf(t, o, w.l2); l1.Sessions != 2 || l2.Sessions != 1 || o.Red != 0 {
		t.Errorf("lecturers: l1 %d, l2 %d sessions, red %d; want 2, 1, 0", l1.Sessions, l2.Sessions, o.Red)
	}
	o = overview(t, svc, run, timetable.OverviewQuery{Kind: "room"})
	if r1, r2 := rowOf(t, o, w.r1), rowOf(t, o, w.r2); r1.Sessions != 2 || r2.Sessions != 1 || o.Red != 0 {
		t.Errorf("rooms: r1 %d, r2 %d sessions, red %d; want 2, 1, 0", r1.Sessions, r2.Sessions, o.Red)
	}

	// Students of Y attend y1; T also takes x1. Every student of X attends the clash of X.
	o = overview(t, svc, run, timetable.OverviewQuery{Kind: "student", ClassID: w.classY})
	for _, r := range o.Rows {
		want := 1
		if r.ID == w.studentT {
			want = 2
		}
		if r.Sessions != want || r.Red != 0 || r.Code == "" {
			t.Errorf("student %s of Y: %d sessions, red %d; want %d, 0", r.Code, r.Sessions, r.Red, want)
		}
	}
	rowOf(t, o, w.studentT)
	o = overview(t, svc, run, timetable.OverviewQuery{Kind: "student", ClassID: w.classX})
	if len(o.Rows) != w.nX || o.Clashing != w.nX || o.Red != w.nX {
		t.Errorf("students of X: %d rows, %d clashing, %d red; want %d each", len(o.Rows), o.Clashing, o.Red, w.nX)
	}
}

// The acceptance test of the overview: a clean week turns red where, and only where, a session
// is moved onto another, and the SQL conflict check agrees.
func TestOverviewTurnsRedWhenASessionIsMoved(t *testing.T) {
	pool, svc, _ := setup(t)
	w, run := seedTimetable(t, pool)
	ctx := context.Background()

	red := func(kind string, class int32) timetable.Overview {
		t.Helper()
		return overview(t, svc, run, timetable.OverviewQuery{Kind: kind, Week: 1, ClassID: class})
	}
	for _, q := range []struct {
		kind  string
		class int32
	}{{"class", 0}, {"lecturer", 0}, {"room", 0}, {"student", w.classX}, {"student", w.classY}} {
		if o := red(q.kind, q.class); o.Red != 0 {
			t.Fatalf("week 1 by %s should start clean, has %d red periods", q.kind, o.Red)
		}
	}

	// y1 (l1, r2) moves onto x1 (l1, r1), Saturday 1-3, at periods 2-4: the lecturer and student T
	// clash on periods 2-3; the classes and rooms differ.
	mustExec(t, pool, `UPDATE calendar_sessions SET date = $1, start_period = 2
	                   WHERE run_id = $2 AND section_id = $3`, w.start.AddDate(0, 0, 5), run, w.y1)
	if o := red("lecturer", 0); o.Red != 2 || rowOf(t, o, w.l1).Red != 2 {
		t.Errorf("lecturer: %d red periods, want 2 on l1", o.Red)
	}
	if o := red("student", w.classY); o.Red != 2 || o.Clashing != 1 || rowOf(t, o, w.studentT).Red != 2 {
		t.Errorf("students of Y: %d red periods on %d rows, want 2 on T", o.Red, o.Clashing)
	}
	if c, r := red("class", 0).Red, red("room", 0).Red; c != 0 || r != 0 {
		t.Errorf("class %d, room %d red periods; want 0", c, r)
	}

	mustExec(t, pool, "UPDATE calendar_sessions SET room_id = $1 WHERE run_id = $2 AND section_id = $3", w.r1, run, w.y1)
	if o := red("room", 0); o.Red != 2 || rowOf(t, o, w.r1).Red != 2 {
		t.Errorf("room: %d red periods, want 2 on r1", o.Red)
	}

	rep, err := svc.Conflicts(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"class": {0, 0}, "student": {1, 2}, "lecturer": {1, 2}, "room": {1, 2}}
	for _, c := range rep.Checks {
		if got := [2]int{c.Pairs, c.Periods}; got != want[c.Key] {
			t.Errorf("conflict check %s: pairs, periods = %v, want %v", c.Key, got, want[c.Key])
		}
	}
}

// Sessions without a room get a row of their own and never turn it red: they share no room.
func TestOverviewKeepsSessionsWithoutRoom(t *testing.T) {
	pool, svc, _ := setup(t)
	w, run := seedTimetable(t, pool)
	for i, s := range []struct {
		section int32
		start   int
	}{{w.y1, 1}, {w.x1, 2}} {
		mustExec(t, pool, `INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, lecturer_id)
		                   VALUES ($1, $2, $3, $4, $5, 3, $6)`, run, s.section, 10+i, w.start.AddDate(0, 0, 8), s.start, w.l2)
	}
	o := overview(t, svc, run, timetable.OverviewQuery{Kind: "room", Week: 2})
	none := rowOf(t, o, 0)
	if none.Sessions != 2 || none.Red != 0 || none.Label != "Chưa có phòng" {
		t.Errorf("no-room row: %+v", none)
	}
}

func TestOverviewWeeksAndBadQueries(t *testing.T) {
	pool, svc, _ := setup(t)
	w, run := seedTimetable(t, pool)
	ctx := context.Background()
	var study int
	if err := pool.QueryRow(ctx, "SELECT study_weeks FROM semesters WHERE id = $1", w.semester).Scan(&study); err != nil {
		t.Fatal(err)
	}

	empty := newRun(t, pool, w.semester)
	if o := overview(t, svc, empty, timetable.OverviewQuery{}); len(o.Weeks) != study+1 {
		t.Errorf("run without sessions: %d weeks, want %d", len(o.Weeks), study+1)
	}

	// A make-up session on the Tuesday after the study weeks extends the picker to its week.
	late := study + 1
	mustExec(t, pool, `INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, room_id, lecturer_id, is_makeup)
	                   VALUES ($1, $2, 20, $3, 1, 3, $4, $5, true)`, run, w.x1, w.start.AddDate(0, 0, 7*study+1), w.r1, w.l1)
	o := overview(t, svc, run, timetable.OverviewQuery{Kind: "class", Week: late})
	if len(o.Weeks) != late+1 || !strings.Contains(o.WeekLabel(), fmt.Sprintf("ngoài %d tuần học", study)) {
		t.Errorf("weeks %d, label %q; want %d weeks, the last one outside the study weeks", len(o.Weeks), o.WeekLabel(), late+1)
	}
	if x := rowOf(t, o, w.classX); x.Sessions != 1 {
		t.Errorf("class X in week %d: %d sessions, want the make-up session", late, x.Sessions)
	}
	if v, err := svc.Timetable(ctx, run, timetable.Query{Kind: "class", ID: w.classX, Week: late}); err != nil || v.Sessions != 1 {
		t.Errorf("grid of week %d: %d sessions, err %v; want 1", late, v.Sessions, err)
	}

	var bad *timetable.BadQuery
	for _, q := range []timetable.OverviewQuery{{Kind: "subject"}, {Week: -1}, {Week: late + 1}} {
		if _, err := svc.Overview(ctx, run, q); !errors.As(err, &bad) {
			t.Errorf("%+v: err %v, want BadQuery", q, err)
		}
	}
	if o, err := svc.Overview(ctx, run, timetable.OverviewQuery{Kind: "student", ClassID: 999999}); err != nil || o.Missing == "" {
		t.Errorf("unknown class: missing %q, err %v; want a message", o.Missing, err)
	}
	if _, err := svc.Overview(ctx, 999999, timetable.OverviewQuery{}); !errors.Is(err, timetable.ErrNotFound) {
		t.Errorf("unknown run: err %v, want ErrNotFound", err)
	}
}

func TestOverviewPageRendersHTML(t *testing.T) {
	pool, _, mux := setup(t)
	w, run := seedTimetable(t, pool)
	base := fmt.Sprintf("/runs/%d/overview", run)

	cases := []struct {
		path string
		code int
		want []string
	}{
		{base, http.StatusOK, []string{
			"Tuần mẫu", "1 hàng có tiết trùng, 1 ô tiết đỏ", "bg-rose-500", "2×", `colspan="12"`,
			fmt.Sprintf(`/runs/%d/timetable?kind=class&id=%d&week=0`, run, w.classX),
			"&#10;", "· tiết 1–3", "· tiết 3–5",
		}},
		{base + "?kind=class&only=clash", http.StatusOK, []string{"checked", w.codeX}},
		{base + "?kind=room&week=1", http.StatusOK, []string{"Không có tiết trùng nào", "nghỉ lễ: Lễ thử"}},
		{fmt.Sprintf("%s?kind=student&class=%d", base, w.classY), http.StatusOK, []string{
			fmt.Sprintf("kind=student&code=%s&week=0", w.codeT), "Sinh viên theo lớp",
		}},
		{base + "?kind=subject", http.StatusBadRequest, nil},
		{base + "?week=99", http.StatusBadRequest, nil},
		{base + "?week=x", http.StatusBadRequest, nil},
		{base + "?kind=student&class=x", http.StatusBadRequest, nil},
		{"/runs/999999/overview", http.StatusNotFound, nil},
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
