package timetable

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// Kinds of timetable, in the order of the picker.
var Kinds = []KindOption{
	{"class", "Lớp"},
	{"student", "Sinh viên"},
	{"lecturer", "Giảng viên"},
	{"room", "Phòng"},
	{"subject", "Môn"},
}

type KindOption struct {
	Key   string
	Title string
}

// Query says which timetable to show. Week 0 is the template week.
type Query struct {
	Kind string
	ID   int32  // class, lecturer, room or subject; 0 picks the first one
	Code string // student code
	Week int
}

// BadQuery is a request the page cannot answer, such as an unknown kind or a week outside the
// semester. Handlers answer it with 400 and show Reason, which is written for the user.
type BadQuery struct{ Reason string }

func (e *BadQuery) Error() string { return "bad timetable query: " + e.Reason }

// Option is an entry of a picker.
type Option struct {
	ID    int32
	Label string
}

// WeekOption is an entry of the week picker.
type WeekOption struct {
	Week  int
	Label string
}

// View is everything the timetable page shows.
type View struct {
	RunID     int64
	Semester  string
	Status    string
	Published bool
	Query     Query
	Weeks     []WeekOption
	Options   []Option // entries of the picker for Query.Kind; empty for students
	// Classmates fills the datalist of the student code box with the current student's class.
	Classmates []store.ListClassmatesRow
	Subject    string // what the grid shows, e.g. "Lớp SE-K2-01"
	Missing    string // why there is no grid, e.g. an unknown student code
	Grid       Grid
	Sessions   int
	Periods    int
}

// HasWeek reports whether the view shows a real week rather than the template week.
func (v View) HasWeek() bool { return v.Query.Week > 0 }

// The previous and next week links step through the template week and weeks 1..N in order.
func (v View) HasPrevWeek() bool { return v.Query.Week > 0 }
func (v View) HasNextWeek() bool { return v.Query.Week < len(v.Weeks)-1 }
func (v View) PrevWeek() int     { return v.Query.Week - 1 }
func (v View) NextWeek() int     { return v.Query.Week + 1 }

// Timetable loads the timetable of one class, student, lecturer, room or subject.
func (s *Service) Timetable(ctx context.Context, runID int64, q Query) (View, error) {
	if q.Kind == "" {
		q.Kind = "class"
	}
	if !validKind(q.Kind) {
		return View{}, &BadQuery{"không có loại lịch " + q.Kind}
	}

	rw, err := s.loadRunWeek(ctx, runID, q.Week)
	if err != nil {
		return View{}, err
	}
	v := View{RunID: rw.run.ID, Semester: rw.run.SemesterName, Status: rw.run.Status, Published: rw.run.Published, Query: q, Weeks: rw.weeks}

	filter, err := s.resolve(ctx, rw.run, &v)
	if err != nil || v.Missing != "" {
		return v, err
	}
	sessions, err := s.sessions(ctx, rw, filter)
	if err != nil {
		return View{}, err
	}

	v.Grid = buildGrid(sessions, q.Kind != "subject")
	v.Sessions = len(sessions)
	for _, x := range sessions {
		v.Periods += x.To - x.From + 1
	}
	days, err := s.weekDays(ctx, rw)
	if err != nil {
		return View{}, err
	}
	for i := range v.Grid.Days {
		v.Grid.Days[i].Date, v.Grid.Days[i].Holiday = days[i].Date, days[i].Holiday
	}
	return v, nil
}

// runWeek is what every timetable page needs to know about a run and the week it shows.
type runWeek struct {
	run    store.GetRunRow
	sem    store.GetSemesterRow
	weeks  []WeekOption
	monday time.Time // zero for the template week
}

// loadRunWeek reads the run and checks the week against it. The last week is the later of the
// study weeks and the last real session, so a make-up session pushed past the study weeks
// still has a page that shows it.
func (s *Service) loadRunWeek(ctx context.Context, runID int64, week int) (runWeek, error) {
	run, err := s.store.GetRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return runWeek{}, ErrNotFound
	}
	if err != nil {
		return runWeek{}, fmt.Errorf("get run %d: %w", runID, err)
	}
	sem, err := s.store.GetSemester(ctx, run.SemesterID)
	if err != nil {
		return runWeek{}, fmt.Errorf("get semester %d: %w", run.SemesterID, err)
	}
	last, err := s.store.LastCalendarWeek(ctx, runID)
	if err != nil {
		return runWeek{}, fmt.Errorf("last calendar week: %w", err)
	}
	weeks := max(int(sem.StudyWeeks), int(last))
	if week < 0 || week > weeks {
		return runWeek{}, &BadQuery{fmt.Sprintf("tuần %d nằm ngoài 0..%d", week, weeks)}
	}
	rw := runWeek{run: run, sem: sem, weeks: weekOptions(sem.StartDate, int(sem.StudyWeeks), weeks)}
	if week > 0 {
		rw.monday = sem.StartDate.AddDate(0, 0, 7*(week-1))
	}
	return rw, nil
}

// sessions reads the sessions of the week, or of the template week, that pass the filter.
func (s *Service) sessions(ctx context.Context, rw runWeek, f filter) ([]Session, error) {
	if rw.monday.IsZero() {
		return s.templateSessions(ctx, rw.run.ID, f)
	}
	return s.weekSessions(ctx, rw.run.ID, rw.monday, f)
}

// weekDays returns Monday to Saturday with their dates and holidays; in the template week only
// the weekdays are set.
func (s *Service) weekDays(ctx context.Context, rw runWeek) ([]Day, error) {
	days := make([]Day, gridDays)
	for i := range days {
		days[i] = Day{Weekday: i + 1, Lanes: 1}
	}
	if rw.monday.IsZero() {
		return days, nil
	}
	holidays, err := s.store.ListHolidays(ctx, rw.run.SemesterID)
	if err != nil {
		return nil, fmt.Errorf("list holidays: %w", err)
	}
	names := make(map[time.Time]string, len(holidays))
	for _, h := range holidays {
		names[h.Date] = h.Name
	}
	for i := range days {
		d := rw.monday.AddDate(0, 0, i)
		days[i].Date, days[i].Holiday = d, names[d]
	}
	return days, nil
}

// filter holds the optional arguments shared by both session queries.
type filter struct {
	class, lecturer, room, subject, student *int32
}

// resolve fills the picker, picks the default entity and returns the filter for it. An entity
// that does not exist sets v.Missing rather than failing: the page then says so next to the
// picker, which is where the user can fix it.
func (s *Service) resolve(ctx context.Context, run store.GetRunRow, v *View) (filter, error) {
	q := &v.Query
	if q.Kind == "student" {
		if q.Code == "" {
			v.Missing = "Nhập mã sinh viên để xem lịch."
			return filter{}, nil
		}
		st, err := s.store.GetStudentByCode(ctx, q.Code)
		if errors.Is(err, pgx.ErrNoRows) {
			v.Missing = "Không có sinh viên mã " + q.Code + "."
			return filter{}, nil
		}
		if err != nil {
			return filter{}, fmt.Errorf("get student %s: %w", q.Code, err)
		}
		if v.Classmates, err = s.store.ListClassmates(ctx, st.ClassID); err != nil {
			return filter{}, fmt.Errorf("list classmates: %w", err)
		}
		v.Subject = "Sinh viên " + st.Code + " · " + st.Name
		return filter{student: &st.ID}, nil
	}

	var err error
	if v.Options, err = s.options(ctx, run, q.Kind); err != nil {
		return filter{}, err
	}

	title := kindTitle(q.Kind)
	if len(v.Options) == 0 {
		v.Missing = "Lần chạy này không có " + strings.ToLower(title) + " nào để xem."
		return filter{}, nil
	}
	if q.ID == 0 {
		q.ID = v.Options[0].ID
	}
	found := false
	for _, o := range v.Options {
		if o.ID == q.ID {
			v.Subject, found = title+" "+o.Label, true
			break
		}
	}
	if !found {
		v.Missing = fmt.Sprintf("Không có %s #%d trong lần chạy này.", strings.ToLower(title), q.ID)
		return filter{}, nil
	}

	id := q.ID
	switch q.Kind {
	case "class":
		return filter{class: &id}, nil
	case "lecturer":
		return filter{lecturer: &id}, nil
	case "room":
		return filter{room: &id}, nil
	default:
		return filter{subject: &id}, nil
	}
}

// options lists the entities of a kind that a run's timetable can show, for the pickers.
func (s *Service) options(ctx context.Context, run store.GetRunRow, kind string) ([]Option, error) {
	var out []Option
	var err error
	switch kind {
	case "class":
		var rows []store.ListTimetableClassesRow
		if rows, err = s.store.ListTimetableClasses(ctx, run.SemesterID); err == nil {
			for _, r := range rows {
				out = append(out, Option{r.ID, r.Code})
			}
		}
	case "lecturer":
		var rows []store.ListTimetableLecturersRow
		if rows, err = s.store.ListTimetableLecturers(ctx, run.ID); err == nil {
			for _, r := range rows {
				out = append(out, Option{r.ID, r.Name + " (" + r.Code + ")"})
			}
		}
	case "room":
		var rows []store.ListTimetableRoomsRow
		if rows, err = s.store.ListTimetableRooms(ctx, run.ID); err == nil {
			for _, r := range rows {
				out = append(out, Option{r.ID, r.Code})
			}
		}
	case "subject":
		var rows []store.ListTimetableSubjectsRow
		if rows, err = s.store.ListTimetableSubjects(ctx, run.SemesterID); err == nil {
			for _, r := range rows {
				out = append(out, Option{r.ID, r.Code + " · " + r.Name})
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("list %s options: %w", kind, err)
	}
	return out, nil
}

func (s *Service) templateSessions(ctx context.Context, runID int64, f filter) ([]Session, error) {
	rows, err := s.store.ListTemplateSessions(ctx, store.ListTemplateSessionsParams{
		RunID: runID, ClassID: f.class, LecturerID: f.lecturer, RoomID: f.room, SubjectID: f.subject,
		StudentID: f.student,
	})
	if err != nil {
		return nil, fmt.Errorf("list template sessions: %w", err)
	}
	out := make([]Session, len(rows))
	for i, r := range rows {
		out[i] = Session{
			SectionID: r.SectionID, SubjectID: r.SubjectID, Subject: r.SubjectCode, SubjectName: r.SubjectName,
			ClassID: r.ClassID, Class: r.ClassCode,
			LecturerID: r.LecturerID, Lecturer: r.LecturerCode, LecturerName: r.LecturerName,
			RoomID: deref(r.RoomID), Room: deref(r.RoomCode),
			Day: int(r.Day), From: int(r.StartPeriod), To: int(r.StartPeriod + r.Length - 1),
		}
	}
	return out, nil
}

func (s *Service) weekSessions(ctx context.Context, runID int64, monday time.Time, f filter) ([]Session, error) {
	rows, err := s.store.ListCalendarSessions(ctx, store.ListCalendarSessionsParams{
		RunID: runID, FromDate: monday, ToDate: monday.AddDate(0, 0, 7),
		ClassID: f.class, LecturerID: f.lecturer, RoomID: f.room, SubjectID: f.subject, StudentID: f.student,
	})
	if err != nil {
		return nil, fmt.Errorf("list calendar sessions: %w", err)
	}
	out := make([]Session, len(rows))
	for i, r := range rows {
		out[i] = Session{
			SectionID: r.SectionID, SubjectID: r.SubjectID, Subject: r.SubjectCode, SubjectName: r.SubjectName,
			ClassID: r.ClassID, Class: r.ClassCode,
			LecturerID: r.LecturerID, Lecturer: r.LecturerCode, LecturerName: r.LecturerName,
			RoomID: deref(r.RoomID), Room: deref(r.RoomCode),
			Day: int(r.Day), From: int(r.StartPeriod), To: int(r.StartPeriod + r.Length - 1),
			Date: r.Date, Makeup: r.IsMakeup,
		}
	}
	return out, nil
}

// PickRun returns the run /timetable opens; see PickTimetableRun.
func (s *Service) PickRun(ctx context.Context) (int64, error) {
	id, err := s.store.PickTimetableRun(ctx)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && id == nil) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("pick timetable run: %w", err)
	}
	return *id, nil
}

// weekOptions lists the template week and weeks 1..last; weeks after the study weeks say so.
func weekOptions(start time.Time, study, last int) []WeekOption {
	out := make([]WeekOption, 0, last+1)
	out = append(out, WeekOption{0, "Tuần mẫu"})
	for w := 1; w <= last; w++ {
		mon := start.AddDate(0, 0, 7*(w-1))
		label := fmt.Sprintf("Tuần %d (%s–%s)", w, mon.Format("02/01"), mon.AddDate(0, 0, 5).Format("02/01"))
		if w > study {
			label += fmt.Sprintf(" · ngoài %d tuần học", study)
		}
		out = append(out, WeekOption{w, label})
	}
	return out
}

func validKind(k string) bool {
	for _, o := range Kinds {
		if o.Key == k {
			return true
		}
	}
	return false
}

func kindTitle(k string) string {
	for _, o := range Kinds {
		if o.Key == k {
			return o.Title
		}
	}
	return k
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
