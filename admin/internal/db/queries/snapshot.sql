-- Queries that build input_snapshot 2.0 (see contracts/README.md). A snapshot holds only what
-- concerns one semester, and every value derived from credits is computed here.

-- name: GetSemester :one
SELECT id, name, start_date, end_date, study_weeks, exam_weeks
FROM semesters
WHERE id = $1;

-- name: ListHolidays :many
SELECT date, name
FROM semester_holidays
WHERE semester_id = $1
ORDER BY date;

-- name: ListRooms :many
SELECT id, code, room_type, capacity
FROM rooms
ORDER BY id;

-- Only subjects with sections in this semester.
-- name: ListSnapshotSubjects :many
SELECT DISTINCT s.id, s.code, s.credits, s.room_type
FROM subjects s
         JOIN course_sections cs ON cs.subject_id = s.id
WHERE cs.semester_id = $1
ORDER BY s.id;

-- Lecturers who can teach at least one subject with sections this semester; subject_ids keeps
-- only those subjects.
-- name: ListSnapshotLecturers :many
SELECT l.id,
       l.code,
       l.max_periods_per_week,
       array_agg(DISTINCT ls.subject_id ORDER BY ls.subject_id)::int[] AS subject_ids
FROM lecturers l
         JOIN lecturer_subjects ls ON ls.lecturer_id = l.id
WHERE ls.subject_id IN (SELECT subject_id FROM course_sections WHERE semester_id = $1)
GROUP BY l.id, l.code, l.max_periods_per_week
ORDER BY l.id;

-- name: ListSnapshotLecturerSlots :many
SELECT ls.lecturer_id, ls.day, ls.period_from, ls.period_to, ls.kind
FROM lecturer_slots ls
WHERE ls.lecturer_id IN (SELECT lsub.lecturer_id
                         FROM lecturer_subjects lsub
                         WHERE lsub.subject_id IN (SELECT subject_id FROM course_sections WHERE semester_id = $1))
ORDER BY ls.lecturer_id, ls.day, ls.period_from;

-- Class size is counted from students (migration 000004 dropped student_classes.size).
-- name: ListSnapshotClasses :many
SELECT sc.id, sc.code, semc.term_no, count(st.id)::int AS size
FROM semester_classes semc
         JOIN student_classes sc ON sc.id = semc.class_id
         LEFT JOIN students st ON st.class_id = sc.id
WHERE semc.semester_id = $1
GROUP BY sc.id, sc.code, semc.term_no
ORDER BY sc.id;

-- The values derived from credits live here and nowhere else; the solver does not recompute them:
--   total_periods  = 15 x credits
--   total_sessions = ceil(total_periods / periods_per_session), in integer arithmetic
--   size           = class size + students taking this section as an extra
-- name: ListSnapshotSections :many
SELECT cs.id,
       cs.class_id,
       cs.subject_id,
       (sub.credits * 15)::int                                                          AS total_periods,
       cr.periods_per_session::int                                                      AS periods_per_session,
       cr.sessions_per_week::int                                                        AS sessions_per_week,
       (((sub.credits * 15) + cr.periods_per_session - 1) / cr.periods_per_session)::int AS total_sessions,
       (cls.size + coalesce(ex.n, 0))::int                                              AS size
FROM course_sections cs
         JOIN subjects sub ON sub.id = cs.subject_id
         JOIN credit_rules cr ON cr.credits = sub.credits
         JOIN (SELECT class_id, count(*)::int AS size FROM students GROUP BY class_id) cls
              ON cls.class_id = cs.class_id
         LEFT JOIN (SELECT section_id, count(*)::int AS n FROM extra_enrollments GROUP BY section_id) ex
                   ON ex.section_id = cs.id
WHERE cs.semester_id = $1
ORDER BY cs.id;

-- Students with the same class and the same extra sections form one group. The snapshot holds
-- group sizes, not individual students.
-- name: ListStudentGroups :many
WITH per_student AS (SELECT st.class_id,
                            array_agg(ee.section_id ORDER BY ee.section_id)::int[] AS extras
                     FROM students st
                              JOIN extra_enrollments ee ON ee.student_id = st.id
                              JOIN course_sections cs ON cs.id = ee.section_id
                     WHERE cs.semester_id = $1
                       AND st.class_id IN (SELECT class_id FROM semester_classes WHERE semester_id = $1)
                     GROUP BY st.id, st.class_id)
SELECT class_id, extras::int[] AS extra_section_ids, count(*)::int AS students
FROM per_student
GROUP BY class_id, extras
ORDER BY class_id, extras;
