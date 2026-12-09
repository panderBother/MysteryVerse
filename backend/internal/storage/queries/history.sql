-- name: ListGameHistoryByUser :many
SELECT
    gs.id AS game_id,
    gs.room_id,
    gs.game_type,
    gs.status AS game_status,
    gs.script_version_id,
    gs.started_at,
    gs.ended_at,
    sc.id AS script_id,
    sc.title AS script_title,
    gres.result_code,
    gres.winner_team_json,
    gres.settled_at,
    mgr.faction_key AS my_faction,
    mgr.team_key AS my_team,
    (
        SELECT COUNT(*)
        FROM game_players pc
        WHERE pc.game_session_id = gs.id
    ) AS player_count
FROM game_players gp
JOIN game_sessions gs ON gs.id = gp.game_session_id
JOIN game_results gres ON gres.game_session_id = gs.id
LEFT JOIN game_roles mgr ON mgr.game_session_id = gs.id AND mgr.player_id = gp.id
JOIN script_versions sv ON sv.id = gs.script_version_id
JOIN scripts sc ON sc.id = sv.script_id
WHERE gp.user_id = ?
  AND gs.status IN ('completed', 'aborted')
ORDER BY COALESCE(gres.settled_at, gs.ended_at, gs.updated_at) DESC, gs.id DESC
LIMIT ? OFFSET ?;

-- name: CountGameHistoryByUser :one
SELECT COUNT(*)
FROM game_players gp
JOIN game_sessions gs ON gs.id = gp.game_session_id
JOIN game_results gres ON gres.game_session_id = gs.id
WHERE gp.user_id = ?
  AND gs.status IN ('completed', 'aborted');

-- name: SummarizeGameHistoryByUser :many
SELECT
    mgr.faction_key AS my_faction,
    JSON_UNQUOTE(JSON_EXTRACT(gres.winner_team_json, '$.team')) AS winner_team,
    COUNT(*) AS game_count
FROM game_players gp
JOIN game_sessions gs ON gs.id = gp.game_session_id
JOIN game_results gres ON gres.game_session_id = gs.id
LEFT JOIN game_roles mgr ON mgr.game_session_id = gs.id AND mgr.player_id = gp.id
WHERE gp.user_id = ?
  AND gs.status = 'completed'
GROUP BY 1, 2;

-- name: GetScriptInfoByVersionID :one
SELECT
    sv.id AS script_version_id,
    sv.script_id,
    sc.title AS script_title,
    sc.game_type AS script_game_type
FROM script_versions sv
JOIN scripts sc ON sc.id = sv.script_id
WHERE sv.id = ?;
