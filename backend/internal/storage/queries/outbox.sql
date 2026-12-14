-- name: CreateOutboxEvent :execrows
INSERT INTO outbox_events (
    id,
    aggregate_type,
    aggregate_id,
    event_type,
    dedupe_key,
    payload_json,
    status,
    attempts,
    available_at
) VALUES (
    ?,
    ?,
    ?,
    ?,
    ?,
    ?,
    'pending',
    0,
    ?
);

-- name: ListPendingOutboxByAggregate :many
SELECT *
FROM outbox_events
WHERE aggregate_type = ?
  AND aggregate_id = ?
  AND status = 'pending'
  AND available_at <= ?
ORDER BY available_at, created_at, id
LIMIT ?;

-- name: ListPendingOutboxAggregates :many
SELECT aggregate_id
FROM outbox_events
WHERE aggregate_type = ?
  AND status = 'pending'
  AND available_at <= ?
GROUP BY aggregate_id
ORDER BY MIN(available_at)
LIMIT ?;

-- name: MarkOutboxPublished :execrows
UPDATE outbox_events
SET status = 'published',
    published_at = ?
WHERE id = ?
  AND status = 'pending';

-- name: MarkOutboxFailure :execrows
UPDATE outbox_events
SET status = IF(attempts + 1 >= ?, 'failed', 'pending'),
    attempts = attempts + 1,
    available_at = ?,
    locked_by = NULL,
    locked_until = NULL
WHERE id = ?
  AND status = 'pending';

-- name: ListActiveGameViewerIDs :many
SELECT user_id
FROM game_players
WHERE game_session_id = ?
  AND runtime_status = 'active'
  AND user_id IS NOT NULL
ORDER BY user_id;

-- name: LeaseDueOutboxEvents :many
SELECT id, aggregate_type, aggregate_id, event_type, dedupe_key, payload_json, status, attempts, available_at, locked_by, locked_until, published_at, created_at, updated_at
FROM outbox_events
WHERE status = 'pending'
  AND available_at <= ?
  AND (locked_until IS NULL OR locked_until <= ?)
ORDER BY available_at, created_at, id
LIMIT ?
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxLeased :execrows
UPDATE outbox_events
SET attempts = attempts + 1,
    locked_by = ?,
    locked_until = ?
WHERE id = ?
  AND status = 'pending';
-- name: MarkOutboxPublishedWithLease :execrows
UPDATE outbox_events
SET status = 'published',
    published_at = ?,
    locked_by = NULL,
    locked_until = NULL
WHERE id = ?
  AND locked_by = ?
  AND locked_until > ?;

-- name: MarkOutboxRetryWithLease :execrows
UPDATE outbox_events
SET status = IF(attempts >= ?, 'failed', 'pending'),
    available_at = ?,
    locked_by = NULL,
    locked_until = NULL
WHERE id = ?
  AND locked_by = ?
  AND locked_until > ?;
