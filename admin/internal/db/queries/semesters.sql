-- Queries of the semester setup pages. GetSemester and ListHolidays (snapshot.sql) are reused as is.

-- name: ListSemesterSummaries :many
SELECT s.id, s.name, s.start_date, s.end_date, s.study_weeks, s.exam_weeks, s.published_run_id,
       (SELECT count(*) FROM semester_classes sc WHERE sc.semester_id = s.id) AS classes,
       (SELECT count(*) FROM course_sections cs WHERE cs.semester_id = s.id) AS sections,
       (SELECT count(*) FROM schedule_runs r WHERE r.semester_id = s.id)     AS runs
FROM semesters s
ORDER BY s.start_date DESC, s.id DESC;

-- Everything the detail page and the delete confirmation show: what deleting the semester takes
-- with it through ON DELETE CASCADE.
-- name: GetSemesterSummary :one
SELECT s.id, s.name, s.start_date, s.end_date, s.study_weeks, s.exam_weeks, s.published_run_id,
       (SELECT count(*) FROM semester_classes sc WHERE sc.semester_id = s.id)  AS classes,
       (SELECT count(*) FROM course_sections cs WHERE cs.semester_id = s.id)   AS sections,
       (SELECT count(*) FROM schedule_runs r WHERE r.semester_id = s.id)       AS runs,
       (SELECT count(*) FROM semester_holidays h WHERE h.semester_id = s.id)   AS holidays,
       (SELECT count(*) FROM extra_enrollments e
          JOIN course_sections cs ON cs.id = e.section_id
         WHERE cs.semester_id = s.id)                                         AS extras
FROM semesters s
WHERE s.id = $1;

-- name: CreateSemester :one
INSERT INTO semesters (name, start_date, end_date, study_weeks, exam_weeks)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- Holidays must lie inside the semester. The guard sits in the statement itself, so a holiday
-- added between reading the semester and saving it cannot end up outside the new dates.
-- name: UpdateSemester :execrows
UPDATE semesters
SET name        = @name,
    start_date  = @start_date,
    end_date    = @end_date,
    study_weeks = @study_weeks,
    exam_weeks  = @exam_weeks
WHERE id = @id
  AND NOT EXISTS (SELECT 1
                  FROM semester_holidays h
                  WHERE h.semester_id = @id
                    AND (h.date < @start_date OR h.date > @end_date));

-- name: HolidaysOutside :many
SELECT date, name
FROM semester_holidays
WHERE semester_id = @semester_id
  AND (date < @start_date::date OR date > @end_date::date)
ORDER BY date;

-- A published schedule must not disappear with its semester; unpublishing comes first.
-- name: DeleteSemester :execrows
DELETE FROM semesters
WHERE id = $1
  AND published_run_id IS NULL;

-- Inserts nothing when the date is outside the semester, for the same reason as UpdateSemester.
-- name: AddHoliday :execrows
INSERT INTO semester_holidays (semester_id, date, name)
SELECT s.id, @date::date, @name::text
FROM semesters s
WHERE s.id = @semester_id
  AND @date::date BETWEEN s.start_date AND s.end_date;

-- name: RemoveHoliday :execrows
DELETE FROM semester_holidays
WHERE semester_id = $1
  AND date = $2;

-- max_term is the last term of the class's curriculum, 0 when its major has none yet; terms past
-- it would generate no sections.
-- name: ListSemesterClasses :many
SELECT c.id, c.code, m.code AS major_code, sc.term_no,
       (SELECT count(*) FROM students st WHERE st.class_id = c.id) AS students,
       (SELECT count(*) FROM course_sections cs
         WHERE cs.semester_id = sc.semester_id AND cs.class_id = c.id) AS sections,
       (SELECT coalesce(max(ci.term_no), 0) FROM curriculum_items ci
         WHERE ci.major_id = c.major_id)::int AS max_term
FROM semester_classes sc
         JOIN student_classes c ON c.id = sc.class_id
         JOIN majors m ON m.id = c.major_id
WHERE sc.semester_id = $1
ORDER BY c.code;

-- name: ListClassesNotInSemester :many
SELECT c.id, c.code, m.code AS major_code,
       (SELECT coalesce(max(ci.term_no), 0) FROM curriculum_items ci
         WHERE ci.major_id = c.major_id)::int AS max_term
FROM student_classes c
         JOIN majors m ON m.id = c.major_id
WHERE NOT EXISTS (SELECT 1 FROM semester_classes sc WHERE sc.semester_id = $1 AND sc.class_id = c.id)
ORDER BY c.code;

-- name: GetClassMaxTerm :one
SELECT c.code,
       (SELECT coalesce(max(ci.term_no), 0) FROM curriculum_items ci
         WHERE ci.major_id = c.major_id)::int AS max_term
FROM student_classes c
WHERE c.id = $1;

-- name: AddSemesterClass :exec
INSERT INTO semester_classes (semester_id, class_id, term_no)
VALUES ($1, $2, $3);

-- name: SetSemesterClassTerm :execrows
UPDATE semester_classes
SET term_no = $3
WHERE semester_id = $1
  AND class_id = $2;

-- What removing a class from the semester takes with it. runs counts the runs that scheduled one
-- of its sections: any of them makes the three ON DELETE RESTRICT keys of migration 000005 refuse
-- the cascade.
-- name: GetSemesterClassImpact :one
SELECT c.code, sc.term_no,
       (SELECT count(*) FROM course_sections cs
         WHERE cs.semester_id = sc.semester_id AND cs.class_id = sc.class_id) AS sections,
       (SELECT count(*) FROM extra_enrollments e
          JOIN course_sections cs ON cs.id = e.section_id
         WHERE cs.semester_id = sc.semester_id AND cs.class_id = sc.class_id) AS extras,
       (SELECT count(DISTINCT x.run_id)
          FROM (SELECT run_id, section_id FROM section_assignments
                UNION ALL SELECT run_id, section_id FROM template_sessions
                UNION ALL SELECT run_id, section_id FROM calendar_sessions) x
          JOIN course_sections cs ON cs.id = x.section_id
         WHERE cs.semester_id = sc.semester_id AND cs.class_id = sc.class_id) AS runs
FROM semester_classes sc
         JOIN student_classes c ON c.id = sc.class_id
WHERE sc.semester_id = @semester_id
  AND sc.class_id = @class_id;

-- name: RemoveSemesterClass :execrows
DELETE FROM semester_classes
WHERE semester_id = $1
  AND class_id = $2;

-- Copies the classes of another semester one term further on: the usual way to start the next
-- semester. Classes past the last term of their curriculum have finished and are left out.
-- Classes already in the target keep their term, so running it again changes nothing.
-- name: CopySemesterClasses :one
WITH src AS (
    SELECT sc.class_id,
           sc.term_no + 1 AS term_no,
           (SELECT max(ci.term_no) FROM curriculum_items ci
             WHERE ci.major_id = c.major_id) AS max_term
    FROM semester_classes sc
             JOIN student_classes c ON c.id = sc.class_id
    WHERE sc.semester_id = @source_id
), ins AS (
    INSERT INTO semester_classes (semester_id, class_id, term_no)
    SELECT @target_id, src.class_id, src.term_no
    FROM src
    WHERE src.term_no <= src.max_term
    ON CONFLICT DO NOTHING
    RETURNING class_id
)
SELECT (SELECT count(*) FROM ins)                                                AS added,
       (SELECT count(*) FROM src WHERE max_term IS NULL OR term_no > max_term)  AS finished,
       ((SELECT count(*) FROM src WHERE term_no <= max_term)
            - (SELECT count(*) FROM ins))::bigint                               AS existing;
