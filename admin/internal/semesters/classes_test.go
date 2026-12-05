package semesters_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// In the small seed, Fall 2026 (id 1) holds eleven classes at terms 1 to 6, and both majors have
// six terms of curriculum. SE-K6-01 (id 6) and WEB-K6-01 (id 11) are in their last term.

func (e env) termOf(t *testing.T, semesterID int32, classCode string) int {
	t.Helper()
	var term int
	err := e.pool.QueryRow(context.Background(),
		`SELECT sc.term_no FROM semester_classes sc JOIN student_classes c ON c.id = sc.class_id
		 WHERE sc.semester_id = $1 AND c.code = $2`, semesterID, classCode).Scan(&term)
	if err != nil {
		return 0
	}
	return term
}

func TestCopyClassesOneTermOn(t *testing.T) {
	e := setup(t)
	path := e.create(t, "ZZ Copy")
	id := e.semesterID(t, "ZZ Copy")

	w := e.post(t, path+"/classes/copy", url.Values{"source_id": {"1"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("copy: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	if got, want := w.Header().Get("Location"), path+"/classes?added=9&existing=0&finished=2&no_curriculum=0"; got != want {
		t.Errorf("redirect = %s, want %s", got, want)
	}
	for code, want := range map[string]int{"SE-K1-01": 2, "SE-K5-01": 6, "WEB-K4-01": 5, "SE-K6-01": 0, "WEB-K6-01": 0} {
		if got := e.termOf(t, id, code); got != want {
			t.Errorf("term of %s = %d, want %d (0: not in the semester)", code, got, want)
		}
	}
	wantBody(t, e.get(t, w.Header().Get("Location")), http.StatusOK,
		"Đã thêm 9 lớp", "Bỏ qua 2 lớp đã học hết chương trình đào tạo")

	// A class moved by hand keeps its term when copying again.
	if w := e.post(t, path+"/classes/1/term", url.Values{"term_no": {"4"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("set term: status = %d. Body: %s", w.Code, w.Body.String())
	}
	w = e.post(t, path+"/classes/copy", url.Values{"source_id": {"1"}})
	if got, want := w.Header().Get("Location"), path+"/classes?added=0&existing=9&finished=2&no_curriculum=0"; got != want {
		t.Errorf("second copy: redirect = %s, want %s", got, want)
	}
	if got := e.termOf(t, id, "SE-K1-01"); got != 4 {
		t.Errorf("term of SE-K1-01 after copying again = %d, want 4", got)
	}

	wantBody(t, e.post(t, path+"/classes/copy", url.Values{"source_id": {itoa(id)}}),
		http.StatusUnprocessableEntity, "Học kỳ nguồn phải khác học kỳ này")
}

func TestAddClassChecksTerm(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	path := e.create(t, "ZZ Add")
	id := e.semesterID(t, "ZZ Add")

	wantBody(t, e.post(t, path+"/classes", url.Values{"class_id": {"6"}, "term_no": {"7"}}),
		http.StatusUnprocessableEntity, "Kỳ đào tạo của lớp SE-K6-01 phải từ 1 đến 6")
	if w := e.post(t, path+"/classes", url.Values{"class_id": {"6"}, "term_no": {"6"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("add: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	wantBody(t, e.post(t, path+"/classes", url.Values{"class_id": {"6"}, "term_no": {"5"}}),
		http.StatusUnprocessableEntity, "Lớp này đã nằm trong học kỳ")

	wantBody(t, e.post(t, path+"/classes/6/term", url.Values{"term_no": {"9"}}),
		http.StatusUnprocessableEntity, "phải từ 1 đến 6")
	if w := e.post(t, path+"/classes/6/term", url.Values{"term_no": {"3"}}); w.Code != http.StatusSeeOther {
		t.Fatalf("set term: status = %d. Body: %s", w.Code, w.Body.String())
	}
	if got := e.termOf(t, id, "SE-K6-01"); got != 3 {
		t.Errorf("term of SE-K6-01 = %d, want 3", got)
	}
	wantBody(t, e.post(t, path+"/classes/7/term", url.Values{"term_no": {"3"}}), http.StatusNotFound)

	// A major without a curriculum gives its classes nothing to study.
	var classID int32
	err := e.pool.QueryRow(ctx,
		`WITH m AS (INSERT INTO majors (code, name) VALUES ('ZZ-MAJ', 'x') ON CONFLICT (code) DO UPDATE SET name = 'x' RETURNING id)
		 INSERT INTO student_classes (code, major_id) SELECT 'ZZ-EMPTY', id FROM m
		 ON CONFLICT (code) DO UPDATE SET code = EXCLUDED.code RETURNING id`).Scan(&classID)
	if err != nil {
		t.Fatal(err)
	}
	wantBody(t, e.post(t, path+"/classes", url.Values{"class_id": {itoa(classID)}, "term_no": {"1"}}),
		http.StatusUnprocessableEntity, "chưa có chương trình đào tạo")

	wantBody(t, e.get(t, path+"/classes"), http.StatusOK, "SE-K6-01", "ZZ-EMPTY")
}

func TestRemoveClass(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	path := e.create(t, "ZZ Remove")
	id := e.semesterID(t, "ZZ Remove")

	// SE-K1-01 gets one section with one student of SE-K2-01 taking it as an extra.
	for _, stmt := range []string{
		`INSERT INTO semester_classes (semester_id, class_id, term_no) VALUES ($1, 1, 1), ($1, 2, 2)`,
		`INSERT INTO course_sections (semester_id, class_id, subject_id)
		 SELECT $1, 1, subject_id FROM course_sections WHERE semester_id = 1 AND class_id = 1 LIMIT 1`,
		`INSERT INTO extra_enrollments (section_id, student_id)
		 SELECT cs.id, st.id FROM course_sections cs, students st
		 WHERE cs.semester_id = $1 AND cs.class_id = 1 AND st.class_id = 2 LIMIT 1`,
	} {
		if _, err := e.pool.Exec(ctx, stmt, id); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	wantBody(t, e.get(t, path+"/classes/1/remove"), http.StatusOK, "Bỏ lớp SE-K1-01", "1 lớp-môn", "1 lượt sinh viên")
	if w := e.post(t, path+"/classes/1/remove", nil); w.Code != http.StatusSeeOther {
		t.Fatalf("remove: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	if got := e.termOf(t, id, "SE-K1-01"); got != 0 {
		t.Errorf("SE-K1-01 still in the semester at term %d", got)
	}
	var sections int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM course_sections WHERE semester_id = $1 AND class_id = 1`, id).Scan(&sections); err != nil {
		t.Fatal(err)
	}
	if sections != 0 {
		t.Errorf("%d sections of the removed class left, want 0", sections)
	}
	wantBody(t, e.post(t, path+"/classes/1/remove", nil), http.StatusNotFound)
}

// A class whose section a run has scheduled stays, with a message about the class rather than
// the section-level text of the RESTRICT key.
func TestRemoveScheduledClassIsRefused(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	path := e.create(t, "ZZ Scheduled")
	id := e.semesterID(t, "ZZ Scheduled")

	for _, stmt := range []string{
		`INSERT INTO semester_classes (semester_id, class_id, term_no) VALUES ($1, 2, 2)`,
		`INSERT INTO course_sections (semester_id, class_id, subject_id)
		 SELECT $1, 2, subject_id FROM course_sections WHERE semester_id = 1 AND class_id = 2 LIMIT 1`,
		`INSERT INTO schedule_runs (semester_id, status, input_snapshot) VALUES ($1, 'CANCELLED', '{}')`,
		`INSERT INTO section_assignments (run_id, section_id, lecturer_id)
		 SELECT r.id, cs.id, (SELECT min(id) FROM lecturers)
		 FROM schedule_runs r, course_sections cs WHERE r.semester_id = $1 AND cs.semester_id = $1`,
	} {
		if _, err := e.pool.Exec(ctx, stmt, id); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}

	want := "Không bỏ được lớp SE-K2-01 khỏi học kỳ: 1 lần chạy đã xếp lịch"
	wantBody(t, e.get(t, path+"/classes/2/remove"), http.StatusOK, want)
	w := e.post(t, path+"/classes/2/remove", nil)
	wantBody(t, w, http.StatusConflict, want)
	if strings.Contains(w.Body.String(), "lớp-môn này") {
		t.Error("refusal uses the section-level message")
	}
	if got := e.termOf(t, id, "SE-K2-01"); got != 2 {
		t.Errorf("SE-K2-01 term = %d after a refused removal, want 2", got)
	}
}

func itoa(n int32) string { return strconv.Itoa(int(n)) }

// A class whose major has no curriculum is counted apart from those that finished it: it has not
// finished anything, its major is missing data.
func TestCopyClassesCountsMajorWithoutCurriculum(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.create(t, "ZZ Source")
	source := e.semesterID(t, "ZZ Source")
	target := e.create(t, "ZZ Target")

	// The page refuses such a class, so it goes into the source semester by SQL.
	_, err := e.pool.Exec(ctx, `
		WITH m AS (INSERT INTO majors (code, name) VALUES ('ZZ-MAJ2', 'x') RETURNING id),
		     c AS (INSERT INTO student_classes (code, major_id) SELECT 'ZZ-NOCUR', id FROM m RETURNING id)
		INSERT INTO semester_classes (semester_id, class_id, term_no)
		SELECT $1::int, id, 1 FROM c UNION ALL SELECT $1::int, 1, 1`, source)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(ctx, `DELETE FROM semester_classes WHERE class_id IN (SELECT id FROM student_classes WHERE code = 'ZZ-NOCUR')`)
		_, _ = e.pool.Exec(ctx, `DELETE FROM student_classes WHERE code = 'ZZ-NOCUR'`)
		_, _ = e.pool.Exec(ctx, `DELETE FROM majors WHERE code = 'ZZ-MAJ2'`)
	})

	w := e.post(t, target+"/classes/copy", url.Values{"source_id": {itoa(source)}})
	if got, want := w.Header().Get("Location"), target+"/classes?added=1&existing=0&finished=0&no_curriculum=1"; got != want {
		t.Fatalf("redirect = %s, want %s. Body: %s", got, want, w.Body.String())
	}
	wantBody(t, e.get(t, w.Header().Get("Location")), http.StatusOK,
		"Bỏ qua 0 lớp đã học hết chương trình đào tạo", "1 lớp thuộc ngành chưa có chương trình đào tạo")
}
