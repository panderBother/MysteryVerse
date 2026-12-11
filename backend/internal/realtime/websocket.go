package realtime

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

const ticketSubprotocolPrefix = "mvws.ticket."

type WebSocketServer struct {
	tickets        *TicketStore
	snapshots      *GameSnapshotProvider
	allowedOrigins []string
	ids            id.Generator
	now            func() time.Time
	logger         *slog.Logger
}

func NewWebSocketServer(
	tickets *TicketStore,
	snapshots *GameSnapshotProvider,
	allowedOrigins []string,
	logger *slog.Logger,
) *WebSocketServer {
	return &WebSocketServer{
		tickets:        tickets,
		snapshots:      snapshots,
		allowedOrigins: allowedOrigins,
		ids:            id.ULIDGenerator{},
		now:            time.Now,
		logger:         logger,
	}
}

type gameSubscribePayload struct {
	GameID           string `json:"game_id"`
	LastGameSeq      uint64 `json:"last_game_seq"`
	LastStateVersion uint64 `json:"last_state_version"`
	ProtocolVersion  string `json:"protocol_version"`
}

type gameSubscribeMessage struct {
	EventType     string               `json:"event_type"`
	RequestID     string               `json:"request_id,omitempty"`
	SchemaVersion int                  `json:"schema_version"`
	Payload       gameSubscribePayload `json:"payload"`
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

	upgrader := websocket.Upgrader{
		Subprotocols:    []string{ProtocolVersion},
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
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

	conn.SetReadLimit(64 * 1024)
	if err := s.writeReady(conn, connectionID); err != nil {
		return
	}

	for {
		input, err := s.readSubscribe(conn)
		if err != nil {
			return
		}
		if input.EventType != "game.subscribe" {
			s.failConnection(conn, connectionID, apperror.New("PROTOCOL_UNSUPPORTED", "Only game.subscribe is supported in R4A.", false, nil))
			return
		}
		if err := validateGameSubscribe(input); err != nil {
			s.failConnection(conn, connectionID, err)
			return
		}
		if claims.GameID == "" || input.Payload.GameID != claims.GameID {
			s.failConnection(conn, connectionID, apperror.New("FORBIDDEN_VIEW", "The game is not authorized for this ticket.", false, nil))
			return
		}
		snapshot, err := s.snapshots.Snapshot(r.Context(), claims.UserID, input.Payload.GameID, input.Payload.LastGameSeq, 200)
		if err != nil {
			s.failConnection(conn, connectionID, err)
			return
		}
		if err := s.writeSnapshot(conn, connectionID, input.Payload.GameID, snapshot); err != nil {
			return
		}
	}
}

func (s *WebSocketServer) readSubscribe(conn *websocket.Conn) (gameSubscribeMessage, error) {
	messageType, payload, err := conn.ReadMessage()
	if err != nil {
		return gameSubscribeMessage{}, err
	}
	if messageType != websocket.TextMessage && messageType != websocket.BinaryMessage {
		return gameSubscribeMessage{}, apperror.New("VALIDATION_ERROR", "Message type is unsupported.", false, nil)
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var input gameSubscribeMessage
	if err := decoder.Decode(&input); err != nil {
		return gameSubscribeMessage{}, apperror.New("VALIDATION_ERROR", "The WebSocket message is invalid.", false, nil)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return gameSubscribeMessage{}, apperror.New("VALIDATION_ERROR", "The WebSocket message is invalid.", false, nil)
	}
	return input, nil
}

func validateGameSubscribe(input gameSubscribeMessage) error {
	if input.SchemaVersion != schemaVersion {
		return apperror.New("PROTOCOL_UNSUPPORTED", "The game subscription schema version is unsupported.", false, nil)
	}
	if input.Payload.GameID == "" || id.Validate(input.Payload.GameID) != nil {
		return apperror.New("VALIDATION_ERROR", "game_id must be a valid ULID.", false, nil)
	}
	if input.Payload.ProtocolVersion != ProtocolVersion {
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

func (s *WebSocketServer) writeReady(conn *websocket.Conn, connectionID string) error {
	envelope := systemEnvelope(s.now().UTC(), map[string]any{
		"connection_id":    connectionID,
		"protocol_version": ProtocolVersion,
	})
	envelope.EventID = contracts.EventID(s.ids.New())
	envelope.StreamID = contracts.Ulid(connectionID)
	return conn.WriteJSON(envelope)
}

func (s *WebSocketServer) writeSnapshot(
	conn *websocket.Conn,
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
	return conn.WriteJSON(envelope)
}

func (s *WebSocketServer) failConnection(conn *websocket.Conn, connectionID string, requestErr error) error {
	envelope := systemEnvelope(s.now().UTC(), map[string]any{
		"message": safeRealtimeErrorMessage(requestErr),
	})
	envelope.EventType = "server.error"
	envelope.EventID = contracts.EventID(s.ids.New())
	envelope.StreamID = contracts.Ulid(connectionID)
	_ = conn.WriteJSON(envelope)
	return conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(closeCodeFor(requestErr), safeRealtimeErrorText(requestErr)),
		time.Now().Add(time.Second),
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
