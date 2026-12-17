-- name: InsertGoAgentRunOwner :exec
INSERT INTO go_ai_run_owners (
    ai_job_id,
    ai_run_id,
    game_session_id,
    room_id,
    requester_user_id,
    status
) VALUES (
    ?,
    ?,
    ?,
    ?,
    ?,
    ?
);

-- name: GetGoAgentRunOwnerByJob :one
SELECT *
FROM go_ai_run_owners
WHERE ai_job_id = ?;

-- name: GetGoAgentRunOwnerByRun :one
SELECT *
FROM go_ai_run_owners
WHERE ai_run_id = ?;

-- name: UpdateGoAgentRunOwnerStatus :execrows
UPDATE go_ai_run_owners
SET status = ?
WHERE ai_job_id = ?;

-- name: ListActiveGoAgentRunOwners :many
SELECT *
FROM go_ai_run_owners
WHERE status IN ('queued', 'running')
ORDER BY created_at;
