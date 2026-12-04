package dberr_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yukihirakirito/ga_timetable/admin/internal/dberr"
	"github.com/yukihirakirito/ga_timetable/admin/internal/testdb"
)

// Bài nghiệm thu của bảng dịch lỗi: mọi thông báo phải do **PostgreSQL thật** sinh ra, không phải
// chuỗi tự nghĩ ra. Mỗi ca cố tình gây đúng một lỗi rồi đối chiếu tên ràng buộc DB trả về với khoá
// trong bảng dịch. Migration đổi tên ràng buộc, hay một CHECK khác chen lên trước, là test đỏ ngay.

// probe là một ca thử: chạy setup (nếu có) rồi stmt, kỳ vọng stmt làm vỡ ràng buộc constraint.
// del = true nghĩa là lỗi của một câu DELETE (bảng dịch có nghĩa khác cho cùng ràng buộc).
type probe struct {
	constraint string
	del        bool
	setup      []string
	stmt       string
}

// Mã/tên tạm dùng trong setup. Các ca chạy trong transaction rồi rollback nên không để lại gì.
const (
	badID = 999999 // id chắc chắn không tồn tại
)

func probes() []probe {
	// Vài câu setup dùng lại nhiều lần: tạo một run rỗng để treo kết quả lịch vào.
	newRun := `INSERT INTO schedule_runs (semester_id, input_snapshot)
	           SELECT id, '{}'::jsonb FROM semesters ORDER BY id LIMIT 1`

	return []probe{
		// --- trùng mã: chép lại chính một dòng đang có ------------------------
		{constraint: "departments_code_key",
			stmt: `INSERT INTO departments (code, name) SELECT code, 'x' FROM departments LIMIT 1`},
		{constraint: "majors_code_key",
			stmt: `INSERT INTO majors (code, name) SELECT code, 'x' FROM majors LIMIT 1`},
		{constraint: "subjects_code_key",
			stmt: `INSERT INTO subjects (code, name, credits, room_type, department_id)
			       SELECT code, 'x', credits, room_type, department_id FROM subjects LIMIT 1`},
		{constraint: "rooms_code_key",
			stmt: `INSERT INTO rooms (code, room_type, capacity) SELECT code, room_type, capacity FROM rooms LIMIT 1`},
		{constraint: "lecturers_code_key",
			stmt: `INSERT INTO lecturers (code, name, department_id) SELECT code, 'x', department_id FROM lecturers LIMIT 1`},
		{constraint: "student_classes_code_key",
			stmt: `INSERT INTO student_classes (code, major_id) SELECT code, major_id FROM student_classes LIMIT 1`},
		{constraint: "students_code_key",
			stmt: `INSERT INTO students (code, name, class_id) SELECT code, 'x', class_id FROM students LIMIT 1`},
		{constraint: "room_types_pkey",
			stmt: `INSERT INTO room_types (code, name) SELECT code, 'x' FROM room_types LIMIT 1`},
		{constraint: "credit_rules_pkey",
			stmt: `INSERT INTO credit_rules (credits, periods_per_session, sessions_per_week) VALUES (3, 3, 2)`},
		{constraint: "lecturer_subjects_pkey",
			stmt: `INSERT INTO lecturer_subjects (lecturer_id, subject_id) SELECT lecturer_id, subject_id FROM lecturer_subjects LIMIT 1`},
		{constraint: "curriculum_items_pkey",
			stmt: `INSERT INTO curriculum_items (major_id, term_no, subject_id)
			       SELECT major_id, term_no, subject_id FROM curriculum_items LIMIT 1`},
		{constraint: "extra_enrollments_pkey",
			stmt: `INSERT INTO extra_enrollments (section_id, student_id) SELECT section_id, student_id FROM extra_enrollments LIMIT 1`},
		{constraint: "semesters_name_key",
			stmt: `INSERT INTO semesters (name, start_date, end_date, study_weeks, exam_weeks)
			       SELECT name, start_date, end_date, study_weeks, exam_weeks FROM semesters LIMIT 1`},
		{constraint: "semester_classes_pkey",
			stmt: `INSERT INTO semester_classes (semester_id, class_id, term_no)
			       SELECT semester_id, class_id, term_no FROM semester_classes LIMIT 1`},
		{constraint: "semester_holidays_pkey",
			stmt: `INSERT INTO semester_holidays (semester_id, date, name) SELECT semester_id, date, 'x' FROM semester_holidays LIMIT 1`},
		{constraint: "course_sections_uq",
			stmt: `INSERT INTO course_sections (semester_id, class_id, subject_id)
			       SELECT semester_id, class_id, subject_id FROM course_sections LIMIT 1`},

		// --- khoá ngoại, hướng "lưu": trỏ tới một dòng không tồn tại ----------
		{constraint: "subjects_department_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO subjects (code, name, credits, room_type, department_id)
			                   VALUES ('ZZ-SUB', 'x', 3, 'THEORY', %d)`, badID)},
		{constraint: "subjects_credits_fkey",
			stmt: `INSERT INTO subjects (code, name, credits, room_type, department_id)
			       SELECT 'ZZ-SUB', 'x', 9, 'THEORY', id FROM departments LIMIT 1`},
		{constraint: "subjects_room_type_fkey",
			stmt: `INSERT INTO subjects (code, name, credits, room_type, department_id)
			       SELECT 'ZZ-SUB', 'x', 3, 'ZZ-TYPE', id FROM departments LIMIT 1`},
		{constraint: "rooms_room_type_fkey",
			stmt: `INSERT INTO rooms (code, room_type, capacity) VALUES ('ZZ-ROOM', 'ZZ-TYPE', 40)`},
		{constraint: "lecturers_department_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO lecturers (code, name, department_id) VALUES ('ZZ-LEC', 'x', %d)`, badID)},
		{constraint: "student_classes_major_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO student_classes (code, major_id) VALUES ('ZZ-CLS', %d)`, badID)},
		{constraint: "students_class_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO students (code, name, class_id) VALUES ('ZZ-STU', 'x', %d)`, badID)},
		{constraint: "lecturer_subjects_lecturer_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO lecturer_subjects (lecturer_id, subject_id)
			                   SELECT %d, id FROM subjects LIMIT 1`, badID)},
		{constraint: "lecturer_subjects_subject_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO lecturer_subjects (lecturer_id, subject_id)
			                   SELECT id, %d FROM lecturers LIMIT 1`, badID)},
		{constraint: "lecturer_slots_lecturer_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
			                   VALUES (%d, 1, 1, 2, 'UNAVAILABLE')`, badID)},
		{constraint: "curriculum_items_major_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO curriculum_items (major_id, term_no, subject_id)
			                   SELECT %d, 9, id FROM subjects LIMIT 1`, badID)},
		{constraint: "curriculum_items_subject_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO curriculum_items (major_id, term_no, subject_id)
			                   SELECT id, 9, %d FROM majors LIMIT 1`, badID)},
		{constraint: "extra_enrollments_section_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO extra_enrollments (section_id, student_id) SELECT %d, id FROM students LIMIT 1`, badID)},
		{constraint: "extra_enrollments_student_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO extra_enrollments (section_id, student_id) SELECT id, %d FROM course_sections LIMIT 1`, badID)},
		{constraint: "course_sections_subject_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO course_sections (semester_id, class_id, subject_id)
			                   SELECT semester_id, class_id, %d FROM semester_classes LIMIT 1`, badID)},
		{constraint: "semester_classes_class_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO semester_classes (semester_id, class_id, term_no)
			                   SELECT id, %d, 1 FROM semesters LIMIT 1`, badID)},

		// --- khoá ngoại, hướng "xoá": dựng một dòng con rồi xoá dòng cha ------
		// Dòng cha luôn là dòng mới tạo trong setup, để chỉ đúng một ràng buộc vỡ: xoá một dòng
		// sẵn có trong seed thì nhiều khoá ngoại cùng chặn và PostgreSQL báo cái nào trước là
		// không xác định.
		{constraint: "subjects_department_id_fkey", del: true,
			setup: []string{
				`INSERT INTO departments (code, name) VALUES ('ZZ-DEP', 'x')`,
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'THEORY', id FROM departments WHERE code = 'ZZ-DEP'`,
			},
			stmt: `DELETE FROM departments WHERE code = 'ZZ-DEP'`},
		{constraint: "lecturers_department_id_fkey", del: true,
			setup: []string{
				`INSERT INTO departments (code, name) VALUES ('ZZ-DEP', 'x')`,
				`INSERT INTO lecturers (code, name, department_id)
				 SELECT 'ZZ-LEC', 'x', id FROM departments WHERE code = 'ZZ-DEP'`,
			},
			stmt: `DELETE FROM departments WHERE code = 'ZZ-DEP'`},
		{constraint: "subjects_credits_fkey", del: true,
			stmt: `DELETE FROM credit_rules WHERE credits = (SELECT credits FROM subjects LIMIT 1)`},
		{constraint: "subjects_room_type_fkey", del: true,
			setup: []string{
				`INSERT INTO room_types (code, name) VALUES ('ZZ-TYPE', 'x')`,
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'ZZ-TYPE', id FROM departments LIMIT 1`,
			},
			stmt: `DELETE FROM room_types WHERE code = 'ZZ-TYPE'`},
		{constraint: "rooms_room_type_fkey", del: true,
			setup: []string{
				`INSERT INTO room_types (code, name) VALUES ('ZZ-TYPE', 'x')`,
				`INSERT INTO rooms (code, room_type, capacity) VALUES ('ZZ-ROOM', 'ZZ-TYPE', 40)`,
			},
			stmt: `DELETE FROM room_types WHERE code = 'ZZ-TYPE'`},
		{constraint: "student_classes_major_id_fkey", del: true,
			setup: []string{
				`INSERT INTO majors (code, name) VALUES ('ZZ-MAJ', 'x')`,
				`INSERT INTO student_classes (code, major_id) SELECT 'ZZ-CLS', id FROM majors WHERE code = 'ZZ-MAJ'`,
			},
			stmt: `DELETE FROM majors WHERE code = 'ZZ-MAJ'`},
		{constraint: "students_class_id_fkey", del: true,
			setup: []string{
				`INSERT INTO student_classes (code, major_id) SELECT 'ZZ-CLS', id FROM majors LIMIT 1`,
				`INSERT INTO students (code, name, class_id) SELECT 'ZZ-STU', 'x', id FROM student_classes WHERE code = 'ZZ-CLS'`,
			},
			stmt: `DELETE FROM student_classes WHERE code = 'ZZ-CLS'`},
		{constraint: "semester_classes_class_id_fkey", del: true,
			setup: []string{
				`INSERT INTO student_classes (code, major_id) SELECT 'ZZ-CLS', id FROM majors LIMIT 1`,
				`INSERT INTO semester_classes (semester_id, class_id, term_no)
				 SELECT s.id, c.id, 1 FROM semesters s, student_classes c WHERE c.code = 'ZZ-CLS' LIMIT 1`,
			},
			stmt: `DELETE FROM student_classes WHERE code = 'ZZ-CLS'`},
		{constraint: "curriculum_items_subject_id_fkey", del: true,
			setup: []string{
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'THEORY', id FROM departments LIMIT 1`,
				`INSERT INTO curriculum_items (major_id, term_no, subject_id)
				 SELECT m.id, 9, s.id FROM majors m, subjects s WHERE s.code = 'ZZ-SUB' LIMIT 1`,
			},
			stmt: `DELETE FROM subjects WHERE code = 'ZZ-SUB'`},
		{constraint: "course_sections_subject_id_fkey", del: true,
			setup: []string{
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'THEORY', id FROM departments LIMIT 1`,
				`INSERT INTO course_sections (semester_id, class_id, subject_id)
				 SELECT sc.semester_id, sc.class_id, s.id FROM semester_classes sc, subjects s
				 WHERE s.code = 'ZZ-SUB' LIMIT 1`,
			},
			stmt: `DELETE FROM subjects WHERE code = 'ZZ-SUB'`},

		// Khoá ngoại từ bảng kết quả về danh mục: xoá phòng / giảng viên đang nằm trong lịch đã lưu.
		{constraint: "section_assignments_lecturer_id_fkey", del: true,
			setup: []string{
				`INSERT INTO lecturers (code, name, department_id) SELECT 'ZZ-LEC', 'x', id FROM departments LIMIT 1`,
				newRun,
				`INSERT INTO section_assignments (run_id, section_id, lecturer_id)
				 SELECT r.id, cs.id, l.id FROM schedule_runs r, course_sections cs, lecturers l
				 WHERE l.code = 'ZZ-LEC' ORDER BY r.id DESC, cs.id LIMIT 1`,
			},
			stmt: `DELETE FROM lecturers WHERE code = 'ZZ-LEC'`},
		{constraint: "calendar_sessions_lecturer_id_fkey", del: true,
			setup: []string{
				`INSERT INTO lecturers (code, name, department_id) SELECT 'ZZ-LEC', 'x', id FROM departments LIMIT 1`,
				newRun,
				// start_date của học kỳ là Thứ 2 (CHECK semesters_start_monday_ck), nên dùng được
				// cho calendar_sessions_weekday_ck.
				`INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, lecturer_id)
				 SELECT r.id, cs.id, 1, s.start_date, 1, 3, l.id
				 FROM schedule_runs r, course_sections cs, semesters s, lecturers l
				 WHERE l.code = 'ZZ-LEC' ORDER BY r.id DESC, cs.id LIMIT 1`,
			},
			stmt: `DELETE FROM lecturers WHERE code = 'ZZ-LEC'`},
		{constraint: "template_sessions_room_id_fkey", del: true,
			setup: []string{
				`INSERT INTO rooms (code, room_type, capacity) VALUES ('ZZ-ROOM', 'THEORY', 40)`,
				newRun,
				`INSERT INTO template_sessions (run_id, section_id, idx, day, start_period, length, room_id)
				 SELECT r.id, cs.id, 0, 1, 1, 3, rm.id
				 FROM schedule_runs r, course_sections cs, rooms rm
				 WHERE rm.code = 'ZZ-ROOM' ORDER BY r.id DESC, cs.id LIMIT 1`,
			},
			stmt: `DELETE FROM rooms WHERE code = 'ZZ-ROOM'`},
		{constraint: "calendar_sessions_room_id_fkey", del: true,
			setup: []string{
				`INSERT INTO rooms (code, room_type, capacity) VALUES ('ZZ-ROOM', 'THEORY', 40)`,
				newRun,
				`INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, room_id, lecturer_id)
				 SELECT r.id, cs.id, 1, s.start_date, 1, 3, rm.id, l.id
				 FROM schedule_runs r, course_sections cs, semesters s, rooms rm, lecturers l
				 WHERE rm.code = 'ZZ-ROOM' ORDER BY r.id DESC, cs.id, l.id LIMIT 1`,
			},
			stmt: `DELETE FROM rooms WHERE code = 'ZZ-ROOM'`},

		// --- CHECK trên một dòng ---------------------------------------------
		{constraint: "rooms_capacity_check",
			stmt: `INSERT INTO rooms (code, room_type, capacity) VALUES ('ZZ-ROOM', 'THEORY', 0)`},
		{constraint: "lecturers_max_periods_per_week_check",
			stmt: `INSERT INTO lecturers (code, name, department_id, max_periods_per_week)
			       SELECT 'ZZ-LEC', 'x', id, 0 FROM departments LIMIT 1`},
		{constraint: "curriculum_items_term_no_check",
			stmt: `INSERT INTO curriculum_items (major_id, term_no, subject_id)
			       SELECT m.id, 0, s.id FROM majors m, subjects s LIMIT 1`},
		// Các ca credit_rules phải chọn số sao cho chỉ đúng một CHECK vỡ: PostgreSQL không bảo
		// đảm thứ tự kiểm tra, nên số nào vỡ hai CHECK là ca thử không ổn định.
		{constraint: "credit_rules_credits_check",
			stmt: `INSERT INTO credit_rules (credits, periods_per_session, sessions_per_week) VALUES (6, 3, 2)`},
		{constraint: "credit_rules_periods_per_session_check",
			stmt: `UPDATE credit_rules SET periods_per_session = 1, sessions_per_week = 6 WHERE credits = 1`},
		{constraint: "credit_rules_sessions_per_week_check",
			stmt: `UPDATE credit_rules SET periods_per_session = 3, sessions_per_week = 7 WHERE credits = 1`},
		{constraint: "credit_rules_min_length_ck",
			stmt: `UPDATE credit_rules SET periods_per_session = 2, sessions_per_week = 2 WHERE credits = 4`},
		{constraint: "credit_rules_last_session_ck",
			stmt: `UPDATE credit_rules SET periods_per_session = 4, sessions_per_week = 2 WHERE credits = 3`},
		{constraint: "credit_rules_fits_term_ck",
			stmt: `UPDATE credit_rules SET periods_per_session = 3, sessions_per_week = 1 WHERE credits = 5`},
		{constraint: "lecturer_slots_day_check",
			stmt: `INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
			       SELECT id, 7, 1, 2, 'UNAVAILABLE' FROM lecturers LIMIT 1`},
		{constraint: "lecturer_slots_period_from_check",
			stmt: `INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
			       SELECT id, 1, 0, 5, 'UNAVAILABLE' FROM lecturers LIMIT 1`},
		{constraint: "lecturer_slots_period_to_check",
			stmt: `INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
			       SELECT id, 1, 1, 13, 'UNAVAILABLE' FROM lecturers LIMIT 1`},
		{constraint: "lecturer_slots_kind_check",
			stmt: `INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
			       SELECT id, 1, 1, 2, 'BUSY' FROM lecturers LIMIT 1`},
		{constraint: "lecturer_slots_range_ck",
			stmt: `INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
			       SELECT id, 1, 5, 3, 'UNAVAILABLE' FROM lecturers LIMIT 1`},

		// --- học kỳ (dùng từ G5) ---------------------------------------------
		{constraint: "semester_classes_term_no_check",
			stmt: `INSERT INTO semester_classes (semester_id, class_id, term_no)
			       SELECT s.id, c.id, 0 FROM semesters s, student_classes c LIMIT 1`},
		{constraint: "semesters_study_weeks_check",
			stmt: `INSERT INTO semesters (name, start_date, end_date, study_weeks) VALUES ('ZZ-SEM', '2026-01-05', '2027-01-04', 0)`},
		{constraint: "semesters_exam_weeks_check",
			stmt: `INSERT INTO semesters (name, start_date, end_date, exam_weeks) VALUES ('ZZ-SEM', '2026-01-05', '2027-01-04', -1)`},
		{constraint: "semesters_start_monday_ck",
			// 06/01/2026 là Thứ 3; khoảng ngày vẫn đủ dài để chỉ CHECK Thứ 2 vỡ.
			stmt: `INSERT INTO semesters (name, start_date, end_date) VALUES ('ZZ-SEM', '2026-01-06', '2027-01-04')`},
		{constraint: "semesters_length_ck",
			stmt: `INSERT INTO semesters (name, start_date, end_date) VALUES ('ZZ-SEM', '2026-01-05', '2026-01-19')`},
	}
}

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testdb.Pool(t, testdb.SeedSmall)
}

// TestMoiThongBaoDoPostgresThatSinhRa chạy từng ca trong một transaction rồi rollback, nên không
// để lại dấu vết trong database test.
func TestMoiThongBaoDoPostgresThatSinhRa(t *testing.T) {
	p := pool(t)
	ctx := context.Background()

	for _, pr := range probes() {
		name := pr.constraint
		if pr.del {
			name += "/xoá"
		}
		t.Run(name, func(t *testing.T) {
			save, del, ok := dberr.Rule(pr.constraint)
			if !ok {
				t.Fatalf("bảng dịch không có ràng buộc %s", pr.constraint)
			}
			want := save
			if pr.del {
				want = del
			}
			if want == "" {
				t.Fatalf("bảng dịch không có thông báo cho %s theo hướng del=%v", pr.constraint, pr.del)
			}

			err := inTx(ctx, p, func(tx pgx.Tx) error {
				for i, s := range pr.setup {
					if _, err := tx.Exec(ctx, s); err != nil {
						return fmt.Errorf("setup câu %d: %w", i+1, err)
					}
				}
				_, err := tx.Exec(ctx, pr.stmt)
				return err
			})
			if err == nil {
				t.Fatalf("câu lệnh không gây lỗi, ca thử không còn kiểm được gì:\n%s", pr.stmt)
			}

			var pg *pgconn.PgError
			if !errors.As(err, &pg) {
				t.Fatalf("lỗi không phải của PostgreSQL: %v", err)
			}
			if pg.ConstraintName != pr.constraint {
				t.Fatalf("vỡ ràng buộc %s (%s) chứ không phải %s — sửa lại ca thử hoặc bảng dịch\nDETAIL: %s",
					pg.ConstraintName, pg.Code, pr.constraint, pg.Detail)
			}

			var got *dberr.Message
			if pr.del {
				got = dberr.Delete(err)
			} else {
				got = dberr.Save(err)
			}
			if got == nil {
				t.Fatalf("không dịch được lỗi %s", pr.constraint)
			}
			if got.Text != want {
				t.Fatalf("thông báo = %q, muốn %q", got.Text, want)
			}
			// Lỗi lúc xoá là lỗi của cả bản ghi, không gắn vào ô nhập nào.
			if pr.del && got.Field != "" {
				t.Fatalf("lỗi khi xoá không nên gắn vào ô %q", got.Field)
			}
		})
	}
}

// TestBangDichKhongBoSotRangBuocNao: mọi ràng buộc trong bảng dịch phải có ca thử ở trên. Nếu
// không thì thông báo đó chưa từng được PostgreSQL xác nhận, tức là chỉ do người viết nghĩ ra.
func TestBangDichKhongBoSotRangBuocNao(t *testing.T) {
	covered := map[string]bool{}
	for _, pr := range probes() {
		covered[key(pr.constraint, pr.del)] = true
	}

	var missing []string
	for _, name := range dberr.Known() {
		save, del, _ := dberr.Rule(name)
		if save != "" && !covered[key(name, false)] {
			missing = append(missing, name+" (lưu)")
		}
		if del != "" && !covered[key(name, true)] {
			missing = append(missing, name+" (xoá)")
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("thiếu ca thử cho:\n  %s", strings.Join(missing, "\n  "))
	}
}

// TestTenRangBuocDeuCoThatTrongDatabase bắt lỗi gõ sai tên mà không cần gây ra lỗi: so bảng dịch
// với pg_constraint. Chạy nhanh và phủ cả những ràng buộc khó gây lỗi đúng một cái.
func TestTenRangBuocDeuCoThatTrongDatabase(t *testing.T) {
	p := pool(t)
	rows, err := p.Query(context.Background(),
		`SELECT conname FROM pg_constraint WHERE connamespace = 'public'::regnamespace`)
	if err != nil {
		t.Fatalf("đọc pg_constraint: %v", err)
	}
	defer rows.Close()

	real := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("đọc tên ràng buộc: %v", err)
		}
		real[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("đọc pg_constraint: %v", err)
	}

	var ghost []string
	for _, name := range dberr.Known() {
		if !real[name] {
			ghost = append(ghost, name)
		}
	}
	sort.Strings(ghost)
	if len(ghost) > 0 {
		t.Fatalf("bảng dịch nhắc tới ràng buộc không có trong database:\n  %s", strings.Join(ghost, "\n  "))
	}
}

// TestLoiKhongPhaiCuaPostgresThiKhongDich: lỗi mạng, lỗi context... phải để nguyên cho bên gọi
// coi là lỗi hệ thống, không được biến thành thông báo cho người dùng.
func TestLoiKhongPhaiCuaPostgresThiKhongDich(t *testing.T) {
	if m := dberr.Save(errors.New("mất kết nối")); m != nil {
		t.Fatalf("không nên dịch lỗi thường, nhận %q", m.Text)
	}
	if m := dberr.Delete(context.DeadlineExceeded); m != nil {
		t.Fatalf("không nên dịch lỗi context, nhận %q", m.Text)
	}
}

// TestRangBuocLaBaoVeTheoMaSQLSTATE: ràng buộc chưa có trong bảng vẫn phải ra thông báo đọc được,
// kèm tên ràng buộc để lần ra.
func TestRangBuocLaBaoVeTheoMaSQLSTATE(t *testing.T) {
	err := &pgconn.PgError{Code: "23505", ConstraintName: "bang_moi_code_key"}
	m := dberr.Save(err)
	if m == nil {
		t.Fatal("phải có thông báo dự phòng")
	}
	if !strings.Contains(m.Text, "bang_moi_code_key") {
		t.Fatalf("thông báo dự phòng phải nhắc tên ràng buộc, nhận %q", m.Text)
	}

	notNull := &pgconn.PgError{Code: "23502", ColumnName: "name"}
	if m := dberr.Save(notNull); m == nil || m.Field != "name" {
		t.Fatalf("lỗi NOT NULL phải gắn vào cột, nhận %+v", m)
	}
}

func key(constraint string, del bool) string {
	if del {
		return constraint + "|del"
	}
	return constraint + "|save"
}

// inTx chạy fn trong một transaction rồi **luôn** rollback: ca thử không để lại gì trong database.
func inTx(ctx context.Context, p *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(tx)
}
