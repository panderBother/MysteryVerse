package realtime

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/gorilla/websocket"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	goredis "github.com/redis/go-redis/v9"
)

func TestWebSocketRoomSnapshotSubscription(t *testing.T) {
	projection := validRoomProjection(ticketUserID)
	projection.RoomEventSeq = 5
	events := []room.RoomEventView{
		{
			EventID:       id.ULIDGenerator{}.New(),
			EventType:     "room.member_joined",
			Stream:        "room",
			StreamID:      ticketRoomID,
			Seq:           5,
			SchemaVersion: 1,
			Timestamp:     time.Now().UTC(),
			Payload:       json.RawMessage(`{"member_count":2}`),
		},
	}
	rooms := &fakeRoomTicketSource{projection: projection, eventSeq: 5, events: events}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, []string{"https://app.test"}, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "room.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"room_id":          ticketRoomID,
			"last_room_seq":    3,
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	envelope := readEnvelope(t, conn)
	if envelope.EventType != "room.snapshot" ||
		envelope.Stream != contracts.WebSocketStreamRoom ||
		string(envelope.StreamID) != ticketRoomID || envelope.Seq != 5 {
		t.Fatalf("snapshot envelope = %#v", envelope)
	}
	raw, err := json.Marshal(envelope.Payload)
	if err != nil {
		t.Fatalf("marshal payload error = %v", err)
	}
	var snapshot RoomSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot error = %v", err)
	}
	if snapshot.Projection.Room.ID != ticketRoomID || snapshot.CurrentSeq != 5 || snapshot.HasMore {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	if len(snapshot.Events) != 1 || snapshot.Events[0].Seq != 5 {
		t.Fatalf("snapshot events = %#v", snapshot.Events)
	}
	if rooms.actor != ticketUserID || rooms.roomID != ticketRoomID {
		t.Fatalf("room query identity = %#v", rooms)
	}
}

func TestWebSocketRoomChatSnapshotSubscription(t *testing.T) {
	rooms := &fakeRoomTicketSource{
		projection: validRoomProjection(ticketUserID),
		messages: []room.MessageView{
			{MessageID: "3", ChatSeq: 3, Text: "third"},
			{MessageID: "2", ChatSeq: 2, Text: "second"},
			{MessageID: "1", ChatSeq: 1, Text: "first"},
		},
	}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, nil, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "room_chat.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"room_id":          ticketRoomID,
			"last_chat_seq":    1,
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	envelope := readEnvelope(t, conn)
	if envelope.EventType != "room_chat.snapshot" ||
		envelope.Stream != contracts.WebSocketStreamRoomChat ||
		string(envelope.StreamID) != ticketRoomID || envelope.Seq != 3 {
		t.Fatalf("chat snapshot envelope = %#v", envelope)
	}
	raw, err := json.Marshal(envelope.Payload)
	if err != nil {
		t.Fatalf("marshal payload error = %v", err)
	}
	var snapshot RoomChatSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot error = %v", err)
	}
	if snapshot.CurrentChatSeq != 3 || snapshot.HasMore || len(snapshot.Messages) != 2 {
		t.Fatalf("chat snapshot = %#v", snapshot)
	}
	if snapshot.Messages[0].ChatSeq != 2 || snapshot.Messages[1].ChatSeq != 3 {
		t.Fatalf("chat order = %#v", snapshot.Messages)
	}
}

func TestWebSocketRejectsUnauthorizedRoom(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	otherRoomID := id.ULIDGenerator{}.New()
	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, nil, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "room.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"room_id":          otherRoomID,
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	if envelope := readEnvelope(t, conn); envelope.EventType != "server.error" {
		t.Fatalf("error event = %#v", envelope)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("connection remained open after unauthorized room")
	}
}

func TestWebSocketRejectsUnsupportedStream(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, GameID: ticketGameID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, nil, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "system.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	if envelope := readEnvelope(t, conn); envelope.EventType != "server.error" {
		t.Fatalf("error event = %#v", envelope)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("connection remained open after unsupported stream")
	}
}

func TestWebSocketRoomChatSnapshotKeepsHeartbeatAlive(t *testing.T) {
	rooms := &fakeRoomTicketSource{
		projection: validRoomProjection(ticketUserID),
		messages: []room.MessageView{
			{MessageID: "1", ChatSeq: 1, Text: "first"},
		},
	}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, nil, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "room_chat.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"room_id":          ticketRoomID,
			"last_chat_seq":    0,
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	if envelope := readEnvelope(t, conn); envelope.EventType != "room_chat.snapshot" {
		t.Fatalf("snapshot event = %#v", envelope)
	}

	// The server auto-pongs client pings; after the pong is consumed the
	// connection must stay usable for another subscription.
	if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
		t.Fatalf("client ping error = %v", err)
	}
	if err := conn.WriteJSON(map[string]any{
		"event_type":     "room.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"room_id":          ticketRoomID,
			"last_room_seq":    0,
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() after ping error = %v", err)
	}
	if envelope := readEnvelope(t, conn); envelope.EventType != "room.snapshot" {
		t.Fatalf("snapshot after ping event = %#v", envelope)
	}
}
func TestWebSocketRoomSubscriptionTracksPresence(t *testing.T) {
	projection := validRoomProjection(ticketUserID)
	rooms := &fakeRoomTicketSource{projection: projection, eventSeq: 0}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	server := miniredis.RunT(t)
	redisClient := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: server.Addr()}))
	t.Cleanup(func() { _ = redisClient.Close() })
	presence := NewRoomPresence(redisClient)

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, []string{"https://app.test"}, nil)
	wsServer.SetRoomPresence(presence)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "room.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"room_id":          ticketRoomID,
			"last_room_seq":    0,
			"protocol_version": ProtocolVersion,
		},
	}); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	envelope := readEnvelope(t, conn)
	if envelope.EventType != "room.snapshot" {
		t.Fatalf("event type = %s, want room.snapshot", envelope.EventType)
	}
	raw, err := json.Marshal(envelope.Payload)
	if err != nil {
		t.Fatalf("marshal payload error = %v", err)
	}
	var snapshot RoomSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot error = %v", err)
	}
	if len(snapshot.OnlineUserIDs) != 1 || snapshot.OnlineUserIDs[0] != ticketUserID {
		t.Fatalf("online = %#v, want [%s]", snapshot.OnlineUserIDs, ticketUserID)
	}

	online, err := presence.Online(context.Background(), ticketRoomID)
	if err != nil || len(online) != 1 || online[0] != ticketUserID {
		t.Fatalf("presence online = %#v, %v", online, err)
	}

	// Closing the connection must remove the member immediately.
	if err := conn.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		online, err = presence.Online(context.Background(), ticketRoomID)
		if err != nil {
			t.Fatalf("Online() error = %v", err)
		}
		if len(online) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("presence not removed after disconnect: %#v", online)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
func TestWebSocketMessageAckIsIdempotentAndObservable(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, nil, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	firstEventID := id.ULIDGenerator{}.New()
	for range 2 {
		if err := conn.WriteJSON(map[string]any{
			"event_type":     "message.ack",
			"schema_version": 1,
			"payload": map[string]any{
				"event_id": firstEventID,
			},
		}); err != nil {
			t.Fatalf("ack write error = %v", err)
		}
	}
	secondEventID := id.ULIDGenerator{}.New()
	if err := conn.WriteJSON(map[string]any{
		"event_type":     "message.ack",
		"schema_version": 1,
		"payload": map[string]any{
			"event_id": secondEventID,
		},
	}); err != nil {
		t.Fatalf("second ack write error = %v", err)
	}

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "heartbeat.ping",
		"schema_version": 1,
		"payload":        map[string]any{},
	}); err != nil {
		t.Fatalf("heartbeat write error = %v", err)
	}
	envelope := readEnvelope(t, conn)
	if envelope.EventType != "heartbeat.pong" {
		t.Fatalf("pong event = %#v", envelope)
	}
	raw, err := json.Marshal(envelope.Payload)
	if err != nil {
		t.Fatalf("marshal pong payload error = %v", err)
	}
	var payload struct {
		MessageAckCount int `json:"message_ack_count"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal pong payload error = %v", err)
	}
	if payload.MessageAckCount != 2 {
		t.Fatalf("message_ack_count = %d, want 2", payload.MessageAckCount)
	}
}

func TestWebSocketMessageAckRejectsInvalidEventID(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, nil, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)

	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)

	if err := conn.WriteJSON(map[string]any{
		"event_type":     "message.ack",
		"schema_version": 1,
		"payload": map[string]any{
			"event_id": "not-a-ulid",
		},
	}); err != nil {
		t.Fatalf("ack write error = %v", err)
	}
	if envelope := readEnvelope(t, conn); envelope.EventType != "server.error" {
		t.Fatalf("error event = %#v", envelope)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("connection remained open after invalid message ack")
	}
}
