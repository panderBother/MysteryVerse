package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

const (
	ticketSubprotocolPrefix = "mvws.ticket."

	// Realtime R4B keeps one ping per connection and treats a slow or dead
	// consumer as a disconnect. Pongs and incoming reads refresh the deadline.
	pingInterval    = 30 * time.Second
	pongTimeout     = 65 * time.Second
	writeTimeout    = 10 * time.Second
	maxMessageBytes = 64 * 1024
)

type WebSocketServer struct {
	tickets        *TicketStore
	snapshots      *GameSnapshotProvider
	rooms          *RoomSnapshotProvider
	registry       *ConnectionRegistry
	bridge         *PushBridge
	presence       *RoomPresence
	allowedOrigins []string
	ids            id.Generator
	now            func() time.Time
	logger         *slog.Logger
}

func NewWebSocketServer(
	tickets *TicketStore,
	snapshots *GameSnapshotProvider,
	rooms *RoomSnapshotProvider,
	registry *ConnectionRegistry,
	bridge *PushBridge,
	allowedOrigins []string,
	logger *slog.Logger,
) *WebSocketServer {
	if registry == nil {
		registry = NewConnectionRegistry()
	}
	return &WebSocketServer{
		tickets:        tickets,
		snapshots:      snapshots,
		rooms:          rooms,
		registry:       registry,
		bridge:         bridge,
		allowedOrigins: allowedOrigins,
		ids:            id.ULIDGenerator{},
		now:            time.Now,
		logger:         logger,
	}
}

// SetRoomPresence wires optional Redis presence tracking. Disabled presence
// leaves snapshots and REST compensation unchanged.
func (s *WebSocketServer) SetRoomPresence(presence *RoomPresence) {
	s.presence = presence
}

// connWriter serializes all frames for one connection. Gorilla permits only
// one concurrent writer; the heartbeat goroutine and the subscribe loop share
// this wrapper. A write failure (deadline exceeded or closed socket) closes
// the connection so a slow consumer cannot pin server resources.
type connWriter struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (w *connWriter) WriteJSON(value any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return w.conn.WriteJSON(value)
}

func (w *connWriter) WriteControl(messageType int, data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.conn.WriteControl(
		messageType,
		data,
		time.Now().Add(writeTimeout),
	)
}

type subscribeMessage struct {
	EventType     string          `json:"event_type"`
	RequestID     string          `json:"request_id,omitempty"`
	SchemaVersion int             `json:"schema_version"`
	Payload       json.RawMessage `json:"payload"`
}

type gameSubscribePayload struct {
	GameID           string `json:"game_id"`
	LastGameSeq      uint64 `json:"last_game_seq"`
	LastStateVersion uint64 `json:"last_state_version"`
	ProtocolVersion  string `json:"protocol_version"`
}

type roomSubscribePayload struct {
	RoomID          string `json:"room_id"`
	LastRoomSeq     uint64 `json:"last_room_seq"`
	ProtocolVersion string `json:"protocol_version"`
}

type roomChatSubscribePayload struct {
	RoomID          string `json:"room_id"`
	LastChatSeq     uint64 `json:"last_chat_seq"`
	ProtocolVersion string `json:"protocol_version"`
}

type messageAckPayload struct {
	EventID string `json:"event_id"`
}

type aiProgressSubscribePayload struct {
	AIJobID         string `json:"ai_job_id"`
	ProtocolVersion string `json:"protocol_version"`
}

type aiStreamSubscribePayload struct {
	GameID          string `json:"game_id"`
	AIRunID         string `json:"ai_run_id"`
	ProtocolVersion string `json:"protocol_version"`
}

type aiSnapshotPayload struct {
	CurrentSeq int  `json:"current_seq"`
	HasMore    bool `json:"has_more"`
}

type heartbeatPingPayload struct {
	ClientTime string `json:"client_time,omitempty"`
}

type resyncRequestPayload struct {
	RoomID           string `json:"room_id,omitempty"`
	GameID           string `json:"game_id,omitempty"`
	LastRoomSeq      uint64 `json:"last_room_seq,omitempty"`
	LastRoomChatSeq  uint64 `json:"last_room_chat_seq,omitempty"`
	LastGameSeq      uint64 `json:"last_game_seq,omitempty"`
	LastStateVersion uint64 `json:"last_state_version,omitempty"`
	Reason           string `json:"reason,omitempty"`
}

func (s *WebSocketServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws/v1" {
		http.NotFound(w, r)
		return
	}
	if err := s.checkOrigin(r); err != nil {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	protocols := websocket.Subprotocols(r)
	if !containsProtocol(protocols, ProtocolVersion) {
		http.Error(w, "mvws.v1 subprotocol is required", http.StatusBadRequest)
		return
	}
	token, err := ticketFromSubprotocols(protocols)
	if err != nil {
		http.Error(w, "ticket is required", http.StatusUnauthorized)
		return
	}
	claims, err := s.tickets.Consume(r.Context(), token)
	if err != nil {
		http.Error(w, "ticket is invalid", http.StatusUnauthorized)
		return
	}

	// We have already applied the configured origin allowlist above. Gorilla's
	// default same-host check would otherwise reject the approved Web origin.
	upgrader := websocket.Upgrader{
		Subprotocols:    []string{ProtocolVersion},
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin:     func(*http.Request) bool { return true },
	}
	connectionID := s.ids.New()
	conn, err := upgrader.Upgrade(w, r, http.Header{
		"X-Mv-Connection-Id": []string{connectionID},
	})
	if err != nil {
		if s.logger != nil {
			s.logger.Debug("websocket upgrade failed", "error", err)
		}
		return
	}
	defer conn.Close()

	conn.SetReadLimit(maxMessageBytes)
	writer := &connWriter{conn: conn}
	state := s.registry.Register(connectionID, claims, writer)
	subscribeSystemControl(context.Background(), s.bridge, claims.UserID)
	defer func() {
		for _, channel := range state.channels() {
			s.bridge.Unsubscribe(context.Background(), channel)
		}
		s.leavePresence(context.Background(), state)
		s.registry.Unregister(connectionID)
		_ = conn.Close()
	}()

	// Heartbeat: the server pings and closes the connection when the client
	// stops answering. Incoming reads and pongs refresh the read deadline.
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongTimeout))
	})
	stopHeartbeat := make(chan struct{})
	defer close(stopHeartbeat)
	go s.runHeartbeat(writer, stopHeartbeat)

	if err := s.writeReady(writer, connectionID); err != nil {
		return
	}

	for {
		input, err := s.readSubscribe(conn)
		if err != nil {
			return
		}
		done, err := s.handleSubscribe(r.Context(), writer, connectionID, claims, state, input)
		if err != nil {
			_ = s.failConnection(writer, connectionID, err)
			return
		}
		if done {
			return
		}
	}
}

// handleSubscribe validates one subscription request and writes the matching
// snapshot. done reports that the connection must be closed after a failure
// reply was already sent.
func (s *WebSocketServer) handleSubscribe(
	ctx context.Context,
	writer *connWriter,
	connectionID string,
	claims TicketClaims,
	state *connectionState,
	input subscribeMessage,
) (bool, error) {
	switch input.EventType {
	case "room.subscribe":
		var payload roomSubscribePayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if err := validateRoomSubscribe(input, payload); err != nil {
			return false, err
		}
		if claims.RoomID == "" || payload.RoomID != claims.RoomID {
			return false, apperror.New("FORBIDDEN_VIEW", "The room is not authorized for this ticket.", false, nil)
		}
		snapshot, err := s.rooms.Snapshot(ctx, claims.UserID, payload.RoomID, payload.LastRoomSeq, 200)
		if err != nil {
			return false, err
		}
		state.TrackRoomSeq(snapshot.CurrentSeq)
		s.applyRoomPresence(ctx, &snapshot, payload.RoomID, claims.UserID)
		if err := s.writeRoomSnapshot(writer, connectionID, payload.RoomID, snapshot); err != nil {
			return false, err
		}
		state.Subscribe(contracts.WebSocketStreamRoom, payload.RoomID)
		if s.bridge != nil {
			channel, _ := ChannelFor(contracts.WebSocketStreamRoom, payload.RoomID)
			if channel != "" {
				_ = s.bridge.Subscribe(ctx, channel)
			}
		}
		if err := s.presence.Join(ctx, payload.RoomID, claims.UserID); err != nil && s.logger != nil {
			s.logger.Warn("room presence join failed", "room_id", payload.RoomID, "error", err)
		}
		return false, nil
	case "room_chat.subscribe":
		var payload roomChatSubscribePayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if err := validateRoomChatSubscribe(input, payload); err != nil {
			return false, err
		}
		if claims.RoomID == "" || payload.RoomID != claims.RoomID {
			return false, apperror.New("FORBIDDEN_VIEW", "The room is not authorized for this ticket.", false, nil)
		}
		snapshot, err := s.rooms.ChatSnapshot(ctx, claims.UserID, payload.RoomID, payload.LastChatSeq)
		if err != nil {
			return false, err
		}
		if err := s.writeRoomChatSnapshot(writer, connectionID, payload.RoomID, snapshot); err != nil {
			return false, err
		}
		state.Subscribe(contracts.WebSocketStreamRoomChat, payload.RoomID)
		if s.bridge != nil {
			channel, _ := ChannelFor(contracts.WebSocketStreamRoomChat, payload.RoomID)
			if channel != "" {
				_ = s.bridge.Subscribe(ctx, channel)
			}
		}
		return false, nil
	case "game.subscribe":
		var payload gameSubscribePayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if err := validateGameSubscribe(input, payload); err != nil {
			return false, err
		}
		if claims.GameID == "" || payload.GameID != claims.GameID {
			return false, apperror.New("FORBIDDEN_VIEW", "The game is not authorized for this ticket.", false, nil)
		}
		snapshot, err := s.snapshots.Snapshot(ctx, claims.UserID, payload.GameID, payload.LastGameSeq, 200)
		if err != nil {
			return false, err
		}
		if err := s.writeGameSnapshot(writer, connectionID, payload.GameID, snapshot); err != nil {
			return false, err
		}
		state.TrackGameSeq(snapshot.CurrentSeq)
		state.Subscribe(contracts.WebSocketStreamGame, payload.GameID)
		if s.bridge != nil {
			channel, _ := ViewerChannelFor(contracts.WebSocketStreamGame, payload.GameID, claims.UserID)
			if channel != "" {
				_ = s.bridge.Subscribe(ctx, channel)
			}
		}
		return false, nil
	case "ai_progress.subscribe":
		var payload aiProgressSubscribePayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if err := validateAIProgressSubscribe(input, payload); err != nil {
			return false, err
		}
		if claims.AIJobID == "" || payload.AIJobID != claims.AIJobID {
			return false, apperror.New("FORBIDDEN_VIEW", "The AI job is not authorized for this ticket.", false, nil)
		}
		if err := s.writeAISnapshot(writer, connectionID, "ai_progress.snapshot", contracts.WebSocketStreamAiProgress, payload.AIJobID, nil); err != nil {
			return false, err
		}
		state.Subscribe(contracts.WebSocketStreamAiProgress, payload.AIJobID)
		if s.bridge != nil {
			channel, _ := ViewerChannelFor(contracts.WebSocketStreamAiProgress, payload.AIJobID, claims.UserID)
			if channel != "" {
				_ = s.bridge.Subscribe(ctx, channel)
			}
		}
		return false, nil
	case "ai_stream.subscribe":
		var payload aiStreamSubscribePayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if err := validateAIStreamSubscribe(input, payload); err != nil {
			return false, err
		}
		if claims.AIRunID == "" || payload.AIRunID != claims.AIRunID || claims.GameID == "" || payload.GameID != claims.GameID {
			return false, apperror.New("FORBIDDEN_VIEW", "The AI stream is not authorized for this ticket.", false, nil)
		}
		gameID := contracts.GameID(payload.GameID)
		if err := s.writeAISnapshot(writer, connectionID, "ai_stream.snapshot", contracts.WebSocketStreamAiStream, payload.AIRunID, &gameID); err != nil {
			return false, err
		}
		state.Subscribe(contracts.WebSocketStreamAiStream, payload.AIRunID)
		if s.bridge != nil {
			channel, _ := ViewerChannelFor(contracts.WebSocketStreamAiStream, payload.AIRunID, claims.UserID)
			if channel != "" {
				_ = s.bridge.Subscribe(ctx, channel)
			}
		}
		return false, nil
	case "heartbeat.ping":
		var payload heartbeatPingPayload
		if input.Payload != nil {
			if err := decodeSubscribePayload(input, &payload); err != nil {
				return false, err
			}
		}
		if input.SchemaVersion != schemaVersion {
			return false, apperror.New("PROTOCOL_UNSUPPORTED", "The heartbeat schema version is unsupported.", false, nil)
		}
		roomSeq, gameSeq, hasRoomSeq, hasGameSeq := state.trackedSequences()
		if roomID := state.subscribedStream(contracts.WebSocketStreamRoom); roomID != "" {
			_ = s.presence.Join(ctx, roomID, claims.UserID)
		}
		response := map[string]any{
			"server_time":       s.now().UTC().Format(time.RFC3339Nano),
			"message_ack_count": state.ackedMessageCount(),
		}
		if hasRoomSeq {
			response["room_seq"] = roomSeq
		}
		if hasGameSeq {
			response["game_seq"] = gameSeq
		}
		envelope := systemEnvelope(s.now().UTC(), response)
		envelope.EventType = "heartbeat.pong"
		envelope.EventID = contracts.EventID(s.ids.New())
		envelope.StreamID = contracts.Ulid(connectionID)
		if err := validateEnvelope(envelope); err != nil {
			return false, err
		}
		return false, writer.WriteJSON(envelope)
	case "message.ack":
		var payload messageAckPayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if input.SchemaVersion != schemaVersion {
			return false, apperror.New("PROTOCOL_UNSUPPORTED", "The message ack schema version is unsupported.", false, nil)
		}
		if payload.EventID == "" || id.Validate(payload.EventID) != nil {
			return false, apperror.New("VALIDATION_ERROR", "message ack event_id must be a valid ULID.", false, nil)
		}
		state.TrackMessageAck(payload.EventID)
		return false, nil
	case "resync.request":
		var payload resyncRequestPayload
		if err := decodeSubscribePayload(input, &payload); err != nil {
			return false, err
		}
		if err := s.handleResyncRequest(ctx, writer, claims, state, payload); err != nil {
			return false, err
		}
		return false, nil
	default:
		return true, apperror.New(
			"PROTOCOL_UNSUPPORTED",
			"Only room, chat, game and AI subscriptions, resync, ack and heartbeat are supported.",
			false,
			nil,
		)
	}
}

// leavePresence removes this connection's room membership from Redis on
// disconnect. Failures are ignored: presence is a rebuildable index and
// expiry is the correctness backstop.
func (s *WebSocketServer) leavePresence(ctx context.Context, state *connectionState) {
	if roomID := state.subscribedStream(contracts.WebSocketStreamRoom); roomID != "" {
		_ = s.presence.Leave(ctx, roomID, state.claims.UserID)
	}
}

// applyRoomPresence attaches the current Redis presence listing to a room
// snapshot. The caller is always included; a Redis failure only removes the
// informational field, never the snapshot itself.
func (s *WebSocketServer) applyRoomPresence(ctx context.Context, snapshot *RoomSnapshot, roomID string, userID string) {
	if s.presence == nil || !s.presence.Enabled() {
		return
	}
	online, err := s.presence.Online(ctx, roomID)
	if err != nil {
		return
	}
	found := false
	for _, id := range online {
		if id == userID {
			found = true
			break
		}
	}
	if !found {
		online = append(online, userID)
	}
	sort.Strings(online)
	snapshot.OnlineUserIDs = online
}

func (s *WebSocketServer) handleResyncRequest(
	ctx context.Context,
	writer *connWriter,
	claims TicketClaims,
	state *connectionState,
	payload resyncRequestPayload,
) error {
	if payload.RoomID == "" && payload.GameID == "" {
		return apperror.New("VALIDATION_ERROR", "The resync request must identify a stream.", false, nil)
	}
	if payload.RoomID != "" && (id.Validate(payload.RoomID) != nil || claims.RoomID != payload.RoomID) {
		return apperror.New("FORBIDDEN_VIEW", "The room is not authorized for this ticket.", false, nil)
	}
	if payload.GameID != "" && (id.Validate(payload.GameID) != nil || claims.GameID != payload.GameID) {
		return apperror.New("FORBIDDEN_VIEW", "The game is not authorized for this ticket.", false, nil)
	}

	sent := false
	if payload.RoomID != "" {
		if state.subscribedStream(contracts.WebSocketStreamRoom) == payload.RoomID {
			snapshot, err := s.rooms.Snapshot(ctx, claims.UserID, payload.RoomID, payload.LastRoomSeq, 200)
			if err != nil {
				return err
			}
			if err := s.writeRoomSnapshot(writer, state.id, payload.RoomID, snapshot); err != nil {
				return err
			}
			state.TrackRoomSeq(snapshot.CurrentSeq)
			sent = true
		}
		if state.subscribedStream(contracts.WebSocketStreamRoomChat) == payload.RoomID {
			snapshot, err := s.rooms.ChatSnapshot(ctx, claims.UserID, payload.RoomID, payload.LastRoomChatSeq)
			if err != nil {
				return err
			}
			if err := s.writeRoomChatSnapshot(writer, state.id, payload.RoomID, snapshot); err != nil {
				return err
			}
			sent = true
		}
	}
	if payload.GameID != "" && state.subscribedStream(contracts.WebSocketStreamGame) == payload.GameID {
		snapshot, err := s.snapshots.Snapshot(ctx, claims.UserID, payload.GameID, payload.LastGameSeq, 200)
		if err != nil {
			return err
		}
		if err := s.writeGameSnapshot(writer, state.id, payload.GameID, snapshot); err != nil {
			return err
		}
		state.TrackGameSeq(snapshot.CurrentSeq)
		sent = true
	}
	if !sent {
		return apperror.New("VALIDATION_ERROR", "The resync request does not match an active stream.", false, nil)
	}
	return nil
}

func (s *WebSocketServer) runHeartbeat(writer *connWriter, stop <-chan struct{}) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if err := writer.WriteControl(websocket.PingMessage, nil); err != nil {
				_ = writer.conn.Close()
				return
			}
		}
	}
}

func (s *WebSocketServer) readSubscribe(conn *websocket.Conn) (subscribeMessage, error) {
	_ = conn.SetReadDeadline(time.Now().Add(pongTimeout))
	messageType, payload, err := conn.ReadMessage()
	if err != nil {
		return subscribeMessage{}, err
	}
	if messageType != websocket.TextMessage && messageType != websocket.BinaryMessage {
		return subscribeMessage{}, apperror.New("VALIDATION_ERROR", "Message type is unsupported.", false, nil)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var input subscribeMessage
	if err := decoder.Decode(&input); err != nil {
		return subscribeMessage{}, apperror.New("VALIDATION_ERROR", "The WebSocket message is invalid.", false, nil)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return subscribeMessage{}, apperror.New("VALIDATION_ERROR", "The WebSocket message is invalid.", false, nil)
	}
	return input, nil
}

func decodeSubscribePayload(input subscribeMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(input.Payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return apperror.New("VALIDATION_ERROR", "The subscription payload is invalid.", false, nil)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return apperror.New("VALIDATION_ERROR", "The subscription payload is invalid.", false, nil)
	}
	return nil
}

func validateRoomSubscribe(input subscribeMessage, payload roomSubscribePayload) error {
	if input.SchemaVersion != schemaVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The room subscription schema version is unsupported.", false, nil)
	}
	if payload.RoomID == "" || id.Validate(payload.RoomID) != nil {
		return apperror.New("VALIDATION_ERROR", "room_id must be a valid ULID.", false, nil)
	}
	if payload.ProtocolVersion != ProtocolVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The realtime protocol version is unsupported.", false, nil)
	}
	return nil
}

func validateRoomChatSubscribe(input subscribeMessage, payload roomChatSubscribePayload) error {
	if input.SchemaVersion != schemaVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The room chat subscription schema version is unsupported.", false, nil)
	}
	if payload.RoomID == "" || id.Validate(payload.RoomID) != nil {
		return apperror.New("VALIDATION_ERROR", "room_id must be a valid ULID.", false, nil)
	}
	if payload.ProtocolVersion != ProtocolVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The realtime protocol version is unsupported.", false, nil)
	}
	return nil
}

func validateGameSubscribe(input subscribeMessage, payload gameSubscribePayload) error {
	if input.SchemaVersion != schemaVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The game subscription schema version is unsupported.", false, nil)
	}
	if payload.GameID == "" || id.Validate(payload.GameID) != nil {
		return apperror.New("VALIDATION_ERROR", "game_id must be a valid ULID.", false, nil)
	}
	if payload.ProtocolVersion != ProtocolVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The realtime protocol version is unsupported.", false, nil)
	}
	return nil
}

func (s *WebSocketServer) writeAISnapshot(
	writer *connWriter,
	connectionID string,
	eventType string,
	stream contracts.WebSocketStream,
	streamID string,
	gameID *contracts.GameID,
) error {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(s.ids.New()),
		EventType:     eventType,
		Stream:        stream,
		StreamID:      contracts.Ulid(streamID),
		Seq:           0,
		SchemaVersion: schemaVersion,
		GameID:        gameID,
		Timestamp:     contracts.Timestamp(s.now().UTC()),
		Payload:       aiSnapshotPayload{CurrentSeq: 0, HasMore: false},
	}
	if err := validateEnvelope(envelope); err != nil {
		return err
	}
	return writer.WriteJSON(envelope)
}

func validateAIProgressSubscribe(input subscribeMessage, payload aiProgressSubscribePayload) error {
	if input.SchemaVersion != schemaVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The AI progress subscription schema version is unsupported.", false, nil)
	}
	if payload.AIJobID == "" || id.Validate(payload.AIJobID) != nil {
		return apperror.New("VALIDATION_ERROR", "ai_job_id must be a valid ULID.", false, nil)
	}
	if payload.ProtocolVersion != ProtocolVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The realtime protocol version is unsupported.", false, nil)
	}
	return nil
}

func validateAIStreamSubscribe(input subscribeMessage, payload aiStreamSubscribePayload) error {
	if input.SchemaVersion != schemaVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The AI stream subscription schema version is unsupported.", false, nil)
	}
	if payload.GameID == "" || id.Validate(payload.GameID) != nil {
		return apperror.New("VALIDATION_ERROR", "game_id must be a valid ULID.", false, nil)
	}
	if payload.AIRunID == "" || id.Validate(payload.AIRunID) != nil {
		return apperror.New("VALIDATION_ERROR", "ai_run_id must be a valid ULID.", false, nil)
	}
	if payload.ProtocolVersion != ProtocolVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The realtime protocol version is unsupported.", false, nil)
	}
	return nil
}

func (s *WebSocketServer) checkOrigin(r *http.Request) error {
	origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
	if origin == "" {
		return nil
	}
	for _, allowed := range s.allowedOrigins {
		if origin == strings.TrimRight(allowed, "/") {
			return nil
		}
	}
	return apperror.New("CSRF_INVALID", "Origin is not allowed.", false, nil)
}

func containsProtocol(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func ticketFromSubprotocols(values []string) (string, error) {
	for _, value := range values {
		if !strings.HasPrefix(value, ticketSubprotocolPrefix) {
			continue
		}
		token := strings.TrimPrefix(value, ticketSubprotocolPrefix)
		if strings.TrimSpace(token) == "" {
			break
		}
		return token, nil
	}
	return "", apperror.New("AUTH_REQUIRED", "A realtime ticket is required.", false, nil)
}

func (s *WebSocketServer) writeReady(writer *connWriter, connectionID string) error {
	envelope := systemEnvelope(s.now().UTC(), map[string]any{
		"connection_id":    connectionID,
		"protocol_version": ProtocolVersion,
	})
	envelope.EventID = contracts.EventID(s.ids.New())
	envelope.StreamID = contracts.Ulid(connectionID)
	return writer.WriteJSON(envelope)
}

func (s *WebSocketServer) writeRoomSnapshot(
	writer *connWriter,
	connectionID string,
	roomID string,
	snapshot RoomSnapshot,
) error {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(s.ids.New()),
		EventType:     "room.snapshot",
		Stream:        contracts.WebSocketStreamRoom,
		StreamID:      contracts.Ulid(roomID),
		Seq:           int(snapshot.CurrentSeq),
		SchemaVersion: schemaVersion,
		Timestamp:     contracts.Timestamp(s.now().UTC()),
		Payload:       snapshot,
	}
	if err := validateEnvelope(envelope); err != nil {
		return err
	}
	return writer.WriteJSON(envelope)
}

func (s *WebSocketServer) writeRoomChatSnapshot(
	writer *connWriter,
	connectionID string,
	roomID string,
	snapshot RoomChatSnapshot,
) error {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(s.ids.New()),
		EventType:     "room_chat.snapshot",
		Stream:        contracts.WebSocketStreamRoomChat,
		StreamID:      contracts.Ulid(roomID),
		Seq:           int(snapshot.CurrentChatSeq),
		SchemaVersion: schemaVersion,
		Timestamp:     contracts.Timestamp(s.now().UTC()),
		Payload:       snapshot,
	}
	if err := validateEnvelope(envelope); err != nil {
		return err
	}
	return writer.WriteJSON(envelope)
}

func (s *WebSocketServer) writeGameSnapshot(
	writer *connWriter,
	connectionID string,
	gameID string,
	snapshot GameSnapshot,
) error {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(s.ids.New()),
		EventType:     "game.snapshot",
		Stream:        contracts.WebSocketStreamGame,
		StreamID:      contracts.Ulid(gameID),
		Seq:           int(snapshot.CurrentSeq),
		SchemaVersion: schemaVersion,
		GameID:        gameIDPointer(gameID),
		Timestamp:     contracts.Timestamp(s.now().UTC()),
		Payload:       snapshot,
	}
	if err := validateEnvelope(envelope); err != nil {
		return err
	}
	return writer.WriteJSON(envelope)
}

func (s *WebSocketServer) failConnection(writer *connWriter, connectionID string, requestErr error) error {
	envelope := systemEnvelope(s.now().UTC(), map[string]any{
		"message": safeRealtimeErrorMessage(requestErr),
	})
	envelope.EventType = "server.error"
	envelope.EventID = contracts.EventID(s.ids.New())
	envelope.StreamID = contracts.Ulid(connectionID)
	_ = writer.WriteJSON(envelope)
	return writer.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(closeCodeFor(requestErr), safeRealtimeErrorText(requestErr)),
	)
}

func closeCodeFor(err error) int {
	var appErr apperror.Error
	if !errors.As(err, &appErr) {
		return websocket.CloseInternalServerErr
	}
	switch appErr.Code {
	case "AUTH_REQUIRED":
		return 4001
	case "TICKET_INVALID":
		return 4002
	case "FORBIDDEN_VIEW", "FORBIDDEN_ACTION", "NOT_ROOM_MEMBER", "NOT_GAME_PLAYER", "GAME_NOT_FOUND":
		return 4004
	case "PROTOCOL_UNSUPPORTED":
		return 4008
	case "VALIDATION_ERROR":
		return websocket.ClosePolicyViolation
	case "DEPENDENCY_ERROR", "DEPENDENCY_UNAVAILABLE", "SERVICE_UNAVAILABLE":
		return websocket.CloseInternalServerErr
	default:
		return websocket.CloseInternalServerErr
	}
}

func safeRealtimeErrorMessage(err error) string {
	return safeRealtimeErrorText(err)
}

func safeRealtimeErrorText(err error) string {
	var appErr apperror.Error
	if !errors.As(err, &appErr) || appErr.Message == "" {
		return "The realtime request failed."
	}
	return appErr.Message
}
