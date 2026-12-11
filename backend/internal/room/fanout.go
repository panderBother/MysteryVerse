package room

import (
	"context"
	"encoding/json"
	"time"
)

// FanoutPublisher receives committed, room-visible room projections after the
// authoritative transaction has committed. Implementations map these views to
// the realtime transport; the Room Runtime keeps MySQL as the only authority
// for room state, sequences and chat messages.
type FanoutPublisher interface {
	// PublishRoomEvent sends one committed room event projection to the
	// room stream. Delivery is best-effort and at-least-once; clients
	// recover with snapshots and REST compensation.
	PublishRoomEvent(ctx context.Context, event RoomEventView) error

	// PublishRoomChat sends one committed waiting-room chat message to the
	// room_chat stream. The room ID is passed explicitly because MessageView
	// is the shared REST DTO and intentionally does not expose it.
	PublishRoomChat(ctx context.Context, roomID string, message MessageView) error
}

// SetFanoutPublisher is called by process wiring. A nil publisher leaves REST
// polling and snapshot compensation as the only update path.
func (s *Service) SetFanoutPublisher(publisher FanoutPublisher) {
	s.fanout = publisher
}

// publishRoomEvents is called only after the enclosing transaction commits.
// A fanout failure must never fail the authoritative operation or roll back
// room state; clients compensate via the room snapshot and REST event log.
func (s *Service) publishRoomEvents(
	ctx context.Context,
	events ...RoomEventView,
) {
	if s == nil || s.fanout == nil {
		return
	}
	for _, event := range events {
		_ = s.fanout.PublishRoomEvent(ctx, event)
	}
}

// publishRoomChat mirrors publishRoomEvents for waiting-room chat. Replayed
// idempotent sends must not publish twice and are filtered by the caller.
func (s *Service) publishRoomChat(
	ctx context.Context,
	roomID string,
	message MessageView,
) {
	if s == nil || s.fanout == nil {
		return
	}
	_ = s.fanout.PublishRoomChat(ctx, roomID, message)
}

func roomEventView(
	roomID string,
	eventID string,
	eventType string,
	seq uint64,
	actorUserID string,
	timestamp time.Time,
	payload []byte,
) RoomEventView {
	var actorType *string
	var actorID *string
	if actorUserID != "" {
		value := "user"
		actorType = &value
		actorID = &actorUserID
	}
	return RoomEventView{
		EventID:       eventID,
		EventType:     eventType,
		Stream:        "room",
		StreamID:      roomID,
		Seq:           seq,
		SchemaVersion: 1,
		ActorType:     actorType,
		ActorID:       actorID,
		Timestamp:     timestamp,
		Payload:       append(json.RawMessage(nil), payload...),
	}
}
