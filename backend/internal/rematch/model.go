package rematch

import (
	"context"

	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

type ParticipantCandidate struct {
	PlayerID        string `json:"player_id"`
	UserID          string `json:"user_id"`
	DisplayName     string `json:"display_name"`
	PreviousStatus  string `json:"previous_status"`
	CandidateStatus string `json:"candidate_status"`
}

type Result struct {
	SourceGameID          string                 `json:"source_game_id"`
	Room                  room.RoomView          `json:"room"`
	Host                  room.MemberView        `json:"host"`
	ParticipantCandidates []ParticipantCandidate `json:"participant_candidates"`
	RoomEventSeq          uint64                 `json:"room_event_seq"`
	Replay                bool                   `json:"replay"`
}

type gameRepository interface {
	GetGameSession(ctx context.Context, id string) (sqlc.GameSession, error)
	GetGamePlayerByUser(
		ctx context.Context,
		params sqlc.GetGamePlayerByUserParams,
	) (sqlc.GamePlayer, error)
	GetGameResultBySession(ctx context.Context, gameSessionID string) (sqlc.GameResult, error)
	GetGameRoom(ctx context.Context, id string) (sqlc.GameRoom, error)
	ListGamePlayers(ctx context.Context, gameSessionID string) ([]sqlc.GamePlayer, error)
}

type roomCreator interface {
	CreateRematch(
		ctx context.Context,
		actorUserID string,
		input room.CreateInput,
		idempotencyKey string,
		sourceGameID string,
	) (room.CreateResult, error)
}
