// Package dashboard serves the overview page: row counts, semesters and recent runs.
package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// Store lists the queries this package needs. store.Queries satisfies it; tests use a fake.
type Store interface {
	DashboardCounts(ctx context.Context) (store.DashboardCountsRow, error)
	ListSemesters(ctx context.Context) ([]store.Semester, error)
	ListRecentRuns(ctx context.Context, limit int32) ([]store.ListRecentRunsRow, error)
}

type Service struct {
	store Store
}

func NewService(s Store) *Service { return &Service{store: s} }

// Card is one number on the overview page.
type Card struct {
	Label string
	Value int64
}

type Semester struct {
	Name           string
	StartDate      time.Time
	EndDate        time.Time
	StudyWeeks     int16
	ExamWeeks      int16
	PublishedRunID *int64
}

type Run struct {
	ID             int64
	Status         string
	Fitness        string
	HardViolations string
	CreatedAt      time.Time
	FinishedAt     time.Time
}

type Overview struct {
	Cards     []Card
	Semesters []Semester
	Runs      []Run
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	var out Overview

	counts, err := s.store.DashboardCounts(ctx)
	if err != nil {
		return out, fmt.Errorf("count rows: %w", err)
	}
	out.Cards = []Card{
		{"Học kỳ", counts.Semesters},
		{"Lớp", counts.Classes},
		{"Lớp-môn", counts.Sections},
		{"Giảng viên", counts.Lecturers},
		{"Phòng", counts.Rooms},
		{"Sinh viên", counts.Students},
		{"Lần chạy", counts.Runs},
	}

	semesters, err := s.store.ListSemesters(ctx)
	if err != nil {
		return out, fmt.Errorf("list semesters: %w", err)
	}
	out.Semesters = make([]Semester, 0, len(semesters))
	for _, r := range semesters {
		out.Semesters = append(out.Semesters, Semester{
			Name: r.Name, StartDate: r.StartDate, EndDate: r.EndDate,
			StudyWeeks: r.StudyWeeks, ExamWeeks: r.ExamWeeks, PublishedRunID: r.PublishedRunID,
		})
	}

	runs, err := s.store.ListRecentRuns(ctx, 10)
	if err != nil {
		return out, fmt.Errorf("list recent runs: %w", err)
	}
	out.Runs = make([]Run, 0, len(runs))
	for _, r := range runs {
		out.Runs = append(out.Runs, Run{
			ID: r.ID, Status: r.Status,
			Fitness:        formatFloat(r.BestFitness),
			HardViolations: formatInt(r.HardViolations),
			CreatedAt:      r.CreatedAt,
			FinishedAt:     derefTime(r.FinishedAt),
		})
	}
	return out, nil
}
