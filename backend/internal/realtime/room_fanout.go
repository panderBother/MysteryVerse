package realtime

import (
	"context"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
)

// RoomFanoutAdapter maps committed Room Runtime projections onto the frozen
// WebSocket envelope contract and publishes them to shared logical channels.
// The adapter performs no authorization: channel routing is internal and the
// WS server authorizes every subscription before delivering payloads.
type RoomFanoutAdapter struct {
	fanout *RedisFanout
}

func NewRoomFanoutAdapter(fanout *RedisFanout) *RoomFanoutAdapter {
	if fanout == nil {
		return nil
	}
	return &RoomFanoutAdapter{fanout: fanout}
}

func (a *RoomFanoutAdapter) PublishRoomEvent(
	ctx context.Context,
	event room.RoomEventView,
) error {
	if a == nil || a.fanout == nil {
		return nil
	}
	envelope, err := RoomEventEnvelope(event)
	if err != nil {
		return err
	}
	_, err = a.fanout.PublishEnvelope(ctx, envelope)
	return err
}

func (a *RoomFanoutAdapter) PublishRoomChat(
	ctx context.Context,
	roomID string,
	message room.MessageView,
) error {
	if a == nil || a.fanout == nil {
		return nil
	}
	envelope, err := RoomChatEnvelope(roomID, message)
	if err != nil {
		return err
	}
	_, err = a.fanout.PublishEnvelope(ctx, envelope)
	return err
}

// RoomEventEnvelope converts one room-visible committed event into the
// envelope contract. event_id and seq always come from MySQL.
func RoomEventEnvelope(event room.RoomEventView) (contracts.WebSocketEnvelope, error) {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(event.EventID),
		EventType:     event.EventType,
		Stream:        contracts.WebSocketStream(event.Stream),
		StreamID:      contracts.Ulid(event.StreamID),
		Seq:           int(event.Seq),
		SchemaVersion: event.SchemaVersion,
		Timestamp:     contracts.Timestamp(event.Timestamp),
		Payload:       event.Payload,
	}
	if err := validateEnvelope(envelope); err != nil {
		return contracts.WebSocketEnvelope{}, err
	}
	if envelope.Stream != contracts.WebSocketStreamRoom {
		return contracts.WebSocketEnvelope{}, invalidEnvelope("room event must use the room stream")
	}
	if string(envelope.StreamID) != event.StreamID {
		return contracts.WebSocketEnvelope{}, invalidEnvelope("room event stream_id mismatch")
	}
	return envelope, nil
}

// RoomChatEnvelope converts one committed waiting-room message into the
// room_chat envelope. The room ID is the stream_id and the message is the
// same room-visible payload used by the REST DTO.
func RoomChatEnvelope(
	roomID string,
	message room.MessageView,
) (contracts.WebSocketEnvelope, error) {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(message.EventID),
		EventType:     "room.message_received",
		Stream:        contracts.WebSocketStreamRoomChat,
		StreamID:      contracts.Ulid(roomID),
		Seq:           int(message.ChatSeq),
		SchemaVersion: 1,
		Timestamp:     contracts.Timestamp(message.SentAt),
		Payload:       message,
	}
	if err := validateEnvelope(envelope); err != nil {
		return contracts.WebSocketEnvelope{}, err
	}
	return envelope, nil
}
