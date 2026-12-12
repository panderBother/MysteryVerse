package ports

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
)

// RoomEventView is the committed, room-visible projection used by both the
// Room Runtime and Game Runtime room state transitions.
type RoomEventView struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	Stream        string          `json:"stream"`
	StreamID      string          `json:"stream_id"`
	Seq           uint64          `json:"seq"`
	SchemaVersion int             `json:"schema_version"`
	ActorType     *string         `json:"actor_type"`
	ActorID       *string         `json:"actor_id"`
	Timestamp     time.Time       `json:"timestamp"`
	Payload       json.RawMessage `json:"payload"`
}

// RoomEventPublisher sends one committed room event to the non-authoritative
// realtime fanout. Delivery is best-effort and at-least-once.
type RoomEventPublisher interface {
	PublishRoomEvent(ctx context.Context, event RoomEventView) error
}
type RoomStartMember struct {
	RoomMemberID string
	UserID       string
	SeatNo       int
	DisplayName  string
}

type RoomStartSnapshot struct {
	RoomID          string
	HostUserID      string
	ScriptVersionID string
	GameType        string
	RuleTemplateID  *string
	CapacityMin     int
	CapacityMax     int
	ModeConfig      json.RawMessage
	RoomEventSeq    uint64
	Members         []RoomStartMember
}

type RoomGameLeaveResult struct {
	WasHost           bool
	NewHostUserID     *string
	ActiveMemberCount int
	RoomStatus        string
	RoomEventSeq      uint64
}

type RoomStartPort interface {
	LockForStart(
		ctx context.Context,
		repo storage.Repository,
		actorUserID string,
		roomID string,
		expectedRoomEventSeq uint64,
		now time.Time,
	) (RoomStartSnapshot, error)
	MarkStarted(
		ctx context.Context,
		repo storage.Repository,
		roomID string,
		gameID string,
		expectedRoomEventSeq uint64,
		now time.Time,
	) ([]RoomEventView, error)
	IsHost(
		ctx context.Context,
		repo storage.Repository,
		roomID string,
		userID string,
	) (bool, error)
	LeaveGame(
		ctx context.Context,
		repo storage.Repository,
		roomID string,
		userID string,
		now time.Time,
	) (RoomGameLeaveResult, []RoomEventView, error)
	MarkResultReady(
		ctx context.Context,
		repo storage.Repository,
		roomID string,
		gameID string,
		now time.Time,
	) ([]RoomEventView, error)
}
