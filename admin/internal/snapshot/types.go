// Package snapshot builds and validates input_snapshot 2.0, the only interface between the admin
// app and the Python solver (see contracts/README.md).
//
// Creating a run freezes the whole input into schedule_runs.input_snapshot. The solver reads only
// the snapshot, never the catalog tables, so every value derived from credits is computed here.
package snapshot

// Version is the schema_version this package writes. A structural change bumps it here, in
// contracts/input_snapshot.schema.json and in solver/src/solver/problem.py.
const Version = "2.0"

// Field order follows the JSON Schema, so the output diffs cleanly against db/seeds/*.snapshot.json.
type Snapshot struct {
	SchemaVersion string         `json:"schema_version"`
	GeneratedAt   string         `json:"generated_at"`
	Semester      Semester       `json:"semester"`
	TimeGrid      TimeGrid       `json:"time_grid"`
	Rooms         []Room         `json:"rooms"`
	Lecturers     []Lecturer     `json:"lecturers"`
	Subjects      []Subject      `json:"subjects"`
	Classes       []Class        `json:"classes"`
	Sections      []Section      `json:"sections"`
	StudentGroups []StudentGroup `json:"student_groups"`
}

type Semester struct {
	ID         int       `json:"id"`
	Name       string    `json:"name"`
	StartDate  string    `json:"start_date"` // YYYY-MM-DD, always a Monday
	EndDate    string    `json:"end_date"`
	StudyWeeks int       `json:"study_weeks"`
	ExamWeeks  int       `json:"exam_weeks"`
	Holidays   []Holiday `json:"holidays"`
}

type Holiday struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

// TimeGrid is fixed by the problem (12 periods a day, 6 days a week, 2 shifts) and not stored in
// the database. It travels in the snapshot so the solver need not hard-code shift boundaries (H8).
type TimeGrid struct {
	DaysPerWeek   int     `json:"days_per_week"`
	PeriodsPerDay int     `json:"periods_per_day"`
	Shifts        []Shift `json:"shifts"`
}

type Shift struct {
	Code        string `json:"code"`
	FirstPeriod int    `json:"first_period"`
	LastPeriod  int    `json:"last_period"`
}

// DefaultTimeGrid matches the period table in docs/decisions.md §3.
func DefaultTimeGrid() TimeGrid {
	return TimeGrid{
		DaysPerWeek:   6,
		PeriodsPerDay: 12,
		Shifts: []Shift{
			{Code: "MORNING", FirstPeriod: 1, LastPeriod: 6},
			{Code: "AFTERNOON", FirstPeriod: 7, LastPeriod: 12},
		},
	}
}

type Room struct {
	ID       int    `json:"id"`
	Code     string `json:"code"`
	RoomType string `json:"room_type"`
	Capacity int    `json:"capacity"`
}

type Lecturer struct {
	ID                int         `json:"id"`
	Code              string      `json:"code"`
	MaxPeriodsPerWeek int         `json:"max_periods_per_week"`
	SubjectIDs        []int       `json:"subject_ids"`
	Unavailable       []TimeRange `json:"unavailable"` // H5
	Preferred         []TimeRange `json:"preferred"`   // S5
}

type TimeRange struct {
	Day        int `json:"day"` // 1 = Monday ... 6 = Saturday
	PeriodFrom int `json:"period_from"`
	PeriodTo   int `json:"period_to"`
}

type Subject struct {
	ID       int    `json:"id"`
	Code     string `json:"code"`
	Credits  int    `json:"credits"`
	RoomType string `json:"room_type"`
}

type Class struct {
	ID     int    `json:"id"`
	Code   string `json:"code"`
	TermNo int    `json:"term_no"`
	Size   int    `json:"size"` // counted from the students table
}

type Section struct {
	ID                int `json:"id"`
	ClassID           int `json:"class_id"`
	SubjectID         int `json:"subject_id"`
	TotalPeriods      int `json:"total_periods"`
	PeriodsPerSession int `json:"periods_per_session"`
	SessionsPerWeek   int `json:"sessions_per_week"`
	TotalSessions     int `json:"total_sessions"`
	Size              int `json:"size"` // class size plus students taking it as an extra
}

// StudentGroup is Students students of class ClassID who take every section of their own class
// plus the sections ExtraSectionIDs of other classes (H10). Students without extras form no group.
type StudentGroup struct {
	ClassID         int   `json:"class_id"`
	ExtraSectionIDs []int `json:"extra_section_ids"`
	Students        int   `json:"students"`
}
