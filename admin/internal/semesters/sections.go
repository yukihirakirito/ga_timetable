package semesters

import (
	"context"
	"errors"
	"fmt"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
)

// Section is a course section of the semester.
type Section struct {
	ID           int32
	SubjectCode  string
	SubjectName  string
	Credits      int
	Size         int // students of the class plus extra enrollments
	InCurriculum bool
}

// ClassSections groups the sections of one class.
type ClassSections struct {
	Class    string
	TermNo   int
	Sections []Section
}

// Missing is a section the curriculum asks for that the semester lacks.
type Missing struct {
	Class       string
	TermNo      int
	SubjectCode string
	SubjectName string
	Credits     int
}

// Stray is a section the curriculum no longer asks for.
type Stray struct {
	ID          int32
	Class       string
	TermNo      int
	SubjectCode string
	SubjectName string
	Extras      int64
	Runs        int64 // runs that scheduled it; any of them blocks the delete
}

// SectionOverview compares the semester's sections with its curriculum.
type SectionOverview struct {
	Classes []ClassSections
	Missing []Missing
	Stray   []Stray
	Total   int
	Matched int
}

func (s *Service) Sections(ctx context.Context, semesterID int32) (SectionOverview, error) {
	var ov SectionOverview
	rows, err := s.store.ListSemesterSections(ctx, semesterID)
	if err != nil {
		return ov, fmt.Errorf("list sections: %w", err)
	}
	for _, r := range rows {
		n := len(ov.Classes)
		if n == 0 || ov.Classes[n-1].Class != r.ClassCode {
			ov.Classes = append(ov.Classes, ClassSections{Class: r.ClassCode, TermNo: int(r.TermNo)})
			n++
		}
		ov.Classes[n-1].Sections = append(ov.Classes[n-1].Sections, Section{
			ID: r.ID, SubjectCode: r.SubjectCode, SubjectName: r.SubjectName, Credits: int(r.Credits),
			Size: int(r.Size), InCurriculum: r.InCurriculum,
		})
		ov.Total++
		if r.InCurriculum {
			ov.Matched++
		}
	}

	missing, err := s.store.ListMissingSections(ctx, semesterID)
	if err != nil {
		return ov, fmt.Errorf("list missing sections: %w", err)
	}
	for _, r := range missing {
		ov.Missing = append(ov.Missing, Missing{
			Class: r.ClassCode, TermNo: int(r.TermNo), SubjectCode: r.SubjectCode, SubjectName: r.SubjectName,
			Credits: int(r.Credits),
		})
	}

	stray, err := s.store.ListStraySections(ctx, semesterID)
	if err != nil {
		return ov, fmt.Errorf("list stray sections: %w", err)
	}
	for _, r := range stray {
		ov.Stray = append(ov.Stray, Stray{
			ID: r.ID, Class: r.ClassCode, TermNo: int(r.TermNo), SubjectCode: r.SubjectCode,
			SubjectName: r.SubjectName, Extras: r.Extras, Runs: r.Runs,
		})
	}
	return ov, nil
}

// GenerateSections adds every section the curriculum asks for and the semester lacks, and returns
// how many it added. It deletes nothing: stray sections are left for the user to decide one by one.
func (s *Service) GenerateSections(ctx context.Context, semesterID int32) (int64, error) {
	n, err := s.store.GenerateSections(ctx, semesterID)
	if err != nil {
		return 0, fmt.Errorf("generate sections: %w", err)
	}
	return n, nil
}

// ErrInCurriculum means the section is still in the curriculum, so it cannot be deleted here.
var ErrInCurriculum = errors.New("section is in the curriculum")

// DeleteStraySection deletes a section the curriculum no longer asks for, with its extra
// enrollments. A section a run scheduled is refused by the database (ON DELETE RESTRICT), whose
// message dberr translates; here the user is deleting a section, so that message fits.
func (s *Service) DeleteStraySection(ctx context.Context, semesterID, sectionID int32) error {
	n, err := s.store.DeleteStraySection(ctx, store.DeleteStraySectionParams{ID: sectionID, SemesterID: semesterID})
	if err != nil {
		return userError(err, true)
	}
	if n == 1 {
		return nil
	}
	exists, err := s.store.SectionInSemester(ctx, store.SectionInSemesterParams{ID: sectionID, SemesterID: semesterID})
	if err != nil {
		return fmt.Errorf("check section %d: %w", sectionID, err)
	}
	if exists {
		return ErrInCurriculum
	}
	return ErrNotFound
}
