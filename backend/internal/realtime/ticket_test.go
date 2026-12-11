package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	sqlc "github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

var (
	ticketUserID = id.ULIDGenerator{}.New()
	ticketRoomID = id.ULIDGenerator{}.New()
	ticketGameID = id.ULIDGenerator{}.New()
	otherGameID  = id.ULIDGenerator{}.New()
)

type fakeGameRoomSource struct {
	roomID string
	err    error
}

func (f *fakeGameRoomSource) GameRoomID(context.Context, string) (string, error) {
	return f.roomID, f.err
}

type fakeRoomTicketSource struct {
	projection room.Projection
	err        error
	actor      string
	roomID     string
	eventSeq   uint64
	events     []room.RoomEventView
	messages   []room.MessageView
	messagesCall int
}

func (f *fakeRoomTicketSource) Projection(_ context.Context, actor string, roomID string) (room.Projection, error) {
	f.actor = actor
	f.roomID = roomID
	return f.projection, f.err
}

func (f *fakeRoomTicketSource) RoomEvents(
	_ context.Context,
	actor string,
	roomID string,
	afterSeq uint64,
	limit int,
) ([]room.RoomEventView, uint64, error) {
	f.actor, f.roomID = actor, roomID
	filtered := make([]room.RoomEventView, 0, len(f.events))
	current := afterSeq
	for _, event := range f.events {
		if event.Seq > afterSeq && uint64(len(filtered)) < uint64(limit) {
			filtered = append(filtered, event)
			current = event.Seq
		}
	}
	return filtered, current, nil
}

func (f *fakeRoomTicketSource) Messages(
	_ context.Context,
	actor string,
	roomID string,
	cursor *uint64,
	limit int,
) (room.MessagePage, error) {
	f.actor, f.roomID = actor, roomID
	f.messagesCall++
	items := make([]room.MessageView, 0, limit)
	start := 0
	if cursor != nil {
		for index, message := range f.messages {
			if message.ChatSeq < *cursor {
				start = index
				break
			}
		}
	}
	for _, message := range f.messages[start:] {
		if len(items) >= limit {
			break
		}
		items = append(items, message)
	}
	var nextCursor *uint64
	if start+len(items) < len(f.messages) {
		value := f.messages[start+len(items)-1].ChatSeq
		nextCursor = &value
	}
	return room.MessagePage{Items: items, NextCursor: nextCursor}, nil
}

type fakeTicketGameSource struct {
	projectionErr error
	projection    runtime.Projection
	page          runtime.EventPage
	actor         string
	gameID        string
	after         uint64
	limit         int
}

func (f *fakeTicketGameSource) Projection(_ context.Context, actor string, gameID string) (runtime.Projection, error) {
	f.actor, f.gameID = actor, gameID
	if f.projectionErr != nil {
		return runtime.Projection{}, f.projectionErr
	}
	return f.projection, nil
}

func (f *fakeTicketGameSource) Events(_ context.Context, actor string, gameID string, after uint64, limit int) (runtime.EventPage, error) {
	f.actor, f.gameID, f.after, f.limit = actor, gameID, after, limit
	return f.page, nil
}

func newTicketTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: mr.Addr()}))
	t.Cleanup(func() {
		_ = client.Close()
	})
	return client, mr
}

func validRoomProjection(userID string) room.Projection {
	return room.Projection{
		Room: room.RoomView{ID: ticketRoomID, Status: "waiting"},
		Members: []room.MemberView{
			{UserID: userID, MemberStatus: "ready"},
		},
	}
}

func validGameProjection() runtime.Projection {
	return runtime.Projection{
		GameID:       ticketGameID,
		Status:       "running",
		EventSeq:     7,
		StateVersion: 2,
	}
}

func newTicketService(t *testing.T, roomSource RoomTicketSource, gameSource GameSource) (*TicketService, *miniredis.Miniredis) {
	t.Helper()
	client, mr := newTicketTestRedis(t)
	store := NewTicketStore(client)
	return NewTicketService(roomSource, gameSource, &fakeGameRoomSource{roomID: ticketRoomID}, store, nil, "ws://127.0.0.1:8081/ws/v1"), mr
}

func TestTicketIssueBindsUserRoomGameAndHashesToken(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, mr := newTicketService(t, rooms, games)

	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		GameID:          ticketGameID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	if len(result.Ticket) < 32 || result.WsURL != "ws://127.0.0.1:8081/ws/v1" {
		t.Fatalf("Issue() = %#v", result)
	}
	if rooms.actor != ticketUserID || rooms.roomID != ticketRoomID || games.actor != ticketUserID || games.gameID != ticketGameID {
		t.Fatalf("authorization queries = rooms(%q,%q) games(%q,%q)", rooms.actor, rooms.roomID, games.actor, games.gameID)
	}
	for _, key := range mr.Keys() {
		if strings.Contains(key, result.Ticket) {
			t.Fatal("redis ticket key contains raw token")
		}
	}
}

func TestTicketIssueValidationAndAuthorization(t *testing.T) {
	cases := []struct {
		name     string
		userID   string
		input    TicketIssueInput
		rooms    *fakeRoomTicketSource
		games    *fakeTicketGameSource
		wantCode string
	}{
		{
			name:     "unsupported protocol",
			userID:   ticketUserID,
			input:    TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: "mvws.v0"},
			rooms:    &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)},
			games:    &fakeTicketGameSource{projection: validGameProjection()},
			wantCode: "PROTOCOL_UNSUPPORTED",
		},
		{
			name:     "closed room",
			userID:   ticketUserID,
			input:    TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion},
			rooms:    &fakeRoomTicketSource{projection: func() room.Projection { p := validRoomProjection(ticketUserID); p.Room.Status = "cancelled"; return p }()},
			games:    &fakeTicketGameSource{projection: validGameProjection()},
			wantCode: "ROOM_CLOSED",
		},
		{
			name:     "not room member",
			userID:   ticketUserID,
			input:    TicketIssueInput{RoomID: ticketRoomID, ProtocolVersion: ProtocolVersion},
			rooms:    &fakeRoomTicketSource{projection: validRoomProjection("01JFFFFFFFFFFFFFFFFFFFFFFF")},
			games:    &fakeTicketGameSource{projection: validGameProjection()},
			wantCode: "NOT_ROOM_MEMBER",
		},
		{
			name:     "game mismatch",
			userID:   ticketUserID,
			input:    TicketIssueInput{RoomID: ticketRoomID, GameID: otherGameID, ProtocolVersion: ProtocolVersion},
			rooms:    &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)},
			games:    &fakeTicketGameSource{projectionErr: apperror.New("GAME_NOT_FOUND", "The game does not exist.", false, nil)},
			wantCode: "GAME_NOT_FOUND",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newTicketService(t, tc.rooms, tc.games)
			_, err := service.Issue(context.Background(), tc.userID, tc.input)
			if !hasCode(err, tc.wantCode) {
				t.Fatalf("Issue() error = %v, want %s", err, tc.wantCode)
			}
		})
	}
}

type fakeGameSessionRepository struct {
	storage.Repository
	sessionErr error
}

func (r *fakeGameSessionRepository) GetGameSession(context.Context, string) (sqlc.GameSession, error) {
	return sqlc.GameSession{}, r.sessionErr
}

func TestMySQLGameRoomSourceErrors(t *testing.T) {
	source := NewMySQLGameRoomSource(&fakeGameSessionRepository{
		sessionErr: &database.Error{Code: database.CodeDeadlineExceeded},
	})
	_, err := source.GameRoomID(context.Background(), ticketGameID)
	if !hasCode(err, "DEPENDENCY_ERROR") {
		t.Fatalf("GameRoomID(error) error = %#v, want DEPENDENCY_ERROR", err)
	}

	source = NewMySQLGameRoomSource(&fakeGameSessionRepository{
		sessionErr: &database.Error{Code: database.CodeNotFound},
	})
	_, err = source.GameRoomID(context.Background(), ticketGameID)
	if !hasCode(err, "GAME_NOT_FOUND") {
		t.Fatalf("GameRoomID(not found) error = %#v, want GAME_NOT_FOUND", err)
	}
}

func TestTicketConsumeIsOneTime(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	ctx := context.Background()

	result, err := service.Issue(ctx, ticketUserID, TicketIssueInput{RoomID: ticketRoomID, GameID: ticketGameID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	store := service.store
	first, err := store.Consume(ctx, result.Ticket)
	if err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if first.UserID != ticketUserID || first.RoomID != ticketRoomID || first.GameID != ticketGameID {
		t.Fatalf("Consume() = %#v", first)
	}
	_, err = store.Consume(ctx, result.Ticket)
	if !hasCode(err, "TICKET_INVALID") {
		t.Fatalf("Consume(reused) error = %v", err)
	}
	_, err = store.Consume(ctx, strings.Repeat("x", 64))
	if !hasCode(err, "TICKET_INVALID") {
		t.Fatalf("Consume(invalid) error = %v", err)
	}
}

func newWebsocketURL(server *httptest.Server) string {
	return "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/v1"
}

func dialRealtime(t *testing.T, url string, header http.Header, subprotocols ...string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	dialer := websocket.Dialer{HandshakeTimeout: time.Second, Subprotocols: subprotocols}
	return dialer.Dial(url, header)
}

func readEnvelope(t *testing.T, conn *websocket.Conn) contracts.WebSocketEnvelope {
	t.Helper()
	var envelope contracts.WebSocketEnvelope
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if err := conn.ReadJSON(&envelope); err != nil {
		t.Fatalf("ReadJSON() error = %v", err)
	}
	return envelope
}

func TestWebSocketHandshakeAuthorizationAndGameSnapshot(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection(), page: runtime.EventPage{CurrentSeq: 7, StateVersion: 2}}
	service, _ := newTicketService(t, rooms, games)
	ctx := context.Background()
	result, err := service.Issue(ctx, ticketUserID, TicketIssueInput{RoomID: ticketRoomID, GameID: ticketGameID, ProtocolVersion: ProtocolVersion})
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

	ready := readEnvelope(t, conn)
	if ready.EventType != "server.ready" {
		t.Fatalf("ready event = %#v", ready)
	}

	request := map[string]any{
		"event_type":     "game.subscribe",
		"request_id":     "01JGGGGGGGGGGGGGGGGGGGGGGG",
		"schema_version": 1,
		"payload": map[string]any{
			"game_id":            ticketGameID,
			"last_game_seq":      0,
			"last_state_version": 0,
			"protocol_version":   ProtocolVersion,
		},
	}
	conn.SetWriteDeadline(time.Now().Add(time.Second))
	if err := conn.WriteJSON(request); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	envelope := readEnvelope(t, conn)
	if envelope.EventType != "game.snapshot" || envelope.GameID == nil || string(*envelope.GameID) != ticketGameID {
		t.Fatalf("snapshot envelope = %#v", envelope)
	}
	raw, err := json.Marshal(envelope.Payload)
	if err != nil {
		t.Fatalf("marshal payload error = %v", err)
	}
	var snapshot GameSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot error = %v", err)
	}
	if snapshot.Projection.GameID != ticketGameID || snapshot.CurrentSeq != 7 || snapshot.StateVersion != 2 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	if games.actor != ticketUserID || games.gameID != ticketGameID || games.limit != 200 {
		t.Fatalf("runtime query = %#v", games)
	}
}

func TestWebSocketHandshakeFailures(t *testing.T) {
	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	service, _ := newTicketService(t, rooms, games)
	result, err := service.Issue(context.Background(), ticketUserID, TicketIssueInput{RoomID: ticketRoomID, GameID: ticketGameID, ProtocolVersion: ProtocolVersion})
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	wsServer := NewWebSocketServer(service.store, NewGameSnapshotProvider(games), NewRoomSnapshotProvider(rooms), NewConnectionRegistry(), nil, []string{"https://app.test"}, nil)
	apiServer := httptest.NewServer(wsServer)
	t.Cleanup(apiServer.Close)
	url := newWebsocketURL(apiServer)

	if _, _, err = dialRealtime(t, url, nil); err == nil {
		t.Fatal("Dial(without subprotocol) succeeded")
	}
	if _, _, err = dialRealtime(t, url, nil, ProtocolVersion); err == nil {
		t.Fatal("Dial(without ticket) succeeded")
	}
	if _, _, err = dialRealtime(t, url, nil, ProtocolVersion, ticketSubprotocolPrefix+"invalid-ticket"); err == nil {
		t.Fatal("Dial(invalid ticket) succeeded")
	}
	if _, _, err = dialRealtime(t, url, http.Header{"Origin": []string{"https://evil.test"}}, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket); err == nil {
		t.Fatal("Dil(illegal origin) succeeded")
	}
}

func TestWebSocketRejectsUnauthorizedGame(t *testing.T) {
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

	err = conn.WriteJSON(map[string]any{
		"event_type":     "game.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"game_id":          otherGameID,
			"protocol_version": ProtocolVersion,
		},
	})
	if err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	errorEnvelope := readEnvelope(t, conn)
	if errorEnvelope.EventType != "server.error" {
		t.Fatalf("error event = %#v", errorEnvelope)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("connection remained open after forbidden game")
	}
}

func TestWebSocketRejectsTicketWithoutGameBinding(t *testing.T) {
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
	err = conn.WriteJSON(map[string]any{
		"event_type":     "game.subscribe",
		"schema_version": 1,
		"payload": map[string]any{
			"game_id":          ticketGameID,
			"protocol_version": ProtocolVersion,
		},
	})
	if err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	if envelope := readEnvelope(t, conn); envelope.EventType != "server.error" {
		t.Fatalf("error event = %#v", envelope)
	}
}

func TestWebSocketRejectsMalformedMessage(t *testing.T) {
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
	if err := conn.WriteMessage(websocket.TextMessage, []byte("{bad")); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	_, _, err = conn.ReadMessage()
	if err == nil {
		t.Fatal("connection remained open after malformed message")
	}
}

func TestWebSocketTicketReuse(t *testing.T) {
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
	url := newWebsocketURL(apiServer)

	first, _, err := dialRealtime(t, url, nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket)
	if err != nil {
		t.Fatalf("first Dial() error = %v", err)
	}
	_ = readEnvelope(t, first)
	_ = first.Close()

	if _, _, err = dialRealtime(t, url, nil, ProtocolVersion, ticketSubprotocolPrefix+result.Ticket); err == nil {
		t.Fatal("reused ticket handshake succeeded")
	}
}

func TestTicketStoreDependency(t *testing.T) {
	store := NewTicketStore(nil)
	if _, err := store.Issue(context.Background(), TicketClaims{UserID: ticketUserID, RoomID: ticketRoomID, IssuedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute)}); !hasCode(err, "DEPENDENCY_ERROR") {
		t.Fatalf("Issue(nil) error = %v", err)
	}
	if _, err := store.Consume(context.Background(), strings.Repeat("x", 64)); !hasCode(err, "DEPENDENCY_ERROR") {
		t.Fatalf("Consume(nil) error = %v", err)
	}
}

func TestAppErrorTicketInvalid(t *testing.T) {
	err := apperror.New("TICKET_INVALID", "invalid", false, nil)
	if !hasCode(err, "TICKET_INVALID") {
		t.Fatal("TICKET_INVALID apperror unavailable")
	}
}
