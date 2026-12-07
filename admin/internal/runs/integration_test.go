package runs_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/runs"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// These tests use the small seed, which is enough for a valid snapshot. Each test empties
// schedule_runs first so that test order does not matter.

func setup(t *testing.T) (*pgxpool.Pool, *runs.Service, *http.ServeMux) {
	t.Helper()
	pool := testdb.Pool(t, testdb.SeedSmall)
	if _, err := pool.Exec(context.Background(), "DELETE FROM schedule_runs"); err != nil {
		t.Fatalf("empty schedule_runs: %v", err)
	}

	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	validator, err := snapshot.NewValidator(snapshot.SchemaPath(root))
	if err != nil {
		t.Fatalf("NewValidator: %v", err)
	}
	params, err := runs.NewParamsSchema(runs.ParamsSchemaPath(root))
	if err != nil {
		t.Fatalf("NewParamsSchema: %v", err)
	}
	renderer, err := web.NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}

	svc := runs.NewService(store.New(pool), params, validator)
	mux := http.NewServeMux()
	runs.NewHandler(svc, renderer, testLogger()).Routes(mux)
	return pool, svc, mux
}

func semesterID(t *testing.T, pool *pgxpool.Pool) int32 {
	t.Helper()
	var id int32
	if err := pool.QueryRow(context.Background(), "SELECT id FROM semesters ORDER BY id LIMIT 1").Scan(&id); err != nil {
		t.Fatalf("get semester: %v", err)
	}
	return id
}

// Creating a run stores a PENDING job with complete params and a frozen 2.0 snapshot.
func TestCreateRunStoresPendingJob(t *testing.T) {
	pool, svc, _ := setup(t)
	ctx := context.Background()
	sem := semesterID(t, pool)

	id, err := svc.Create(ctx, sem, map[string]string{"ga.generations": "3", "ga.pop_size": "6", "ga.local_search": "true"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	var (
		status     string
		paramsJSON []byte
		version    string
		nSections  int
		worker     *string
		startedAt  *time.Time
	)
	err = pool.QueryRow(ctx, `
		SELECT status, params, input_snapshot->>'schema_version',
		       jsonb_array_length(input_snapshot->'sections'), worker_id, started_at
		FROM schedule_runs WHERE id = $1`, id).
		Scan(&status, &paramsJSON, &version, &nSections, &worker, &startedAt)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if status != "PENDING" || worker != nil || startedAt != nil {
		t.Errorf("new run: status=%s worker=%v started_at=%v, want PENDING and unclaimed", status, worker, startedAt)
	}
	if version != "2.0" {
		t.Errorf("schema_version = %q, want 2.0", version)
	}
	if nSections == 0 {
		t.Error("input_snapshot has no sections")
	}

	// params must hold every field, defaults included, as the solver's enqueue stores them.
	var saved struct {
		GA      map[string]any `json:"ga"`
		Weights map[string]any `json:"weights"`
	}
	if err := json.Unmarshal(paramsJSON, &saved); err != nil {
		t.Fatalf("parse params: %v", err)
	}
	if len(saved.GA) != 14 || len(saved.Weights) != 8 {
		t.Errorf("params hold %d ga + %d weights fields, want 14 + 8", len(saved.GA), len(saved.Weights))
	}
	if saved.GA["generations"] != 3.0 || saved.GA["pop_size"] != 6.0 {
		t.Errorf("params lost the user input: %v", saved.GA)
	}
	if saved.GA["stagnation"] != 60.0 || saved.Weights["hard"] != 10000.0 {
		t.Errorf("params lack defaults: %v %v", saved.GA, saved.Weights)
	}
}

func TestCreateRunRejectsBadParams(t *testing.T) {
	pool, svc, _ := setup(t)
	ctx := context.Background()

	_, err := svc.Create(ctx, semesterID(t, pool), map[string]string{"ga.pop_size": "4", "ga.elite": "4"})
	if err == nil {
		t.Fatal("want an error for elite >= pop_size")
	}
	var invalid *runs.InvalidInput
	if !errors.As(err, &invalid) {
		t.Fatalf("error type %T, want *runs.InvalidInput", err)
	}
	if !strings.Contains(strings.Join(invalid.Errors, " "), "elite") {
		t.Errorf("messages = %v", invalid.Errors)
	}

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schedule_runs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("stored %d runs despite bad params", n)
	}
}

func TestCreateRunMissingSemester(t *testing.T) {
	_, svc, _ := setup(t)
	if _, err := svc.Create(context.Background(), 9999, nil); err == nil {
		t.Fatal("want an error for a missing semester")
	}
}

// No worker holds a PENDING run, so cancelling it sets finished_at right away.
func TestCancelPendingRunOnce(t *testing.T) {
	pool, svc, _ := setup(t)
	ctx := context.Background()
	id, err := svc.Create(ctx, semesterID(t, pool), map[string]string{"ga.generations": "1"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := svc.Cancel(ctx, id); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	var status string
	var finished *time.Time
	if err := pool.QueryRow(ctx, "SELECT status, finished_at FROM schedule_runs WHERE id = $1", id).
		Scan(&status, &finished); err != nil {
		t.Fatal(err)
	}
	if status != "CANCELLED" || finished == nil {
		t.Errorf("after cancel: status=%s finished_at=%v", status, finished)
	}

	if err := svc.Cancel(ctx, id); err == nil {
		t.Error("second cancel succeeded, want an error")
	}
	if err := svc.Cancel(ctx, 9999); err == nil {
		t.Error("cancelling a missing run succeeded, want an error")
	}
}

// The three pages render, and the cancel button shows only while the run can be cancelled.
func TestRunPagesRenderHTML(t *testing.T) {
	pool, svc, mux := setup(t)
	ctx := context.Background()
	id, err := svc.Create(ctx, semesterID(t, pool), map[string]string{"ga.generations": "2"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	runPath := "/runs/" + strconv.FormatInt(id, 10)

	cases := []struct {
		path string
		want []string
	}{
		{"/runs", []string{"Chạy xếp lịch", "Tạo lần chạy mới", "#" + strconv.FormatInt(id, 10), "PENDING"}},
		{"/runs/new", []string{"pop_size", "generations", "Trọng số điểm phạt", "Tạo và đưa vào hàng đợi"}},
		{runPath, []string{"PENDING", "Đường hội tụ", "Huỷ lần chạy", "Tham số đã dùng", "progress.js"}},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", w.Code)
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

	if _, err := pool.Exec(ctx,
		"UPDATE schedule_runs SET status='DONE', started_at=now(), finished_at=now(), best_fitness=1234.5, hard_violations=0 WHERE id=$1",
		id); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, runPath, nil))
	if body := w.Body.String(); strings.Contains(body, "Huỷ lần chạy") || !strings.Contains(body, runPath+"/publish") {
		t.Error("DONE run: cancel button shown or publish link missing")
	}

	// Once published, the run says so on both pages and offers to unpublish instead.
	if _, err := pool.Exec(ctx, "UPDATE semesters SET published_run_id = $1 WHERE id = $2", id, semesterID(t, pool)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, want string }{{runPath, runPath + "/unpublish"}, {"/runs", "Đang công bố"}} {
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, c.path, nil))
		if body := w.Body.String(); !strings.Contains(body, "Đang công bố") || !strings.Contains(body, c.want) {
			t.Errorf("%s of a published run is missing %q", c.path, c.want)
		}
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/999999", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("missing run: status %d, want 404", w.Code)
	}
}

// A valid form redirects (303) to the progress page; an invalid one gets 422 and the form again.
func TestCreateRunFormOverHTTP(t *testing.T) {
	pool, _, mux := setup(t)
	sem := strconv.Itoa(int(semesterID(t, pool)))

	form := url.Values{"semester_id": {sem}, "ga.generations": {"2"}, "ga.pop_size": {"6"}}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, postForm("/runs", form))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/runs/") {
		t.Errorf("Location = %q", loc)
	}

	bad := url.Values{"semester_id": {sem}, "ga.pop_size": {"thirty"}}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, postForm("/runs", bad))
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "thirty") || !strings.Contains(body, "phải là số nguyên") {
		t.Error("form lost the input or its field error")
	}

	// Through htmx, cancel answers 204 with HX-Redirect and htmx navigates.
	var id int64
	if err := pool.QueryRow(context.Background(),
		"SELECT id FROM schedule_runs ORDER BY id DESC LIMIT 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	r := postForm("/runs/"+strconv.FormatInt(id, 10)+"/cancel", nil)
	r.Header.Set("HX-Request", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent || w.Header().Get("HX-Redirect") == "" {
		t.Errorf("htmx cancel: status=%d HX-Redirect=%q", w.Code, w.Header().Get("HX-Redirect"))
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, postForm("/runs/"+strconv.FormatInt(id, 10)+"/cancel", nil))
	if w.Code != http.StatusConflict {
		t.Errorf("cancel of CANCELLED run: status %d, want 409", w.Code)
	}
}

func TestSSESendsCurveAndClosesFinishedRun(t *testing.T) {
	pool, svc, mux := setup(t)
	ctx := context.Background()
	id, err := svc.Create(ctx, semesterID(t, pool), map[string]string{"ga.generations": "3"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	seedProgress(t, pool, id, 3)
	if _, err := pool.Exec(ctx, `
		UPDATE schedule_runs SET status='DONE', started_at=now() - interval '70 seconds', finished_at=now(),
		       best_fitness=1234.5, hard_violations=0, soft_penalty=1234.5 WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/"+strconv.FormatInt(id, 10)+"/progress?from=-1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}

	body := w.Body.String()
	if !strings.Contains(body, "retry: 2000") || !strings.Contains(body, "event: progress") {
		t.Fatalf("body is not an event stream:\n%s", body)
	}
	p := parseFirstEvent(t, body)
	if p.Status != "DONE" || !p.Done {
		t.Errorf("status=%s done=%v, want DONE and done", p.Status, p.Done)
	}
	if len(p.Points) != 3 || p.Last != 2 {
		t.Errorf("sent %d points, last=%d, want 3 points and last=2", len(p.Points), p.Last)
	}
	if p.Fitness != "1234.5" || p.Hard != "0" || p.Duration != "1 phút 10 s" {
		t.Errorf("display values: fitness=%q hard=%q duration=%q", p.Fitness, p.Hard, p.Duration)
	}
	if p.Points[0].Generation != 0 || p.Points[2].HardViolations != 0 {
		t.Errorf("wrong first or last point: %+v", p.Points)
	}

	// from limits the stream to newer generations.
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/"+strconv.FormatInt(id, 10)+"/progress?from=1", nil))
	if p := parseFirstEvent(t, w.Body.String()); len(p.Points) != 1 || p.Points[0].Generation != 2 {
		t.Errorf("from=1 sent %d points: %+v", len(p.Points), p.Points)
	}
}

// For a running run the stream stays open, and the handler returns when the client leaves.
func TestSSEKeepsRunningRunOpen(t *testing.T) {
	pool, svc, mux := setup(t)
	ctx := context.Background()
	id, err := svc.Create(ctx, semesterID(t, pool), map[string]string{"ga.generations": "100"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	seedProgress(t, pool, id, 2)
	if _, err := pool.Exec(ctx, `
		UPDATE schedule_runs SET status='RUNNING', worker_id='test', started_at=now(), heartbeat_at=now()
		WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(mux)
	defer srv.Close()

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet,
		srv.URL+"/runs/"+strconv.FormatInt(id, 10)+"/progress", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// The first message must arrive at once, not when the run ends.
	sc := bufio.NewScanner(resp.Body)
	var data string
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data: ") {
			data = strings.TrimPrefix(sc.Text(), "data: ")
			break
		}
	}
	if data == "" {
		t.Fatal("no message received")
	}
	var p runs.Progress
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		t.Fatalf("parse %q: %v", data, err)
	}
	if p.Status != "RUNNING" || p.Done {
		t.Errorf("status=%s done=%v, want RUNNING and not done", p.Status, p.Done)
	}
	if len(p.Points) != 2 {
		t.Errorf("sent %d points, want 2", len(p.Points))
	}
	// The handler is waiting for the next tick; cancelling the request must make it return.
	cancel()
}

func TestSSEUnknownRun(t *testing.T) {
	_, _, mux := setup(t)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/999999/progress", nil))
	if !strings.Contains(w.Body.String(), "event: gone") {
		t.Errorf("want a gone event, got:\n%s", w.Body.String())
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/1/progress?from=abc", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("from=abc: status %d, want 400", w.Code)
	}
}

// seedProgress writes n fake generations to run_progress, as the worker would: fitness falls and
// hard violations reach 0 in the last one.
func seedProgress(t *testing.T, pool *pgxpool.Pool, runID int64, n int) {
	t.Helper()
	for g := 0; g < n; g++ {
		_, err := pool.Exec(context.Background(), `
			INSERT INTO run_progress (run_id, generation, best_fitness, avg_fitness, hard_violations, elapsed_ms)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			runID, g, 5000.0-float64(g)*100, 6000.0-float64(g)*100, n-1-g, (g+1)*500)
		if err != nil {
			t.Fatalf("insert run_progress: %v", err)
		}
	}
}

func parseFirstEvent(t *testing.T, body string) runs.Progress {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var p runs.Progress
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &p); err != nil {
			t.Fatalf("parse event data: %v", err)
		}
		return p
	}
	t.Fatalf("no data: line in\n%s", body)
	return runs.Progress{}
}

// testLogger discards the handler's logs.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func postForm(path string, form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}
