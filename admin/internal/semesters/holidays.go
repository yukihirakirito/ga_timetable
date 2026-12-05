package semesters

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// Holiday is a day off, placed in the semester so the page can say which week it hits.
type Holiday struct {
	Date    time.Time
	Name    string
	Weekday string
	Week    string // "tuần 3", or "tuần thi 2" for the exam weeks
}

func (s *Service) Holidays(ctx context.Context, sem Semester) ([]Holiday, error) {
	rows, err := s.store.ListHolidays(ctx, sem.ID)
	if err != nil {
		return nil, fmt.Errorf("list holidays: %w", err)
	}
	var out []Holiday
	for _, r := range rows {
		out = append(out, Holiday{Date: r.Date, Name: r.Name, Weekday: weekday(r.Date), Week: weekLabel(sem, r.Date)})
	}
	return out, nil
}

// weekLabel counts weeks from the start Monday. Study weeks come first, then exam weeks.
func weekLabel(sem Semester, d time.Time) string {
	week := int(d.Sub(sem.Start).Hours()/24)/7 + 1
	if week <= sem.StudyWeeks {
		return fmt.Sprintf("tuần %d", week)
	}
	return fmt.Sprintf("tuần thi %d", week-sem.StudyWeeks)
}

var weekdays = [...]string{"Chủ nhật", "Thứ 2", "Thứ 3", "Thứ 4", "Thứ 5", "Thứ 6", "Thứ 7"}

func weekday(d time.Time) string { return weekdays[d.Weekday()] }

// HolidayForm is the add-holiday form as typed.
type HolidayForm struct {
	Date string
	Name string
}

// AddHoliday adds a day off to the semester.
//
// The range check runs here for a clear message and again inside the INSERT, which also covers
// dates changed meanwhile. A Sunday is refused because no class is ever held on Sunday: the
// holiday would change nothing, and listing it would suggest that it does.
func (s *Service) AddHoliday(ctx context.Context, sem Semester, f HolidayForm) error {
	bad := &InvalidInput{}
	date, err := time.Parse(dateLayout, strings.TrimSpace(f.Date))
	if err != nil {
		bad.add("date", "Ngày không hợp lệ")
	}
	name := strings.TrimSpace(f.Name)
	switch {
	case name == "":
		bad.add("name", "Chưa nhập tên ngày lễ")
	case !utf8.ValidString(name):
		bad.add("name", invalidText)
	}
	if err == nil {
		switch {
		case date.Before(sem.Start) || date.After(sem.End):
			bad.add("date", fmt.Sprintf("Ngày lễ phải nằm trong học kỳ, từ %s đến %s",
				sem.Start.Format("02/01/2006"), sem.End.Format("02/01/2006")))
		case date.Weekday() == time.Sunday:
			bad.add("date", "Ngày này là Chủ nhật: Chủ nhật vốn không có lịch học nên không cần khai báo nghỉ")
		}
	}
	if !bad.empty() {
		return bad
	}

	n, err := s.store.AddHoliday(ctx, store.AddHolidayParams{SemesterID: sem.ID, Date: date, Name: name})
	if err != nil {
		return userError(err, false, "date", "name")
	}
	if n == 0 {
		return &InvalidInput{FieldErrors: map[string]string{
			"date": "Học kỳ vừa bị sửa hoặc xoá và ngày này không còn nằm trong học kỳ",
		}}
	}
	return nil
}

// RemoveHoliday deletes a day off. Removing one that is already gone is not an error.
func (s *Service) RemoveHoliday(ctx context.Context, semesterID int32, date string) error {
	d, err := time.Parse(dateLayout, date)
	if err != nil {
		return &InvalidInput{Errors: []string{"Ngày không hợp lệ"}}
	}
	if _, err := s.store.RemoveHoliday(ctx, store.RemoveHolidayParams{SemesterID: semesterID, Date: d}); err != nil {
		return fmt.Errorf("remove holiday: %w", err)
	}
	return nil
}
