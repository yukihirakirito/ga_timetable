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
