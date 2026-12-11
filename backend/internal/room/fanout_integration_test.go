package room

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
)

type fakeFanoutPublisher struct {
	mu     sync.Mutex
	events []RoomEventView
	rooms  []string
	chats  []MessageView
}

func (f *fakeFanoutPublisher) PublishRoomEvent(
	_ context.Context,
	event RoomEventView,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
	return nil
}

func (f *fakeFanoutPublisher) PublishRoomChat(
	_ context.Context,
	roomID string,
	message MessageView,
) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rooms = append(f.rooms, roomID)
	f.chats = append(f.chats, message)
	return nil
}

func (f *fakeFanoutPublisher) snapshot() ([]RoomEventView, []string, []MessageView) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]RoomEventView{}, f.events...), append([]string{}, f.rooms...), append([]MessageView{}, f.chats...)
}

func TestRoomEventViewProjection(t *testing.T) {
	timestamp := time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC)
	raw, err := json.Marshal(map[string]any{"schema_version": "1.0.0"})
	if err != nil {
		t.Fatalf("marshal payload error = %v", err)
	}
	roomID := integrationRoomID()
	view := roomEventView(
		roomID,
		integrationRoomID(),
		"room.member_ready",
		7,
		integrationRoomID(),
		timestamp,
		raw,
	)
	if view.Stream != "room" || view.StreamID != roomID || view.Seq != 7 ||
		view.SchemaVersion != 1 || view.ActorType == nil || *view.ActorType != "user" ||
		view.ActorID == nil || !view.Timestamp.Equal(timestamp) ||
		string(view.Payload) != string(raw) {
		t.Fatalf("roomEventView() = %#v", view)
	}

	anonymous := roomEventView(roomID, integrationRoomID(), "room.closed", 2, "", timestamp, raw)
	if anonymous.ActorType != nil || anonymous.ActorID != nil {
		t.Fatalf("anonymous actor view = %#v", anonymous)
	}
}

func TestRoomFanoutPublishesAfterCommit(t *testing.T) {
	repo, db := openRoomIntegrationRepository(t)
	service := NewService(repo, roomTestConfig(time.Hour), ratelimit.NewInMemory())
	publisher := &fakeFanoutPublisher{}
	service.SetFanoutPublisher(publisher)
	service.now = func() time.Time { return time.Now().UTC() }
	ctx := context.Background()

	hostID := integrationRoomID()
	seedRoomUser(t, db, hostID, "FanoutHost")
	t.Cleanup(func() { cleanupRoomUsers(t, db, []string{hostID}) })
	scriptID, versionID := seedPlayableScript(t, db, hostID)
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM script_versions WHERE id = ?", versionID)
		deleteRows(t, db, "DELETE FROM scripts WHERE id = ?", scriptID)
	})

	var roomIDs []string
	t.Cleanup(func() { cleanupRooms(t, db, roomIDs) })

	// A failed create must not publish anything.
	_, err := service.Create(ctx, hostID, CreateInput{
		ScriptVersionID:  versionID,
		GameType:         "script_murder",
		Title:            "Fanout Invalid",
		Visibility:       "public",
		Capacity:         Capacity{Min: 2, Max: 1},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, integrationKey())
	if err == nil {
		t.Fatal("Create(invalid capacity) error = nil")
	}
	if events, _, chats := publisher.snapshot(); len(events) != 0 || len(chats) != 0 {
		t.Fatalf("failed create published events=%d chats=%d", len(events), len(chats))
	}

	created, err := service.Create(ctx, hostID, CreateInput{
		ScriptVersionID:  versionID,
		GameType:         "script_murder",
		Title:            "Fanout Room",
		Visibility:       "public",
		Capacity:         Capacity{Min: 1, Max: 4},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, integrationKey())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	roomID := created.Room.ID
	roomIDs = append(roomIDs, roomID)

	events, _, chats := publisher.snapshot()
	if len(events) != 1 || events[0].EventType != "room.created" ||
		events[0].Seq != 1 || events[0].StreamID != roomID {
		t.Fatalf("create events = %#v", events)
	}
	if len(chats) != 0 {
		t.Fatalf("create chats = %#v", chats)
	}

	if _, err := service.Ready(ctx, hostID, roomID, ReadyInput{
		Ready:                true,
		ExpectedRoomEventSeq: created.RoomEventSeq,
	}, integrationKey()); err != nil {
		t.Fatalf("Ready() error = %v", err)
	}
	events, _, _ = publisher.snapshot()
	if len(events) != 2 || events[1].EventType != "room.member_ready" || events[1].Seq != 2 {
		t.Fatalf("ready events = %#v", events)
	}

	clientMessageID := integrationRoomID()
	message, err := service.SendMessage(ctx, hostID, roomID, SendMessageInput{
		ClientMessageID: clientMessageID,
		Text:            "fanout hello",
	}, fmt.Sprintf("idem-%s", clientMessageID))
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	_, chatRooms, chats := publisher.snapshot()
	if len(chats) != 1 || len(chatRooms) != 1 || chatRooms[0] != roomID ||
		chats[0].MessageID != message.Message.MessageID || chats[0].ChatSeq != 1 {
		t.Fatalf("chat publications = rooms %#v messages %#v", chatRooms, chats)
	}

	replay, err := service.SendMessage(ctx, hostID, roomID, SendMessageInput{
		ClientMessageID: clientMessageID,
		Text:            "fanout hello",
	}, fmt.Sprintf("idem-%s", clientMessageID))
	if err != nil || !replay.Replay {
		t.Fatalf("SendMessage(replay) = %#v, %v", replay, err)
	}
	if _, _, chats = publisher.snapshot(); len(chats) != 1 {
		t.Fatalf("replay republished chat = %#v", chats)
	}
}
