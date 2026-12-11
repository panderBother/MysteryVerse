package realtime

import (
	"context"
	"errors"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
)

// GameRoomSource prevents a ticket issued for room A from being used to
// subscribe to a game that belongs to room B.
type GameRoomSource interface {
	GameRoomID(ctx context.Context, gameID string) (string, error)
}

type MySQLGameRoomSource struct {
	repository storage.Repository
}

func NewMySQLGameRoomSource(repository storage.Repository) *MySQLGameRoomSource {
	return &MySQLGameRoomSource{repository: repository}
}

func (s *MySQLGameRoomSource) GameRoomID(ctx context.Context, gameID string) (string, error) {
	session, err := s.repository.GetGameSession(ctx, gameID)
	if err != nil {
		var dbErr *database.Error
		if errors.As(err, &dbErr) && dbErr.Code == database.CodeNotFound {
			return "", apperror.New("GAME_NOT_FOUND", "The game does not exist.", false, nil)
		}
		return "", dependencyError("The game lookup failed.")
	}
	return session.RoomID, nil
}
