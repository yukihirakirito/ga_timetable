package semesters

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// Class is a class taking part in a semester.
type Class struct {
	ID       int32
	Code     string
	Major    string
	TermNo   int
	MaxTerm  int // last term of the major's curriculum, 0 if it has none
	Students int64
	Sections int64
}

// Terms lists the terms the class can be moved to.
func (c Class) Terms() []int { return termRange(c.MaxTerm) }

// ClassOption is a class not yet in the semester.
type ClassOption struct {
	ID      int32
	Code    string
	Major   string
	MaxTerm int
}

func termRange(n int) []int {
	out := make([]int, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, i)
	}
	return out
}

func (s *Service) Classes(ctx context.Context, semesterID int32) ([]Class, error) {
	rows, err := s.store.ListSemesterClasses(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("list semester classes: %w", err)
	}
	var out []Class
	for _, r := range rows {
		out = append(out, Class{
			ID: r.ID, Code: r.Code, Major: r.MajorCode, TermNo: int(r.TermNo), MaxTerm: int(r.MaxTerm),
			Students: r.Students, Sections: r.Sections,
		})
	}
	return out, nil
}

func (s *Service) ClassOptions(ctx context.Context, semesterID int32) ([]ClassOption, error) {
	rows, err := s.store.ListClassesNotInSemester(ctx, semesterID)
	if err != nil {
		return nil, fmt.Errorf("list classes not in semester: %w", err)
	}
	var out []ClassOption
	for _, r := range rows {
		out = append(out, ClassOption{ID: r.ID, Code: r.Code, Major: r.MajorCode, MaxTerm: int(r.MaxTerm)})
	}
	return out, nil
}

// checkTerm parses term and checks it against the curriculum of the class's major. A term past
// the curriculum is refused rather than stored, because the class would get no sections and the
// semester would silently lose it.
func (s *Service) checkTerm(ctx context.Context, classID int32, term string) (int16, error) {
	cls, err := s.store.GetClassMaxTerm(ctx, classID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, &InvalidInput{FieldErrors: map[string]string{"class_id": "Lớp không tồn tại"}}
	}
	if err != nil {
		return 0, fmt.Errorf("get class %d: %w", classID, err)
	}
	if cls.MaxTerm == 0 {
		return 0, &InvalidInput{FieldErrors: map[string]string{
			"class_id": "Ngành của lớp " + cls.Code + " chưa có chương trình đào tạo: thêm ở Danh mục › Ngành trước",
		}}
	}
	n, err := strconv.Atoi(strings.TrimSpace(term))
	if err != nil || n < 1 || n > int(cls.MaxTerm) {
		return 0, &InvalidInput{FieldErrors: map[string]string{
			"term_no": fmt.Sprintf("Kỳ đào tạo của lớp %s phải từ 1 đến %d (kỳ cuối của chương trình đào tạo)", cls.Code, cls.MaxTerm),
		}}
	}
	return int16(n), nil
}

// AddClass puts a class into the semester at the given term.
func (s *Service) AddClass(ctx context.Context, semesterID int32, classID, term string) error {
	id, err := strconv.ParseInt(classID, 10, 32)
	if err != nil {
		return &InvalidInput{FieldErrors: map[string]string{"class_id": "Chưa chọn lớp"}}
	}
	n, err := s.checkTerm(ctx, int32(id), term)
	if err != nil {
		return err
	}
	err = s.store.AddSemesterClass(ctx, store.AddSemesterClassParams{SemesterID: semesterID, ClassID: int32(id), TermNo: n})
	if err != nil {
		return userError(err, false, "class_id", "term_no")
	}
	return nil
}

// SetClassTerm moves a class to another term. Its sections stay as they are: the sections page
// shows which ones the new term no longer needs.
func (s *Service) SetClassTerm(ctx context.Context, semesterID, classID int32, term string) error {
	n, err := s.checkTerm(ctx, classID, term)
	if err != nil {
		return err
	}
	rows, err := s.store.SetSemesterClassTerm(ctx, store.SetSemesterClassTermParams{
		SemesterID: semesterID, ClassID: classID, TermNo: n,
	})
	if err != nil {
		return userError(err, false, "term_no")
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// Impact is what removing a class from the semester takes with it.
type Impact struct {
	Code     string
	TermNo   int
	Sections int64
	Extras   int64
	Runs     int64 // runs that scheduled one of its sections; any blocks the removal
}

func (s *Service) ClassImpact(ctx context.Context, semesterID, classID int32) (Impact, error) {
	r, err := s.store.GetSemesterClassImpact(ctx, store.GetSemesterClassImpactParams{
		SemesterID: semesterID, ClassID: classID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Impact{}, ErrNotFound
	}
	if err != nil {
		return Impact{}, fmt.Errorf("get class impact: %w", err)
	}
	return Impact{Code: r.Code, TermNo: int(r.TermNo), Sections: r.Sections, Extras: r.Extras, Runs: r.Runs}, nil
}

// ErrScheduled means a run has scheduled sections of the class, so removing the class would
// delete part of a stored schedule.
var ErrScheduled = errors.New("class has scheduled sections")

// RemoveClass takes the class out of the semester, with its sections and their extra
// enrollments.
//
// The runs are counted first so the refusal can speak of the class. The database refuses as well
// (ON DELETE RESTRICT), which covers a run finishing between the two statements, but its message
// is about a section: one constraint cannot know which parent the user was deleting.
func (s *Service) RemoveClass(ctx context.Context, semesterID, classID int32) error {
	imp, err := s.ClassImpact(ctx, semesterID, classID)
	if err != nil {
		return err
	}
	if imp.Runs > 0 {
		return ErrScheduled
	}
	n, err := s.store.RemoveSemesterClass(ctx, store.RemoveSemesterClassParams{SemesterID: semesterID, ClassID: classID})
	if err != nil {
		return userError(err, true)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ScheduledMessage is the refusal shown when runs hold sections of the class.
func ScheduledMessage(imp Impact) string {
	return fmt.Sprintf("Không bỏ được lớp %s khỏi học kỳ: %d lần chạy đã xếp lịch cho lớp-môn của lớp này (xoá các lần chạy đó trước).",
		imp.Code, imp.Runs)
}

// CopyResult counts what copying the classes of another semester did.
type CopyResult struct {
	Added        int64 // inserted one term further on
	Finished     int64 // past the last term of their curriculum, left out
	NoCurriculum int64 // their major has no curriculum yet, left out
	Existing     int64 // already in the target, left as they were
}

// CopyClasses adds the classes of semester source to target, each one term further on.
func (s *Service) CopyClasses(ctx context.Context, targetID int32, source string) (CopyResult, error) {
	id, err := strconv.ParseInt(source, 10, 32)
	if err != nil {
		return CopyResult{}, &InvalidInput{FieldErrors: map[string]string{"source_id": "Chưa chọn học kỳ nguồn"}}
	}
	if int32(id) == targetID {
		return CopyResult{}, &InvalidInput{FieldErrors: map[string]string{"source_id": "Học kỳ nguồn phải khác học kỳ này"}}
	}
	r, err := s.store.CopySemesterClasses(ctx, store.CopySemesterClassesParams{SourceID: int32(id), TargetID: targetID})
	if err != nil {
		return CopyResult{}, userError(err, false, "source_id")
	}
	return CopyResult{Added: r.Added, Finished: r.Finished, NoCurriculum: r.NoCurriculum, Existing: r.Existing}, nil
}

// SourceOption is a semester the classes can be copied from.
type SourceOption struct {
	ID   int32
	Name string
}

// Sources lists the other semesters, and picks the latest one that starts before target: copying
// moves classes one term on, so the source is normally the semester just before.
func (s *Service) Sources(ctx context.Context, target Semester) ([]SourceOption, int32, error) {
	rows, err := s.store.ListSemesters(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("list semesters: %w", err)
	}
	var out []SourceOption
	var pick int32
	for _, r := range rows { // newest first
		if r.ID == target.ID {
			continue
		}
		out = append(out, SourceOption{ID: r.ID, Name: r.Name})
		if pick == 0 && r.StartDate.Before(target.Start) {
			pick = r.ID
		}
	}
	return out, pick, nil
}
