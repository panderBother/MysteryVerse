package realtime

import (
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

const schemaVersion = 1

func validateEnvelope(envelope contracts.WebSocketEnvelope) error {
	if envelope.EventID == "" || id.Validate(string(envelope.EventID)) != nil {
		return invalidEnvelope("event_id must be a valid ULID")
	}
	if envelope.StreamID == "" || id.Validate(string(envelope.StreamID)) != nil {
		return invalidEnvelope("stream_id must be a valid ULID")
	}
	if envelope.EventType == "" {
		return invalidEnvelope("event_type is required")
	}
	if envelope.SchemaVersion < 1 {
		return invalidEnvelope("schema_version must be positive")
	}
	if time.Time(envelope.Timestamp).IsZero() {
		return invalidEnvelope("timestamp is required")
	}
	return validateGameID(envelope)
}

func validateGameID(envelope contracts.WebSocketEnvelope) error {
	gameScoped := envelope.Stream == contracts.WebSocketStreamGame ||
		envelope.Stream == contracts.WebSocketStreamAiStream
	if !gameScoped && envelope.GameID != nil && *envelope.GameID != "" {
		return invalidEnvelope("game_id is forbidden for this stream")
	}
	if !gameScoped {
		return nil
	}
	if envelope.GameID == nil || *envelope.GameID == "" {
		return invalidEnvelope("game_id is required for this stream")
	}
	if id.Validate(string(*envelope.GameID)) != nil {
		return invalidEnvelope("game_id must be a valid ULID")
	}
	if envelope.Stream == contracts.WebSocketStreamGame &&
		string(envelope.StreamID) != string(*envelope.GameID) {
		return invalidEnvelope("game stream_id must equal game_id")
	}
	return nil
}

func invalidEnvelope(message string) error {
	return apperror.New("PROTOCOL_UNSUPPORTED", message, false, nil)
}

// GameEnvelope converts a Go game runtime event that has already passed the
// authorized Viewer projection into the frozen WebSocket envelope.
func GameEnvelope(view runtime.EventView) (contracts.WebSocketEnvelope, error) {
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(view.EventID),
		EventType:     view.EventType,
		Stream:        contracts.WebSocketStream(view.Stream),
		StreamID:      contracts.Ulid(view.StreamID),
		Seq:           int(view.Seq),
		SchemaVersion: view.SchemaVersion,
		GameID:        gameIDPointer(view.GameID),
		Timestamp:     contracts.Timestamp(view.Timestamp),
		Payload:       view.Payload,
	}
	if err := validateEnvelope(envelope); err != nil {
		return contracts.WebSocketEnvelope{}, err
	}
	return envelope, nil
}

func gameIDPointer(value string) *contracts.GameID {
	if value == "" {
		return nil
	}
	gameID := contracts.GameID(value)
	return &gameID
}

func systemEnvelope(now time.Time, payload any) contracts.WebSocketEnvelope {
	return contracts.WebSocketEnvelope{
		EventType:     "server.ready",
		Stream:        contracts.WebSocketStreamSystem,
		Seq:           1,
		SchemaVersion: schemaVersion,
		Timestamp:     contracts.Timestamp(now.UTC()),
		Payload:       payload,
	}
}
