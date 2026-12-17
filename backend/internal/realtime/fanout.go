package realtime

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	platformredis "github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

const channelPrefix = "mv:realtime:v1:"

// RedisFanout publishes already-authorized envelopes to a logical Redis
// Pub/Sub channel. Redis is a lossy transport, never the authority for seq,
// state or event recovery.
type RedisFanout struct {
	client *platformredis.Client
	ids    id.Generator
	now    func() time.Time
}

type PublishedMessage struct {
	Envelope      contracts.WebSocketEnvelope `json:"envelope"`
	Channel       string                      `json:"channel"`
	ReceiverCount int64                       `json:"receiver_count"`
}

func NewRedisFanout(client *platformredis.Client) *RedisFanout {
	return &RedisFanout{
		client: client,
		ids:    id.ULIDGenerator{},
		now:    time.Now,
	}
}

// PublishEnvelope validates the caller-provided envelope and sends its exact
// JSON representation. Callers must obtain event_id and seq from MySQL.
func (f *RedisFanout) PublishEnvelope(
	ctx context.Context,
	envelope contracts.WebSocketEnvelope,
) (PublishedMessage, error) {
	if f == nil || f.client == nil {
		return PublishedMessage{}, dependencyError("Redis fanout is unavailable.")
	}
	if err := validateEnvelope(envelope); err != nil {
		return PublishedMessage{}, err
	}
	channel, err := ChannelFor(envelope.Stream, string(envelope.StreamID))
	if err != nil {
		return PublishedMessage{}, err
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return PublishedMessage{}, dependencyError("The realtime message could not be encoded.")
	}
	receiverCount, err := f.client.PublishChannel(ctx, channel, json.RawMessage(payload))
	if err != nil {
		return PublishedMessage{}, err
	}
	return PublishedMessage{
		Envelope:      envelope,
		Channel:       channel,
		ReceiverCount: receiverCount,
	}, nil
}

// PublishAIProgressForViewer sends non-authoritative generation progress to
// one viewer-directed channel. seq is owned by the AI job producer; this
// adapter never creates authoritative state or guarantees replay.
func (f *RedisFanout) PublishAIProgressForViewer(
	ctx context.Context,
	viewerUserID string,
	jobID string,
	seq uint64,
	payload contracts.AIProgressEventPayload,
) error {
	if seq == 0 {
		return invalidEnvelope("AI progress seq must be positive")
	}
	if err := validateAIProgressPayload(payload); err != nil {
		return err
	}
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(f.ids.New()),
		EventType:     "ai.progress",
		Stream:        contracts.WebSocketStreamAiProgress,
		StreamID:      contracts.Ulid(jobID),
		Seq:           int(seq),
		SchemaVersion: schemaVersion,
		Timestamp:     contracts.Timestamp(f.now().UTC()),
		Payload:       payload,
	}
	if err := validateEnvelope(envelope); err != nil {
		return err
	}
	channel, err := ViewerChannelFor(envelope.Stream, string(envelope.StreamID), viewerUserID)
	if err != nil {
		return err
	}
	return f.publishJSON(ctx, channel, envelope)
}

// PublishAIStreamChunkForViewer sends a temporary presentation chunk to one
// viewer-directed channel. It never advances game state or event sequence.
func (f *RedisFanout) PublishAIStreamChunkForViewer(
	ctx context.Context,
	viewerUserID string,
	gameID string,
	runID string,
	seq uint64,
	payload contracts.AIStreamChunkPayload,
) error {
	if seq == 0 {
		return invalidEnvelope("AI stream seq must be positive")
	}
	if err := validateAIStreamChunkPayload(payload); err != nil {
		return err
	}
	gameIDValue := contracts.GameID(gameID)
	envelope := contracts.WebSocketEnvelope{
		EventID:       contracts.EventID(f.ids.New()),
		EventType:     "ai.stream.chunk",
		Stream:        contracts.WebSocketStreamAiStream,
		StreamID:      contracts.Ulid(runID),
		Seq:           int(seq),
		SchemaVersion: schemaVersion,
		GameID:        &gameIDValue,
		Timestamp:     contracts.Timestamp(f.now().UTC()),
		Payload:       payload,
	}
	if err := validateEnvelope(envelope); err != nil {
		return err
	}
	channel, err := ViewerChannelFor(envelope.Stream, string(envelope.StreamID), viewerUserID)
	if err != nil {
		return err
	}
	return f.publishJSON(ctx, channel, envelope)
}

func (f *RedisFanout) publishJSON(
	ctx context.Context,
	channel string,
	envelope contracts.WebSocketEnvelope,
) error {
	payload, err := json.Marshal(envelope)
	if err != nil {
		return dependencyError("The realtime message could not be encoded.")
	}
	if _, err := f.client.PublishChannel(ctx, channel, json.RawMessage(payload)); err != nil {
		return err
	}
	return nil
}

func validateAIProgressPayload(payload contracts.AIProgressEventPayload) error {
	switch payload.Status {
	case contracts.AIProgressStatusQueued,
		contracts.AIProgressStatusRunning,
		contracts.AIProgressStatusCompleted,
		contracts.AIProgressStatusFailed,
		contracts.AIProgressStatusCancelled:
	default:
		return invalidEnvelope("AI progress status is unsupported")
	}
	if payload.ProgressPercent < 0 || payload.ProgressPercent > 100 {
		return invalidEnvelope("AI progress percent is out of range")
	}
	return nil
}

func validateAIStreamChunkPayload(payload contracts.AIStreamChunkPayload) error {
	if payload.ChunkIndex < 0 {
		return invalidEnvelope("AI chunk index must not be negative")
	}
	if payload.Done && payload.FinishReason == nil {
		return invalidEnvelope("AI final chunk requires finish_reason")
	}
	if !payload.Done && payload.FinishReason != nil {
		return invalidEnvelope("AI non-final chunk must not have finish_reason")
	}
	return nil
}

// Ready emits only connection metadata. It contains no room, game or private
// data and therefore can be sent before any stream subscription.
func (f *RedisFanout) Ready(
	ctx context.Context,
	connectionID string,
	payload any,
) (PublishedMessage, error) {
	envelope := systemEnvelope(f.now(), payload)
	envelope.EventID = contracts.EventID(f.ids.New())
	envelope.StreamID = contracts.Ulid(connectionID)
	return f.PublishEnvelope(ctx, envelope)
}

// PublishGameEventForViewer sends a viewer-projected envelope to a directed
// viewer channel. Private payloads must never use the shared game channel.
func (f *RedisFanout) PublishGameEventForViewer(
	ctx context.Context,
	viewerUserID string,
	view runtime.EventView,
) error {
	envelope, err := GameEnvelope(view)
	if err != nil {
		return err
	}
	channel, err := ViewerChannelFor(envelope.Stream, string(envelope.StreamID), viewerUserID)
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

// ChannelFor keeps one logical channel per stream instance. It intentionally
// does not authorize a subscriber; channel routing is internal and the future
// WS server must authorize every subscription and payload projection.
func ChannelFor(stream contracts.WebSocketStream, streamID string) (string, error) {
	switch stream {
	case contracts.WebSocketStreamSystem,
		contracts.WebSocketStreamRoom,
		contracts.WebSocketStreamRoomChat,
		contracts.WebSocketStreamGame,
		contracts.WebSocketStreamAiProgress,
		contracts.WebSocketStreamAiStream:
	default:
		return "", invalidEnvelope("unsupported WebSocket stream")
	}
	if strings.TrimSpace(streamID) == "" || id.Validate(streamID) != nil {
		return "", invalidEnvelope("stream_id must be a valid ULID")
	}
	return channelPrefix + string(stream) + ":" + streamID, nil
}

// ViewerChannelFor keeps private or viewer-specific payloads off the shared
// stream channel. Redis is internal routing; the future WS server still
// validates ticket, membership and viewer identity before subscribing.
func ViewerChannelFor(
	stream contracts.WebSocketStream,
	streamID string,
	viewerUserID string,
) (string, error) {
	if viewerUserID == "" || id.Validate(viewerUserID) != nil {
		return "", invalidEnvelope("viewer_user_id must be a valid ULID")
	}
	base, err := ChannelFor(stream, streamID)
	if err != nil {
		return "", err
	}
	return base + ":viewer:" + viewerUserID, nil
}
