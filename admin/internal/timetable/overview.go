package timetable

import (
	"context"
	"fmt"
	"sort"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// OverviewKinds are the kinds the overview has rows for. Subjects are left out: classes of one
// subject meeting at once is normal, so red cells would mean nothing.
var OverviewKinds = []KindOption{
	{"class", "Lớp"},
	{"lecturer", "Giảng viên"},
	{"room", "Phòng"},
	{"student", "Sinh viên theo lớp"},
}

// OverviewQuery says which overview to show. ClassID picks the class whose students are the
// rows of a student overview; 0 picks the first class.
type OverviewQuery struct {
	Kind      string
	Week      int
	ClassID   int32
	OnlyClash bool
}

// Segment is a run of periods of one day attended by the same sessions: none (free), one, or
// several, which is a clash when the row is a class, lecturer, room or student.
type Segment struct {
	From, To int
	Sessions []Session
	Clash    bool
	Holiday  bool
}

// Span is the number of periods, the colspan of the cell.
func (s Segment) Span() int { return s.To - s.From + 1 }

// Color is the colour of the first session; clash and free cells are styled by the template.
func (s Segment) Color() string {
	if len(s.Sessions) == 0 {
		return ""
	}
	return subjectColor(s.Sessions[0].SubjectID)
}

// OverviewRow is one entity across the week.
type OverviewRow struct {
	ID       int32  // 0 for the row of sessions without a room
	Code     string // student code, which the grid page takes instead of an ID
	Label    string
	Days     [][]Segment
	Sessions int
	Red      int // periods in clash
}

// Overview is everything the overview page shows.
type Overview struct {
	RunID    int64
	Semester string
	Status   string
	Query    OverviewQuery
	Weeks    []WeekOption
	Classes  []Option // picker of the student overview
	Days     []Day    // headings
	Rows     []OverviewRow
	Total    int // rows before OnlyClash drops the clean ones
	Clashing int // rows with a red cell
	Red      int // red periods over all rows
	Missing  string
}

// HasWeek reports whether the overview shows a real week rather than the template week.
func (o Overview) HasWeek() bool { return o.Query.Week > 0 }

// WeekLabel names the week shown, as in the week picker.
func (o Overview) WeekLabel() string {
	for _, w := range o.Weeks {
		if w.Week == o.Query.Week {
			return w.Label
		}
	}
	return ""
}

// Periods numbers the period columns of one day.
func (Overview) Periods() []int {
	out := make([]int, 2*morningPeriod)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// noRoom is the row key of sessions the solver found no room for.
const noRoom int32 = 0

// Overview lays out one row per class, lecturer, room or student of a class for one week.
func (s *Service) Overview(ctx context.Context, runID int64, q OverviewQuery) (Overview, error) {
	if q.Kind == "" {
		q.Kind = "class"
	}
	if !validOverviewKind(q.Kind) {
		return Overview{}, &BadQuery{"bảng tổng không có loại " + q.Kind}
	}
	rw, err := s.loadRunWeek(ctx, runID, q.Week)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{RunID: rw.run.ID, Semester: rw.run.SemesterName, Status: rw.run.Status, Query: q, Weeks: rw.weeks}
	if o.Days, err = s.weekDays(ctx, rw); err != nil {
		return Overview{}, err
	}

	var f filter
	var studentSections map[int32][]int32 // section -> students of the class who attend it
	if q.Kind == "student" {
		if f, studentSections, err = s.classStudents(ctx, rw.run, &o); err != nil || o.Missing != "" {
			return o, err
		}
	}
	sessions, err := s.sessions(ctx, rw, f)
	if err != nil {
		return Overview{}, err
	}

	rows, err := s.overviewRows(ctx, rw.run, &o)
	if err != nil {
		return Overview{}, err
	}
	index := make(map[int32]int, len(rows))
	for i, r := range rows {
		index[r.ID] = i
	}
	grouped := make([][]Session, len(rows))
	add := func(key int32, label string, x Session) {
		i, ok := index[key]
		if !ok {
			// A session whose entity is not in the list still gets a row: dropping it would hide
			// exactly the odd data this page is for, such as sessions without a room.
			i = len(rows)
			index[key] = i
			rows = append(rows, OverviewRow{ID: key, Label: label})
			grouped = append(grouped, nil)
		}
		grouped[i] = append(grouped[i], x)
	}
	for _, x := range sessions {
		switch q.Kind {
		case "class":
			add(x.ClassID, x.Class, x)
		case "lecturer":
			add(x.LecturerID, x.LecturerName+" ("+x.Lecturer+")", x)
		case "room":
			if x.RoomID == noRoom {
				add(noRoom, "Chưa có phòng", x)
			} else {
				add(x.RoomID, x.Room, x)
			}
		case "student":
			for _, st := range studentSections[x.SectionID] {
				add(st, "", x)
			}
		}
	}

	holidays := make([]bool, gridDays)
	for i, d := range o.Days {
		holidays[i] = d.Holiday != ""
	}
	for i := range rows {
		// Sessions without a room share no room, so their overlaps are not clashes.
		mark := !(q.Kind == "room" && rows[i].ID == noRoom)
		rows[i].Days, rows[i].Red = buildRow(grouped[i], mark, holidays)
		rows[i].Sessions = len(grouped[i])
		o.Red += rows[i].Red
		if rows[i].Red > 0 {
			o.Clashing++
		}
	}
	o.Total = len(rows)
	if q.OnlyClash {
		kept := rows[:0]
		for _, r := range rows {
			if r.Red > 0 {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	o.Rows = rows
	return o, nil
}

// overviewRows lists every entity of the kind, so that one without sessions this week still
// shows as an empty row.
func (s *Service) overviewRows(ctx context.Context, run store.GetRunRow, o *Overview) ([]OverviewRow, error) {
	var rows []OverviewRow
	switch o.Query.Kind {
	case "class":
		list, err := s.store.ListTimetableClasses(ctx, run.SemesterID)
		if err != nil {
			return nil, fmt.Errorf("list classes: %w", err)
		}
		for _, r := range list {
			rows = append(rows, OverviewRow{ID: r.ID, Label: r.Code})
		}
	case "lecturer":
		list, err := s.store.ListTimetableLecturers(ctx, run.ID)
		if err != nil {
			return nil, fmt.Errorf("list lecturers: %w", err)
		}
		for _, r := range list {
			rows = append(rows, OverviewRow{ID: r.ID, Label: r.Name + " (" + r.Code + ")"})
		}
	case "room":
		list, err := s.store.ListTimetableRooms(ctx, run.ID)
		if err != nil {
			return nil, fmt.Errorf("list rooms: %w", err)
		}
		for _, r := range list {
			rows = append(rows, OverviewRow{ID: r.ID, Label: r.Code})
		}
	case "student":
		list, err := s.store.ListClassmates(ctx, o.Query.ClassID)
		if err != nil {
			return nil, fmt.Errorf("list students: %w", err)
		}
		for _, r := range list {
			rows = append(rows, OverviewRow{ID: r.ID, Code: r.Code, Label: r.Code + " · " + r.Name})
		}
	}
	return rows, nil
}

// classStudents fills the class picker of the student overview and maps each section to the
// students of the chosen class who attend it. The returned filter reads every session of the
// week: the extra sections of a class's students belong to other classes.
func (s *Service) classStudents(ctx context.Context, run store.GetRunRow, o *Overview) (filter, map[int32][]int32, error) {
	classes, err := s.store.ListTimetableClasses(ctx, run.SemesterID)
	if err != nil {
		return filter{}, nil, fmt.Errorf("list classes: %w", err)
	}
	for _, c := range classes {
		o.Classes = append(o.Classes, Option{c.ID, c.Code})
	}
	if len(o.Classes) == 0 {
		o.Missing = "Học kỳ này chưa có lớp nào."
		return filter{}, nil, nil
	}
	if o.Query.ClassID == 0 {
		o.Query.ClassID = o.Classes[0].ID
	}
	label := ""
	for _, c := range o.Classes {
		if c.ID == o.Query.ClassID {
			label = c.Label
		}
	}
	if label == "" {
		o.Missing = fmt.Sprintf("Không có lớp #%d trong học kỳ này.", o.Query.ClassID)
		return filter{}, nil, nil
	}

	pairs, err := s.store.ListClassStudentSections(ctx, store.ListClassStudentSectionsParams{
		SemesterID: run.SemesterID, ClassID: o.Query.ClassID,
	})
	if err != nil {
		return filter{}, nil, fmt.Errorf("list student sections: %w", err)
	}
	if len(pairs) == 0 {
		o.Missing = "Lớp " + label + " không có sinh viên nào học trong học kỳ này."
		return filter{}, nil, nil
	}
	bySection := make(map[int32][]int32)
	for _, p := range pairs {
		bySection[p.SectionID] = append(bySection[p.SectionID], p.StudentID)
	}
	return filter{}, bySection, nil
}

// buildRow cuts each day into segments of periods attended by the same sessions and returns
// them with the number of red periods. Segments always break at period 7, after lunch, so the
// page can draw the break; sessions never cross it (H8).
func buildRow(sessions []Session, markClashes bool, holidays []bool) ([][]Segment, int) {
	byDay := make([][]Session, gridDays)
	for _, s := range sessions {
		if s.Day >= 1 && s.Day <= gridDays {
			byDay[s.Day-1] = append(byDay[s.Day-1], s)
		}
	}
	days := make([][]Segment, gridDays)
	red := 0
	for d, list := range byDay {
		sort.SliceStable(list, func(i, j int) bool { return list[i].From < list[j].From })
		var cur []Session
		for p := 1; p <= 2*morningPeriod; p++ {
			var at []Session
			for _, s := range list {
				if s.From <= p && p <= s.To {
					at = append(at, s)
				}
			}
			if p == 1 || p == morningPeriod+1 || !sameSessions(at, cur) {
				days[d] = append(days[d], Segment{From: p, Sessions: at, Holiday: holidays[d]})
			}
			seg := &days[d][len(days[d])-1]
			seg.To = p
			seg.Clash = markClashes && len(at) > 1
			if seg.Clash {
				red++
			}
			cur = at
		}
	}
	return days, red
}

// sameSessions compares two lists built in the same order from the same day's sessions.
func sameSessions(a, b []Session) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].SectionID != b[i].SectionID || a[i].From != b[i].From || a[i].Date != b[i].Date {
			return false
		}
	}
	return true
}

func validOverviewKind(k string) bool {
	for _, o := range OverviewKinds {
		if o.Key == k {
			return true
		}
	}
	return false
}
