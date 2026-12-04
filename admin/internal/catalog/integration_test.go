package catalog_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/catalog"
	"github.com/yukihirakirito/ga_timetable/admin/internal/config"
	"github.com/yukihirakirito/ga_timetable/admin/internal/db/store"
	"github.com/yukihirakirito/ga_timetable/admin/internal/snapshot"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
	"github.com/yukihirakirito/ga_timetable/admin/internal/web"
)

// These tests go the way a browser does (HTTP form, handler, database) and read the result back
// with SQL.

type env struct {
	mux  *http.ServeMux
	pool *pgxpool.Pool
	q    *store.Queries
}

func setup(t *testing.T) env {
	t.Helper()
	pool := testdb.Pool(t, testdb.SeedSmall)
	q := store.New(pool)

	renderer, err := web.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	validator, err := snapshot.NewValidator(snapshot.SchemaPath(root))
	if err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	catalog.NewHandler(q, catalog.NewChecker(q, validator, renderer, log), renderer, log).Routes(mux)
	return env{mux: mux, pool: pool, q: q}
}

func (e env) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func (e env) post(t *testing.T, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	return w
}

func TestCreateUpdateDelete(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// create
	w := e.post(t, "/catalog/departments", url.Values{"code": {"ZZ"}, "name": {"Khoa thử"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("create: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Location"); got != "/catalog/departments" {
		t.Errorf("create redirects to %q, want the list", got)
	}

	id := departmentID(t, e.pool, "ZZ")

	// update
	w = e.post(t, "/catalog/departments/"+strconv.Itoa(int(id)), url.Values{
		"code": {"ZZ"}, "name": {"Khoa đã đổi tên"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("update: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	d, err := e.q.GetDepartment(ctx, id)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if d.Name != "Khoa đã đổi tên" {
		t.Errorf("stored name = %q", d.Name)
	}

	// delete: the new department has no subjects or lecturers yet
	w = e.post(t, "/catalog/departments/"+strconv.Itoa(int(id))+"/delete", nil)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("delete: status = %d, want 303. Body: %s", w.Code, w.Body.String())
	}
	if _, err := e.q.GetDepartment(ctx, id); err == nil {
		t.Error("row still exists after delete")
	}
}

func TestDuplicateCodeIsFieldError(t *testing.T) {
	e := setup(t)

	existing := firstString(t, e.pool, "SELECT code FROM departments ORDER BY id LIMIT 1")
	w := e.post(t, "/catalog/departments", url.Values{"code": {existing}, "name": {"Trùng mã"}})

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Mã khoa này đã có") {
		t.Errorf("no translated departments_code_key message:\n%s", body)
	}
	if !strings.Contains(body, `value="`+existing+`"`) {
		t.Error("form lost the code input")
	}
	if !strings.Contains(body, "Trùng mã") {
		t.Error("form lost the name input")
	}
	if n := count(t, e.pool, "SELECT count(*) FROM departments WHERE name = 'Trùng mã'"); n != 0 {
		t.Errorf("stored %d rows from a rejected form", n)
	}
}

func TestBlockedDeleteExplainsWhy(t *testing.T) {
	e := setup(t)

	// Every seeded department has subjects, so the delete must be blocked.
	id := count(t, e.pool, "SELECT id FROM departments ORDER BY id LIMIT 1")
	w := e.post(t, "/catalog/departments/"+strconv.Itoa(id)+"/delete", nil)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", w.Code)
	}
	if !strings.Contains(w.Body.String(), "còn môn học thuộc khoa") {
		t.Errorf("no explanation:\n%s", w.Body.String())
	}
	if n := count(t, e.pool, "SELECT count(*) FROM departments WHERE id = "+strconv.Itoa(id)); n != 1 {
		t.Error("row deleted although the delete should be blocked")
	}
}

func TestCreditRuleCheckIsReadable(t *testing.T) {
	e := setup(t)

	// 5 credits at 3 periods per session and 1 session a week take 25 weeks, more than 15.
	w := e.post(t, "/catalog/credit-rules/5", url.Values{
		"periods_per_session": {"3"}, "sessions_per_week": {"1"},
	})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", w.Code)
	}
	if !strings.Contains(w.Body.String(), "không hết trong 15 tuần") {
		t.Errorf("no credit_rules_fits_term_ck explanation:\n%s", w.Body.String())
	}
}

func TestReadOnlyResourceRejectsWrites(t *testing.T) {
	e := setup(t)

	if w := e.get(t, "/catalog/room-types"); w.Code != http.StatusOK {
		t.Fatalf("list: status = %d", w.Code)
	}
	for _, path := range []string{
		"/catalog/room-types/new",
	} {
		if w := e.get(t, path); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: status = %d, want 405", path, w.Code)
		}
	}
	if w := e.post(t, "/catalog/room-types", url.Values{"code": {"X"}}); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d, want 405", w.Code)
	}
}

func TestEveryResourcePageRenders(t *testing.T) {
	e := setup(t)

	if w := e.get(t, "/catalog"); w.Code != http.StatusOK {
		t.Fatalf("/catalog: status = %d", w.Code)
	}
	for _, res := range catalog.Resources(nil) {
		t.Run(res.Slug, func(t *testing.T) {
			w := e.get(t, "/catalog/"+res.Slug)
			if w.Code != http.StatusOK {
				t.Fatalf("list: status = %d. Body: %s", w.Code, w.Body.String())
			}
			// every column title must appear
			for _, c := range res.Columns {
				if !strings.Contains(w.Body.String(), c.Title) {
					t.Errorf("column %q missing", c.Title)
				}
			}
			if res.ReadOnly {
				return
			}
			if w := e.get(t, "/catalog/"+res.Slug+"/new"); w.Code != http.StatusOK {
				t.Fatalf("create form: status = %d. Body: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestEditFormShowsCurrentValues(t *testing.T) {
	e := setup(t)

	id := count(t, e.pool, "SELECT id FROM rooms ORDER BY id LIMIT 1")
	code := firstString(t, e.pool, "SELECT code FROM rooms ORDER BY id LIMIT 1")
	capacity := count(t, e.pool, "SELECT capacity FROM rooms ORDER BY id LIMIT 1")

	w := e.get(t, "/catalog/rooms/"+strconv.Itoa(id)+"/edit")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, `value="`+code+`"`) {
		t.Error("form lacks the room code")
	}
	if !strings.Contains(body, `value="`+strconv.Itoa(capacity)+`"`) {
		t.Error("form lacks the capacity")
	}
	if !strings.Contains(body, "selected") {
		t.Error("select box does not mark the current value")
	}
}

func TestUnknownIDIs404(t *testing.T) {
	e := setup(t)
	for _, path := range []string{
		"/catalog/departments/999999/edit",
		"/catalog/khong-co-danh-muc-nay",
		"/catalog/lecturers/999999/subjects",
	} {
		if w := e.get(t, path); w.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", path, w.Code)
		}
	}
}

func TestSearchAndPaginateStudents(t *testing.T) {
	e := setup(t)

	total := count(t, e.pool, "SELECT count(*) FROM students")
	if total <= 50 {
		t.Skipf("seed has only %d students, too few to paginate", total)
	}

	w := e.get(t, "/catalog/students")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "trong "+strconv.Itoa(total)) {
		t.Errorf("first page does not show the total %d", total)
	}

	first := e.get(t, "/catalog/students?page=1").Body.String()
	second := e.get(t, "/catalog/students?page=2").Body.String()
	if first == second {
		t.Error("page 2 equals page 1")
	}
	if !strings.Contains(second, "Trang 2 /") {
		t.Error("page 2 shows the wrong page number")
	}

	// Searching for one student's full code leaves one row.
	code := firstString(t, e.pool, "SELECT code FROM students ORDER BY id LIMIT 1")
	w = e.get(t, "/catalog/students?q="+url.QueryEscape(code))
	body := w.Body.String()
	if !strings.Contains(body, code) {
		t.Errorf("%s not found", code)
	}
	if !strings.Contains(body, "trong 1") {
		t.Errorf("search by full code, want 1 row:\n%s", body)
	}

	w = e.get(t, "/catalog/students?page=9999")
	if strings.Contains(w.Body.String(), "Chưa có dòng nào") {
		t.Error("page past the end does not fall back to the last page")
	}

	// htmx gets the table alone, without the layout.
	r := httptest.NewRequest(http.MethodGet, "/catalog/students?q="+url.QueryEscape(code), nil)
	r.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	if strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Error("htmx request got the whole page")
	}
	if !strings.Contains(rec.Body.String(), code) {
		t.Error("table fragment lacks the found row")
	}
}

func TestAssignAndRemoveLecturerSubject(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	lecturerID := count(t, e.pool, "SELECT id FROM lecturers ORDER BY id LIMIT 1")
	// a subject this lecturer cannot teach yet
	subjectID := count(t, e.pool, `SELECT s.id FROM subjects s
		WHERE NOT EXISTS (SELECT 1 FROM lecturer_subjects ls
		                  WHERE ls.lecturer_id = `+strconv.Itoa(lecturerID)+` AND ls.subject_id = s.id)
		ORDER BY s.id LIMIT 1`)

	base := "/catalog/lecturers/" + strconv.Itoa(lecturerID) + "/subjects"
	if w := e.get(t, base); w.Code != http.StatusOK {
		t.Fatalf("open page: status = %d. Body: %s", w.Code, w.Body.String())
	}

	w := e.post(t, base, url.Values{"subject_id": {strconv.Itoa(subjectID)}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add subject: status = %d. Body: %s", w.Code, w.Body.String())
	}
	rows, err := e.q.ListLecturerSubjects(ctx, int32(lecturerID))
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !hasSubject(rows, int32(subjectID)) {
		t.Fatal("added subject not found")
	}

	// Adding again hits ON CONFLICT DO NOTHING: no error, no second row.
	before := len(rows)
	if w := e.post(t, base, url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
		t.Fatalf("add again: status = %d", w.Code)
	}
	rows, _ = e.q.ListLecturerSubjects(ctx, int32(lecturerID))
	if len(rows) != before {
		t.Errorf("duplicate add changed the row count from %d to %d", before, len(rows))
	}

	if w := e.post(t, base+"/remove", url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
		t.Fatalf("remove subject: status = %d", w.Code)
	}
	rows, _ = e.q.ListLecturerSubjects(ctx, int32(lecturerID))
	if hasSubject(rows, int32(subjectID)) {
		t.Error("subject still there after removal")
	}
}

func TestAddAndDeleteLecturerSlot(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	lecturerID := int32(count(t, e.pool, "SELECT id FROM lecturers ORDER BY id LIMIT 1"))
	base := "/catalog/lecturers/" + strconv.Itoa(int(lecturerID)) + "/slots"

	if w := e.get(t, base); w.Code != http.StatusOK {
		t.Fatalf("open page: status = %d. Body: %s", w.Code, w.Body.String())
	}

	w := e.post(t, base, url.Values{
		"kind": {"UNAVAILABLE"}, "day": {"3"}, "period_from": {"1"}, "period_to": {"6"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add slot: status = %d. Body: %s", w.Code, w.Body.String())
	}

	slots, err := e.q.ListLecturerSlots(ctx, lecturerID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	var added int32
	for _, s := range slots {
		if s.Day == 3 && s.PeriodFrom == 1 && s.PeriodTo == 6 && s.Kind == "UNAVAILABLE" {
			added = s.ID
		}
	}
	if added == 0 {
		t.Fatal("added slot not found")
	}

	// A reversed range violates lecturer_slots_range_ck, which must come back readable.
	w = e.post(t, base, url.Values{
		"kind": {"PREFERRED"}, "day": {"2"}, "period_from": {"8"}, "period_to": {"3"},
	})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("reversed range: status = %d, want 422", w.Code)
	}
	if !strings.Contains(w.Body.String(), "lớn hơn hoặc bằng tiết bắt đầu") {
		t.Errorf("no explanation:\n%s", w.Body.String())
	}

	if w := e.post(t, base+"/remove", url.Values{"slot_id": {strconv.Itoa(int(added))}}); w.Code != http.StatusSeeOther {
		t.Fatalf("delete slot: status = %d", w.Code)
	}
	slots, _ = e.q.ListLecturerSlots(ctx, lecturerID)
	for _, s := range slots {
		if s.ID == added {
			t.Error("slot still there after delete")
		}
	}
}

func TestCannotDeleteAnotherLecturersSlot(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// The slot belongs to lecturer A; the delete goes through lecturer B's page.
	slot := firstString(t, e.pool, "SELECT id || ',' || lecturer_id FROM lecturer_slots ORDER BY id LIMIT 1")
	parts := strings.Split(slot, ",")
	slotID, ownerID := parts[0], parts[1]
	other := firstString(t, e.pool, "SELECT id::text FROM lecturers WHERE id <> "+ownerID+" ORDER BY id LIMIT 1")

	w := e.post(t, "/catalog/lecturers/"+other+"/slots/remove", url.Values{"slot_id": {slotID}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", w.Code)
	}
	n, _ := strconv.Atoi(ownerID)
	slots, err := e.q.ListLecturerSlots(ctx, int32(n))
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	found := false
	for _, s := range slots {
		if strconv.Itoa(int(s.ID)) == slotID {
			found = true
		}
	}
	if !found {
		t.Error("another lecturer's slot was deleted")
	}
}

func TestEditCurriculum(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	majorID := int32(count(t, e.pool, "SELECT id FROM majors ORDER BY id LIMIT 1"))
	base := "/catalog/majors/" + strconv.Itoa(int(majorID)) + "/curriculum"

	w := e.get(t, base)
	if w.Code != http.StatusOK {
		t.Fatalf("open page: status = %d. Body: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Kỳ 1") {
		t.Error("page does not group by term")
	}

	// a subject not yet in this major's curriculum
	subjectID := count(t, e.pool, `SELECT s.id FROM subjects s
		WHERE NOT EXISTS (SELECT 1 FROM curriculum_items ci
		                  WHERE ci.major_id = `+strconv.Itoa(int(majorID))+` AND ci.subject_id = s.id)
		ORDER BY s.id LIMIT 1`)

	w = e.post(t, base, url.Values{"term_no": {"1"}, "subject_id": {strconv.Itoa(subjectID)}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("add subject: status = %d. Body: %s", w.Code, w.Body.String())
	}
	items, err := e.q.ListCurriculum(ctx, majorID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	found := false
	for _, it := range items {
		if it.SubjectID == int32(subjectID) && it.TermNo == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("added subject not found")
	}

	w = e.post(t, base+"/remove", url.Values{"term_no": {"1"}, "subject_id": {strconv.Itoa(subjectID)}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("remove subject: status = %d", w.Code)
	}
	items, _ = e.q.ListCurriculum(ctx, majorID)
	for _, it := range items {
		if it.SubjectID == int32(subjectID) && it.TermNo == 1 {
			t.Error("subject still there after removal")
		}
	}
}

// The three extra enrollment rules the database cannot CHECK, as described in migration 000004
// and contracts/validate.py.
func TestExtraEnrollmentChecksTheDatabaseCannot(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// a student whose class has sections this semester
	studentID := int32(count(t, e.pool, `SELECT st.id FROM students st
		JOIN course_sections cs ON cs.class_id = st.class_id
		ORDER BY st.id LIMIT 1`))
	base := "/catalog/students/" + strconv.Itoa(int(studentID)) + "/extras"

	if w := e.get(t, base); w.Code != http.StatusOK {
		t.Fatalf("open page: status = %d. Body: %s", w.Code, w.Body.String())
	}

	t.Run("section of own class", func(t *testing.T) {
		own := count(t, e.pool, `SELECT cs.id FROM course_sections cs
			JOIN students st ON st.class_id = cs.class_id
			WHERE st.id = `+strconv.Itoa(int(studentID))+` ORDER BY cs.id LIMIT 1`)
		w := e.post(t, base, url.Values{"section_id": {strconv.Itoa(own)}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "thuộc chính lớp của sinh viên") {
			t.Errorf("no explanation:\n%s", w.Body.String())
		}
		if n := count(t, e.pool, "SELECT count(*) FROM extra_enrollments WHERE student_id = "+
			strconv.Itoa(int(studentID))+" AND section_id = "+strconv.Itoa(own)); n != 0 {
			t.Error("rejected enrollment was stored")
		}
	})

	t.Run("subject the class already takes", func(t *testing.T) {
		// a section of another class teaching a subject the student's class takes
		sameSubject := count(t, e.pool, `SELECT other.id
			FROM course_sections other
			JOIN students st ON st.id = `+strconv.Itoa(int(studentID))+`
			JOIN course_sections own ON own.class_id = st.class_id
			                        AND own.semester_id = other.semester_id
			                        AND own.subject_id = other.subject_id
			WHERE other.class_id <> st.class_id
			ORDER BY other.id LIMIT 1`)
		if sameSubject == 0 {
			t.Skip("seed has no section sharing a subject with another class")
		}
		w := e.post(t, base, url.Values{"section_id": {strconv.Itoa(sameSubject)}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "học hai lần một môn") {
			t.Errorf("no explanation:\n%s", w.Body.String())
		}
	})

	t.Run("valid add then duplicate", func(t *testing.T) {
		options, err := e.q.ListSectionsForExtra(ctx, studentID)
		if err != nil {
			t.Fatalf("list options: %v", err)
		}
		if len(options) == 0 {
			t.Skip("no section left to enroll in")
		}
		sectionID := options[0].ID

		w := e.post(t, base, url.Values{"section_id": {strconv.Itoa(int(sectionID))}})
		if w.Code != http.StatusSeeOther {
			t.Fatalf("add: status = %d. Body: %s", w.Code, w.Body.String())
		}
		rows, _ := e.q.ListExtraEnrollments(ctx, studentID)
		found := false
		for _, r := range rows {
			if r.SectionID == sectionID {
				found = true
			}
		}
		if !found {
			t.Fatal("added section not found")
		}

		// adding again reports a duplicate
		w = e.post(t, base, url.Values{"section_id": {strconv.Itoa(int(sectionID))}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("duplicate add: status = %d, want 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "đã có trong danh sách") {
			t.Errorf("no explanation:\n%s", w.Body.String())
		}

		// remove it to restore the data
		if w := e.post(t, base+"/remove", url.Values{"section_id": {strconv.Itoa(int(sectionID))}}); w.Code != http.StatusSeeOther {
			t.Fatalf("remove: status = %d", w.Code)
		}
	})

	t.Run("unknown section", func(t *testing.T) {
		w := e.post(t, base, url.Values{"section_id": {"999999"}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "không tồn tại") {
			t.Errorf("no explanation:\n%s", w.Body.String())
		}
	})
}

// A catalog edit that breaks the data must show up on the check page, and undoing it must make
// the page clean again.
func TestCheckPageFollowsCatalogEdits(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// the seed starts clean
	w := e.get(t, "/catalog/check")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d. Body: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Dữ liệu hợp lệ") {
		t.Fatalf("seed data reported as broken:\n%s", w.Body.String())
	}

	// Remove every lecturer of a subject that has sections this semester.
	subjectID := count(t, e.pool, `SELECT DISTINCT cs.subject_id FROM course_sections cs
		JOIN lecturer_subjects ls ON ls.subject_id = cs.subject_id
		ORDER BY cs.subject_id LIMIT 1`)
	lecturers := []int32{}
	rows, err := e.pool.Query(ctx,
		"SELECT lecturer_id FROM lecturer_subjects WHERE subject_id = $1", subjectID)
	if err != nil {
		t.Fatalf("list lecturers: %v", err)
	}
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("list lecturers: %v", err)
		}
		lecturers = append(lecturers, id)
	}
	rows.Close()

	for _, lecturerID := range lecturers {
		path := "/catalog/lecturers/" + strconv.Itoa(int(lecturerID)) + "/subjects/remove"
		if w := e.post(t, path, url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
			t.Fatalf("remove subject of lecturer %d: status = %d", lecturerID, w.Code)
		}
	}

	w = e.get(t, "/catalog/check")
	body := w.Body.String()
	if !strings.Contains(body, "không có giảng viên nào dạy được") {
		t.Errorf("check page misses the subject without lecturers:\n%s", body)
	}
	if !strings.Contains(body, "chưa xếp lịch được") {
		t.Errorf("check page misses the snapshot error:\n%s", body)
	}

	// assigning one lecturer back makes it clean again
	path := "/catalog/lecturers/" + strconv.Itoa(int(lecturers[0])) + "/subjects"
	if w := e.post(t, path, url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
		t.Fatalf("add again: status = %d", w.Code)
	}
	w = e.get(t, "/catalog/check")
	if !strings.Contains(w.Body.String(), "Dữ liệu hợp lệ") {
		t.Errorf("still broken after the fix:\n%s", w.Body.String())
	}
}

func hasSubject(rows []store.ListLecturerSubjectsRow, id int32) bool {
	for _, r := range rows {
		if r.SubjectID == id {
			return true
		}
	}
	return false
}

func count(t *testing.T, p *pgxpool.Pool, sql string) int {
	t.Helper()
	var n *int
	if err := p.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	if n == nil {
		return 0
	}
	return *n
}

func firstString(t *testing.T, p *pgxpool.Pool, sql string) string {
	t.Helper()
	var s string
	if err := p.QueryRow(context.Background(), sql).Scan(&s); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return s
}

func departmentID(t *testing.T, p *pgxpool.Pool, code string) int32 {
	t.Helper()
	var id int32
	err := p.QueryRow(context.Background(), "SELECT id FROM departments WHERE code = $1", code).Scan(&id)
	if err != nil {
		t.Fatalf("department %s: %v", code, err)
	}
	return id
}
