package realtime

import (
	"context"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
)

// GameSource is satisfied by the authoritative Go game runtime. Snapshot and
// delta are always rebuilt through its Viewer projection; Redis only carries
// the resulting bytes.
type GameSource interface {
	Projection(
		ctx context.Context,
		actorUserID string,
		gameID string,
	) (runtime.Projection, error)
	Events(
		ctx context.Context,
		actorUserID string,
		gameID string,
		afterSeq uint64,
		limit int,
	) (runtime.EventPage, error)
}

// GameSnapshotProvider returns an authorized projection and the authorized
// event delta after afterSeq. Caller identity is always passed to GameSource.
type GameSnapshotProvider struct {
	source GameSource
	now    func() time.Time
}

type GameSnapshot struct {
	Projection       runtime.Projection  `json:"projection"`
	Events           []runtime.EventView `json:"events"`
	CurrentSeq       uint64              `json:"current_seq"`
	StateVersion     uint64              `json:"state_version"`
	HasMore          bool                `json:"has_more"`
	RequiresSnapshot bool                `json:"requires_snapshot"`
	GeneratedAt      time.Time           `json:"generated_at"`
}

func NewGameSnapshotProvider(source GameSource) *GameSnapshotProvider {
	return &GameSnapshotProvider{
		source: source,
		now:    time.Now,
	}
}

// Snapshot enforces a coherent seq/state-version pair by re-reading when the
// authoritative game advances between Projection and Events. It does not
// claim exactly-once delivery and never caches private state.
func (p *GameSnapshotProvider) Snapshot(
	ctx context.Context,
	actorUserID string,
	gameID string,
	afterSeq uint64,
	limit int,
) (GameSnapshot, error) {
	if p == nil || p.source == nil {
		return GameSnapshot{}, dependencyError("Game snapshot source is unavailable.")
	}
	const attempts = 3
	var projection runtime.Projection
	var page runtime.EventPage
	for attempt := 0; attempt < attempts; attempt++ {
		var err error
		projection, err = p.source.Projection(ctx, actorUserID, gameID)
		if err != nil {
			return GameSnapshot{}, err
		}
		page, err = p.source.Events(ctx, actorUserID, gameID, afterSeq, limit)
		if err != nil {
			return GameSnapshot{}, err
		}
		if page.CurrentSeq == projection.EventSeq &&
			page.StateVersion == projection.StateVersion {
			return GameSnapshot{
				Projection:       projection,
				Events:           page.Events,
				CurrentSeq:       page.CurrentSeq,
				StateVersion:     page.StateVersion,
				HasMore:          page.HasMore,
				RequiresSnapshot: page.RequiresSnapshot,
				GeneratedAt:      p.now().UTC(),
			}, nil
		}
	}
	return GameSnapshot{}, dependencyError("The game changed while rebuilding the snapshot.")
}
