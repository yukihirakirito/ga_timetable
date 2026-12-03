-- name: DashboardCounts :one
SELECT (SELECT count(*) FROM semesters)       AS semesters,
       (SELECT count(*) FROM student_classes) AS classes,
       (SELECT count(*) FROM course_sections) AS sections,
       (SELECT count(*) FROM lecturers)       AS lecturers,
       (SELECT count(*) FROM rooms)           AS rooms,
       (SELECT count(*) FROM students)        AS students,
       (SELECT count(*) FROM schedule_runs)   AS runs;

-- name: ListSemesters :many
SELECT id, name, start_date, end_date, study_weeks, exam_weeks, published_run_id, created_at
FROM semesters
ORDER BY start_date DESC, id DESC;

-- name: ListRecentRuns :many
SELECT id, semester_id, status, best_fitness, hard_violations, soft_penalty, created_at, finished_at
FROM schedule_runs
ORDER BY created_at DESC, id DESC
LIMIT $1;
