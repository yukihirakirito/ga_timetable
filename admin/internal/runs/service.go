// Package runs creates scheduling runs, follows their progress and cancels them.
//
// The GA itself runs in the Python worker. Creating a run only inserts a PENDING row into
// schedule_runs with two frozen inputs: the params (contracts/run_params.schema.json) and the
// input snapshot (internal/snapshot). Workers claim rows with SELECT ... FOR UPDATE SKIP LOCKED.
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

// Store lists the queries this package needs. It embeds snapshot.Store because creating a run
// builds a snapshot first.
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

// ParamsSchema returns the contract the run form is generated from.
func (s *Service) ParamsSchema() *ParamsSchema { return s.params }

// InvalidInput reports a problem the user can fix: bad params, or a semester whose data cannot
// be scheduled yet. Handlers detect it with errors.As and answer 422 with the form instead of 500.
type InvalidInput struct {
	Errors      []string          // messages for the page
	FieldErrors map[string]string // messages attached to form fields
}

func (e *InvalidInput) Error() string {
	return "invalid input: " + strings.Join(e.Errors, "; ")
}

// ErrCannotCancel means the run has already finished (DONE, FAILED or CANCELLED).
var ErrCannotCancel = errors.New("run is not cancellable")

// ErrNotFound means there is no run with that ID.
var ErrNotFound = errors.New("run not found")

// Semester is an option of the semester select box.
type Semester struct {
	ID   int32
	Name string
}

func (s *Service) Semesters(ctx context.Context) ([]Semester, error) {
	rows, err := s.store.ListSemesters(ctx)
	if err != nil {
		return nil, fmt.Errorf("list semesters: %w", err)
	}
	out := make([]Semester, 0, len(rows))
	for _, r := range rows {
		out = append(out, Semester{ID: r.ID, Name: r.Name})
	}
	return out, nil
}

// Create stores a PENDING run for the semester and returns its ID.
//
// Params are checked first because that is cheap and where mistakes usually are; the snapshot
// needs queries over the whole semester. The snapshot is validated against the contract the
// worker uses, so bad data shows up now instead of as a FAILED run later.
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
		return 0, fmt.Errorf("insert run: %w", err)
	}
	return row.ID, nil
}

// Row is one line of the run list.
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
	Published  bool // the run is the published timetable of its semester
}

// List returns the latest runs. A nil semesterID means all semesters.
func (s *Service) List(ctx context.Context, semesterID *int32, limit int32) ([]Row, error) {
	rows, err := s.store.ListRuns(ctx, store.ListRunsParams{SemesterID: semesterID, Lim: limit})
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, Row{
			ID: r.ID, Semester: r.SemesterName, Status: r.Status, Published: r.Published,
			Fitness: formatFloat(r.BestFitness), Hard: formatInt(r.HardViolations),
			Soft: formatFloat(r.SoftPenalty), CreatedAt: r.CreatedAt,
			FinishedAt: deref(r.FinishedAt),
			Duration:   duration(r.Status, r.StartedAt, r.FinishedAt, s.now()),
		})
	}
	return out, nil
}

type Violation struct {
	Code     string
	Severity string
	Count    int32
}

// Detail is everything the run detail page shows.
type Detail struct {
	ID               int64
	SemesterID       int32
	Semester         string
	Status           string
	Worker           string
	Params           []Section // stored params, in contract order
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
	LastGeneration   int32 // -1 before the first generation; where the progress stream starts
	Generations      int   // generations in params, the length of the chart's x axis
	Error            string
	Violations       []Violation
	Live             bool // PENDING or RUNNING: the page follows progress
	CanCancel        bool
	Published        bool
}

func (s *Service) Get(ctx context.Context, id int64) (Detail, error) {
	var out Detail
	r, err := s.store.GetRun(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrNotFound
		}
		return out, fmt.Errorf("get run %d: %w", id, err)
	}

	values, err := s.params.Values(r.Params)
	if err != nil {
		return out, fmt.Errorf("params of run %d: %w", id, err)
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
	out.Published = r.Published

	vs, err := s.store.CountRunViolations(ctx, id)
	if err != nil {
		return out, fmt.Errorf("count violations of run %d: %w", id, err)
	}
	out.Violations = make([]Violation, 0, len(vs))
	for _, v := range vs {
		out.Violations = append(out.Violations, Violation{Code: v.Code, Severity: v.Severity, Count: v.N})
	}
	return out, nil
}

// Cancel moves a PENDING or RUNNING run to CANCELLED. A worker running it notices at its next
// heartbeat and stops on its own, so there is nothing to wait for here.
func (s *Service) Cancel(ctx context.Context, id int64) error {
	if _, err := s.store.CancelRun(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrCannotCancel
		}
		return err
	}
	return nil
}

// Point is one generation of the convergence curve.
type Point struct {
	Generation     int32   `json:"g"`
	BestFitness    float64 `json:"best"`
	AvgFitness     float64 `json:"avg"`
	HardViolations int32   `json:"hard"`
	ElapsedMs      int32   `json:"ms"`
}

// Progress is the current run state plus the generations not sent yet.
type Progress struct {
	Status   string  `json:"status"`
	Fitness  string  `json:"fitness"`
	Hard     string  `json:"hard"`
	Soft     string  `json:"soft"`
	Duration string  `json:"duration"`
	Error    string  `json:"error"`
	Points   []Point `json:"points"`
	Last     int32   `json:"last"` // newest generation sent; the next request starts after it
	Done     bool    `json:"done"` // the run has finished and the client should close
}

// ProgressAfter returns the run state and the generations after after. It runs every second
// while the GA works, so it only reads and holds no transaction.
func (s *Service) ProgressAfter(ctx context.Context, id int64, after int32) (Progress, error) {
	var out Progress
	st, err := s.store.GetRunState(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrNotFound
		}
		return out, fmt.Errorf("get state of run %d: %w", id, err)
	}
	rows, err := s.store.ListRunProgress(ctx, store.ListRunProgressParams{RunID: id, Generation: after})
	if err != nil {
		return out, fmt.Errorf("list progress of run %d: %w", id, err)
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
