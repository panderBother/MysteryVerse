package ai

import (
	"context"

	gameruntime "github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
)

// GameProjectionAdapter adapts the authoritative game runtime Projection to
// the minimal GameAccessProjection needed by the AI service. This keeps the
// AI package decoupled from the game package while still using the same
// authorization path.
type GameProjectionAdapter struct {
	runtime *gameruntime.Service
}

// NewGameProjectionAdapter creates the adapter.
func NewGameProjectionAdapter(runtime *gameruntime.Service) *GameProjectionAdapter {
	return &GameProjectionAdapter{runtime: runtime}
}

// Projection delegates to the game runtime and converts the result.
func (a *GameProjectionAdapter) Projection(
	ctx context.Context,
	actorUserID string,
	gameID string,
) (GameAccessProjection, error) {
	proj, err := a.runtime.Projection(ctx, actorUserID, gameID)
	if err != nil {
		return GameAccessProjection{}, err
	}
	return GameAccessProjection{
		GameID: proj.GameID,
		RoomID: proj.RoomID,
		Status: proj.Status,
		Phase:  proj.Phase.Key,
		Viewer: proj.Viewer.PlayerID,
	}, nil
}
