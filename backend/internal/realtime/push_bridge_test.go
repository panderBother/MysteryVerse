package realtime

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

func newPushBridgeTestServer(
	t *testing.T,
) (*WebSocketServer, *redis.Client, *TicketService, *httptest.Server) {
	t.Helper()
	client, _ := newTicketTestRedis(t)
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection(), page: runtime.EventPage{CurrentSeq: 7, StateVersion: 2}}
	store := NewTicketStore(client)
	service := NewTicketService(
		rooms,
		games,
		&fakeGameRoomSource{roomID: ticketRoomID},
		store,
		nil,
		"ws://127.0.0.1:8081/ws/v1",
	)
	registry := NewConnectionRegistry()
	bridge := NewPushBridge(client, registry)
	server := NewWebSocketServer(
		store,
		NewGameSnapshotProvider(games),
		NewRoomSnapshotProvider(rooms),
		registry,
		bridge,
		nil,
		nil,
	)
	apiServer := httptest.NewServer(server)
	t.Cleanup(func() {
		apiServer.Close()
		_ = bridge.Close()
	})
	return server, client, service, apiServer
}

func subscribeAndWait(t *testing.T, conn *websocket.Conn, event string, payload map[string]any) contracts.WebSocketEnvelope {
	t.Helper()
	request := map[string]any{
		"event_type":     event,
		"schema_version": 1,
		"payload":        payload,
	}
	if err := conn.WriteJSON(request); err != nil {
		t.Fatalf("WriteJSON(%s) error = %v", event, err)
	}
	return readEnvelope(t, conn)
}

func TestPushBridgeDeliversAuthorizedSubscriptions(t *testing.T) {
	server, client, ticketService, apiServer := newPushBridgeTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.bridge.Run(ctx)

	issue, err := ticketService.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		GameID:          ticketGameID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+issue.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn) // server.ready

	roomSnapshot := subscribeAndWait(t, conn, "room.subscribe", map[string]any{
		"room_id":          ticketRoomID,
		"last_room_seq":    0,
		"protocol_version": ProtocolVersion,
	})
	if roomSnapshot.EventType != "room.snapshot" {
		t.Fatalf("room snapshot = %#v", roomSnapshot)
	}

	gameSnapshot := subscribeAndWait(t, conn, "game.subscribe", map[string]any{
		"game_id":            ticketGameID,
		"last_game_seq":      0,
		"last_state_version": 0,
		"protocol_version":   ProtocolVersion,
	})
	if gameSnapshot.EventType != "game.snapshot" {
		t.Fatalf("game snapshot = %#v", gameSnapshot)
	}

	heartbeat := subscribeAndWait(t, conn, "heartbeat.ping", nil)
	if heartbeat.EventType != "heartbeat.pong" || heartbeat.Stream != contracts.WebSocketStreamSystem {
		t.Fatalf("heartbeat = %#v", heartbeat)
	}
	payload, ok := heartbeat.Payload.(map[string]any)
	if !ok {
		t.Fatalf("heartbeat payload = %#v", heartbeat.Payload)
	}
	if payload["room_seq"] != float64(0) || payload["game_seq"] != float64(7) {
		t.Fatalf("heartbeat sequences = %#v", payload)
	}

	resync := subscribeAndWait(t, conn, "resync.request", map[string]any{
		"game_id":            ticketGameID,
		"last_game_seq":      3,
		"last_state_version": 1,
		"reason":             "game_seq_gap",
	})
	if resync.EventType != "game.snapshot" || string(resync.StreamID) != ticketGameID {
		t.Fatalf("resync snapshot = %#v", resync)
	}
	resyncPayload, ok := resync.Payload.(map[string]any)
	if !ok {
		t.Fatalf("resync payload = %#v", resync.Payload)
	}
	if resyncPayload["current_seq"] != float64(7) || resyncPayload["state_version"] != float64(2) {
		t.Fatalf("resync snapshot cursor = %#v", resyncPayload)
	}

	// Wait for the Redis subscription to become effective before publishing.
	time.Sleep(100 * time.Millisecond)
	fanout := NewRedisFanout(client)
	roomEvent := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(id.ULIDGenerator{}.New()),
		EventType:     "room.updated",
		Stream:        contracts.WebSocketStreamRoom,
		StreamID:      contracts.Ulid(ticketRoomID),
		Seq:           2,
		SchemaVersion: 1,
		Timestamp:     contracts.Timestamp(time.Now().UTC()),
		Payload:       map[string]any{"status": "running"},
	}
	if _, err = fanout.PublishEnvelope(ctx, roomEvent); err != nil {
		t.Fatalf("PublishEnvelope(room) error = %v", err)
	}

	gameEvent := runtime.EventView{
		EventID:       id.ULIDGenerator{}.New(),
		EventType:     "game.phase_changed",
		Stream:        "game",
		StreamID:      ticketGameID,
		Seq:           8,
		SchemaVersion: 1,
		GameID:        ticketGameID,
		Timestamp:     time.Now().UTC(),
		Payload:       map[string]any{"phase": "search"},
	}
	if err = fanout.PublishGameEventForViewer(ctx, ticketUserID, gameEvent); err != nil {
		t.Fatalf("PublishGameEventForViewer() error = %v", err)
	}

	pushed := readEnvelope(t, conn)
	if pushed.EventType != "room.updated" || string(pushed.StreamID) != ticketRoomID {
		t.Fatalf("first push = %#v", pushed)
	}
	pushed = readEnvelope(t, conn)
	if pushed.EventType != "game.phase_changed" || string(pushed.StreamID) != ticketGameID || pushed.GameID == nil || string(*pushed.GameID) != ticketGameID {
		t.Fatalf("game push = %#v", pushed)
	}

	// A viewer-directed game event for another user must never reach this
	// connection, even though it subscribed to the same game stream.
	foreignEvent := gameEvent
	foreignEvent.EventID = id.ULIDGenerator{}.New()
	foreignEvent.Payload = map[string]any{"role": "private"}
	if err = fanout.PublishGameEventForViewer(ctx, id.ULIDGenerator{}.New(), foreignEvent); err != nil {
		t.Fatalf("PublishGameEventForViewer(foreign) error = %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("connection received an unauthorized viewer push")
	} else if !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		// Expected read deadline timeout or connection close; both are fine.
	}
}
