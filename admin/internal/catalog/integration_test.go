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

// Test tích hợp của G4: đi qua đúng đường mà trình duyệt đi (HTTP form → handler → DB), rồi đọc
// lại bằng SQL. Không có DB thì testdb tự bỏ qua.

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
		t.Fatalf("nạp template: %v", err)
	}
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatalf("gốc repo: %v", err)
	}
	validator, err := snapshot.NewValidator(snapshot.SchemaPath(root))
	if err != nil {
		t.Fatalf("nạp hợp đồng snapshot: %v", err)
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

// --- CRUD phẳng ----------------------------------------------------------------

func TestThemSuaXoaMotDongDanhMuc(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// Thêm
	w := e.post(t, "/catalog/departments", url.Values{"code": {"ZZ"}, "name": {"Khoa thử"}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("thêm: status = %d, muốn 303. Thân: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Location"); got != "/catalog/departments" {
		t.Errorf("thêm xong phải về danh sách, nhận %q", got)
	}

	id := departmentID(t, e.pool, "ZZ")

	// Sửa
	w = e.post(t, "/catalog/departments/"+strconv.Itoa(int(id)), url.Values{
		"code": {"ZZ"}, "name": {"Khoa đã đổi tên"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("sửa: status = %d, muốn 303. Thân: %s", w.Code, w.Body.String())
	}
	d, err := e.q.GetDepartment(ctx, id)
	if err != nil {
		t.Fatalf("đọc lại: %v", err)
	}
	if d.Name != "Khoa đã đổi tên" {
		t.Errorf("tên trong DB = %q", d.Name)
	}

	// Xoá được vì khoa mới chưa có môn/giảng viên nào
	w = e.post(t, "/catalog/departments/"+strconv.Itoa(int(id))+"/delete", nil)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("xoá: status = %d, muốn 303. Thân: %s", w.Code, w.Body.String())
	}
	if _, err := e.q.GetDepartment(ctx, id); err == nil {
		t.Error("dòng vẫn còn sau khi xoá")
	}
}

func TestTrungMaThiTraLaiFormKemLoiGanVaoOMa(t *testing.T) {
	e := setup(t)

	existing := firstString(t, e.pool, "SELECT code FROM departments ORDER BY id LIMIT 1")
	w := e.post(t, "/catalog/departments", url.Values{"code": {existing}, "name": {"Trùng mã"}})

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, muốn 422", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "Mã khoa này đã có") {
		t.Errorf("thiếu thông báo đã dịch từ ràng buộc departments_code_key:\n%s", body)
	}
	// Không mất thứ vừa nhập.
	if !strings.Contains(body, `value="`+existing+`"`) {
		t.Error("form không giữ lại mã vừa nhập")
	}
	if !strings.Contains(body, "Trùng mã") {
		t.Error("form không giữ lại tên vừa nhập")
	}
	// Không ghi thêm dòng nào.
	if n := count(t, e.pool, "SELECT count(*) FROM departments WHERE name = 'Trùng mã'"); n != 0 {
		t.Errorf("đã ghi %d dòng dù form bị từ chối", n)
	}
}

func TestXoaBiKhoaNgoaiChanThiGiaiThichLyDo(t *testing.T) {
	e := setup(t)

	// Khoa trong seed nào cũng có môn học, nên xoá phải bị chặn.
	id := count(t, e.pool, "SELECT id FROM departments ORDER BY id LIMIT 1")
	w := e.post(t, "/catalog/departments/"+strconv.Itoa(id)+"/delete", nil)

	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, muốn 409", w.Code)
	}
	if !strings.Contains(w.Body.String(), "còn môn học thuộc khoa") {
		t.Errorf("thiếu lời giải thích:\n%s", w.Body.String())
	}
	if n := count(t, e.pool, "SELECT count(*) FROM departments WHERE id = "+strconv.Itoa(id)); n != 1 {
		t.Error("dòng bị xoá dù lẽ ra phải bị chặn")
	}
}

func TestCheckCuaBangQuyDoiRaCauDeHieu(t *testing.T) {
	e := setup(t)

	// 5 TC, 3 tiết/buổi, 1 buổi/tuần = 25 tuần, quá 15 tuần học của học kỳ.
	w := e.post(t, "/catalog/credit-rules/5", url.Values{
		"periods_per_session": {"3"}, "sessions_per_week": {"1"},
	})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, muốn 422", w.Code)
	}
	if !strings.Contains(w.Body.String(), "không hết trong 15 tuần") {
		t.Errorf("thiếu câu giải thích CHECK credit_rules_fits_term_ck:\n%s", w.Body.String())
	}
}

func TestDanhMucChiXemThiKhongGhiDuoc(t *testing.T) {
	e := setup(t)

	if w := e.get(t, "/catalog/room-types"); w.Code != http.StatusOK {
		t.Fatalf("xem được: status = %d", w.Code)
	}
	for _, path := range []string{
		"/catalog/room-types/new",
	} {
		if w := e.get(t, path); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: status = %d, muốn 405", path, w.Code)
		}
	}
	if w := e.post(t, "/catalog/room-types", url.Values{"code": {"X"}}); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d, muốn 405", w.Code)
	}
}

func TestMoiTrangDanhMucDeuRenderDuoc(t *testing.T) {
	e := setup(t)

	if w := e.get(t, "/catalog"); w.Code != http.StatusOK {
		t.Fatalf("/catalog: status = %d", w.Code)
	}
	for _, res := range catalog.Resources(nil) {
		t.Run(res.Slug, func(t *testing.T) {
			w := e.get(t, "/catalog/"+res.Slug)
			if w.Code != http.StatusOK {
				t.Fatalf("danh sách: status = %d. Thân: %s", w.Code, w.Body.String())
			}
			// Mọi tiêu đề cột phải có mặt: bắt lỗi hàm List dựng thiếu ô so với Columns.
			for _, c := range res.Columns {
				if !strings.Contains(w.Body.String(), c.Title) {
					t.Errorf("thiếu cột %q", c.Title)
				}
			}
			if res.ReadOnly {
				return
			}
			if w := e.get(t, "/catalog/"+res.Slug+"/new"); w.Code != http.StatusOK {
				t.Fatalf("form thêm: status = %d. Thân: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestFormSuaHienDungGiaTriDangCo(t *testing.T) {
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
		t.Error("form thiếu mã phòng")
	}
	if !strings.Contains(body, `value="`+strconv.Itoa(capacity)+`"`) {
		t.Error("form thiếu sức chứa")
	}
	// Ô chọn loại phòng phải có sẵn lựa chọn đang dùng.
	if !strings.Contains(body, "selected") {
		t.Error("ô chọn không đánh dấu giá trị đang dùng")
	}
}

func TestIDKhongTonTaiThiRa404(t *testing.T) {
	e := setup(t)
	for _, path := range []string{
		"/catalog/departments/999999/edit",
		"/catalog/khong-co-danh-muc-nay",
		"/catalog/lecturers/999999/subjects",
	} {
		if w := e.get(t, path); w.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, muốn 404", path, w.Code)
		}
	}
}

// --- tìm kiếm và phân trang (sinh viên) ----------------------------------------

func TestTimKiemVaPhanTrangSinhVien(t *testing.T) {
	e := setup(t)

	total := count(t, e.pool, "SELECT count(*) FROM students")
	if total <= 50 {
		t.Skipf("bộ seed chỉ có %d sinh viên, không đủ để kiểm phân trang", total)
	}

	w := e.get(t, "/catalog/students")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "trong "+strconv.Itoa(total)) {
		t.Errorf("trang đầu phải nói tổng số %d", total)
	}

	// Trang 2 phải có dòng khác trang 1.
	first := e.get(t, "/catalog/students?page=1").Body.String()
	second := e.get(t, "/catalog/students?page=2").Body.String()
	if first == second {
		t.Error("trang 2 giống trang 1")
	}
	if !strings.Contains(second, "Trang 2 /") {
		t.Error("trang 2 không hiện đúng số trang")
	}

	// Tìm kiếm theo mã một sinh viên cụ thể: còn đúng một dòng.
	code := firstString(t, e.pool, "SELECT code FROM students ORDER BY id LIMIT 1")
	w = e.get(t, "/catalog/students?q="+url.QueryEscape(code))
	body := w.Body.String()
	if !strings.Contains(body, code) {
		t.Errorf("không tìm thấy %s", code)
	}
	if !strings.Contains(body, "trong 1") {
		t.Errorf("tìm theo mã đầy đủ phải còn 1 dòng:\n%s", body)
	}

	// Trang vượt quá số trang thì lùi về trang cuối, không hiện bảng rỗng.
	w = e.get(t, "/catalog/students?page=9999")
	if strings.Contains(w.Body.String(), "Chưa có dòng nào") {
		t.Error("trang vượt quá giới hạn phải lùi về trang cuối")
	}

	// htmx chỉ nhận mảnh bảng, không có layout.
	r := httptest.NewRequest(http.MethodGet, "/catalog/students?q="+url.QueryEscape(code), nil)
	r.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	if strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Error("request htmx không được trả cả trang")
	}
	if !strings.Contains(rec.Body.String(), code) {
		t.Error("mảnh bảng thiếu dòng tìm được")
	}
}

// --- màn hình quan hệ ----------------------------------------------------------

func TestGanVaBoMonGiangVienDayDuoc(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	lecturerID := count(t, e.pool, "SELECT id FROM lecturers ORDER BY id LIMIT 1")
	// Một môn mà giảng viên này chưa dạy được.
	subjectID := count(t, e.pool, `SELECT s.id FROM subjects s
		WHERE NOT EXISTS (SELECT 1 FROM lecturer_subjects ls
		                  WHERE ls.lecturer_id = `+strconv.Itoa(lecturerID)+` AND ls.subject_id = s.id)
		ORDER BY s.id LIMIT 1`)

	base := "/catalog/lecturers/" + strconv.Itoa(lecturerID) + "/subjects"
	if w := e.get(t, base); w.Code != http.StatusOK {
		t.Fatalf("mở trang: status = %d. Thân: %s", w.Code, w.Body.String())
	}

	w := e.post(t, base, url.Values{"subject_id": {strconv.Itoa(subjectID)}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("gán môn: status = %d. Thân: %s", w.Code, w.Body.String())
	}
	rows, err := e.q.ListLecturerSubjects(ctx, int32(lecturerID))
	if err != nil {
		t.Fatalf("đọc lại: %v", err)
	}
	if !hasSubject(rows, int32(subjectID)) {
		t.Fatal("không thấy môn vừa gán")
	}

	// Gán lại lần nữa: ON CONFLICT DO NOTHING nên không lỗi, cũng không thêm dòng thứ hai.
	before := len(rows)
	if w := e.post(t, base, url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
		t.Fatalf("gán lại: status = %d", w.Code)
	}
	rows, _ = e.q.ListLecturerSubjects(ctx, int32(lecturerID))
	if len(rows) != before {
		t.Errorf("gán trùng làm số dòng đổi từ %d thành %d", before, len(rows))
	}

	if w := e.post(t, base+"/remove", url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
		t.Fatalf("bỏ môn: status = %d", w.Code)
	}
	rows, _ = e.q.ListLecturerSubjects(ctx, int32(lecturerID))
	if hasSubject(rows, int32(subjectID)) {
		t.Error("môn vẫn còn sau khi bỏ")
	}
}

func TestThemVaXoaKhungGioGiangVien(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	lecturerID := int32(count(t, e.pool, "SELECT id FROM lecturers ORDER BY id LIMIT 1"))
	base := "/catalog/lecturers/" + strconv.Itoa(int(lecturerID)) + "/slots"

	if w := e.get(t, base); w.Code != http.StatusOK {
		t.Fatalf("mở trang: status = %d. Thân: %s", w.Code, w.Body.String())
	}

	w := e.post(t, base, url.Values{
		"kind": {"UNAVAILABLE"}, "day": {"3"}, "period_from": {"1"}, "period_to": {"6"},
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("thêm khung giờ: status = %d. Thân: %s", w.Code, w.Body.String())
	}

	slots, err := e.q.ListLecturerSlots(ctx, lecturerID)
	if err != nil {
		t.Fatalf("đọc lại: %v", err)
	}
	var added int32
	for _, s := range slots {
		if s.Day == 3 && s.PeriodFrom == 1 && s.PeriodTo == 6 && s.Kind == "UNAVAILABLE" {
			added = s.ID
		}
	}
	if added == 0 {
		t.Fatal("không thấy khung giờ vừa thêm")
	}

	// Tiết kết thúc nhỏ hơn tiết bắt đầu: CHECK lecturer_slots_range_ck, phải thành câu dễ hiểu.
	w = e.post(t, base, url.Values{
		"kind": {"PREFERRED"}, "day": {"2"}, "period_from": {"8"}, "period_to": {"3"},
	})
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("khoảng tiết sai: status = %d, muốn 422", w.Code)
	}
	if !strings.Contains(w.Body.String(), "lớn hơn hoặc bằng tiết bắt đầu") {
		t.Errorf("thiếu câu giải thích:\n%s", w.Body.String())
	}

	if w := e.post(t, base+"/remove", url.Values{"slot_id": {strconv.Itoa(int(added))}}); w.Code != http.StatusSeeOther {
		t.Fatalf("xoá khung giờ: status = %d", w.Code)
	}
	slots, _ = e.q.ListLecturerSlots(ctx, lecturerID)
	for _, s := range slots {
		if s.ID == added {
			t.Error("khung giờ vẫn còn sau khi xoá")
		}
	}
}

func TestKhongXoaDuocKhungGioCuaGiangVienKhac(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// Khung giờ thuộc giảng viên A, gửi lệnh xoá qua đường dẫn của giảng viên B.
	slot := firstString(t, e.pool, "SELECT id || ',' || lecturer_id FROM lecturer_slots ORDER BY id LIMIT 1")
	parts := strings.Split(slot, ",")
	slotID, ownerID := parts[0], parts[1]
	other := firstString(t, e.pool, "SELECT id::text FROM lecturers WHERE id <> "+ownerID+" ORDER BY id LIMIT 1")

	w := e.post(t, "/catalog/lecturers/"+other+"/slots/remove", url.Values{"slot_id": {slotID}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", w.Code)
	}
	// Câu DELETE kèm lecturer_id nên không xoá được gì.
	n, _ := strconv.Atoi(ownerID)
	slots, err := e.q.ListLecturerSlots(ctx, int32(n))
	if err != nil {
		t.Fatalf("đọc lại: %v", err)
	}
	found := false
	for _, s := range slots {
		if strconv.Itoa(int(s.ID)) == slotID {
			found = true
		}
	}
	if !found {
		t.Error("khung giờ của giảng viên khác đã bị xoá")
	}
}

func TestSuaChuongTrinhDaoTao(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	majorID := int32(count(t, e.pool, "SELECT id FROM majors ORDER BY id LIMIT 1"))
	base := "/catalog/majors/" + strconv.Itoa(int(majorID)) + "/curriculum"

	w := e.get(t, base)
	if w.Code != http.StatusOK {
		t.Fatalf("mở trang: status = %d. Thân: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Kỳ 1") {
		t.Error("trang không nhóm theo kỳ đào tạo")
	}

	// Thêm một môn chưa có trong chương trình của ngành này.
	subjectID := count(t, e.pool, `SELECT s.id FROM subjects s
		WHERE NOT EXISTS (SELECT 1 FROM curriculum_items ci
		                  WHERE ci.major_id = `+strconv.Itoa(int(majorID))+` AND ci.subject_id = s.id)
		ORDER BY s.id LIMIT 1`)

	w = e.post(t, base, url.Values{"term_no": {"1"}, "subject_id": {strconv.Itoa(subjectID)}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("thêm môn: status = %d. Thân: %s", w.Code, w.Body.String())
	}
	items, err := e.q.ListCurriculum(ctx, majorID)
	if err != nil {
		t.Fatalf("đọc lại: %v", err)
	}
	found := false
	for _, it := range items {
		if it.SubjectID == int32(subjectID) && it.TermNo == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("không thấy môn vừa thêm")
	}

	w = e.post(t, base+"/remove", url.Values{"term_no": {"1"}, "subject_id": {strconv.Itoa(subjectID)}})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("bỏ môn: status = %d", w.Code)
	}
	items, _ = e.q.ListCurriculum(ctx, majorID)
	for _, it := range items {
		if it.SubjectID == int32(subjectID) && it.TermNo == 1 {
			t.Error("môn vẫn còn sau khi bỏ")
		}
	}
}

// Ba điều kiện của học thêm mà DB không CHECK được: kiểm ở tầng Go, đúng như migration 000004
// và contracts/validate.py mô tả.
func TestHocThemChanBaTruongHopDBKhongCheckDuoc(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// Sinh viên của một lớp có lớp-môn trong học kỳ.
	studentID := int32(count(t, e.pool, `SELECT st.id FROM students st
		JOIN course_sections cs ON cs.class_id = st.class_id
		ORDER BY st.id LIMIT 1`))
	base := "/catalog/students/" + strconv.Itoa(int(studentID)) + "/extras"

	if w := e.get(t, base); w.Code != http.StatusOK {
		t.Fatalf("mở trang: status = %d. Thân: %s", w.Code, w.Body.String())
	}

	t.Run("lớp-môn của chính lớp mình", func(t *testing.T) {
		own := count(t, e.pool, `SELECT cs.id FROM course_sections cs
			JOIN students st ON st.class_id = cs.class_id
			WHERE st.id = `+strconv.Itoa(int(studentID))+` ORDER BY cs.id LIMIT 1`)
		w := e.post(t, base, url.Values{"section_id": {strconv.Itoa(own)}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, muốn 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "thuộc chính lớp của sinh viên") {
			t.Errorf("thiếu lời giải thích:\n%s", w.Body.String())
		}
		if n := count(t, e.pool, "SELECT count(*) FROM extra_enrollments WHERE student_id = "+
			strconv.Itoa(int(studentID))+" AND section_id = "+strconv.Itoa(own)); n != 0 {
			t.Error("vẫn ghi vào DB dù bị từ chối")
		}
	})

	t.Run("trùng môn mà lớp đang học", func(t *testing.T) {
		// Lớp-môn ở lớp khác nhưng cùng môn mà lớp của sinh viên cũng học.
		sameSubject := count(t, e.pool, `SELECT other.id
			FROM course_sections other
			JOIN students st ON st.id = `+strconv.Itoa(int(studentID))+`
			JOIN course_sections own ON own.class_id = st.class_id
			                        AND own.semester_id = other.semester_id
			                        AND own.subject_id = other.subject_id
			WHERE other.class_id <> st.class_id
			ORDER BY other.id LIMIT 1`)
		if sameSubject == 0 {
			t.Skip("seed không có lớp-môn nào trùng môn ở lớp khác")
		}
		w := e.post(t, base, url.Values{"section_id": {strconv.Itoa(sameSubject)}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, muốn 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "học hai lần một môn") {
			t.Errorf("thiếu lời giải thích:\n%s", w.Body.String())
		}
	})

	t.Run("thêm hợp lệ rồi thêm trùng", func(t *testing.T) {
		options, err := e.q.ListSectionsForExtra(ctx, studentID)
		if err != nil {
			t.Fatalf("lấy danh sách chọn: %v", err)
		}
		if len(options) == 0 {
			t.Skip("không còn lớp-môn nào hợp lệ để học thêm")
		}
		sectionID := options[0].ID

		w := e.post(t, base, url.Values{"section_id": {strconv.Itoa(int(sectionID))}})
		if w.Code != http.StatusSeeOther {
			t.Fatalf("thêm: status = %d. Thân: %s", w.Code, w.Body.String())
		}
		rows, _ := e.q.ListExtraEnrollments(ctx, studentID)
		found := false
		for _, r := range rows {
			if r.SectionID == sectionID {
				found = true
			}
		}
		if !found {
			t.Fatal("không thấy lớp-môn vừa thêm")
		}

		// Thêm lại: báo đã có, không ghi thêm.
		w = e.post(t, base, url.Values{"section_id": {strconv.Itoa(int(sectionID))}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("thêm trùng: status = %d, muốn 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "đã có trong danh sách") {
			t.Errorf("thiếu lời giải thích:\n%s", w.Body.String())
		}

		// Bỏ ra, trả dữ liệu về như cũ.
		if w := e.post(t, base+"/remove", url.Values{"section_id": {strconv.Itoa(int(sectionID))}}); w.Code != http.StatusSeeOther {
			t.Fatalf("bỏ: status = %d", w.Code)
		}
	})

	t.Run("lớp-môn không tồn tại", func(t *testing.T) {
		w := e.post(t, base, url.Values{"section_id": {"999999"}})
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, muốn 422", w.Code)
		}
		if !strings.Contains(w.Body.String(), "không tồn tại") {
			t.Errorf("thiếu lời giải thích:\n%s", w.Body.String())
		}
	})
}

// --- trang kiểm tra dữ liệu ----------------------------------------------------

// Bài nghiệm thu của G4: sửa danh mục qua đúng đường của trình duyệt rồi trang kiểm tra phải
// phát hiện, và sửa lại thì sạch trở lại. Nó dùng chính internal/snapshot của việc tạo run.
func TestTrangKiemTraBatLoiDoSuaDanhMucVaSachLaiSauKhiSua(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	// Trước khi sửa gì: dữ liệu seed phải sạch.
	w := e.get(t, "/catalog/check")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d. Thân: %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Dữ liệu hợp lệ") {
		t.Fatalf("dữ liệu seed lẽ ra phải sạch:\n%s", w.Body.String())
	}

	// Bỏ hết giảng viên dạy được một môn đang có lớp-môn trong học kỳ.
	subjectID := count(t, e.pool, `SELECT DISTINCT cs.subject_id FROM course_sections cs
		JOIN lecturer_subjects ls ON ls.subject_id = cs.subject_id
		ORDER BY cs.subject_id LIMIT 1`)
	lecturers := []int32{}
	rows, err := e.pool.Query(ctx,
		"SELECT lecturer_id FROM lecturer_subjects WHERE subject_id = $1", subjectID)
	if err != nil {
		t.Fatalf("đọc giảng viên: %v", err)
	}
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("đọc giảng viên: %v", err)
		}
		lecturers = append(lecturers, id)
	}
	rows.Close()

	for _, lecturerID := range lecturers {
		path := "/catalog/lecturers/" + strconv.Itoa(int(lecturerID)) + "/subjects/remove"
		if w := e.post(t, path, url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
			t.Fatalf("bỏ môn của giảng viên %d: status = %d", lecturerID, w.Code)
		}
	}

	w = e.get(t, "/catalog/check")
	body := w.Body.String()
	if !strings.Contains(body, "không có giảng viên nào dạy được") {
		t.Errorf("trang kiểm tra không báo môn mất giảng viên:\n%s", body)
	}
	if !strings.Contains(body, "chưa xếp lịch được") {
		t.Errorf("trang kiểm tra không báo lỗi từ snapshot:\n%s", body)
	}

	// Gán lại một giảng viên: sạch trở lại.
	path := "/catalog/lecturers/" + strconv.Itoa(int(lecturers[0])) + "/subjects"
	if w := e.post(t, path, url.Values{"subject_id": {strconv.Itoa(subjectID)}}); w.Code != http.StatusSeeOther {
		t.Fatalf("gán lại: status = %d", w.Code)
	}
	w = e.get(t, "/catalog/check")
	if !strings.Contains(w.Body.String(), "Dữ liệu hợp lệ") {
		t.Errorf("sửa xong vẫn còn lỗi:\n%s", w.Body.String())
	}
}

// --- tiện ích ------------------------------------------------------------------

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
		t.Fatalf("truy vấn %q: %v", sql, err)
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
		t.Fatalf("truy vấn %q: %v", sql, err)
	}
	return s
}

func departmentID(t *testing.T, p *pgxpool.Pool, code string) int32 {
	t.Helper()
	var id int32
	err := p.QueryRow(context.Background(), "SELECT id FROM departments WHERE code = $1", code).Scan(&id)
	if err != nil {
		t.Fatalf("không tìm được khoa %s: %v", code, err)
	}
	return id
}
