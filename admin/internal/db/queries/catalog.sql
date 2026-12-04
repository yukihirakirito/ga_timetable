-- Catalog queries. Every table gets its own List, Get, Create, Update and Delete, since sqlc needs
-- concrete tables and columns to generate types; internal/catalog writes the handler once for all.
--
-- A List query that needs a related table joins it and returns its name column, so the list page
-- needs no query per row.

-- Departments

-- name: ListDepartments :many
SELECT id, code, name
FROM departments
ORDER BY code;

-- name: GetDepartment :one
SELECT id, code, name
FROM departments
WHERE id = $1;

-- name: CreateDepartment :one
INSERT INTO departments (code, name)
VALUES ($1, $2)
RETURNING id;

-- name: UpdateDepartment :execrows
UPDATE departments
SET code = $2,
    name = $3
WHERE id = $1;

-- name: DeleteDepartment :execrows
DELETE
FROM departments
WHERE id = $1;

-- Majors

-- name: ListMajors :many
SELECT m.id,
       m.code,
       m.name,
       (SELECT count(*) FROM curriculum_items ci WHERE ci.major_id = m.id)::int AS curriculum_items
FROM majors m
ORDER BY m.code;

-- name: GetMajor :one
SELECT id, code, name
FROM majors
WHERE id = $1;

-- name: CreateMajor :one
INSERT INTO majors (code, name)
VALUES ($1, $2)
RETURNING id;

-- name: UpdateMajor :execrows
UPDATE majors
SET code = $2,
    name = $3
WHERE id = $1;

-- name: DeleteMajor :execrows
DELETE
FROM majors
WHERE id = $1;

-- Subjects

-- The subject's schedule comes from its credit rule; the list shows it as "2 buổi x 3 tiết".
-- name: ListSubjects :many
SELECT s.id,
       s.code,
       s.name,
       s.credits,
       s.room_type,
       rt.name    AS room_type_name,
       s.department_id,
       d.code     AS department_code,
       cr.periods_per_session,
       cr.sessions_per_week
FROM subjects s
         JOIN departments d ON d.id = s.department_id
         JOIN room_types rt ON rt.code = s.room_type
         JOIN credit_rules cr ON cr.credits = s.credits
WHERE sqlc.narg('department_id')::int IS NULL
   OR s.department_id = sqlc.narg('department_id')::int
ORDER BY s.code;

-- name: GetSubject :one
SELECT id, code, name, credits, room_type, department_id
FROM subjects
WHERE id = $1;

-- name: CreateSubject :one
INSERT INTO subjects (code, name, credits, room_type, department_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: UpdateSubject :execrows
UPDATE subjects
SET code          = $2,
    name          = $3,
    credits       = $4,
    room_type     = $5,
    department_id = $6
WHERE id = $1;

-- name: DeleteSubject :execrows
DELETE
FROM subjects
WHERE id = $1;

-- Rooms

-- name: ListRoomsCatalog :many
SELECT r.id, r.code, r.room_type, rt.name AS room_type_name, r.capacity
FROM rooms r
         JOIN room_types rt ON rt.code = r.room_type
ORDER BY r.code;

-- name: GetRoom :one
SELECT id, code, room_type, capacity
FROM rooms
WHERE id = $1;

-- name: CreateRoom :one
INSERT INTO rooms (code, room_type, capacity)
VALUES ($1, $2, $3)
RETURNING id;

-- name: UpdateRoom :execrows
UPDATE rooms
SET code      = $2,
    room_type = $3,
    capacity  = $4
WHERE id = $1;

-- name: DeleteRoom :execrows
DELETE
FROM rooms
WHERE id = $1;

-- Lecturers

-- name: ListLecturers :many
SELECT l.id,
       l.code,
       l.name,
       l.department_id,
       d.code                                                                     AS department_code,
       l.max_periods_per_week,
       (SELECT count(*) FROM lecturer_subjects ls WHERE ls.lecturer_id = l.id)::int AS subjects,
       (SELECT count(*) FROM lecturer_slots s WHERE s.lecturer_id = l.id)::int      AS slots
FROM lecturers l
         JOIN departments d ON d.id = l.department_id
WHERE sqlc.narg('department_id')::int IS NULL
   OR l.department_id = sqlc.narg('department_id')::int
ORDER BY l.code;

-- name: GetLecturer :one
SELECT id, code, name, department_id, max_periods_per_week
FROM lecturers
WHERE id = $1;

-- name: CreateLecturer :one
INSERT INTO lecturers (code, name, department_id, max_periods_per_week)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: UpdateLecturer :execrows
UPDATE lecturers
SET code                 = $2,
    name                 = $3,
    department_id        = $4,
    max_periods_per_week = $5
WHERE id = $1;

-- name: DeleteLecturer :execrows
DELETE
FROM lecturers
WHERE id = $1;

-- Classes

-- Class size is counted from students (migration 000004 dropped student_classes.size).
-- name: ListStudentClasses :many
SELECT c.id,
       c.code,
       c.major_id,
       m.code                                                            AS major_code,
       (SELECT count(*) FROM students s WHERE s.class_id = c.id)::int     AS students
FROM student_classes c
         JOIN majors m ON m.id = c.major_id
ORDER BY c.code;

-- name: GetStudentClass :one
SELECT id, code, major_id
FROM student_classes
WHERE id = $1;

-- name: CreateStudentClass :one
INSERT INTO student_classes (code, major_id)
VALUES ($1, $2)
RETURNING id;

-- name: UpdateStudentClass :execrows
UPDATE student_classes
SET code     = $2,
    major_id = $3
WHERE id = $1;

-- name: DeleteStudentClass :execrows
DELETE
FROM student_classes
WHERE id = $1;

-- Students

-- The largest table (2 477 rows in large), and the only one with search and pagination.
-- name: ListStudents :many
SELECT s.id,
       s.code,
       s.name,
       s.class_id,
       c.code                                                                     AS class_code,
       (SELECT count(*) FROM extra_enrollments e WHERE e.student_id = s.id)::int   AS extras
FROM students s
         JOIN student_classes c ON c.id = s.class_id
WHERE (sqlc.narg('class_id')::int IS NULL OR s.class_id = sqlc.narg('class_id')::int)
  AND (sqlc.narg('q')::text IS NULL
    OR s.code ILIKE '%' || sqlc.narg('q')::text || '%'
    OR s.name ILIKE '%' || sqlc.narg('q')::text || '%')
ORDER BY s.code
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: CountStudents :one
SELECT count(*)::int
FROM students s
WHERE (sqlc.narg('class_id')::int IS NULL OR s.class_id = sqlc.narg('class_id')::int)
  AND (sqlc.narg('q')::text IS NULL
    OR s.code ILIKE '%' || sqlc.narg('q')::text || '%'
    OR s.name ILIKE '%' || sqlc.narg('q')::text || '%');

-- name: GetStudent :one
SELECT id, code, name, class_id
FROM students
WHERE id = $1;

-- name: CreateStudent :one
INSERT INTO students (code, name, class_id)
VALUES ($1, $2, $3)
RETURNING id;

-- name: UpdateStudent :execrows
UPDATE students
SET code     = $2,
    name     = $3,
    class_id = $4
WHERE id = $1;

-- name: DeleteStudent :execrows
DELETE
FROM students
WHERE id = $1;

-- Credit rules

-- The primary key is credits, not a serial id. The derived values (periods, sessions, weeks) are
-- computed here so the list can show what each rule implies; the formulas match snapshot.sql.
-- name: ListCreditRules :many
SELECT credits,
       periods_per_session,
       sessions_per_week,
       (credits * 15)                                                                AS total_periods,
       ((credits * 15 + periods_per_session - 1) / periods_per_session)::int          AS total_sessions,
       (((credits * 15 + periods_per_session - 1) / periods_per_session
           + sessions_per_week - 1) / sessions_per_week)::int                         AS weeks,
       (SELECT count(*) FROM subjects s WHERE s.credits = credit_rules.credits)::int  AS subjects
FROM credit_rules
ORDER BY credits;

-- name: GetCreditRule :one
SELECT credits, periods_per_session, sessions_per_week
FROM credit_rules
WHERE credits = $1;

-- name: CreateCreditRule :one
INSERT INTO credit_rules (credits, periods_per_session, sessions_per_week)
VALUES ($1, $2, $3)
RETURNING credits;

-- name: UpdateCreditRule :execrows
UPDATE credit_rules
SET periods_per_session = $2,
    sessions_per_week   = $3
WHERE credits = $1;

-- name: DeleteCreditRule :execrows
DELETE
FROM credit_rules
WHERE credits = $1;

-- Room types

-- Read-only: code depends on the THEORY, LAB and STUDIO codes.
-- name: ListRoomTypes :many
SELECT rt.code,
       rt.name,
       (SELECT count(*) FROM rooms r WHERE r.room_type = rt.code)::int    AS rooms,
       (SELECT count(*) FROM subjects s WHERE s.room_type = rt.code)::int AS subjects
FROM room_types rt
ORDER BY rt.code;

-- Select box options

-- name: OptionsDepartments :many
SELECT id, (code || ' — ' || name)::text AS label
FROM departments
ORDER BY code;

-- name: OptionsMajors :many
SELECT id, (code || ' — ' || name)::text AS label
FROM majors
ORDER BY code;

-- name: OptionsRoomTypes :many
SELECT code, name AS label
FROM room_types
ORDER BY code;

-- name: OptionsCredits :many
SELECT credits,
       (credits || ' TC (' || sessions_per_week || ' buổi x ' || periods_per_session || ' tiết)')::text AS label
FROM credit_rules
ORDER BY credits;

-- name: OptionsStudentClasses :many
SELECT id, code AS label
FROM student_classes
ORDER BY code;

-- Subjects a lecturer can teach (H7)

-- name: ListLecturerSubjects :many
SELECT ls.subject_id, s.code, s.name, s.credits
FROM lecturer_subjects ls
         JOIN subjects s ON s.id = ls.subject_id
WHERE ls.lecturer_id = $1
ORDER BY s.code;

-- name: AddLecturerSubject :exec
INSERT INTO lecturer_subjects (lecturer_id, subject_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveLecturerSubject :execrows
DELETE
FROM lecturer_subjects
WHERE lecturer_id = $1
  AND subject_id = $2;

-- Subjects not yet assigned to the lecturer. Their own department's subjects come first, but other
-- departments' subjects are allowed: lecturers do teach across departments.
-- name: ListSubjectsNotTaughtBy :many
SELECT s.id, s.code, s.name, s.department_id, d.code AS department_code
FROM subjects s
         JOIN departments d ON d.id = s.department_id
WHERE NOT EXISTS (SELECT 1
                  FROM lecturer_subjects ls
                  WHERE ls.lecturer_id = $1
                    AND ls.subject_id = s.id)
ORDER BY s.code;

-- Lecturers per subject, to warn about subjects only one lecturer can teach.
-- name: CountLecturersPerSubject :many
SELECT s.id, s.code, count(ls.lecturer_id)::int AS lecturers
FROM subjects s
         LEFT JOIN lecturer_subjects ls ON ls.subject_id = s.id
GROUP BY s.id, s.code
ORDER BY lecturers, s.code;

-- Lecturer busy (H5) and preferred (S5) slots

-- name: ListLecturerSlots :many
SELECT id, lecturer_id, day, period_from, period_to, kind
FROM lecturer_slots
WHERE lecturer_id = $1
ORDER BY day, period_from, id;

-- name: CreateLecturerSlot :one
INSERT INTO lecturer_slots (lecturer_id, day, period_from, period_to, kind)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: DeleteLecturerSlot :execrows
DELETE
FROM lecturer_slots
WHERE id = $1
  AND lecturer_id = $2;

-- Curriculum

-- name: ListCurriculum :many
SELECT ci.term_no, ci.subject_id, s.code, s.name, s.credits
FROM curriculum_items ci
         JOIN subjects s ON s.id = ci.subject_id
WHERE ci.major_id = $1
ORDER BY ci.term_no, s.code;

-- name: AddCurriculumItem :exec
INSERT INTO curriculum_items (major_id, term_no, subject_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: RemoveCurriculumItem :execrows
DELETE
FROM curriculum_items
WHERE major_id = $1
  AND term_no = $2
  AND subject_id = $3;

-- The major's highest term, which decides how many terms the page shows.
-- name: MaxTermNo :one
SELECT coalesce(max(term_no), 0)::int AS max_term
FROM curriculum_items
WHERE major_id = $1;

-- Extra enrollments (H10)

-- name: ListExtraEnrollments :many
SELECT e.section_id,
       cs.semester_id,
       sem.name  AS semester_name,
       cs.class_id,
       c.code    AS class_code,
       s.code    AS subject_code,
       s.name    AS subject_name
FROM extra_enrollments e
         JOIN course_sections cs ON cs.id = e.section_id
         JOIN semesters sem ON sem.id = cs.semester_id
         JOIN student_classes c ON c.id = cs.class_id
         JOIN subjects s ON s.id = cs.subject_id
WHERE e.student_id = $1
ORDER BY sem.start_date DESC, s.code;

-- Sections the student may take as extras: not their own class's sections and not subjects they
-- already take. A CHECK cannot express this because it spans tables (see migration 000004 and
-- contracts/validate.py).
-- name: ListSectionsForExtra :many
SELECT cs.id,
       cs.semester_id,
       sem.name AS semester_name,
       c.code   AS class_code,
       s.code   AS subject_code,
       s.name   AS subject_name
FROM course_sections cs
         JOIN semesters sem ON sem.id = cs.semester_id
         JOIN student_classes c ON c.id = cs.class_id
         JOIN subjects s ON s.id = cs.subject_id
         JOIN students st ON st.id = sqlc.arg('student_id')
WHERE cs.class_id <> st.class_id
  AND NOT EXISTS (SELECT 1
                  FROM extra_enrollments e
                  WHERE e.student_id = st.id
                    AND e.section_id = cs.id)
  -- Not a subject the student's own class takes this semester, only in another class.
  -- validate.py reports this as "trùng môn mà lớp đang học".
  AND NOT EXISTS (SELECT 1
                  FROM course_sections own
                  WHERE own.semester_id = cs.semester_id
                    AND own.class_id = st.class_id
                    AND own.subject_id = cs.subject_id)
ORDER BY sem.start_date DESC, s.code, c.code;

-- name: AddExtraEnrollment :exec
INSERT INTO extra_enrollments (section_id, student_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: RemoveExtraEnrollment :execrows
DELETE
FROM extra_enrollments
WHERE section_id = $1
  AND student_id = $2;

-- Data check

-- Subjects with sections this semester that no lecturer can teach. The snapshot check reports
-- them too; this adds the department, which makes them quicker to fix.
-- name: SubjectsWithoutLecturer :many
SELECT DISTINCT s.id, s.code, s.name, d.code AS department_code
FROM course_sections cs
         JOIN subjects s ON s.id = cs.subject_id
         JOIN departments d ON d.id = s.department_id
WHERE cs.semester_id = $1
  AND NOT EXISTS (SELECT 1 FROM lecturer_subjects ls WHERE ls.subject_id = s.id)
ORDER BY s.code;

-- Why a section can or cannot be added as an extra. A CHECK cannot express these three rules
-- because they span tables, so Go checks them before the INSERT; they are the errors
-- contracts/validate.py would report otherwise.
-- name: CheckExtraEnrollment :one
SELECT (cs.class_id = st.class_id)                                 AS own_class,
       EXISTS (SELECT 1
               FROM course_sections own
               WHERE own.semester_id = cs.semester_id
                 AND own.class_id = st.class_id
                 AND own.subject_id = cs.subject_id)               AS same_subject,
       EXISTS (SELECT 1
               FROM extra_enrollments e
               WHERE e.student_id = st.id
                 AND e.section_id = cs.id)                         AS already,
       s.code                                                      AS subject_code
FROM course_sections cs
         JOIN subjects s ON s.id = cs.subject_id,
     students st
WHERE cs.id = sqlc.arg('section_id')
  AND st.id = sqlc.arg('student_id');
