package realtime

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gorilla/websocket"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

// SystemControlChannel names the user-directed control topic. It carries only
// minimal authentication lifecycle signals, never room, game or role payloads.
func SystemControlChannel(userID string) (string, error) {
	return ViewerChannelFor(contracts.WebSocketStreamSystem, userID, userID)
}

// SessionRevokedEnvelope builds the minimal system control signal. user_id is
// already represented by stream_id and the directed channel; the payload must
// not identify other users, sessions or any private game state.
func SessionRevokedEnvelope(now time.Time, userID string) (contracts.WebSocketEnvelope, error) {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(id.ULIDGenerator{}.New()),
		EventType:     "session.revoked",
		Stream:        contracts.WebSocketStreamSystem,
		StreamID:      contracts.Ulid(userID),
		Seq:           1,
		SchemaVersion: schemaVersion,
		Timestamp:     contracts.Timestamp(now.UTC()),
		Payload:       map[string]any{"reason": "logout"},
	}
	if err := validateEnvelope(envelope); err != nil {
		return contracts.WebSocketEnvelope{}, err
	}
	return envelope, nil
}

// PublishSessionRevocation sends a logout signal across all Realtime Runtime
// instances. Redis remains a best-effort, at-least-once transport; the MySQL
// session state revoked by Identity is authoritative.
func (f *RedisFanout) PublishSessionRevocation(
	ctx context.Context,
	userID string,
) error {
	if f == nil || f.client == nil {
		return dependencyError("Redis fanout is unavailable.")
	}
	envelope, err := SessionRevokedEnvelope(f.now(), userID)
	if err != nil {
		return err
	}
	channel, err := SystemControlChannel(userID)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return dependencyError("The realtime message could not be encoded.")
	}
	if _, err := f.client.PublishChannel(ctx, channel, json.RawMessage(payload)); err != nil {
		return err
	}
	return nil
}

// connectionCloser is implemented by the real connection writer. Tests can use
// a plain outboundWriter when they do not need to assert socket closure.
type connectionCloser interface {
	CloseWith(value any) error
}

// CloseWith serializes the final control envelope, sends a WebSocket close
// frame and closes the underlying socket. All writes use the shared writer
// lock to avoid interleaving frames with the outbound pump.
func (w *connWriter) CloseWith(value any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	_ = w.conn.WriteJSON(value)
	_ = w.conn.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "session_revoked"),
		time.Now().Add(writeTimeout),
	)
	return w.conn.Close()
}

// serveHTTPSubscribeControl is split out to keep ServeHTTP readable.
func subscribeSystemControl(ctx context.Context, bridge *PushBridge, userID string) {
	if bridge == nil || !bridge.Enabled() {
		return
	}
	channel, err := SystemControlChannel(userID)
	if err != nil {
		return
	}
	_ = bridge.Subscribe(ctx, channel)
}
