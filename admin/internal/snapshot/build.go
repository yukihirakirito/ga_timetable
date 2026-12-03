package snapshot

import (
	"context"
	"fmt"
	"time"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

const dateLayout = "2006-01-02"

// Store gom đúng các truy vấn cần để dựng snapshot (khai báo tại nơi dùng, xem internal/dashboard).
type Store interface {
	GetSemester(ctx context.Context, id int32) (store.GetSemesterRow, error)
	ListHolidays(ctx context.Context, semesterID int32) ([]store.ListHolidaysRow, error)
	ListRooms(ctx context.Context) ([]store.Room, error)
	ListSnapshotSubjects(ctx context.Context, semesterID int32) ([]store.ListSnapshotSubjectsRow, error)
	ListSnapshotLecturers(ctx context.Context, semesterID int32) ([]store.ListSnapshotLecturersRow, error)
	ListSnapshotLecturerSlots(ctx context.Context, semesterID int32) ([]store.ListSnapshotLecturerSlotsRow, error)
	ListSnapshotClasses(ctx context.Context, semesterID int32) ([]store.ListSnapshotClassesRow, error)
	ListSnapshotSections(ctx context.Context, semesterID int32) ([]store.ListSnapshotSectionsRow, error)
	ListStudentGroups(ctx context.Context, semesterID int32) ([]store.ListStudentGroupsRow, error)
}

// Build dựng snapshot cho một học kỳ. `now` là giá trị cho generated_at, truyền vào thay vì gọi
// time.Now() bên trong để test so sánh được từng byte với snapshot mẫu.
func Build(ctx context.Context, s Store, semesterID int32, now time.Time) (*Snapshot, error) {
	sem, err := s.GetSemester(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc học kỳ %d: %w", semesterID, err)
	}
	holidays, err := s.ListHolidays(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc ngày lễ: %w", err)
	}
	rooms, err := s.ListRooms(ctx)
	if err != nil {
		return nil, fmt.Errorf("đọc phòng: %w", err)
	}
	lecturers, err := s.ListSnapshotLecturers(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc giảng viên: %w", err)
	}
	slots, err := s.ListSnapshotLecturerSlots(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc khung giờ giảng viên: %w", err)
	}
	subjects, err := s.ListSnapshotSubjects(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc môn: %w", err)
	}
	classes, err := s.ListSnapshotClasses(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc lớp: %w", err)
	}
	sections, err := s.ListSnapshotSections(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc lớp-môn: %w", err)
	}
	groups, err := s.ListStudentGroups(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("đọc nhóm sinh viên: %w", err)
	}

	out := &Snapshot{
		SchemaVersion: Version,
		GeneratedAt:   now.Format(time.RFC3339),
		Semester: Semester{
			ID:         int(sem.ID),
			Name:       sem.Name,
			StartDate:  sem.StartDate.Format(dateLayout),
			EndDate:    sem.EndDate.Format(dateLayout),
			StudyWeeks: int(sem.StudyWeeks),
			ExamWeeks:  int(sem.ExamWeeks),
			Holidays:   make([]Holiday, 0, len(holidays)),
		},
		TimeGrid:      DefaultTimeGrid(),
		Rooms:         make([]Room, 0, len(rooms)),
		Lecturers:     make([]Lecturer, 0, len(lecturers)),
		Subjects:      make([]Subject, 0, len(subjects)),
		Classes:       make([]Class, 0, len(classes)),
		Sections:      make([]Section, 0, len(sections)),
		StudentGroups: make([]StudentGroup, 0, len(groups)),
	}

	for _, h := range holidays {
		out.Semester.Holidays = append(out.Semester.Holidays, Holiday{
			Date: h.Date.Format(dateLayout), Name: h.Name,
		})
	}
	for _, r := range rooms {
		out.Rooms = append(out.Rooms, Room{
			ID: int(r.ID), Code: r.Code, RoomType: r.RoomType, Capacity: int(r.Capacity),
		})
	}

	// Gộp lecturer_slots thành hai danh sách của từng giảng viên (solver không cần biết cột kind).
	unavailable := map[int32][]TimeRange{}
	preferred := map[int32][]TimeRange{}
	for _, sl := range slots {
		r := TimeRange{Day: int(sl.Day), PeriodFrom: int(sl.PeriodFrom), PeriodTo: int(sl.PeriodTo)}
		switch sl.Kind {
		case "UNAVAILABLE":
			unavailable[sl.LecturerID] = append(unavailable[sl.LecturerID], r)
		case "PREFERRED":
			preferred[sl.LecturerID] = append(preferred[sl.LecturerID], r)
		default:
			return nil, fmt.Errorf("giảng viên %d: khung giờ có kind lạ %q", sl.LecturerID, sl.Kind)
		}
	}
	for _, l := range lecturers {
		out.Lecturers = append(out.Lecturers, Lecturer{
			ID:                int(l.ID),
			Code:              l.Code,
			MaxPeriodsPerWeek: int(l.MaxPeriodsPerWeek),
			SubjectIDs:        ints(l.SubjectIds),
			Unavailable:       orEmpty(unavailable[l.ID]),
			Preferred:         orEmpty(preferred[l.ID]),
		})
	}

	for _, s := range subjects {
		out.Subjects = append(out.Subjects, Subject{
			ID: int(s.ID), Code: s.Code, Credits: int(s.Credits), RoomType: s.RoomType,
		})
	}
	for _, c := range classes {
		out.Classes = append(out.Classes, Class{
			ID: int(c.ID), Code: c.Code, TermNo: int(c.TermNo), Size: int(c.Size),
		})
	}
	for _, sec := range sections {
		out.Sections = append(out.Sections, Section{
			ID:                int(sec.ID),
			ClassID:           int(sec.ClassID),
			SubjectID:         int(sec.SubjectID),
			TotalPeriods:      int(sec.TotalPeriods),
			PeriodsPerSession: int(sec.PeriodsPerSession),
			SessionsPerWeek:   int(sec.SessionsPerWeek),
			TotalSessions:     int(sec.TotalSessions),
			Size:              int(sec.Size),
		})
	}
	for _, g := range groups {
		out.StudentGroups = append(out.StudentGroups, StudentGroup{
			ClassID:         int(g.ClassID),
			ExtraSectionIDs: ints(g.ExtraSectionIds),
			Students:        int(g.Students),
		})
	}
	return out, nil
}

func ints(in []int32) []int {
	out := make([]int, 0, len(in))
	for _, v := range in {
		out = append(out, int(v))
	}
	return out
}

// JSON Schema đòi mảng, nên nil phải thành [] chứ không được là null.
func orEmpty(in []TimeRange) []TimeRange {
	if in == nil {
		return []TimeRange{}
	}
	return in
}
