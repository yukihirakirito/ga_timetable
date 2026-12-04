// Package runs là tính năng "chạy xếp lịch" (mốc G3): tạo job cho worker Python, theo dõi tiến độ,
// huỷ job.
//
// Go **không** chạy GA. Tạo run chỉ là ghi một dòng PENDING vào schedule_runs kèm hai thứ đóng băng:
// params (theo contracts/run_params.schema.json) và input_snapshot (xem internal/snapshot).
// Worker Python tự nhận job bằng SELECT ... FOR UPDATE SKIP LOCKED.
package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
)

// Store gom đúng các truy vấn tính năng này cần. snapshot.Store được nhúng vào vì tạo run phải
// dựng snapshot trước; struct Queries do sqlc sinh thoả mãn cả hai.
type Store interface {
	snapshot.Store
	ListSemesters(ctx context.Context) ([]store.Semester, error)
	CreateRun(ctx context.Context, arg store.CreateRunParams) (store.CreateRunRow, error)
	ListRuns(ctx context.Context, arg store.ListRunsParams) ([]store.ListRunsRow, error)
	GetRun(ctx context.Context, id int64) (store.GetRunRow, error)
	GetRunState(ctx context.Context, id int64) (store.GetRunStateRow, error)
	ListRunProgress(ctx context.Context, arg store.ListRunProgressParams) ([]store.ListRunProgressRow, error)
	CancelRun(ctx context.Context, id int64) (string, error)
	CountRunViolations(ctx context.Context, id int64) ([]store.CountRunViolationsRow, error)
}

type Service struct {
	store     Store
	params    *ParamsSchema
	validator *snapshot.Validator
	now       func() time.Time
}

func NewService(s Store, params *ParamsSchema, v *snapshot.Validator) *Service {
	return &Service{store: s, params: params, validator: v, now: time.Now}
}

// ParamsSchema cho handler dùng để sinh form.
func (s *Service) ParamsSchema() *ParamsSchema { return s.params }

// --- lỗi -----------------------------------------------------------------------

// InvalidInput là lỗi do dữ liệu người dùng gửi lên (params sai, snapshot của học kỳ chưa đủ điều
// kiện xếp lịch), khác với lỗi hệ thống. Handler phân biệt bằng errors.As để trả 422 kèm form
// thay vì 500.
type InvalidInput struct {
	Errors      []string          // thông báo để hiện trên trang
	FieldErrors map[string]string // lỗi gắn vào từng trường của form
}

func (e *InvalidInput) Error() string {
	return "dữ liệu không hợp lệ: " + strings.Join(e.Errors, "; ")
}

// ErrCannotCancel: run đã kết thúc (DONE/FAILED/CANCELLED) thì không huỷ được nữa.
var ErrCannotCancel = errors.New("run không ở trạng thái huỷ được")

// ErrNotFound: không có run với id đó.
var ErrNotFound = errors.New("không có run này")

// --- tạo run -------------------------------------------------------------------

// Semester là một học kỳ trong ô chọn của form.
type Semester struct {
	ID   int32
	Name string
}

func (s *Service) Semesters(ctx context.Context) ([]Semester, error) {
	rows, err := s.store.ListSemesters(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Semester, 0, len(rows))
	for _, r := range rows {
		out = append(out, Semester{ID: r.ID, Name: r.Name})
	}
	return out, nil
}

// Create dựng snapshot + params rồi ghi một run PENDING. Trả về id của run.
//
// Thứ tự kiểm tra có chủ ý: params trước (rẻ, lỗi thường ở đây), snapshot sau (phải truy vấn
// cả học kỳ). Snapshot được kiểm tra bằng đúng hợp đồng dùng chung với Python, nên lỗi dữ liệu
// hiện ngay lúc bấm tạo chứ không đợi worker chạy rồi mới FAILED.
func (s *Service) Create(ctx context.Context, semesterID int32, values map[string]string) (int64, error) {
	params, fieldErrors, errs := s.params.ParseForm(values)
	errs = append(errs, s.params.ValidateParams(params)...)
	if len(errs) > 0 || len(fieldErrors) > 0 {
		return 0, &InvalidInput{Errors: errs, FieldErrors: fieldErrors}
	}

	snap, err := snapshot.Build(ctx, s.store, semesterID, s.now())
	if err != nil {
		return 0, &InvalidInput{Errors: []string{"không dựng được dữ liệu đầu vào: " + err.Error()}}
	}
	if errs := s.validator.Validate(snap); len(errs) > 0 {
		return 0, &InvalidInput{Errors: append([]string{
			"dữ liệu học kỳ chưa xếp lịch được:"}, errs...)}
	}

	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return 0, err
	}
	snapJSON, err := json.Marshal(snap)
	if err != nil {
		return 0, err
	}
	row, err := s.store.CreateRun(ctx, store.CreateRunParams{
		SemesterID: semesterID, Params: paramsJSON, InputSnapshot: snapJSON,
	})
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}

// --- danh sách -----------------------------------------------------------------

// Row là một dòng trong bảng danh sách run.
type Row struct {
	ID         int64
	Semester   string
	Status     string
	Fitness    string
	Hard       string
	Soft       string
	CreatedAt  time.Time
	FinishedAt time.Time
	Duration   string
}

// List trả về các run gần nhất; semesterID nil là tất cả học kỳ.
func (s *Service) List(ctx context.Context, semesterID *int32, limit int32) ([]Row, error) {
	rows, err := s.store.ListRuns(ctx, store.ListRunsParams{SemesterID: semesterID, Lim: limit})
	if err != nil {
		return nil, err
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, Row{
			ID: r.ID, Semester: r.SemesterName, Status: r.Status,
			Fitness: formatFloat(r.BestFitness), Hard: formatInt(r.HardViolations),
			Soft: formatFloat(r.SoftPenalty), CreatedAt: r.CreatedAt,
			FinishedAt: deref(r.FinishedAt),
			Duration:   duration(r.Status, r.StartedAt, r.FinishedAt, s.now()),
		})
	}
	return out, nil
}

// --- chi tiết ------------------------------------------------------------------

type Violation struct {
	Code     string
	Severity string
	Count    int32
}

// Detail là toàn bộ dữ liệu trang chi tiết một run.
type Detail struct {
	ID               int64
	SemesterID       int32
	Semester         string
	Status           string
	Worker           string
	Params           []Section // params đã lưu, hiện theo đúng thứ tự trong hợp đồng
	Fitness          string
	Hard             string
	Soft             string
	CreatedAt        time.Time
	StartedAt        time.Time
	FinishedAt       time.Time
	Heartbeat        time.Time
	Duration         string
	TemplateSessions int64
	CalendarSessions int64
	LastGeneration   int32 // -1 nếu chưa có thế hệ nào; cũng là con trỏ bắt đầu cho SSE
	Generations      int   // số thế hệ tối đa trong params, để vẽ trục x
	Error            string
	Violations       []Violation
	Live             bool // PENDING/RUNNING: trang mở SSE theo dõi
	CanCancel        bool
}

func (s *Service) Get(ctx context.Context, id int64) (Detail, error) {
	var out Detail
	r, err := s.store.GetRun(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrNotFound
		}
		return out, err
	}

	values, err := s.params.Values(r.Params)
	if err != nil {
		return out, fmt.Errorf("đọc params của run %d: %w", id, err)
	}

	out = Detail{
		ID: r.ID, SemesterID: r.SemesterID, Semester: r.SemesterName, Status: r.Status,
		Worker: derefString(r.WorkerID), Params: s.params.Form(values, nil),
		Fitness: formatFloat(r.BestFitness), Hard: formatInt(r.HardViolations),
		Soft:      formatFloat(r.SoftPenalty),
		CreatedAt: r.CreatedAt, StartedAt: deref(r.StartedAt), FinishedAt: deref(r.FinishedAt),
		Heartbeat:        deref(r.HeartbeatAt),
		Duration:         duration(r.Status, r.StartedAt, r.FinishedAt, s.now()),
		TemplateSessions: r.TemplateSessions, CalendarSessions: r.CalendarSessions,
		LastGeneration: r.LastGeneration, Generations: generationsOf(values),
		Error: derefString(r.Error),
		Live:  r.Status == "PENDING" || r.Status == "RUNNING",
	}
	out.CanCancel = out.Live

	vs, err := s.store.CountRunViolations(ctx, id)
	if err != nil {
		return out, err
	}
	out.Violations = make([]Violation, 0, len(vs))
	for _, v := range vs {
		out.Violations = append(out.Violations, Violation{Code: v.Code, Severity: v.Severity, Count: v.N})
	}
	return out, nil
}

// --- huỷ -----------------------------------------------------------------------

// Cancel đổi PENDING/RUNNING thành CANCELLED. Worker đang chạy phát hiện mất quyền ở nhịp
// heartbeat kế tiếp rồi tự dừng, nên ở đây không cần đợi.
func (s *Service) Cancel(ctx context.Context, id int64) error {
	if _, err := s.store.CancelRun(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCannotCancel
		}
		return err
	}
	return nil
}

// --- tiến độ (cho SSE) ---------------------------------------------------------

// Point là một thế hệ trên đường hội tụ.
type Point struct {
	Generation     int32   `json:"g"`
	BestFitness    float64 `json:"best"`
	AvgFitness     float64 `json:"avg"`
	HardViolations int32   `json:"hard"`
	ElapsedMs      int32   `json:"ms"`
}

// Progress là một lát tiến độ: trạng thái hiện tại + những thế hệ chưa gửi.
type Progress struct {
	Status   string  `json:"status"`
	Fitness  string  `json:"fitness"`
	Hard     string  `json:"hard"`
	Soft     string  `json:"soft"`
	Duration string  `json:"duration"`
	Error    string  `json:"error"`
	Points   []Point `json:"points"`
	Last     int32   `json:"last"` // thế hệ mới nhất đã gửi, dùng làm con trỏ cho lần sau
	Done     bool    `json:"done"` // run đã kết thúc: client đóng kết nối
}

// ProgressAfter đọc trạng thái run cộng các thế hệ có generation > after.
// Chỉ đọc bảng, không giữ transaction: hàm này được gọi mỗi giây trong lúc GA chạy.
func (s *Service) ProgressAfter(ctx context.Context, id int64, after int32) (Progress, error) {
	var out Progress
	st, err := s.store.GetRunState(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrNotFound
		}
		return out, err
	}
	rows, err := s.store.ListRunProgress(ctx, store.ListRunProgressParams{RunID: id, Generation: after})
	if err != nil {
		return out, err
	}

	out = Progress{
		Status:   st.Status,
		Fitness:  formatFloat(st.BestFitness),
		Hard:     formatInt(st.HardViolations),
		Soft:     formatFloat(st.SoftPenalty),
		Duration: duration(st.Status, st.StartedAt, st.FinishedAt, s.now()),
		Error:    derefString(st.Error),
		Points:   make([]Point, 0, len(rows)),
		Last:     after,
		Done:     st.Status != "PENDING" && st.Status != "RUNNING",
	}
	for _, r := range rows {
		out.Points = append(out.Points, Point{
			Generation: r.Generation, BestFitness: r.BestFitness, AvgFitness: r.AvgFitness,
			HardViolations: r.HardViolations, ElapsedMs: r.ElapsedMs,
		})
		out.Last = r.Generation
	}
	return out, nil
}
