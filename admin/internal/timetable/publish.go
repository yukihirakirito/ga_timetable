package timetable

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// maxUncovered is how many unscheduled sections the publish page names.
const maxUncovered = 10

// ErrPublishChanged means another run was published or unpublished for the semester after the
// confirmation page was opened, so the choice made there no longer holds.
var ErrPublishChanged = errors.New("published run changed")

// NotPublishable lists why a run cannot be published.
type NotPublishable struct{ Reasons []string }

func (e *NotPublishable) Error() string { return fmt.Sprintf("run not publishable: %v", e.Reasons) }

// RunFigures are the numbers the publish page compares between two runs of a semester.
type RunFigures struct {
	ID       int64
	Fitness  string
	Hard     string
	Sessions int64
}

// Publish is what the publish page shows and what publishing checks.
type Publish struct {
	RunID      int64
	SemesterID int32
	Semester   string
	Status     string
	Run        RunFigures
	Previous   *RunFigures // the run the semester publishes now, nil when none
	Sections   int64       // sections of the semester
	Covered    int64       // sections the run schedules
	Uncovered  []string    // the first maxUncovered sections the run does not schedule
	Conflicts  bool        // the SQL check found a clash or a session without a room
	Reasons    []string    // why the run cannot be published; empty when it can
}

// Current reports whether the run is the one its semester publishes.
func (p Publish) Current() bool { return p.Previous != nil && p.Previous.ID == p.RunID }

// CanPublish reports whether the page offers to publish the run.
func (p Publish) CanPublish() bool { return len(p.Reasons) == 0 && !p.Current() }

// MoreUncovered is how many unscheduled sections the page does not name.
func (p Publish) MoreUncovered() int64 { return p.Sections - p.Covered - int64(len(p.Uncovered)) }

// PreviousToken is the published run as the confirmation form sends it back, empty when none.
func (p Publish) PreviousToken() string {
	if p.Previous == nil {
		return ""
	}
	return strconv.FormatInt(p.Previous.ID, 10)
}

// PublishState checks whether a run can be published. The checks do not trust the solver: the
// conflict check reads the calendar the way the conflict page does, and coverage is counted
// against the sections the semester has now, which may have grown since the run.
func (s *Service) PublishState(ctx context.Context, runID int64) (Publish, error) {
	st, err := s.store.GetPublishState(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Publish{}, ErrNotFound
	}
	if err != nil {
		return Publish{}, fmt.Errorf("publish state of run %d: %w", runID, err)
	}
	p := Publish{
		RunID: st.ID, SemesterID: st.SemesterID, Semester: st.SemesterName, Status: st.Status,
		Run:      RunFigures{ID: st.ID, Fitness: formatFitness(st.BestFitness), Hard: formatCount(st.HardViolations), Sessions: st.Sessions},
		Sections: st.Sections, Covered: st.Covered,
	}
	if st.PublishedRunID != nil {
		p.Previous = &RunFigures{ID: *st.PublishedRunID, Fitness: formatFitness(st.PublishedFitness),
			Hard: formatCount(st.PublishedHard), Sessions: st.PublishedSessions}
	}

	if st.Status != "DONE" {
		// A run that is not DONE has no final calendar to check.
		p.Reasons = append(p.Reasons, "Lần chạy đang ở trạng thái "+st.Status+": chỉ công bố được lần chạy đã xong (DONE).")
		return p, nil
	}
	if st.HardViolations != nil && *st.HardViolations > 0 {
		p.Reasons = append(p.Reasons, fmt.Sprintf("Solver báo %d vi phạm cứng.", *st.HardViolations))
	}

	rep, err := s.Conflicts(ctx, runID)
	if err != nil {
		return Publish{}, err
	}
	if !rep.Clean() {
		p.Conflicts = true
		msg := "Kiểm tra trùng lịch tìm thấy"
		sep := ": "
		for _, c := range rep.Checks {
			if c.Pairs > 0 {
				msg += fmt.Sprintf("%s%d cặp buổi trùng theo %s", sep, c.Pairs, strings.ToLower(c.Title))
				sep = ", "
			}
		}
		if rep.NoRoom > 0 {
			msg += fmt.Sprintf("%s%d buổi chưa có phòng", sep, rep.NoRoom)
		}
		p.Reasons = append(p.Reasons, msg+".")
	}

	if st.Covered < st.Sections {
		rows, err := s.store.ListUncoveredSections(ctx, store.ListUncoveredSectionsParams{RunID: runID, Lim: maxUncovered})
		if err != nil {
			return Publish{}, fmt.Errorf("uncovered sections of run %d: %w", runID, err)
		}
		for _, r := range rows {
			p.Uncovered = append(p.Uncovered, r.ClassCode+" · "+r.SubjectCode)
		}
		p.Reasons = append(p.Reasons, fmt.Sprintf(
			"Lần chạy chỉ xếp %d/%d lớp-môn của học kỳ: %d lớp-môn thêm vào sau khi chạy không có lịch. Cần chạy lại lịch cho học kỳ.",
			st.Covered, st.Sections, st.Sections-st.Covered))
	}
	return p, nil
}

// Publish makes the run the semester's published timetable. previous is the run the
// confirmation page showed as published, nil when none.
func (s *Service) Publish(ctx context.Context, runID int64, previous *int64) error {
	p, err := s.PublishState(ctx, runID)
	if err != nil {
		return err
	}
	if len(p.Reasons) > 0 {
		return &NotPublishable{Reasons: p.Reasons}
	}
	n, err := s.store.PublishRun(ctx, store.PublishRunParams{RunID: runID, Previous: previous})
	if err != nil {
		return fmt.Errorf("publish run %d: %w", runID, err)
	}
	if n == 0 {
		return ErrPublishChanged
	}
	return nil
}

// Unpublish withdraws the run if its semester publishes it. Withdrawing a run that is not
// published, or that someone else has just withdrawn, leaves the same state and is no error.
func (s *Service) Unpublish(ctx context.Context, runID int64) error {
	if _, err := s.store.GetRun(ctx, runID); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("get run %d: %w", runID, err)
	}
	if _, err := s.store.UnpublishRun(ctx, &runID); err != nil {
		return fmt.Errorf("unpublish run %d: %w", runID, err)
	}
	return nil
}

func formatFitness(v *float64) string {
	if v == nil {
		return "—"
	}
	return strconv.FormatFloat(*v, 'f', 1, 64)
}

func formatCount(v *int32) string {
	if v == nil {
		return "—"
	}
	return strconv.Itoa(int(*v))
}
