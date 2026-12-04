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
