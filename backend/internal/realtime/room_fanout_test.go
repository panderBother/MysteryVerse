package realtime

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
)

func TestRoomEventEnvelopeMapping(t *testing.T) {
	roomID := id.ULIDGenerator{}.New()
	eventID := id.ULIDGenerator{}.New()
	timestamp := time.Date(2026, 12, 10, 5, 30, 0, 0, time.UTC)
	envelope, err := RoomEventEnvelope(room.RoomEventView{
		EventID:       eventID,
		EventType:     "room.member_joined",
		Stream:        "room",
		StreamID:      roomID,
		Seq:           3,
		SchemaVersion: 1,
		ActorType:     nil,
		ActorID:       nil,
		Timestamp:     timestamp,
		Payload:       json.RawMessage(`{"schema_version":"1.0.0"}`),
	})
	if err != nil {
		t.Fatalf("RoomEventEnvelope() error = %v", err)
	}
	if envelope.EventID != contracts.EventID(eventID) ||
		envelope.EventType != "room.member_joined" ||
		envelope.Stream != contracts.WebSocketStreamRoom ||
		envelope.StreamID != contracts.Ulid(roomID) ||
		envelope.Seq != 3 || envelope.GameID != nil ||
		!time.Time(envelope.Timestamp).Equal(timestamp) {
		t.Fatalf("envelope = %#v", envelope)
	}

	if _, err = RoomEventEnvelope(room.RoomEventView{
		EventID: eventID, EventType: "room.member_joined", Stream: "room",
		StreamID: roomID, Seq: 3, SchemaVersion: 1, Timestamp: timestamp,
		Payload: json.RawMessage(`{}`),
	}); err != nil {
		t.Fatalf("RoomEventEnvelope(room) error = %v", err)
	}
	if _, err = RoomEventEnvelope(room.RoomEventView{
		EventID: eventID, EventType: "room.member_joined", Stream: "room_chat",
		StreamID: roomID, Seq: 3, SchemaVersion: 1, Timestamp: timestamp,
		Payload: json.RawMessage(`{}`),
	}); err == nil {
		t.Fatal("RoomEventEnvelope(room_chat stream) error = nil")
	}
}

func TestRoomChatEnvelopeMapping(t *testing.T) {
	roomID := id.ULIDGenerator{}.New()
	messageID := id.ULIDGenerator{}.New()
	eventID := id.ULIDGenerator{}.New()
	sentAt := time.Date(2026, 12, 10, 5, 31, 0, 0, time.UTC)
	envelope, err := RoomChatEnvelope(roomID, room.MessageView{
		MessageID:        messageID,
		EventID:          eventID,
		Sender:           room.SenderView{UserID: id.ULIDGenerator{}.New(), DisplayName: "Alice"},
		Text:             "hello",
		ChatSeq:          9,
		SentAt:           sentAt,
		ModerationStatus: "allowed",
	})
	if err != nil {
		t.Fatalf("RoomChatEnvelope() error = %v", err)
	}
	if envelope.EventType != "room.message_received" ||
		envelope.Stream != contracts.WebSocketStreamRoomChat ||
		envelope.StreamID != contracts.Ulid(roomID) || envelope.Seq != 9 ||
		envelope.GameID != nil || !time.Time(envelope.Timestamp).Equal(sentAt) {
		t.Fatalf("envelope = %#v", envelope)
	}
	payload, ok := envelope.Payload.(room.MessageView)
	if !ok || payload.MessageID != messageID {
		t.Fatalf("payload = %#v", envelope.Payload)
	}
}

func TestRoomFanoutAdapterPublishesSharedChannels(t *testing.T) {
	client, server := newTicketTestRedis(t)
	fanout := NewRedisFanout(client)
	adapter := NewRoomFanoutAdapter(fanout)
	if adapter == nil {
		t.Fatal("NewRoomFanoutAdapter() = nil")
	}
	ctx := context.Background()

	roomID := id.ULIDGenerator{}.New()
	eventID := id.ULIDGenerator{}.New()
	messageID := id.ULIDGenerator{}.New()
	chatEventID := id.ULIDGenerator{}.New()
	timestamp := time.Now().UTC().Round(time.Second)

	roomChannel, err := ChannelFor(contracts.WebSocketStreamRoom, roomID)
	if err != nil {
		t.Fatalf("ChannelFor(room) error = %v", err)
	}
	chatChannel, err := ChannelFor(contracts.WebSocketStreamRoomChat, roomID)
	if err != nil {
		t.Fatalf("ChannelFor(room_chat) error = %v", err)
	}
	roomSubscriber := goredis.NewClient(&goredis.Options{Addr: server.Addr()}).Subscribe(ctx, roomChannel)
	t.Cleanup(func() { _ = roomSubscriber.Close() })
	chatSubscriber := goredis.NewClient(&goredis.Options{Addr: server.Addr()}).Subscribe(ctx, chatChannel)
	t.Cleanup(func() { _ = chatSubscriber.Close() })
	for _, subscriber := range []*goredis.PubSub{roomSubscriber, chatSubscriber} {
		if _, err = subscriber.Receive(ctx); err != nil {
			t.Fatalf("subscribe confirmation error = %v", err)
		}
	}

	event := room.RoomEventView{
		EventID:       eventID,
		EventType:     "room.member_joined",
		Stream:        "room",
		StreamID:      roomID,
		Seq:           4,
		SchemaVersion: 1,
		Timestamp:     timestamp,
		Payload:       json.RawMessage(`{"schema_version":"1.0.0"}`),
	}
	if err = adapter.PublishRoomEvent(ctx, event); err != nil {
		t.Fatalf("PublishRoomEvent() error = %v", err)
	}
	message := roomMessage(messageID, chatEventID, 2)
	if err = adapter.PublishRoomChat(ctx, roomID, message); err != nil {
		t.Fatalf("PublishRoomChat() error = %v", err)
	}

	roomMessagePayload, err := roomSubscriber.Receive(ctx)
	if err != nil {
		t.Fatalf("receive room message error = %v", err)
	}
	chatMessagePayload, err := chatSubscriber.Receive(ctx)
	if err != nil {
		t.Fatalf("receive chat message error = %v", err)
	}
	roomEnvelope := readPublishedEnvelope(t, roomMessagePayload.(*goredis.Message).Payload)
	chatEnvelope := readPublishedEnvelope(t, chatMessagePayload.(*goredis.Message).Payload)
	if roomEnvelope.EventID != contracts.EventID(eventID) || roomEnvelope.Seq != 4 {
		t.Fatalf("room envelope = %#v", roomEnvelope)
	}
	if chatEnvelope.EventID != contracts.EventID(chatEventID) || chatEnvelope.Seq != 2 {
		t.Fatalf("chat envelope = %#v", chatEnvelope)
	}
}

func roomMessage(messageID, eventID string, chatSeq uint64) room.MessageView {
	return room.MessageView{
		MessageID:        messageID,
		EventID:          eventID,
		Sender:           room.SenderView{UserID: id.ULIDGenerator{}.New(), DisplayName: "Alice"},
		Text:             "hello",
		ChatSeq:          chatSeq,
		SentAt:           time.Now().UTC().Round(time.Second),
		ModerationStatus: "allowed",
	}
}

func readPublishedEnvelope(t *testing.T, payload string) contracts.WebSocketEnvelope {
	t.Helper()
	var envelope contracts.WebSocketEnvelope
	if err := json.Unmarshal([]byte(payload), &envelope); err != nil {
		t.Fatalf("decode envelope error = %v", err)
	}
	if err := validateEnvelope(envelope); err != nil {
		t.Fatalf("validate published envelope error = %v", err)
	}
	return envelope
}
