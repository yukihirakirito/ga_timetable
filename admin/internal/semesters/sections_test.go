package semesters_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/semesters"
)

// curriculumCount counts the sections the curriculum asks for in a semester, written apart from
// the query under test.
func (e env) curriculumCount(t *testing.T, semesterID int32) int {
	t.Helper()
	var n int
	err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM semester_classes sc
		 JOIN student_classes c ON c.id = sc.class_id
		 JOIN curriculum_items ci ON ci.major_id = c.major_id AND ci.term_no = sc.term_no
		 WHERE sc.semester_id = $1`, semesterID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (e env) sectionCount(t *testing.T, semesterID int32) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM course_sections WHERE semester_id = $1`, semesterID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// newSemesterWithClasses creates a semester holding the classes of Fall 2026 one term on.
func (e env) newSemesterWithClasses(t *testing.T, name string) (string, int32) {
	t.Helper()
	path := e.create(t, name)
	if w := e.post(t, path+"/classes/copy", url.Values{"source_id": {"1"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("copy classes: status = %d. Body: %s", w.Code, w.Body.String())
	}
	return path, e.semesterID(t, name)
}

func TestGenerateSectionsAddsOnlyWhatIsMissing(t *testing.T) {
	e := setup(t)
	path, id := e.newSemesterWithClasses(t, "ZZ Generate")
	want := e.curriculumCount(t, id)
	if want == 0 {
		t.Fatal("curriculum asks for no section; the test proves nothing")
	}
	wantBody(t, e.get(t, path+"/sections"), http.StatusOK, "Sinh lớp-môn (")

	w := e.post(t, path+"/sections/generate", nil)
	if got, wantLoc := w.Header().Get("Location"), path+"/sections?added="+itoa(int32(want)); got != wantLoc {
		t.Fatalf("redirect = %s, want %s", got, wantLoc)
	}
	if got := e.sectionCount(t, id); got != want {
		t.Errorf("%d sections after generating, want %d", got, want)
	}
	wantBody(t, e.get(t, w.Header().Get("Location")), http.StatusOK, "Đã thêm "+itoa(int32(want))+" lớp-môn")

	w = e.post(t, path+"/sections/generate", nil)
	if got, wantLoc := w.Header().Get("Location"), path+"/sections?added=0"; got != wantLoc {
		t.Errorf("second generate: redirect = %s, want %s", got, wantLoc)
	}
	if got := e.sectionCount(t, id); got != want {
		t.Errorf("%d sections after generating twice, want %d", got, want)
	}

	ov, err := semesters.NewService(store.New(e.pool)).Sections(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Missing) != 0 || len(ov.Stray) != 0 || ov.Matched != want || ov.Total != want {
		t.Errorf("overview: %d missing, %d stray, %d matched of %d, want 0, 0, %d of %d",
			len(ov.Missing), len(ov.Stray), ov.Matched, ov.Total, want, want)
	}
}

// Moving a class to another term leaves its old sections in place, listed as stray, and the user
// deletes them one by one.
func TestStraySections(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	svc := semesters.NewService(store.New(e.pool))
	path, id := e.newSemesterWithClasses(t, "ZZ Stray")
	e.post(t, path+"/sections/generate", nil)
	before := e.sectionCount(t, id)

	// SE-K1-01 (id 1) is at term 2 after the copy.
	if w := e.post(t, path+"/classes/1/term", url.Values{"term_no": {"3"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("set term: status = %d. Body: %s", w.Code, w.Body.String())
	}
	ov, err := svc.Sections(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Stray) == 0 || len(ov.Missing) == 0 {
		t.Fatalf("after moving a class: %d stray, %d missing, want both > 0", len(ov.Stray), len(ov.Missing))
	}
	for _, s := range ov.Stray {
		if s.Class != "SE-K1-01" {
			t.Errorf("stray section of %s, want only SE-K1-01", s.Class)
		}
	}

	e.post(t, path+"/sections/generate", nil)
	if got, want := e.sectionCount(t, id), before+len(ov.Missing); got != want {
		t.Errorf("%d sections after generating again, want %d: generation must not delete stray ones", got, want)
	}

	// The first stray section has a student of another class taking it; the second was scheduled.
	first, second := ov.Stray[0].ID, ov.Stray[1].ID
	for _, step := range []struct {
		sql string
		arg int32
	}{
		{`INSERT INTO extra_enrollments (section_id, student_id) SELECT $1, min(id) FROM students WHERE class_id = 2`, first},
		{`INSERT INTO schedule_runs (semester_id, status, input_snapshot)
		  SELECT semester_id, 'CANCELLED', '{}' FROM course_sections WHERE id = $1`, second},
		{`INSERT INTO section_assignments (run_id, section_id, lecturer_id)
		  SELECT (SELECT max(id) FROM schedule_runs), $1, min(id) FROM lecturers`, second},
	} {
		if _, err := e.pool.Exec(ctx, step.sql, step.arg); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}

	ov, err = svc.Sections(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var sizeWithExtra, sizeWithout int
	for _, c := range ov.Classes {
		for _, s := range c.Sections {
			switch s.ID {
			case first:
				sizeWithExtra = s.Size
			case second:
				sizeWithout = s.Size
			}
		}
	}
	if sizeWithExtra != sizeWithout+1 {
		t.Errorf("size with one extra enrollment = %d, want %d", sizeWithExtra, sizeWithout+1)
	}
	wantBody(t, e.get(t, path+"/sections"), http.StatusOK, "Lớp-môn thừa", "đã có 1 lần chạy xếp lịch")

	if w := e.post(t, path+"/sections/"+itoa(first)+"/delete", nil); w.Code != http.StatusSeeOther {
		t.Fatalf("delete stray: status = %d. Body: %s", w.Code, w.Body.String())
	}
	var extras int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM extra_enrollments WHERE section_id = $1`, first).Scan(&extras); err != nil {
		t.Fatal(err)
	}
	if extras != 0 {
		t.Errorf("%d extra enrollments left on the deleted section", extras)
	}

	wantBody(t, e.post(t, path+"/sections/"+itoa(second)+"/delete", nil),
		http.StatusConflict, "Không xoá được lớp-môn này: đã có lần chạy lịch xếp cho nó")

	var inCurriculum int32
	if err := e.pool.QueryRow(ctx,
		`SELECT min(id) FROM course_sections WHERE semester_id = $1 AND class_id = 2`, id).Scan(&inCurriculum); err != nil {
		t.Fatal(err)
	}
	wantBody(t, e.post(t, path+"/sections/"+itoa(inCurriculum)+"/delete", nil),
		http.StatusConflict, "vẫn nằm trong chương trình đào tạo")
	wantBody(t, e.post(t, "/semesters/1/sections/"+itoa(second)+"/delete", nil), http.StatusNotFound)
}
