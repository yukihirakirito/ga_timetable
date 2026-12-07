-- Viewing a run's timetable. The conflict checks read only calendar_sessions (the real, dated
-- sessions, make-up sessions included) and the enrolment tables, never run_violations: they are a
-- check on the solver, so they must not reuse anything the solver computed.
--
-- Two sessions conflict when they are on the same date and their period ranges intersect. Periods
-- are 1-based and a session covers [start_period, start_period + length), so 1-3 and 4-6 touch but
-- do not conflict. Each pair is reported once, ordered by (section_id, seq_no).

-- name: ListClassConflicts :many
SELECT sc.code AS who, a.date,
       greatest(a.start_period, b.start_period)::int AS from_period,
       (least(a.start_period + a.length, b.start_period + b.length) - 1)::int AS to_period,
       sa.code AS a_subject, sc.code AS a_class, a.start_period::int AS a_start, a.length::int AS a_length,
       a.is_makeup AS a_makeup,
       sb.code AS b_subject, sc.code AS b_class, b.start_period::int AS b_start, b.length::int AS b_length,
       b.is_makeup AS b_makeup
FROM calendar_sessions a
  JOIN course_sections ca ON ca.id = a.section_id
  JOIN calendar_sessions b
    ON b.run_id = a.run_id AND b.date = a.date
   AND (a.section_id, a.seq_no) < (b.section_id, b.seq_no)
   AND a.start_period < b.start_period + b.length AND b.start_period < a.start_period + a.length
  JOIN course_sections cb ON cb.id = b.section_id AND cb.class_id = ca.class_id
  JOIN student_classes sc ON sc.id = ca.class_id
  JOIN subjects sa ON sa.id = ca.subject_id
  JOIN subjects sb ON sb.id = cb.subject_id
WHERE a.run_id = $1
ORDER BY a.date, who, from_period, a_subject, b_subject;

-- name: ListLecturerConflicts :many
SELECT (l.name || ' (' || l.code || ')')::text AS who, a.date,
       greatest(a.start_period, b.start_period)::int AS from_period,
       (least(a.start_period + a.length, b.start_period + b.length) - 1)::int AS to_period,
       sa.code AS a_subject, ka.code AS a_class, a.start_period::int AS a_start, a.length::int AS a_length,
       a.is_makeup AS a_makeup,
       sb.code AS b_subject, kb.code AS b_class, b.start_period::int AS b_start, b.length::int AS b_length,
       b.is_makeup AS b_makeup
FROM calendar_sessions a
  JOIN calendar_sessions b
    ON b.run_id = a.run_id AND b.date = a.date AND b.lecturer_id = a.lecturer_id
   AND (a.section_id, a.seq_no) < (b.section_id, b.seq_no)
   AND a.start_period < b.start_period + b.length AND b.start_period < a.start_period + a.length
  JOIN lecturers l ON l.id = a.lecturer_id
  JOIN course_sections ca ON ca.id = a.section_id
  JOIN course_sections cb ON cb.id = b.section_id
  JOIN student_classes ka ON ka.id = ca.class_id
  JOIN student_classes kb ON kb.id = cb.class_id
  JOIN subjects sa ON sa.id = ca.subject_id
  JOIN subjects sb ON sb.id = cb.subject_id
WHERE a.run_id = $1
ORDER BY a.date, who, from_period, a_subject, b_subject;

-- name: ListRoomConflicts :many
-- Sessions without a room cannot clash over one; CountSessionsWithoutRoom counts them instead.
SELECT r.code AS who, a.date,
       greatest(a.start_period, b.start_period)::int AS from_period,
       (least(a.start_period + a.length, b.start_period + b.length) - 1)::int AS to_period,
       sa.code AS a_subject, ka.code AS a_class, a.start_period::int AS a_start, a.length::int AS a_length,
       a.is_makeup AS a_makeup,
       sb.code AS b_subject, kb.code AS b_class, b.start_period::int AS b_start, b.length::int AS b_length,
       b.is_makeup AS b_makeup
FROM calendar_sessions a
  JOIN calendar_sessions b
    ON b.run_id = a.run_id AND b.date = a.date AND b.room_id = a.room_id
   AND (a.section_id, a.seq_no) < (b.section_id, b.seq_no)
   AND a.start_period < b.start_period + b.length AND b.start_period < a.start_period + a.length
  JOIN rooms r ON r.id = a.room_id
  JOIN course_sections ca ON ca.id = a.section_id
  JOIN course_sections cb ON cb.id = b.section_id
  JOIN student_classes ka ON ka.id = ca.class_id
  JOIN student_classes kb ON kb.id = cb.class_id
  JOIN subjects sa ON sa.id = ca.subject_id
  JOIN subjects sb ON sb.id = cb.subject_id
WHERE a.run_id = $1
ORDER BY a.date, who, from_period, a_subject, b_subject;

-- name: ListStudentConflicts :many
-- A student attends every section of their own class in the run's semester, plus their extra
-- enrolments. UNION rather than UNION ALL: an extra enrolment in the student's own class (which
-- the app forbids, but SQL typed by hand could add) must not count the student twice.
-- One row per pair of sessions, with the students who have both, so that a clash between two
-- whole classes is one row of 35 students rather than 35 rows. Measured on the large seed
-- (191 410 student-sessions): about 0.6 s.
WITH enrolment AS (
  SELECT st.id AS student_id, cs.id AS section_id
  FROM schedule_runs sr
    JOIN course_sections cs ON cs.semester_id = sr.semester_id
    JOIN students st ON st.class_id = cs.class_id
  WHERE sr.id = sqlc.arg('run_id')::bigint
  UNION
  SELECT e.student_id, e.section_id
  FROM schedule_runs sr
    JOIN course_sections cs ON cs.semester_id = sr.semester_id
    JOIN extra_enrollments e ON e.section_id = cs.id
  WHERE sr.id = sqlc.arg('run_id')::bigint
), attended AS (
  SELECT e.student_id, c.section_id, c.seq_no, c.date, c.start_period, c.length, c.is_makeup
  FROM enrolment e
    JOIN calendar_sessions c ON c.run_id = sqlc.arg('run_id')::bigint AND c.section_id = e.section_id
), pairs AS (
  SELECT a.date, a.section_id AS a_section, a.seq_no AS a_seq, b.section_id AS b_section, b.seq_no AS b_seq,
         count(*)::int AS students,
         array_agg(st.code ORDER BY st.code)::text[] AS student_codes
  FROM attended a
    JOIN attended b
      ON b.student_id = a.student_id AND b.date = a.date
     AND (a.section_id, a.seq_no) < (b.section_id, b.seq_no)
     AND a.start_period < b.start_period + b.length AND b.start_period < a.start_period + a.length
    JOIN students st ON st.id = a.student_id
  GROUP BY a.date, a.section_id, a.seq_no, b.section_id, b.seq_no
)
SELECT p.date, p.students, p.student_codes,
       greatest(a.start_period, b.start_period)::int AS from_period,
       (least(a.start_period + a.length, b.start_period + b.length) - 1)::int AS to_period,
       sa.code AS a_subject, ka.code AS a_class, a.start_period::int AS a_start, a.length::int AS a_length,
       a.is_makeup AS a_makeup,
       sb.code AS b_subject, kb.code AS b_class, b.start_period::int AS b_start, b.length::int AS b_length,
       b.is_makeup AS b_makeup
FROM pairs p
  JOIN calendar_sessions a
    ON a.run_id = sqlc.arg('run_id')::bigint AND a.section_id = p.a_section AND a.seq_no = p.a_seq
  JOIN calendar_sessions b
    ON b.run_id = sqlc.arg('run_id')::bigint AND b.section_id = p.b_section AND b.seq_no = p.b_seq
  JOIN course_sections ca ON ca.id = a.section_id
  JOIN course_sections cb ON cb.id = b.section_id
  JOIN student_classes ka ON ka.id = ca.class_id
  JOIN student_classes kb ON kb.id = cb.class_id
  JOIN subjects sa ON sa.id = ca.subject_id
  JOIN subjects sb ON sb.id = cb.subject_id
ORDER BY p.date, from_period, a_class, a_subject, b_class, b_subject;

-- name: CountSessionsWithoutRoom :one
SELECT count(*)::int FROM calendar_sessions WHERE run_id = $1 AND room_id IS NULL;

-- The timetable grids read sessions through one query per source (template week, real week).
-- Every filter is optional and they combine with AND: one filter gives the timetable of one
-- class, student, lecturer, room or subject, and no filter gives the whole run, which is what the
-- all-in-one table needs.
-- A student attends the sections of their class in the run's semester plus their extra
-- enrolments, as in ListStudentConflicts.

-- name: ListTemplateSessions :many
SELECT t.section_id, cs.subject_id, su.code AS subject_code, su.name AS subject_name,
       cs.class_id, sc.code AS class_code, sa.lecturer_id, l.code AS lecturer_code, l.name AS lecturer_name,
       t.room_id, r.code AS room_code,
       t.day::int AS day, t.start_period::int AS start_period, t.length::int AS length
FROM template_sessions t
  JOIN course_sections cs ON cs.id = t.section_id
  JOIN subjects su ON su.id = cs.subject_id
  JOIN student_classes sc ON sc.id = cs.class_id
  JOIN section_assignments sa ON sa.run_id = t.run_id AND sa.section_id = t.section_id
  JOIN lecturers l ON l.id = sa.lecturer_id
  LEFT JOIN rooms r ON r.id = t.room_id
WHERE t.run_id = sqlc.arg('run_id')::bigint
  AND (sqlc.narg('class_id')::int IS NULL OR cs.class_id = sqlc.narg('class_id')::int)
  AND (sqlc.narg('lecturer_id')::int IS NULL OR sa.lecturer_id = sqlc.narg('lecturer_id')::int)
  AND (sqlc.narg('room_id')::int IS NULL OR t.room_id = sqlc.narg('room_id')::int)
  AND (sqlc.narg('subject_id')::int IS NULL OR cs.subject_id = sqlc.narg('subject_id')::int)
  AND (sqlc.narg('student_id')::int IS NULL OR t.section_id IN (
        SELECT own.id FROM course_sections own JOIN students st ON st.class_id = own.class_id
        WHERE st.id = sqlc.narg('student_id')::int AND own.semester_id = cs.semester_id
        UNION
        SELECT e.section_id FROM extra_enrollments e WHERE e.student_id = sqlc.narg('student_id')::int))
ORDER BY t.day, t.start_period, sc.code, su.code;

-- name: ListCalendarSessions :many
-- Sessions dated in [from_date, to_date): the caller passes one week.
SELECT c.section_id, cs.subject_id, su.code AS subject_code, su.name AS subject_name,
       cs.class_id, sc.code AS class_code, c.lecturer_id, l.code AS lecturer_code, l.name AS lecturer_name,
       c.room_id, r.code AS room_code,
       extract(isodow FROM c.date)::int AS day, c.start_period::int AS start_period, c.length::int AS length,
       c.date, c.is_makeup
FROM calendar_sessions c
  JOIN course_sections cs ON cs.id = c.section_id
  JOIN subjects su ON su.id = cs.subject_id
  JOIN student_classes sc ON sc.id = cs.class_id
  JOIN lecturers l ON l.id = c.lecturer_id
  LEFT JOIN rooms r ON r.id = c.room_id
WHERE c.run_id = sqlc.arg('run_id')::bigint
  AND c.date >= sqlc.arg('from_date')::date AND c.date < sqlc.arg('to_date')::date
  AND (sqlc.narg('class_id')::int IS NULL OR cs.class_id = sqlc.narg('class_id')::int)
  AND (sqlc.narg('lecturer_id')::int IS NULL OR c.lecturer_id = sqlc.narg('lecturer_id')::int)
  AND (sqlc.narg('room_id')::int IS NULL OR c.room_id = sqlc.narg('room_id')::int)
  AND (sqlc.narg('subject_id')::int IS NULL OR cs.subject_id = sqlc.narg('subject_id')::int)
  AND (sqlc.narg('student_id')::int IS NULL OR c.section_id IN (
        SELECT own.id FROM course_sections own JOIN students st ON st.class_id = own.class_id
        WHERE st.id = sqlc.narg('student_id')::int AND own.semester_id = cs.semester_id
        UNION
        SELECT e.section_id FROM extra_enrollments e WHERE e.student_id = sqlc.narg('student_id')::int))
ORDER BY c.date, c.start_period, sc.code, su.code;

-- name: ListTimetableClasses :many
SELECT sc.id, sc.code
FROM semester_classes sm
  JOIN student_classes sc ON sc.id = sm.class_id
WHERE sm.semester_id = $1
ORDER BY sc.code;

-- name: ListTimetableLecturers :many
-- Only lecturers the run gave something to teach.
SELECT l.id, l.code, l.name
FROM lecturers l
WHERE l.id IN (SELECT lecturer_id FROM section_assignments WHERE run_id = $1)
ORDER BY l.name, l.code;

-- name: ListTimetableRooms :many
-- Make-up sessions may use a room the template week does not, so both tables are read.
SELECT r.id, r.code
FROM rooms r
WHERE r.id IN (SELECT room_id FROM template_sessions WHERE run_id = sqlc.arg('run_id')::bigint
               UNION
               SELECT room_id FROM calendar_sessions WHERE run_id = sqlc.arg('run_id')::bigint)
ORDER BY r.code;

-- name: ListTimetableSubjects :many
SELECT su.id, su.code, su.name
FROM subjects su
WHERE su.id IN (SELECT subject_id FROM course_sections WHERE semester_id = $1)
ORDER BY su.code;

-- name: GetStudentByCode :one
SELECT st.id, st.code, st.name, st.class_id
FROM students st
WHERE st.code = $1;

-- name: ListClassmates :many
SELECT id, code, name FROM students WHERE class_id = $1 ORDER BY code;

-- name: ListClassStudentSections :many
-- What each student of a class attends: every section of the class in the semester, plus the
-- sections they take in other classes.
SELECT st.id AS student_id, cs.id AS section_id
FROM students st
  JOIN course_sections cs ON cs.class_id = st.class_id AND cs.semester_id = sqlc.arg('semester_id')::int
WHERE st.class_id = sqlc.arg('class_id')::int
UNION
SELECT st.id, e.section_id
FROM students st
  JOIN extra_enrollments e ON e.student_id = st.id
WHERE st.class_id = sqlc.arg('class_id')::int;

-- name: LastCalendarWeek :one
-- The last week holding a real session, counted like the week picker (week 1 starts on the
-- semester's start date); 0 when the run has none. Make-up sessions may fall after the study weeks.
SELECT coalesce(max((c.date - s.start_date) / 7 + 1), 0)::int AS last_week
FROM calendar_sessions c
  JOIN schedule_runs r ON r.id = c.run_id
  JOIN semesters s ON s.id = r.semester_id
WHERE c.run_id = $1;

-- name: PickTimetableRun :one
-- The run /timetable opens: the published run of the latest semester that has one; failing
-- that, the latest finished run of any semester. Looking only at the latest semester would find
-- nothing as soon as a new semester is created and not yet scheduled.
SELECT id FROM (
  (SELECT s.published_run_id AS id, 0 AS rank
   FROM semesters s
   WHERE s.published_run_id IS NOT NULL
   ORDER BY s.start_date DESC, s.id DESC
   LIMIT 1)
  UNION ALL
  (SELECT r.id, 1 AS rank
   FROM schedule_runs r
   WHERE r.status = 'DONE'
   ORDER BY r.finished_at DESC, r.id DESC
   LIMIT 1)
) pick
ORDER BY rank
LIMIT 1;

-- name: GetPublishState :one
-- Everything the publish page weighs, for the run and for the run its semester publishes now.
-- covered counts the sections the run schedules: sections added to the semester after the run
-- have no session in it, and publishing it would leave their students with no timetable.
SELECT r.id, r.semester_id, s.name AS semester_name, r.status, r.best_fitness, r.hard_violations,
       (SELECT count(*) FROM calendar_sessions c WHERE c.run_id = r.id) AS sessions,
       (SELECT count(*) FROM course_sections cs WHERE cs.semester_id = r.semester_id) AS sections,
       (SELECT count(DISTINCT t.section_id) FROM template_sessions t WHERE t.run_id = r.id) AS covered,
       s.published_run_id,
       p.best_fitness AS published_fitness, p.hard_violations AS published_hard, p.finished_at AS published_finished_at,
       (SELECT count(*) FROM calendar_sessions c WHERE c.run_id = p.id) AS published_sessions
FROM schedule_runs r
  JOIN semesters s ON s.id = r.semester_id
  LEFT JOIN schedule_runs p ON p.id = s.published_run_id
WHERE r.id = $1;

-- name: ListUncoveredSections :many
SELECT sc.code AS class_code, sub.code AS subject_code
FROM schedule_runs r
  JOIN course_sections cs ON cs.semester_id = r.semester_id
  JOIN student_classes sc ON sc.id = cs.class_id
  JOIN subjects sub ON sub.id = cs.subject_id
WHERE r.id = @run_id
  AND NOT EXISTS (SELECT 1 FROM template_sessions t WHERE t.run_id = r.id AND t.section_id = cs.id)
ORDER BY sc.code, sub.code
LIMIT @lim;

-- name: PublishRun :execrows
-- Compare-and-set on the run the page showed as published, NULL when none: someone publishing
-- another run in between makes this match nothing instead of silently replacing their choice.
UPDATE semesters s
   SET published_run_id = r.id
FROM schedule_runs r
WHERE r.id = @run_id
  AND s.id = r.semester_id
  AND r.status = 'DONE'
  AND s.published_run_id IS NOT DISTINCT FROM sqlc.narg('previous')::bigint;

-- name: UnpublishRun :execrows
UPDATE semesters
   SET published_run_id = NULL
WHERE published_run_id = $1;
