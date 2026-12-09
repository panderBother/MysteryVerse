package history

import (
	"context"
	"database/sql"

	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

// ListResponse is the payload of GET /api/v1/me/history.
type ListResponse struct {
	Items    []ListItem `json:"items"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
	Total    int64      `json:"total"`
	Stats    Stats      `json:"stats"`
}

// ListItem is one finished game the current user participated in.
type ListItem struct {
	GameID          string  `json:"game_id"`
	RoomID          string  `json:"room_id"`
	GameType        string  `json:"game_type"`
	GameStatus      string  `json:"game_status"`
	ScriptID        string  `json:"script_id"`
	ScriptTitle     string  `json:"script_title"`
	ScriptVersionID string  `json:"script_version_id"`
	ResultCode      string  `json:"result_code"`
	WinnerTeam      string  `json:"winner_team"`
	MyFaction       *string `json:"my_faction"`
	MyTeam          *string `json:"my_team"`
	Outcome         string  `json:"outcome"`
	PlayerCount     int     `json:"player_count"`
	StartedAt       string  `json:"started_at"`
	FinishedAt      string  `json:"finished_at"`
	DurationSeconds *int64  `json:"duration_seconds"`
}

// Stats summarizes the current user's finished games.
// completed_games only counts game_sessions.status = 'completed';
// aborted games are shown in history but never counted as completed.
type Stats struct {
	TotalGames     int64 `json:"total_games"`
	CompletedGames int64 `json:"completed_games"`
	Wins           int64 `json:"wins"`
	Losses         int64 `json:"losses"`
	Draws          int64 `json:"draws"`
}

// DetailResponse is the payload of GET /api/v1/me/history/{game_id}.
type DetailResponse struct {
	GameID          string         `json:"game_id"`
	RoomID          string         `json:"room_id"`
	GameType        string         `json:"game_type"`
	GameStatus      string         `json:"game_status"`
	ScriptID        string         `json:"script_id"`
	ScriptTitle     string         `json:"script_title"`
	ScriptVersionID string         `json:"script_version_id"`
	ResultID        string         `json:"result_id"`
	ResultCode      string         `json:"result_code"`
	WinnerTeam      string         `json:"winner_team"`
	Summary         map[string]any `json:"summary"`
	MyPlayerID      string         `json:"my_player_id"`
	MyRole          *RoleIdentity  `json:"my_role"`
	Players         []PlayerView   `json:"players"`
	StartedAt       string         `json:"started_at"`
	FinishedAt      string         `json:"finished_at"`
	SettledAt       string         `json:"settled_at"`
	DurationSeconds *int64         `json:"duration_seconds"`
	Outcome         string         `json:"outcome"`
}

// RoleIdentity is a settlement-safe role summary. Private script bodies,
// goals, clues and any D2-D4 context are intentionally not exposed here.
type RoleIdentity struct {
	CharacterID string `json:"character_id"`
	RoleName    string `json:"role_name"`
	FactionKey  string `json:"faction_key"`
}

// PlayerView describes one participant of a historical game.
type PlayerView struct {
	PlayerID    string        `json:"player_id"`
	DisplayName string        `json:"display_name"`
	SeatNo      int           `json:"seat_no"`
	Status      string        `json:"status"`
	Role        *RoleIdentity `json:"role"`
}

type repository interface {
	ListGameHistoryByUser(
		ctx context.Context,
		params sqlc.ListGameHistoryByUserParams,
	) ([]sqlc.ListGameHistoryByUserRow, error)
	CountGameHistoryByUser(ctx context.Context, userID sql.NullString) (int64, error)
	SummarizeGameHistoryByUser(
		ctx context.Context,
		userID sql.NullString,
	) ([]sqlc.SummarizeGameHistoryByUserRow, error)
	GetGameSession(ctx context.Context, id string) (sqlc.GameSession, error)
	GetGamePlayerByUser(
		ctx context.Context,
		params sqlc.GetGamePlayerByUserParams,
	) (sqlc.GamePlayer, error)
	GetGameResultBySession(ctx context.Context, gameSessionID string) (sqlc.GameResult, error)

	GetScriptInfoByVersionID(ctx context.Context, id string) (sqlc.GetScriptInfoByVersionIDRow, error)
	ListGamePlayers(ctx context.Context, gameSessionID string) ([]sqlc.GamePlayer, error)
	ListGameRoles(ctx context.Context, gameSessionID string) ([]sqlc.GameRole, error)
	GetSecretPayload(ctx context.Context, id string) (sqlc.SecretPayload, error)
}
