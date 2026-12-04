package timetable

import "strconv"

// sampleStudents is how many student codes a conflict row names before "và N SV khác".
const sampleStudents = 3

// DateLabel is the date with its weekday, e.g. "T3 08/09/2026". Sessions never fall on Sunday.
func (c Conflict) DateLabel() string {
	return "T" + strconv.Itoa(int(c.Date.Weekday())+1) + " " + c.Date.Format("02/01/2006")
}

// SampleCodes is the first few students who have both sessions.
func (c Conflict) SampleCodes() []string {
	if len(c.StudentCodes) > sampleStudents {
		return c.StudentCodes[:sampleStudents]
	}
	return c.StudentCodes
}

// MoreStudents is how many students SampleCodes leaves out.
func (c Conflict) MoreStudents() int {
	return c.Students - len(c.SampleCodes())
}
