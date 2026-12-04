-- Tạo và theo dõi job xếp lịch (mốc G3). schedule_runs vừa là bảng kết quả vừa là hàng đợi:
-- Go chỉ INSERT trạng thái PENDING rồi đọc tiến độ, worker Python mới là bên chạy GA.

-- name: CreateRun :one
-- params đã điền đủ mặc định, input_snapshot là đầu vào đóng băng (xem contracts/).
INSERT INTO schedule_runs (semester_id, params, input_snapshot)
VALUES ($1, $2, $3)
RETURNING id, created_at;

-- name: ListRuns :many
SELECT r.id, r.semester_id, s.name AS semester_name, r.status, r.best_fitness, r.hard_violations,
       r.soft_penalty, r.worker_id, r.created_at, r.started_at, r.finished_at
FROM schedule_runs r
  JOIN semesters s ON s.id = r.semester_id
WHERE sqlc.narg('semester_id')::int IS NULL
   OR r.semester_id = sqlc.narg('semester_id')::int
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg('lim');

-- name: GetRun :one
-- Cố ý không lấy input_snapshot: cột jsonb đó nặng vài trăm KB, trang chi tiết không cần.
SELECT r.id, r.semester_id, s.name AS semester_name, r.status, r.params, r.worker_id, r.heartbeat_at,
       r.best_fitness, r.hard_violations, r.soft_penalty, r.error, r.created_at, r.started_at, r.finished_at,
       (SELECT count(*) FROM template_sessions t WHERE t.run_id = r.id) AS template_sessions,
       (SELECT count(*) FROM calendar_sessions c WHERE c.run_id = r.id) AS calendar_sessions,
       -- -1: chưa có thế hệ nào; đồng thời là con trỏ bắt đầu cho SSE
       coalesce((SELECT max(generation) FROM run_progress p WHERE p.run_id = r.id), -1)::int AS last_generation
FROM schedule_runs r
  JOIN semesters s ON s.id = r.semester_id
WHERE r.id = $1;

-- name: GetRunState :one
-- Câu nhẹ cho SSE: gọi mỗi giây trong lúc GA chạy nên chỉ lấy đúng những cột giao diện cần.
SELECT status, best_fitness, hard_violations, soft_penalty, error, started_at, finished_at
FROM schedule_runs
WHERE id = $1;

-- name: ListRunProgress :many
-- Lấy các thế hệ mới hơn thế hệ đã gửi lần trước; không dùng LISTEN/NOTIFY.
SELECT generation, best_fitness, avg_fitness, hard_violations, elapsed_ms
FROM run_progress
WHERE run_id = $1 AND generation > $2
ORDER BY generation;

-- name: CancelRun :one
-- PENDING: chưa ai chạy nên Go chốt luôn finished_at.
-- RUNNING: worker thấy mất quyền ở nhịp heartbeat rồi tự dừng và ghi finished_at.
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
