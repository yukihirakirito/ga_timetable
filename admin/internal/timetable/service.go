// Package timetable shows what a run produced: its timetables, and checks on them that do not
// trust the solver.
package timetable

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// MaxRows is how many conflicts of each kind the page lists. A badly broken run can have
// thousands; the summary still counts all of them.
const MaxRows = 200

// Store lists the queries this package needs.
type Store interface {
	GetRun(ctx context.Context, id int64) (store.GetRunRow, error)
	CountRunViolations(ctx context.Context, id int64) ([]store.CountRunViolationsRow, error)
	ListClassConflicts(ctx context.Context, runID int64) ([]store.ListClassConflictsRow, error)
	ListLecturerConflicts(ctx context.Context, runID int64) ([]store.ListLecturerConflictsRow, error)
	ListRoomConflicts(ctx context.Context, runID int64) ([]store.ListRoomConflictsRow, error)
	ListStudentConflicts(ctx context.Context, runID int64) ([]store.ListStudentConflictsRow, error)
	CountSessionsWithoutRoom(ctx context.Context, runID int64) (int32, error)

	GetSemester(ctx context.Context, id int32) (store.GetSemesterRow, error)
	ListHolidays(ctx context.Context, semesterID int32) ([]store.ListHolidaysRow, error)
	ListTemplateSessions(ctx context.Context, arg store.ListTemplateSessionsParams) ([]store.ListTemplateSessionsRow, error)
	ListCalendarSessions(ctx context.Context, arg store.ListCalendarSessionsParams) ([]store.ListCalendarSessionsRow, error)
	ListTimetableClasses(ctx context.Context, semesterID int32) ([]store.ListTimetableClassesRow, error)
	ListTimetableLecturers(ctx context.Context, runID int64) ([]store.ListTimetableLecturersRow, error)
	ListTimetableRooms(ctx context.Context, runID int64) ([]store.ListTimetableRoomsRow, error)
	ListTimetableSubjects(ctx context.Context, semesterID int32) ([]store.ListTimetableSubjectsRow, error)
	GetStudentByCode(ctx context.Context, code string) (store.Student, error)
	ListClassmates(ctx context.Context, classID int32) ([]store.ListClassmatesRow, error)
	PickTimetableRun(ctx context.Context) (*int64, error)
	LastCalendarWeek(ctx context.Context, runID int64) (int32, error)
	ListClassStudentSections(ctx context.Context, arg store.ListClassStudentSectionsParams) ([]store.ListClassStudentSectionsRow, error)

	GetPublishState(ctx context.Context, id int64) (store.GetPublishStateRow, error)
	ListUncoveredSections(ctx context.Context, arg store.ListUncoveredSectionsParams) ([]store.ListUncoveredSectionsRow, error)
	PublishRun(ctx context.Context, arg store.PublishRunParams) (int64, error)
	UnpublishRun(ctx context.Context, publishedRunID *int64) (int64, error)
}

type Service struct {
	store Store
}

func NewService(s Store) *Service {
	return &Service{store: s}
}

// ErrNotFound means there is no run with that ID.
var ErrNotFound = errors.New("run not found")

// ConflictSession is one side of a conflicting pair.
type ConflictSession struct {
	Subject string
	Class   string
	From    int // first period, 1-based
	To      int // last period, inclusive
	Makeup  bool
}

// Conflict is a pair of sessions on the same date whose periods intersect.
type Conflict struct {
	Who          string // the class, lecturer or room both sessions need; empty for students
	Date         time.Time
	From, To     int // the periods both sessions cover
	A, B         ConflictSession
	Students     int      // students attending both sessions (student check only)
	StudentCodes []string // all of them, sorted
	Week         int      // study week of Date, for links to the week's timetable
}

// Periods is how many periods the two sessions share.
func (c Conflict) Periods() int { return c.To - c.From + 1 }

// Check is the result of one kind of conflict check.
type Check struct {
	Key   string // class, student, lecturer or room
	Title string
	// GACode is the hard constraint the solver reports for the same kind of clash. Its count in
	// run_violations is measured on the template week in other units, so the page shows it
	// next to this check but never as a number that must be equal.
	GACode   string
	GACount  int
	Pairs    int // conflicting pairs of sessions
	Periods  int // shared periods summed over the pairs
	Affected int // distinct classes, students, lecturers or rooms involved
	Rows     []Conflict
}

// Hidden is how many conflicts the page does not list.
func (c Check) Hidden() int { return c.Pairs - len(c.Rows) }

// Report is everything the conflict page shows.
type Report struct {
	RunID     int64
	Semester  string
	Status    string
	Published bool  // the run is the published timetable of its semester
	Sessions  int64 // calendar sessions of the run
	Checks    []Check
	// NoRoom counts sessions the solver could not give a room. They cannot clash over a room,
	// so the room check leaves them out; the solver reports them as H3.
	NoRoom   int
	GANoRoom int
}

// Clean reports whether no check found anything, sessions without a room included.
func (r Report) Clean() bool {
	for _, c := range r.Checks {
		if c.Pairs > 0 {
			return false
		}
	}
	return r.NoRoom == 0
}

// Conflicts runs the four checks on the run's calendar sessions.
func (s *Service) Conflicts(ctx context.Context, runID int64) (Report, error) {
	run, err := s.store.GetRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Report{}, ErrNotFound
	}
	if err != nil {
		return Report{}, fmt.Errorf("get run %d: %w", runID, err)
	}
	rep := Report{RunID: run.ID, Semester: run.SemesterName, Status: run.Status, Published: run.Published, Sessions: run.CalendarSessions}
	sem, err := s.store.GetSemester(ctx, run.SemesterID)
	if err != nil {
		return Report{}, fmt.Errorf("get semester %d: %w", run.SemesterID, err)
	}

	counts, err := s.store.CountRunViolations(ctx, runID)
	if err != nil {
		return Report{}, fmt.Errorf("count violations of run %d: %w", runID, err)
	}
	ga := make(map[string]int, len(counts))
	for _, c := range counts {
		ga[c.Code] = int(c.N)
	}

	classes, err := s.store.ListClassConflicts(ctx, runID)
	if err != nil {
		return Report{}, fmt.Errorf("class conflicts of run %d: %w", runID, err)
	}
	students, err := s.store.ListStudentConflicts(ctx, runID)
	if err != nil {
		return Report{}, fmt.Errorf("student conflicts of run %d: %w", runID, err)
	}
	lecturers, err := s.store.ListLecturerConflicts(ctx, runID)
	if err != nil {
		return Report{}, fmt.Errorf("lecturer conflicts of run %d: %w", runID, err)
	}
	rooms, err := s.store.ListRoomConflicts(ctx, runID)
	if err != nil {
		return Report{}, fmt.Errorf("room conflicts of run %d: %w", runID, err)
	}
	noRoom, err := s.store.CountSessionsWithoutRoom(ctx, runID)
	if err != nil {
		return Report{}, fmt.Errorf("sessions without room of run %d: %w", runID, err)
	}

	cls := make([]Conflict, len(classes))
	for i, r := range classes {
		cls[i] = fromRow(r)
	}
	lec := make([]Conflict, len(lecturers))
	for i, r := range lecturers {
		lec[i] = fromRow(store.ListClassConflictsRow(r))
	}
	rms := make([]Conflict, len(rooms))
	for i, r := range rooms {
		rms[i] = fromRow(store.ListClassConflictsRow(r))
	}
	stu := make([]Conflict, len(students))
	affected := map[string]bool{}
	for i, r := range students {
		c := pair("", r.Date, r.FromPeriod, r.ToPeriod,
			session(r.ASubject, r.AClass, r.AStart, r.ALength, r.AMakeup),
			session(r.BSubject, r.BClass, r.BStart, r.BLength, r.BMakeup))
		c.Students, c.StudentCodes = int(r.Students), r.StudentCodes
		for _, code := range r.StudentCodes {
			affected[code] = true
		}
		stu[i] = c
	}

	rep.Checks = []Check{
		check("class", "Lớp", "H1", ga, cls, distinctWho(cls)),
		check("student", "Sinh viên", "H10", ga, stu, len(affected)),
		check("lecturer", "Giảng viên", "H2", ga, lec, distinctWho(lec)),
		check("room", "Phòng", "", ga, rms, distinctWho(rms)),
	}
	for i := range rep.Checks {
		for j := range rep.Checks[i].Rows {
			rep.Checks[i].Rows[j].Week = weekOf(sem.StartDate, rep.Checks[i].Rows[j].Date)
		}
	}
	rep.NoRoom, rep.GANoRoom = int(noRoom), ga["H3"]
	return rep, nil
}

func session(subject, class string, start, length int32, makeup bool) ConflictSession {
	return ConflictSession{Subject: subject, Class: class, From: int(start), To: int(start + length - 1), Makeup: makeup}
}

// fromRow converts a row of the class, lecturer or room query. The three queries return the same
// columns, so their generated row types convert into one another, and the compiler complains if
// one of them drifts.
func fromRow(r store.ListClassConflictsRow) Conflict {
	return pair(r.Who, r.Date, r.FromPeriod, r.ToPeriod,
		session(r.ASubject, r.AClass, r.AStart, r.ALength, r.AMakeup),
		session(r.BSubject, r.BClass, r.BStart, r.BLength, r.BMakeup))
}

func pair(who string, date time.Time, from, to int32, a, b ConflictSession) Conflict {
	return Conflict{Who: who, Date: date, From: int(from), To: int(to), A: a, B: b}
}

func check(key, title, code string, ga map[string]int, rows []Conflict, affected int) Check {
	c := Check{Key: key, Title: title, GACode: code, Pairs: len(rows), Affected: affected, Rows: rows}
	if code != "" {
		c.GACount = ga[code]
	}
	for _, r := range rows {
		c.Periods += r.Periods()
	}
	if len(c.Rows) > MaxRows {
		c.Rows = c.Rows[:MaxRows]
	}
	return c
}

func distinctWho(rows []Conflict) int {
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Who] = true
	}
	return len(seen)
}

// weekOf is the 1-based study week of date in a semester starting on Monday start.
func weekOf(start, date time.Time) int {
	return int(date.Sub(start).Hours()/24)/7 + 1
}
