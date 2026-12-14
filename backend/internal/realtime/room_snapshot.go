package realtime

import (
	"context"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/room"
)

const (
	roomChatSnapshotMaxMessages = 300
	roomChatSnapshotPageSize    = 100
)

// RoomSnapshotSource is satisfied by the authoritative Go room runtime. Every
// call re-authorizes the viewer, so Redis or any other transport can never
// widen visibility beyond the ticket claims and MySQL-backed projection.
type RoomSnapshotSource interface {
	Projection(
		ctx context.Context,
		actorUserID string,
		roomID string,
	) (room.Projection, error)
	RoomEvents(
		ctx context.Context,
		actorUserID string,
		roomID string,
		afterSeq uint64,
		limit int,
	) ([]room.RoomEventView, uint64, error)
	Messages(
		ctx context.Context,
		actorUserID string,
		roomID string,
		cursor *uint64,
		limit int,
	) (room.MessagePage, error)
}

// RoomSnapshotProvider returns authorized room and room-chat snapshots. It
// does not cache private state and does not claim exactly-once delivery.
type RoomSnapshotProvider struct {
	source RoomSnapshotSource
	now    func() time.Time
}

type RoomSnapshot struct {
	Projection  room.Projection      `json:"projection"`
	Events      []room.RoomEventView `json:"events"`
	CurrentSeq  uint64               `json:"current_seq"`
	HasMore     bool                 `json:"has_more"`
	GeneratedAt time.Time            `json:"generated_at"`

	// OnlineUserIDs is a best-effort Redis presence listing. It is omitted
	// when presence is disabled or unavailable and never used for permission
	// decisions.
	OnlineUserIDs []string `json:"online_user_ids,omitempty"`
}

type RoomChatSnapshot struct {
	Messages       []room.MessageView `json:"messages"`
	CurrentChatSeq uint64             `json:"current_chat_seq"`
	HasMore        bool               `json:"has_more"`
	GeneratedAt    time.Time          `json:"generated_at"`
}

func NewRoomSnapshotProvider(source RoomSnapshotSource) *RoomSnapshotProvider {
	return &RoomSnapshotProvider{
		source: source,
		now:    time.Now,
	}
}

// Snapshot returns the authorized room projection plus the event delta after
// afterSeq. Events are bounded by the caller limit; has_more tells the client
// to keep pulling before it considers itself caught up.
func (p *RoomSnapshotProvider) Snapshot(
	ctx context.Context,
	actorUserID string,
	roomID string,
	afterSeq uint64,
	limit int,
) (RoomSnapshot, error) {
	if p == nil || p.source == nil {
		return RoomSnapshot{}, dependencyError("Room snapshot source is unavailable.")
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	projection, err := p.source.Projection(ctx, actorUserID, roomID)
	if err != nil {
		return RoomSnapshot{}, err
	}
	events, currentSeq, err := p.source.RoomEvents(ctx, actorUserID, roomID, afterSeq, limit)
	if err != nil {
		return RoomSnapshot{}, err
	}
	return RoomSnapshot{
		Projection:  projection,
		Events:      events,
		CurrentSeq:  currentSeq,
		HasMore:     currentSeq < projection.RoomEventSeq,
		GeneratedAt: p.now().UTC(),
	}, nil
}

// ChatSnapshot returns the latest messages after lastChatSeq in ascending
// chat_seq order. Chat history is capped per snapshot; has_more marks a
// truncated history so clients continue through the REST cursor API.
func (p *RoomSnapshotProvider) ChatSnapshot(
	ctx context.Context,
	actorUserID string,
	roomID string,
	lastChatSeq uint64,
) (RoomChatSnapshot, error) {
	if p == nil || p.source == nil {
		return RoomChatSnapshot{}, dependencyError("Room snapshot source is unavailable.")
	}

	// Pages arrive newest-first (descending chat_seq). Walk backwards from the
	// newest message until the requested boundary is covered, the history ends,
	// or the snapshot cap is reached.
	var collected []room.MessageView
	currentChatSeq := uint64(0)
	boundaryReached := false
	historyEnded := false
	cursor := (*uint64)(nil)
	for len(collected) < roomChatSnapshotMaxMessages && !boundaryReached && !historyEnded {
		page, err := p.source.Messages(ctx, actorUserID, roomID, cursor, roomChatSnapshotPageSize)
		if err != nil {
			return RoomChatSnapshot{}, err
		}
		if len(page.Items) == 0 {
			break
		}
		if currentChatSeq == 0 {
			currentChatSeq = page.Items[0].ChatSeq
		}
		for _, message := range page.Items {
			if message.ChatSeq <= lastChatSeq {
				boundaryReached = true
				break
			}
			collected = append(collected, message)
		}
		if boundaryReached || page.NextCursor == nil {
			historyEnded = boundaryReached || page.NextCursor == nil
			if boundaryReached {
				break
			}
		}
		cursor = page.NextCursor
	}

	// Messages were collected newest-first; subscriptions deliver them oldest
	// first so the client can append sequentially by chat_seq.
	messages := make([]room.MessageView, len(collected))
	for index, message := range collected {
		messages[len(collected)-1-index] = message
	}
	hasMore := !boundaryReached && len(collected) >= roomChatSnapshotMaxMessages
	return RoomChatSnapshot{
		Messages:       messages,
		CurrentChatSeq: currentChatSeq,
		HasMore:        hasMore,
		GeneratedAt:    p.now().UTC(),
	}, nil
}
