// Package dashboard là một "tính năng" hoàn chỉnh: store (SQL do sqlc sinh) -> service (nghiệp vụ)
// -> handler (HTTP). Mỗi mốc sau sẽ thêm một package cùng kiểu.
//
// Tương đương Laravel: service.go là Service class, handler.go là Controller, còn repository thì
// không phải tự viết - struct Queries do sqlc sinh đã đóng vai trò đó.
package dashboard

import (
	"context"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// Store là interface **nhỏ**, khai báo ngay tại nơi dùng chứ không phải cạnh phần cài đặt.
// Nhờ vậy service chỉ phụ thuộc đúng 3 câu truy vấn nó cần, và test thay bằng bản giả rất dễ -
// khác với repository interface kiểu Laravel thường liệt kê sẵn mọi phương thức.
type Store interface {
	DashboardCounts(ctx context.Context) (store.DashboardCountsRow, error)
	ListSemesters(ctx context.Context) ([]store.Semester, error)
	ListRecentRuns(ctx context.Context, limit int32) ([]store.ListRecentRunsRow, error)
}

type Service struct {
	store Store
}

func NewService(s Store) *Service { return &Service{store: s} }

// Card là một ô số liệu trên trang tổng quan.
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

// StatusClass trả về class Tailwind cho nhãn trạng thái; để ở đây thay vì nhét if lồng nhau
// trong template.
func (r Run) StatusClass() string {
	switch r.Status {
	case "DONE":
		return "bg-emerald-50 text-emerald-700"
	case "RUNNING":
		return "bg-sky-50 text-sky-700"
	case "PENDING":
		return "bg-slate-100 text-slate-600"
	case "CANCELLED":
		return "bg-amber-50 text-amber-700"
	default: // FAILED
		return "bg-rose-50 text-rose-700"
	}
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
		return out, err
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
		return out, err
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
		return out, err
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
