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

// Every message in the table must be backed by an error that real PostgreSQL produces. Each probe
// breaks exactly one constraint and checks the name the database reports against the table, so a
// renamed constraint, or another CHECK firing first, fails the test.

// probe runs setup, then stmt, which must violate constraint. del marks a DELETE, whose message
// differs from the save message of the same constraint.
type probe struct {
	constraint string
	del        bool
	setup      []string
	stmt       string
}

// badID matches no row in any table.
const badID = 999999

func probes() []probe {
	// an empty run to hang schedule rows on
	newRun := `INSERT INTO schedule_runs (semester_id, input_snapshot)
	           SELECT id, '{}'::jsonb FROM semesters ORDER BY id LIMIT 1`

	return []probe{
		// unique keys: copy an existing row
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

		// foreign keys on save: point at a missing row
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

		// Foreign keys on delete: add a child row, then delete the parent. The parent is always
		// created in setup; a seed row has children in several tables, and which foreign key
		// PostgreSQL reports first is not defined.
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

		// result tables referencing catalog rows: delete a room or lecturer used by a schedule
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
				// A semester starts on a Monday (semesters_start_monday_ck), which satisfies
				// calendar_sessions_weekday_ck.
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

		// result tables referencing a section: migration 000005 turned these into RESTRICT so that
		// deleting a section cannot quietly take part of a finished schedule with it. Each probe
		// writes one result row only, because trigger order decides which of the three fires.
		{constraint: "section_assignments_section_id_fkey", del: true,
			setup: []string{
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'THEORY', id FROM departments LIMIT 1`,
				`INSERT INTO course_sections (semester_id, class_id, subject_id)
				 SELECT sc.semester_id, sc.class_id, s.id FROM semester_classes sc, subjects s
				 WHERE s.code = 'ZZ-SUB' LIMIT 1`,
				newRun,
				`INSERT INTO section_assignments (run_id, section_id, lecturer_id)
				 SELECT r.id, cs.id, l.id
				 FROM schedule_runs r, course_sections cs, subjects s, lecturers l
				 WHERE cs.subject_id = s.id AND s.code = 'ZZ-SUB' ORDER BY r.id DESC, l.id LIMIT 1`,
			},
			stmt: `DELETE FROM course_sections
			       WHERE subject_id = (SELECT id FROM subjects WHERE code = 'ZZ-SUB')`},
		{constraint: "template_sessions_section_id_fkey", del: true,
			setup: []string{
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'THEORY', id FROM departments LIMIT 1`,
				`INSERT INTO course_sections (semester_id, class_id, subject_id)
				 SELECT sc.semester_id, sc.class_id, s.id FROM semester_classes sc, subjects s
				 WHERE s.code = 'ZZ-SUB' LIMIT 1`,
				newRun,
				`INSERT INTO template_sessions (run_id, section_id, idx, day, start_period, length)
				 SELECT r.id, cs.id, 0, 1, 1, 3
				 FROM schedule_runs r, course_sections cs, subjects s
				 WHERE cs.subject_id = s.id AND s.code = 'ZZ-SUB' ORDER BY r.id DESC LIMIT 1`,
			},
			stmt: `DELETE FROM course_sections
			       WHERE subject_id = (SELECT id FROM subjects WHERE code = 'ZZ-SUB')`},
		{constraint: "calendar_sessions_section_id_fkey", del: true,
			setup: []string{
				`INSERT INTO subjects (code, name, credits, room_type, department_id)
				 SELECT 'ZZ-SUB', 'x', 3, 'THEORY', id FROM departments LIMIT 1`,
				`INSERT INTO course_sections (semester_id, class_id, subject_id)
				 SELECT sc.semester_id, sc.class_id, s.id FROM semester_classes sc, subjects s
				 WHERE s.code = 'ZZ-SUB' LIMIT 1`,
				newRun,
				`INSERT INTO calendar_sessions (run_id, section_id, seq_no, date, start_period, length, lecturer_id)
				 SELECT r.id, cs.id, 1, sm.start_date, 1, 3, l.id
				 FROM schedule_runs r, course_sections cs, subjects s, semesters sm, lecturers l
				 WHERE cs.subject_id = s.id AND s.code = 'ZZ-SUB' ORDER BY r.id DESC, l.id LIMIT 1`,
			},
			stmt: `DELETE FROM course_sections
			       WHERE subject_id = (SELECT id FROM subjects WHERE code = 'ZZ-SUB')`},

		// CHECK constraints
		{constraint: "rooms_capacity_check",
			stmt: `INSERT INTO rooms (code, room_type, capacity) VALUES ('ZZ-ROOM', 'THEORY', 0)`},
		{constraint: "lecturers_max_periods_per_week_check",
			stmt: `INSERT INTO lecturers (code, name, department_id, max_periods_per_week)
			       SELECT 'ZZ-LEC', 'x', id, 0 FROM departments LIMIT 1`},
		{constraint: "curriculum_items_term_no_check",
			stmt: `INSERT INTO curriculum_items (major_id, term_no, subject_id)
			       SELECT m.id, 0, s.id FROM majors m, subjects s LIMIT 1`},
		// Each credit_rules probe must break exactly one CHECK: PostgreSQL does not define the
		// order it checks them in.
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

		// semester tables
		{constraint: "semester_holidays_semester_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO semester_holidays (semester_id, date, name) VALUES (%d, '2026-11-20', 'x')`, badID)},
		{constraint: "semester_classes_semester_id_fkey",
			stmt: fmt.Sprintf(`INSERT INTO semester_classes (semester_id, class_id, term_no)
			                   SELECT %d, id, 1 FROM student_classes LIMIT 1`, badID)},
		{constraint: "course_sections_semester_class_fk",
			setup: []string{
				`INSERT INTO student_classes (code, major_id) SELECT 'ZZ-CLS', id FROM majors LIMIT 1`,
			},
			stmt: `INSERT INTO course_sections (semester_id, class_id, subject_id)
			       SELECT sm.id, c.id, s.id FROM semesters sm, student_classes c, subjects s
			       WHERE c.code = 'ZZ-CLS' LIMIT 1`},
		{constraint: "semester_classes_term_no_check",
			stmt: `INSERT INTO semester_classes (semester_id, class_id, term_no)
			       SELECT s.id, c.id, 0 FROM semesters s, student_classes c LIMIT 1`},
		{constraint: "semesters_study_weeks_check",
			stmt: `INSERT INTO semesters (name, start_date, end_date, study_weeks) VALUES ('ZZ-SEM', '2026-01-05', '2027-01-04', 0)`},
		{constraint: "semesters_exam_weeks_check",
			stmt: `INSERT INTO semesters (name, start_date, end_date, exam_weeks) VALUES ('ZZ-SEM', '2026-01-05', '2027-01-04', -1)`},
		{constraint: "semesters_start_monday_ck",
			// 2026-01-06 is a Tuesday; the range is long enough that only the Monday check fails.
			stmt: `INSERT INTO semesters (name, start_date, end_date) VALUES ('ZZ-SEM', '2026-01-06', '2027-01-04')`},
		{constraint: "semesters_length_ck",
			stmt: `INSERT INTO semesters (name, start_date, end_date) VALUES ('ZZ-SEM', '2026-01-05', '2026-01-19')`},
	}
}

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return testdb.Pool(t, testdb.SeedSmall)
}

// TestMessagesFromRealPostgres runs each probe in a transaction that is rolled back.
func TestMessagesFromRealPostgres(t *testing.T) {
	p := pool(t)
	ctx := context.Background()

	for _, pr := range probes() {
		name := pr.constraint
		if pr.del {
			name += "/delete"
		}
		t.Run(name, func(t *testing.T) {
			save, del, ok := dberr.Rule(pr.constraint)
			if !ok {
				t.Fatalf("no rule for %s", pr.constraint)
			}
			want := save
			if pr.del {
				want = del
			}
			if want == "" {
				t.Fatalf("no message for %s with del=%v", pr.constraint, pr.del)
			}

			err := inTx(ctx, p, func(tx pgx.Tx) error {
				for i, s := range pr.setup {
					if _, err := tx.Exec(ctx, s); err != nil {
						return fmt.Errorf("setup statement %d: %w", i+1, err)
					}
				}
				_, err := tx.Exec(ctx, pr.stmt)
				return err
			})
			if err == nil {
				t.Fatalf("statement succeeded, so the probe tests nothing:\n%s", pr.stmt)
			}

			var pg *pgconn.PgError
			if !errors.As(err, &pg) {
				t.Fatalf("not a PostgreSQL error: %v", err)
			}
			if pg.ConstraintName != pr.constraint {
				t.Fatalf("violated %s (%s) instead of %s; fix the probe or the table\nDETAIL: %s",
					pg.ConstraintName, pg.Code, pr.constraint, pg.Detail)
			}

			var got *dberr.Message
			if pr.del {
				got = dberr.Delete(err)
			} else {
				got = dberr.Save(err)
			}
			if got == nil {
				t.Fatalf("%s was not translated", pr.constraint)
			}
			if got.Text != want {
				t.Fatalf("message = %q, want %q", got.Text, want)
			}
			if pr.del && got.Field != "" {
				t.Fatalf("delete error attached to field %q, want none", got.Field)
			}
		})
	}
}

// TestTableCoversEveryConstraint requires a probe for every rule, so no message goes unconfirmed
// by PostgreSQL.
func TestTableCoversEveryConstraint(t *testing.T) {
	covered := map[string]bool{}
	for _, pr := range probes() {
		covered[key(pr.constraint, pr.del)] = true
	}

	var missing []string
	for _, name := range dberr.Known() {
		save, del, _ := dberr.Rule(name)
		if save != "" && !covered[key(name, false)] {
			missing = append(missing, name+" (save)")
		}
		if del != "" && !covered[key(name, true)] {
			missing = append(missing, name+" (delete)")
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("no probe for:\n  %s", strings.Join(missing, "\n  "))
	}
}

// TestConstraintNamesExistInDatabase catches misspelled names by comparing the table with
// pg_constraint, without triggering anything.
func TestConstraintNamesExistInDatabase(t *testing.T) {
	p := pool(t)
	rows, err := p.Query(context.Background(),
		`SELECT conname FROM pg_constraint WHERE connamespace = 'public'::regnamespace`)
	if err != nil {
		t.Fatalf("query pg_constraint: %v", err)
	}
	defer rows.Close()

	real := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan constraint name: %v", err)
		}
		real[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("query pg_constraint: %v", err)
	}

	var ghost []string
	for _, name := range dberr.Known() {
		if !real[name] {
			ghost = append(ghost, name)
		}
	}
	sort.Strings(ghost)
	if len(ghost) > 0 {
		t.Fatalf("rules for constraints the database does not have:\n  %s", strings.Join(ghost, "\n  "))
	}
}

// Network and context errors are system errors and must reach the caller untranslated.
func TestNonPostgresErrorIsNotTranslated(t *testing.T) {
	if m := dberr.Save(errors.New("connection lost")); m != nil {
		t.Fatalf("plain error translated to %q", m.Text)
	}
	if m := dberr.Delete(context.DeadlineExceeded); m != nil {
		t.Fatalf("context error translated to %q", m.Text)
	}
}

func TestUnknownConstraintFallsBackToSQLState(t *testing.T) {
	err := &pgconn.PgError{Code: "23505", ConstraintName: "bang_moi_code_key"}
	m := dberr.Save(err)
	if m == nil {
		t.Fatal("no fallback message")
	}
	if !strings.Contains(m.Text, "bang_moi_code_key") {
		t.Fatalf("fallback %q does not name the constraint", m.Text)
	}

	notNull := &pgconn.PgError{Code: "23502", ColumnName: "name"}
	if m := dberr.Save(notNull); m == nil || m.Field != "name" {
		t.Fatalf("NOT NULL error %+v, want it attached to the column", m)
	}
}

func key(constraint string, del bool) string {
	if del {
		return constraint + "|del"
	}
	return constraint + "|save"
}

// inTx runs fn in a transaction that is always rolled back.
func inTx(ctx context.Context, p *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(tx)
}
