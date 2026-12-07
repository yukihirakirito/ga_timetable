package timetable_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/timetable"
)

// cleanRun is a DONE run with no hard violation that schedules every section of the semester
// in its template week and has two calendar sessions that clash with nothing.
func cleanRun(t *testing.T, pool *pgxpool.Pool, w world) int64 {
	t.Helper()
	run := newRun(t, pool, w.semester)
	mustExec(t, pool, "UPDATE schedule_runs SET best_fitness = 1000, hard_violations = 0, soft_penalty = 1000 WHERE id = $1", run)
	mustExec(t, pool, `INSERT INTO template_sessions (run_id, section_id, idx, day, start_period, length)
	                   SELECT $1, id, 0, 1, 1, 2 FROM course_sections WHERE semester_id = $2`, run, w.semester)
	mustExec(t, pool, `INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, room_id, lecturer_id)
	                   VALUES ($1, $2, 1, $3, 1, 3, $4, $5), ($1, $6, 1, $7, 7, 3, $8, $9)`,
		run, w.x1, w.start, w.r1, w.l1, w.y1, w.start.AddDate(0, 0, 2), w.r2, w.l2)
	return run
}

func published(t *testing.T, pool *pgxpool.Pool, semester int32) *int64 {
	t.Helper()
	var id *int64
	if err := pool.QueryRow(context.Background(), "SELECT published_run_id FROM semesters WHERE id = $1", semester).Scan(&id); err != nil {
		t.Fatalf("published run: %v", err)
	}
	return id
}

func wantPublished(t *testing.T, pool *pgxpool.Pool, semester int32, want int64) {
	t.Helper()
	got := published(t, pool, semester)
	switch {
	case want == 0 && got != nil:
		t.Errorf("semester publishes run %d, want none", *got)
	case want != 0 && (got == nil || *got != want):
		t.Errorf("semester publishes %v, want run %d", got, want)
	}
}

func TestPublishAndSwitchRuns(t *testing.T) {
	pool, svc, _ := setup(t)
	w := pickWorld(t, pool)
	a, b := cleanRun(t, pool, w), cleanRun(t, pool, w)
	ctx := context.Background()

	p, err := svc.PublishState(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Reasons) > 0 || p.Previous != nil || p.Sections == 0 || p.Covered != p.Sections || !p.CanPublish() {
		t.Fatalf("clean run: %+v", p)
	}
	if err := svc.Publish(ctx, a, nil); err != nil {
		t.Fatalf("publish a: %v", err)
	}
	wantPublished(t, pool, w.semester, a)
	if id, err := svc.PickRun(ctx); err != nil || id != a {
		t.Errorf("menu opens run %d (%v), want the published run %d", id, err, a)
	}
	if v, err := svc.Timetable(ctx, a, timetable.Query{Kind: "class", ID: w.classX}); err != nil || !v.Published {
		t.Errorf("timetable of a: published %v, %v", v.Published, err)
	}

	// The page for b was opened when nothing was published: too late now.
	if err := svc.Publish(ctx, b, nil); !errors.Is(err, timetable.ErrPublishChanged) {
		t.Errorf("stale publish: %v, want ErrPublishChanged", err)
	}
	wantPublished(t, pool, w.semester, a)

	p, err = svc.PublishState(ctx, b)
	if err != nil || p.Previous == nil || p.Previous.ID != a || p.Previous.Sessions != 2 || p.Previous.Fitness != "1000.0" {
		t.Fatalf("state of b: %+v, %v; want a as the run it replaces", p.Previous, err)
	}
	if err := svc.Publish(ctx, b, &a); err != nil {
		t.Fatalf("publish b over a: %v", err)
	}
	wantPublished(t, pool, w.semester, b)
	if p, _ := svc.PublishState(ctx, b); !p.Current() || p.CanPublish() {
		t.Errorf("b is published: current %v, can publish %v", p.Current(), p.CanPublish())
	}

	// Unpublishing is idempotent: a run that is not published leaves things as they are.
	if err := svc.Unpublish(ctx, a); err != nil {
		t.Errorf("unpublish a: %v", err)
	}
	wantPublished(t, pool, w.semester, b)
	for range 2 {
		if err := svc.Unpublish(ctx, b); err != nil {
			t.Errorf("unpublish b: %v", err)
		}
	}
	wantPublished(t, pool, w.semester, 0)
	if err := svc.Unpublish(ctx, 999999); !errors.Is(err, timetable.ErrNotFound) {
		t.Errorf("unpublish unknown run: %v", err)
	}
	if _, err := svc.PublishState(ctx, 999999); !errors.Is(err, timetable.ErrNotFound) {
		t.Errorf("state of unknown run: %v", err)
	}
}

func TestPublishRefusesBrokenRuns(t *testing.T) {
	pool, svc, _ := setup(t)
	w := pickWorld(t, pool)
	ctx := context.Background()

	var subject int32
	if err := pool.QueryRow(ctx, `SELECT min(id) FROM subjects WHERE id NOT IN
	                                (SELECT subject_id FROM course_sections WHERE semester_id = $1 AND class_id = $2)`,
		w.semester, w.classX).Scan(&subject); err != nil {
		t.Fatalf("subject: %v", err)
	}

	cases := []struct {
		name  string
		brk   func(t *testing.T, run int64)
		want  string
		check func(t *testing.T, p timetable.Publish)
	}{
		{"cancelled", func(t *testing.T, run int64) {
			mustExec(t, pool, "UPDATE schedule_runs SET status = 'CANCELLED' WHERE id = $1", run)
		}, "CANCELLED", nil},
		{"running", func(t *testing.T, run int64) {
			mustExec(t, pool, "UPDATE schedule_runs SET status = 'RUNNING', finished_at = NULL WHERE id = $1", run)
		}, "RUNNING", nil},
		{"failed", func(t *testing.T, run int64) {
			mustExec(t, pool, "UPDATE schedule_runs SET status = 'FAILED' WHERE id = $1", run)
		}, "FAILED", nil},
		{"the solver reports hard violations", func(t *testing.T, run int64) {
			mustExec(t, pool, "UPDATE schedule_runs SET hard_violations = 2 WHERE id = $1", run)
		}, "2 vi phạm cứng", nil},
		{"a session moved onto another of its class", func(t *testing.T, run int64) {
			mustExec(t, pool, `INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, room_id, lecturer_id)
			                   VALUES ($1, $2, 1, $3, 2, 3, $4, $5)`, run, w.x2, w.start, w.r2, w.l2)
		}, "1 cặp buổi trùng theo lớp", nil},
		{"a session without a room", func(t *testing.T, run int64) {
			mustExec(t, pool, "UPDATE calendar_sessions SET room_id = NULL WHERE run_id = $1 AND section_id = $2", run, w.y1)
		}, "1 buổi chưa có phòng", nil},
		{"a section added to the semester after the run", func(t *testing.T, run int64) {
			var id int32
			if err := pool.QueryRow(ctx, "INSERT INTO course_sections (semester_id, class_id, subject_id) VALUES ($1, $2, $3) RETURNING id",
				w.semester, w.classX, subject).Scan(&id); err != nil {
				t.Fatalf("add section: %v", err)
			}
			t.Cleanup(func() {
				mustExec(t, pool, "DELETE FROM template_sessions WHERE section_id = $1", id)
				mustExec(t, pool, "DELETE FROM course_sections WHERE id = $1", id)
			})
		}, "thêm vào sau khi chạy", func(t *testing.T, p timetable.Publish) {
			// The page names the section that has no timetable.
			if p.Covered != p.Sections-1 || len(p.Uncovered) != 1 || !strings.HasPrefix(p.Uncovered[0], w.codeX+" · ") || p.MoreUncovered() != 0 {
				t.Errorf("covered %d/%d, uncovered %q", p.Covered, p.Sections, p.Uncovered)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			run := cleanRun(t, pool, w)
			c.brk(t, run)
			p, err := svc.PublishState(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			if p.CanPublish() || !strings.Contains(strings.Join(p.Reasons, " | "), c.want) {
				t.Errorf("reasons %q, want one with %q", p.Reasons, c.want)
			}
			if c.check != nil {
				c.check(t, p)
			}
			var refused *timetable.NotPublishable
			if err := svc.Publish(ctx, run, nil); !errors.As(err, &refused) {
				t.Errorf("publish: %v, want NotPublishable", err)
			}
			wantPublished(t, pool, w.semester, 0)
		})
	}

}

func TestPublishPages(t *testing.T) {
	pool, _, mux := setup(t)
	w := pickWorld(t, pool)
	a, b := cleanRun(t, pool, w), cleanRun(t, pool, w)
	broken := cleanRun(t, pool, w)
	mustExec(t, pool, "UPDATE schedule_runs SET hard_violations = 3 WHERE id = $1", broken)

	do := func(method, path string, form url.Values, htmx bool) *httptest.ResponseRecorder {
		t.Helper()
		var req *http.Request
		if form != nil {
			req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		if htmx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "ZgotmplZ") {
			t.Errorf("%s %s: html/template rejected a value", method, path)
		}
		return rec
	}
	expect := func(rec *httptest.ResponseRecorder, code int, want ...string) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("status %d, want %d: %s", rec.Code, code, rec.Body.String())
		}
		for _, s := range want {
			if !strings.Contains(rec.Body.String(), s) {
				t.Errorf("page is missing %q", s)
			}
		}
	}
	path := func(run int64, page string) string { return fmt.Sprintf("/runs/%d/%s", run, page) }
	none := url.Values{"previous": {""}}

	expect(do("GET", path(a, "publish"), nil, false), http.StatusOK,
		"Công bố lần chạy #", `name="previous" value=""`, "xếp đủ", "chưa công bố lịch nào", "chưa công bố")
	expect(do("GET", path(a, "timetable"), nil, false), http.StatusOK, "chưa công bố")

	rec := do("POST", path(a, "publish"), none, false)
	expect(rec, http.StatusSeeOther)
	if loc := rec.Header().Get("Location"); loc != fmt.Sprintf("/runs/%d", a) {
		t.Errorf("redirect to %q", loc)
	}
	for _, page := range []string{"timetable", "overview", "conflicts", fmt.Sprintf("compare?e=class:%d", w.classX)} {
		expect(do("GET", path(a, page), nil, false), http.StatusOK, "Đang công bố")
	}
	expect(do("GET", path(a, "publish"), nil, false), http.StatusOK, "đang là lịch công bố")

	expect(do("GET", path(b, "publish"), nil, false), http.StatusOK,
		fmt.Sprintf("Công bố thay #%d", a), fmt.Sprintf(`name="previous" value="%d"`, a), "thôi công bố", "1000.0")
	expect(do("POST", path(b, "publish"), none, false), http.StatusConflict, "vừa thay đổi", fmt.Sprintf("Công bố thay #%d", a))
	expect(do("POST", path(b, "publish"), url.Values{"previous": {"abc"}}, false), http.StatusBadRequest)
	expect(do("POST", path(b, "publish"), url.Values{"previous": {fmt.Sprint(a)}}, false), http.StatusSeeOther)
	wantPublished(t, pool, w.semester, b)

	expect(do("POST", path(broken, "publish"), none, false), http.StatusConflict, "Không công bố được", "3 vi phạm cứng")
	expect(do("GET", path(broken, "publish"), nil, false), http.StatusOK, "Không công bố được")

	rec = do("POST", path(b, "unpublish"), nil, true)
	expect(rec, http.StatusNoContent)
	if got := rec.Header().Get("HX-Redirect"); got != fmt.Sprintf("/runs/%d", b) {
		t.Errorf("HX-Redirect %q", got)
	}
	expect(do("POST", path(b, "unpublish"), nil, false), http.StatusSeeOther)
	wantPublished(t, pool, w.semester, 0)

	expect(do("GET", "/runs/999999/publish", nil, false), http.StatusNotFound)
	expect(do("POST", "/runs/999999/publish", none, false), http.StatusNotFound)
	expect(do("POST", "/runs/999999/unpublish", nil, false), http.StatusNotFound)
	expect(do("GET", "/runs/abc/publish", nil, false), http.StatusNotFound)
}
