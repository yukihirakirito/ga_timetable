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

// Chạy trên database test đã nạp bộ small (nhẹ hơn large, vẫn đủ để dựng snapshot hợp lệ).
// Mỗi test tự dọn bảng schedule_runs để không phụ thuộc thứ tự chạy.

func setup(t *testing.T) (*pgxpool.Pool, *runs.Service, *http.ServeMux) {
	t.Helper()
	pool := testdb.Pool(t, testdb.SeedSmall)
	if _, err := pool.Exec(context.Background(), "DELETE FROM schedule_runs"); err != nil {
		t.Fatalf("dọn schedule_runs: %v", err)
	}

	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("gốc repo: %v", err)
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
		t.Fatalf("đọc học kỳ: %v", err)
	}
	return id
}

// Tạo run là ghi một job PENDING kèm params đầy đủ và snapshot 2.0 đóng băng.
func TestTaoRunGhiJobPendingKemSnapshot(t *testing.T) {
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
		t.Fatalf("đọc run: %v", err)
	}
	if status != "PENDING" || worker != nil || startedAt != nil {
		t.Errorf("run mới: status=%s worker=%v started_at=%v, muốn PENDING và chưa ai nhận", status, worker, startedAt)
	}
	if version != "2.0" {
		t.Errorf("schema_version = %q, muốn 2.0", version)
	}
	if nSections == 0 {
		t.Error("input_snapshot không có lớp-môn nào")
	}

	// params phải đủ mọi trường (đã điền mặc định), đúng như worker.enqueue bên Python.
	var saved struct {
		GA      map[string]any `json:"ga"`
		Weights map[string]any `json:"weights"`
	}
	if err := json.Unmarshal(paramsJSON, &saved); err != nil {
		t.Fatalf("đọc params: %v", err)
	}
	if len(saved.GA) != 14 || len(saved.Weights) != 8 {
		t.Errorf("params lưu %d trường ga + %d weights, muốn 14 + 8", len(saved.GA), len(saved.Weights))
	}
	if saved.GA["generations"] != 3.0 || saved.GA["pop_size"] != 6.0 {
		t.Errorf("params không giữ thứ người dùng nhập: %v", saved.GA)
	}
	if saved.GA["stagnation"] != 60.0 || saved.Weights["hard"] != 10000.0 {
		t.Errorf("params không điền mặc định: %v %v", saved.GA, saved.Weights)
	}
}

// Params sai thì không được ghi gì vào DB.
func TestTaoRunTuChoiParamsSaiVaKhongGhiGi(t *testing.T) {
	pool, svc, _ := setup(t)
	ctx := context.Background()

	_, err := svc.Create(ctx, semesterID(t, pool), map[string]string{"ga.pop_size": "4", "ga.elite": "4"})
	if err == nil {
		t.Fatal("muốn lỗi vì elite >= pop_size")
	}
	var invalid *runs.InvalidInput
	if !errors.As(err, &invalid) {
		t.Fatalf("lỗi kiểu %T, muốn *runs.InvalidInput", err)
	}
	if !strings.Contains(strings.Join(invalid.Errors, " "), "elite") {
		t.Errorf("thông báo = %v", invalid.Errors)
	}

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schedule_runs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("đã ghi %d run dù params sai", n)
	}
}

func TestTaoRunBaoLoiKhiHocKyKhongTonTai(t *testing.T) {
	_, svc, _ := setup(t)
	if _, err := svc.Create(context.Background(), 9999, nil); err == nil {
		t.Fatal("muốn lỗi khi học kỳ không tồn tại")
	}
}

// Huỷ run PENDING: Go chốt luôn finished_at vì chưa worker nào nhận job.
func TestHuyRunPendingRoiKhongHuyLaiDuoc(t *testing.T) {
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
		t.Errorf("sau khi huỷ: status=%s finished_at=%v", status, finished)
	}

	if err := svc.Cancel(ctx, id); err == nil {
		t.Error("huỷ lần hai phải báo lỗi")
	}
	if err := svc.Cancel(ctx, 9999); err == nil {
		t.Error("huỷ run không tồn tại phải báo lỗi")
	}
}

// Ba trang HTML dựng được và nút huỷ chỉ hiện khi run còn huỷ được.
func TestCacTrangTraVeHTML(t *testing.T) {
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
				t.Fatalf("status = %d, muốn 200", w.Code)
			}
			body := w.Body.String()
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Errorf("trang thiếu %q", want)
				}
			}
			if strings.Contains(body, "Không đọc được dữ liệu") {
				t.Error("trang báo lỗi dù database bình thường")
			}
		})
	}

	// Run đã kết thúc thì không còn nút huỷ.
	if _, err := pool.Exec(ctx,
		"UPDATE schedule_runs SET status='DONE', started_at=now(), finished_at=now(), best_fitness=1234.5, hard_violations=0 WHERE id=$1",
		id); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, runPath, nil))
	if body := w.Body.String(); strings.Contains(body, "Huỷ lần chạy") {
		t.Error("run DONE vẫn hiện nút huỷ")
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/999999", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("run không tồn tại trả %d, muốn 404", w.Code)
	}
}

// Gửi form tạo run qua HTTP: thành công thì 303 sang trang tiến độ, sai thì 422 kèm lại form.
func TestFormTaoRunQuaHTTP(t *testing.T) {
	pool, _, mux := setup(t)
	sem := strconv.Itoa(int(semesterID(t, pool)))

	form := url.Values{"semester_id": {sem}, "ga.generations": {"2"}, "ga.pop_size": {"6"}}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, postForm("/runs", form))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, muốn 303. Thân: %s", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/runs/") {
		t.Errorf("Location = %q", loc)
	}

	bad := url.Values{"semester_id": {sem}, "ga.pop_size": {"ba mươi"}}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, postForm("/runs", bad))
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, muốn 422", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "ba mươi") || !strings.Contains(body, "phải là số nguyên") {
		t.Error("form không trả lại giá trị đã nhập kèm lỗi của ô đó")
	}

	// Huỷ qua htmx: trả 204 kèm HX-Redirect để htmx tự chuyển trang.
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
		t.Errorf("huỷ qua htmx: status=%d HX-Redirect=%q", w.Code, w.Header().Get("HX-Redirect"))
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, postForm("/runs/"+strconv.FormatInt(id, 10)+"/cancel", nil))
	if w.Code != http.StatusConflict {
		t.Errorf("huỷ run đã CANCELLED trả %d, muốn 409", w.Code)
	}
}

// Run đã kết thúc: SSE gửi cả đường hội tụ một lần rồi đóng, nên trang xem lại run cũ dùng
// đúng đường này để nạp biểu đồ.
func TestSSEGuiCaDuongHoiTuRoiDongVoiRunDaXong(t *testing.T) {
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
		t.Fatalf("status = %d, muốn 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}

	body := w.Body.String()
	if !strings.Contains(body, "retry: 2000") || !strings.Contains(body, "event: progress") {
		t.Fatalf("thân phản hồi không đúng dạng SSE:\n%s", body)
	}
	p := parseFirstEvent(t, body)
	if p.Status != "DONE" || !p.Done {
		t.Errorf("status=%s done=%v, muốn DONE và done", p.Status, p.Done)
	}
	if len(p.Points) != 3 || p.Last != 2 {
		t.Errorf("gửi %d điểm, last=%d, muốn 3 điểm và last=2", len(p.Points), p.Last)
	}
	if p.Fitness != "1234.5" || p.Hard != "0" || p.Duration != "1 phút 10 s" {
		t.Errorf("số hiển thị: fitness=%q cứng=%q thời gian=%q", p.Fitness, p.Hard, p.Duration)
	}
	if p.Points[0].Generation != 0 || p.Points[2].HardViolations != 0 {
		t.Errorf("điểm đầu/cuối sai: %+v", p.Points)
	}

	// from: chỉ nhận thế hệ mới hơn, để tải lại trang không phải nhận lại cả đường hội tụ.
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/"+strconv.FormatInt(id, 10)+"/progress?from=1", nil))
	if p := parseFirstEvent(t, w.Body.String()); len(p.Points) != 1 || p.Points[0].Generation != 2 {
		t.Errorf("from=1 trả %d điểm: %+v", len(p.Points), p.Points)
	}
}

// Run đang chạy: SSE giữ kết nối và gửi tiếp, client rời trang thì handler thoát.
func TestSSEGiuKetNoiVoiRunDangChay(t *testing.T) {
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
		t.Fatalf("mở SSE: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	// Đọc tới thông điệp đầu tiên: phải tới ngay, không đợi hết run.
	sc := bufio.NewScanner(resp.Body)
	var data string
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data: ") {
			data = strings.TrimPrefix(sc.Text(), "data: ")
			break
		}
	}
	if data == "" {
		t.Fatal("không nhận được thông điệp nào")
	}
	var p runs.Progress
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		t.Fatalf("đọc JSON %q: %v", data, err)
	}
	if p.Status != "RUNNING" || p.Done {
		t.Errorf("status=%s done=%v, muốn RUNNING và chưa done", p.Status, p.Done)
	}
	if len(p.Points) != 2 {
		t.Errorf("gửi %d điểm, muốn 2", len(p.Points))
	}
	// Kết nối vẫn mở (handler đang đợi nhịp sau); huỷ request là handler thoát.
	cancel()
}

func TestSSEBaoLoiVoiRunKhongTonTai(t *testing.T) {
	_, _, mux := setup(t)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/999999/progress", nil))
	if !strings.Contains(w.Body.String(), "event: gone") {
		t.Errorf("muốn event gone, nhận:\n%s", w.Body.String())
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/runs/1/progress?from=abc", nil))
	if w.Code != http.StatusBadRequest {
		t.Errorf("from=abc trả %d, muốn 400", w.Code)
	}
}

// --- tiện ích -----------------------------------------------------------------

// seedProgress ghi n thế hệ giả vào run_progress (bình thường worker Python ghi):
// fitness giảm dần, vi phạm cứng về 0 ở thế hệ cuối.
func seedProgress(t *testing.T, pool *pgxpool.Pool, runID int64, n int) {
	t.Helper()
	for g := 0; g < n; g++ {
		_, err := pool.Exec(context.Background(), `
			INSERT INTO run_progress (run_id, generation, best_fitness, avg_fitness, hard_violations, elapsed_ms)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			runID, g, 5000.0-float64(g)*100, 6000.0-float64(g)*100, n-1-g, (g+1)*500)
		if err != nil {
			t.Fatalf("ghi run_progress: %v", err)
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
			t.Fatalf("đọc JSON của SSE: %v", err)
		}
		return p
	}
	t.Fatalf("không có dòng data: trong\n%s", body)
	return runs.Progress{}
}

// testLogger: handler ghi log lỗi, test không cần thấy.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func postForm(path string, form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}
