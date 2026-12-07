-- Scheduling runs. schedule_runs is both the result table and the job queue: Go inserts PENDING
-- rows and reads progress; the Python worker runs the GA.

-- name: CreateRun :one
-- params has every default filled in; input_snapshot is the frozen input (see contracts/).
INSERT INTO schedule_runs (semester_id, params, input_snapshot)
VALUES ($1, $2, $3)
RETURNING id, created_at;

-- name: ListRuns :many
SELECT r.id, r.semester_id, s.name AS semester_name, r.status, r.best_fitness, r.hard_violations,
       r.soft_penalty, r.worker_id, r.created_at, r.started_at, r.finished_at,
       (s.published_run_id IS NOT DISTINCT FROM r.id) AS published
FROM schedule_runs r
  JOIN semesters s ON s.id = r.semester_id
WHERE sqlc.narg('semester_id')::int IS NULL
   OR r.semester_id = sqlc.narg('semester_id')::int
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg('lim');

-- name: GetRun :one
-- Leaves out input_snapshot on purpose: it is a few hundred KB of jsonb the page does not need.
SELECT r.id, r.semester_id, s.name AS semester_name, r.status, r.params, r.worker_id, r.heartbeat_at,
       r.best_fitness, r.hard_violations, r.soft_penalty, r.error, r.created_at, r.started_at, r.finished_at,
       (SELECT count(*) FROM template_sessions t WHERE t.run_id = r.id) AS template_sessions,
       (SELECT count(*) FROM calendar_sessions c WHERE c.run_id = r.id) AS calendar_sessions,
       -- -1 before the first generation; where the progress stream starts
       coalesce((SELECT max(generation) FROM run_progress p WHERE p.run_id = r.id), -1)::int AS last_generation,
       (s.published_run_id IS NOT DISTINCT FROM r.id) AS published
FROM schedule_runs r
  JOIN semesters s ON s.id = r.semester_id
WHERE r.id = $1;

-- name: GetRunState :one
-- Runs every second during a GA run, so it reads only the columns the page shows.
SELECT status, best_fitness, hard_violations, soft_penalty, error, started_at, finished_at
FROM schedule_runs
WHERE id = $1;

-- name: ListRunProgress :many
-- Generations newer than the last one sent. Polling, not LISTEN/NOTIFY.
SELECT generation, best_fitness, avg_fitness, hard_violations, elapsed_ms
FROM run_progress
WHERE run_id = $1 AND generation > $2
ORDER BY generation;

-- name: CancelRun :one
-- A PENDING run has no worker, so finished_at is set here. A RUNNING run's worker notices at its
-- next heartbeat, stops and sets finished_at itself.
UPDATE schedule_runs
   SET status = 'CANCELLED',
       finished_at = CASE WHEN status = 'PENDING' THEN now() ELSE finished_at END
WHERE id = $1 AND status IN ('PENDING', 'RUNNING')
RETURNING status;

-- name: CountRunViolations :many
SELECT code, severity, count(*)::int AS n
FROM run_violations
WHERE run_id = $1
GROUP BY code, severity
ORDER BY severity, code;
