// Package semesters sets up the input of a semester: its dates and holidays, the classes taking
// part with the term each is in, and the course sections generated from the curriculum.
//
// Runs never read these tables directly. Creating a run freezes them into an input snapshot, so
// editing a semester after a run changes later runs only.
package semesters

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/dberr"
)

// Store lists the queries this package needs.
type Store interface {
	ListSemesterSummaries(ctx context.Context) ([]store.ListSemesterSummariesRow, error)
	GetSemesterSummary(ctx context.Context, id int32) (store.GetSemesterSummaryRow, error)
	CreateSemester(ctx context.Context, arg store.CreateSemesterParams) (int32, error)
	UpdateSemester(ctx context.Context, arg store.UpdateSemesterParams) (int64, error)
	HolidaysOutside(ctx context.Context, arg store.HolidaysOutsideParams) ([]store.HolidaysOutsideRow, error)
	DeleteSemester(ctx context.Context, id int32) (int64, error)

	ListHolidays(ctx context.Context, semesterID int32) ([]store.ListHolidaysRow, error)
	AddHoliday(ctx context.Context, arg store.AddHolidayParams) (int64, error)
	RemoveHoliday(ctx context.Context, arg store.RemoveHolidayParams) (int64, error)

	ListSemesters(ctx context.Context) ([]store.Semester, error)
	ListSemesterClasses(ctx context.Context, semesterID int32) ([]store.ListSemesterClassesRow, error)
	ListClassesNotInSemester(ctx context.Context, semesterID int32) ([]store.ListClassesNotInSemesterRow, error)
	GetClassMaxTerm(ctx context.Context, id int32) (store.GetClassMaxTermRow, error)
	AddSemesterClass(ctx context.Context, arg store.AddSemesterClassParams) error
	SetSemesterClassTerm(ctx context.Context, arg store.SetSemesterClassTermParams) (int64, error)
	GetSemesterClassImpact(ctx context.Context, arg store.GetSemesterClassImpactParams) (store.GetSemesterClassImpactRow, error)
	RemoveSemesterClass(ctx context.Context, arg store.RemoveSemesterClassParams) (int64, error)
	CopySemesterClasses(ctx context.Context, arg store.CopySemesterClassesParams) (store.CopySemesterClassesRow, error)

	ListSemesterSections(ctx context.Context, semesterID int32) ([]store.ListSemesterSectionsRow, error)
	ListMissingSections(ctx context.Context, semesterID int32) ([]store.ListMissingSectionsRow, error)
	ListStraySections(ctx context.Context, semesterID int32) ([]store.ListStraySectionsRow, error)
	GenerateSections(ctx context.Context, semesterID int32) (int64, error)
	DeleteStraySection(ctx context.Context, arg store.DeleteStraySectionParams) (int64, error)
	SectionInSemester(ctx context.Context, arg store.SectionInSemesterParams) (bool, error)
}

type Service struct {
	store Store
}

func NewService(s Store) *Service {
	return &Service{store: s}
}

// ErrNotFound means there is no semester with that ID.
var ErrNotFound = errors.New("semester not found")

// ErrPublished means the semester has a published schedule and cannot be deleted.
var ErrPublished = errors.New("semester has a published run")

// InvalidInput reports mistakes the user can fix. Handlers detect it with errors.As and show the
// form again instead of an error page.
type InvalidInput struct {
	Errors      []string          // messages for the whole form
	FieldErrors map[string]string // messages attached to form fields
}

func (e *InvalidInput) Error() string {
	var parts []string
	parts = append(parts, e.Errors...)
	for f, m := range e.FieldErrors {
		parts = append(parts, f+": "+m)
	}
	return "invalid input: " + strings.Join(parts, "; ")
}

func (e *InvalidInput) add(field, msg string) {
	if field == "" {
		e.Errors = append(e.Errors, msg)
		return
	}
	if e.FieldErrors == nil {
		e.FieldErrors = map[string]string{}
	}
	if _, ok := e.FieldErrors[field]; !ok {
		e.FieldErrors[field] = msg
	}
}

func (e *InvalidInput) empty() bool { return len(e.Errors) == 0 && len(e.FieldErrors) == 0 }

// userError turns a constraint violation into an InvalidInput, and returns other errors as they
// are. A message for a field the form does not have goes to the top of the form.
func userError(err error, del bool, fields ...string) error {
	msg := dberr.Save(err)
	if del {
		msg = dberr.Delete(err)
	}
	if msg == nil {
		return err
	}
	bad := &InvalidInput{}
	field := ""
	for _, f := range fields {
		if f == msg.Field {
			field = f
		}
	}
	bad.add(field, msg.Text)
	return bad
}

// Semester is a semester with the amount of data hanging off it.
type Semester struct {
	ID          int32
	Name        string
	Start       time.Time
	End         time.Time
	StudyWeeks  int
	ExamWeeks   int
	PublishedID int64 // 0 when no run is published
	Classes     int64
	Sections    int64
	Runs        int64
	Holidays    int64
	Extras      int64
}

func (s *Service) List(ctx context.Context) ([]Semester, error) {
	rows, err := s.store.ListSemesterSummaries(ctx)
	if err != nil {
		return nil, fmt.Errorf("list semesters: %w", err)
	}
	out := make([]Semester, 0, len(rows))
	for _, r := range rows {
		out = append(out, Semester{
			ID: r.ID, Name: r.Name, Start: r.StartDate, End: r.EndDate,
			StudyWeeks: int(r.StudyWeeks), ExamWeeks: int(r.ExamWeeks), PublishedID: deref(r.PublishedRunID),
			Classes: r.Classes, Sections: r.Sections, Runs: r.Runs,
		})
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id int32) (Semester, error) {
	r, err := s.store.GetSemesterSummary(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Semester{}, ErrNotFound
	}
	if err != nil {
		return Semester{}, fmt.Errorf("get semester %d: %w", id, err)
	}
	return Semester{
		ID: r.ID, Name: r.Name, Start: r.StartDate, End: r.EndDate,
		StudyWeeks: int(r.StudyWeeks), ExamWeeks: int(r.ExamWeeks), PublishedID: deref(r.PublishedRunID),
		Classes: r.Classes, Sections: r.Sections, Runs: r.Runs, Holidays: r.Holidays, Extras: r.Extras,
	}, nil
}

// Form is the semester form as typed: strings, so a bad value can be shown back unchanged.
type Form struct {
	Name       string
	StartDate  string
	EndDate    string
	StudyWeeks string
	ExamWeeks  string
}

// FormOf fills the edit form from a stored semester.
func FormOf(sem Semester) Form {
	return Form{
		Name:       sem.Name,
		StartDate:  sem.Start.Format(dateLayout),
		EndDate:    sem.End.Format(dateLayout),
		StudyWeeks: strconv.Itoa(sem.StudyWeeks),
		ExamWeeks:  strconv.Itoa(sem.ExamWeeks),
	}
}

// DefaultForm is the form for a new semester: 15 study weeks and 3 exam weeks as in the spec.
func DefaultForm() Form {
	return Form{StudyWeeks: "15", ExamWeeks: "3"}
}

// invalidText answers text that is not UTF-8, which PostgreSQL would reject with a system error.
// Browsers always send UTF-8; other clients may not.
const invalidText = "Tên chứa ký tự không hợp lệ (không phải UTF-8)"

// dateLayout is what <input type="date"> sends and expects.
const dateLayout = "2006-01-02"

var semesterFields = []string{"name", "start_date", "end_date", "study_weeks", "exam_weeks"}

// parse checks what the database cannot: the form's own syntax. Monday start, weeks > 0 and the
// length of the semester are CHECK constraints, translated by dberr when they fail.
//
// An empty end date becomes the Saturday of the last exam week, the earliest end the
// semesters_length_ck constraint accepts.
func (f Form) parse() (store.CreateSemesterParams, error) {
	bad := &InvalidInput{}
	var p store.CreateSemesterParams

	p.Name = strings.TrimSpace(f.Name)
	switch {
	case p.Name == "":
		bad.add("name", "Chưa nhập tên học kỳ")
	case !utf8.ValidString(p.Name):
		bad.add("name", invalidText)
	}
	start, err := time.Parse(dateLayout, strings.TrimSpace(f.StartDate))
	if err != nil {
		bad.add("start_date", "Ngày bắt đầu không hợp lệ")
	}
	p.StartDate = start
	study, ok := smallInt(f.StudyWeeks)
	if !ok {
		bad.add("study_weeks", "Số tuần học phải là số nguyên")
	}
	p.StudyWeeks = study
	exam, ok := smallInt(f.ExamWeeks)
	if !ok {
		bad.add("exam_weeks", "Số tuần thi phải là số nguyên")
	}
	p.ExamWeeks = exam

	if end := strings.TrimSpace(f.EndDate); end != "" {
		p.EndDate, err = time.Parse(dateLayout, end)
		if err != nil {
			bad.add("end_date", "Ngày kết thúc không hợp lệ")
		}
	} else if bad.empty() {
		p.EndDate = DefaultEnd(start, int(study), int(exam))
	}

	if !bad.empty() {
		return p, bad
	}
	return p, nil
}

// DefaultEnd is the Saturday of the last week: weeks from the start Monday, minus Sunday.
func DefaultEnd(start time.Time, studyWeeks, examWeeks int) time.Time {
	return start.AddDate(0, 0, (studyWeeks+examWeeks)*7-2)
}

func smallInt(s string) (int16, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 16)
	return int16(n), err == nil
}

// Create stores a new semester and returns its ID.
func (s *Service) Create(ctx context.Context, f Form) (int32, error) {
	p, err := f.parse()
	if err != nil {
		return 0, err
	}
	id, err := s.store.CreateSemester(ctx, p)
	if err != nil {
		return 0, userError(err, false, semesterFields...)
	}
	return id, nil
}

// Update saves the form over semester id. New dates that would leave a holiday outside the
// semester are refused, listing the holidays in the way.
func (s *Service) Update(ctx context.Context, id int32, f Form) error {
	p, err := f.parse()
	if err != nil {
		return err
	}
	n, err := s.store.UpdateSemester(ctx, store.UpdateSemesterParams{
		ID: id, Name: p.Name, StartDate: p.StartDate, EndDate: p.EndDate,
		StudyWeeks: p.StudyWeeks, ExamWeeks: p.ExamWeeks,
	})
	if err != nil {
		return userError(err, false, semesterFields...)
	}
	if n == 1 {
		return nil
	}

	outside, err := s.store.HolidaysOutside(ctx, store.HolidaysOutsideParams{
		SemesterID: id, StartDate: p.StartDate, EndDate: p.EndDate,
	})
	if err != nil {
		return fmt.Errorf("list holidays outside: %w", err)
	}
	if len(outside) == 0 {
		return ErrNotFound
	}
	bad := &InvalidInput{}
	for _, h := range outside {
		bad.add("", fmt.Sprintf("Ngày lễ %s (%s) nằm ngoài khoảng ngày mới: xoá ngày lễ đó trước hoặc chọn lại ngày",
			h.Date.Format("02/01/2006"), h.Name))
	}
	return bad
}

// Delete removes the semester with everything under it, runs included. A semester whose
// schedule is published is kept: the published run must be withdrawn first.
func (s *Service) Delete(ctx context.Context, id int32) error {
	n, err := s.store.DeleteSemester(ctx, id)
	if err != nil {
		return fmt.Errorf("delete semester %d: %w", id, err)
	}
	if n == 1 {
		return nil
	}
	sem, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if sem.PublishedID != 0 {
		return ErrPublished
	}
	// Published when DELETE ran and unpublished by the time of the read.
	return fmt.Errorf("delete semester %d: publication changed meanwhile, try again", id)
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
