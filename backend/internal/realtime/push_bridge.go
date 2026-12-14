package realtime

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	platformredis "github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

// PushBridge consumes already-authorized envelopes from Redis Pub/Sub and
// routes them to local connections. Redis is a lossy at-least-once transport:
// clients recover via authoritative snapshots and REST compensation, and this
// bridge never promotes Redis data to authority.
type PushBridge struct {
	client   *platformredis.Client
	registry *ConnectionRegistry

	mu       sync.Mutex
	sub      *platformredis.Subscription
	refs     map[string]int
	forward  <-chan platformredis.Message
	stopOnce sync.Once
}

func NewPushBridge(client *platformredis.Client, registry *ConnectionRegistry) *PushBridge {
	if client == nil || registry == nil {
		return &PushBridge{registry: registry}
	}
	sub := client.NewSubscription()
	return &PushBridge{
		client:   client,
		registry: registry,
		sub:      sub,
		refs:     map[string]int{},
		forward:  sub.Messages(),
	}
}

// Enabled reports whether Redis push is wired. Disabled bridges leave
// snapshot + REST compensation as the only update path.
func (b *PushBridge) Enabled() bool {
	return b != nil && b.sub != nil
}

// Subscribe adds one channel for the server process. Channels are ref-counted
// because multiple connections can share the same logical stream.
func (b *PushBridge) Subscribe(ctx context.Context, channel string) error {
	if !b.Enabled() {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.refs[channel] > 0 {
		b.refs[channel]++
		return nil
	}
	if err := b.sub.Add(ctx, channel); err != nil {
		return err
	}
	b.refs[channel]++
	return nil
}

// Unsubscribe releases one connection's share of a channel.
func (b *PushBridge) Unsubscribe(ctx context.Context, channel string) {
	if !b.Enabled() {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.refs[channel] <= 0 {
		return
	}
	b.refs[channel]--
	if b.refs[channel] == 0 {
		delete(b.refs, channel)
		_ = b.sub.Remove(ctx, channel)
	}
}

// Run forwards Redis messages until the context is done or the subscription
// closes. A dispatch failure never affects the authoritative state; clients
// still hold snapshot + REST compensation paths.
func (b *PushBridge) Run(ctx context.Context) {
	if b == nil || !b.Enabled() {
		return
	}
	messages := b.forward
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-messages:
			if !ok {
				return
			}
			b.dispatch(message.Channel, message.Payload)
		}
	}
}

// Close releases the shared Redis subscription.
func (b *PushBridge) Close() error {
	if b == nil || !b.Enabled() {
		return nil
	}
	b.stopOnce.Do(func() {
		_ = b.sub.Close()
	})
	return nil
}

func (b *PushBridge) dispatch(channel string, payload []byte) {
	stream, streamID, viewerUserID, err := parseRealtimeChannel(channel)
	if err != nil {
		return
	}
	var envelope contracts.WebSocketEnvelope
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return
	}
	if err := validateEnvelope(envelope); err != nil {
		return
	}
	if contracts.WebSocketStream(envelope.Stream) != stream || string(envelope.StreamID) != streamID {
		return
	}
	if envelope.EventType == "session.revoked" {
		if stream != contracts.WebSocketStreamSystem || viewerUserID != streamID {
			return
		}
		_, channels := b.registry.RevokeUser(streamID, envelope)
		for _, channel := range channels {
			b.Unsubscribe(context.Background(), channel)
		}
		return
	}
	b.registry.Enqueue(stream, streamID, viewerUserID, envelope)
}

// parseRealtimeChannel decodes "mv:realtime:v1:<stream>:<stream_id>" and the
// viewer-directed variant "...:<stream_id>:viewer:<viewer_user_id>".
func parseRealtimeChannel(channel string) (contracts.WebSocketStream, string, string, error) {
	trimmed := strings.TrimPrefix(channel, channelPrefix)
	if trimmed == channel {
		return "", "", "", invalidEnvelope("channel namespace is unsupported")
	}
	parts := strings.Split(trimmed, ":")
	if len(parts) < 2 {
		return "", "", "", invalidEnvelope("channel is missing stream id")
	}
	stream := contracts.WebSocketStream(parts[0])
	streamID := parts[1]
	viewerUserID := ""
	switch {
	case len(parts) == 2:
	case len(parts) == 4 && parts[2] == "viewer":
		viewerUserID = parts[3]
	default:
		return "", "", "", invalidEnvelope("channel shape is unsupported")
	}
	if id.Validate(streamID) != nil {
		return "", "", "", invalidEnvelope("channel stream id is invalid")
	}
	switch stream {
	case contracts.WebSocketStreamRoom,
		contracts.WebSocketStreamRoomChat,
		contracts.WebSocketStreamGame,
		contracts.WebSocketStreamSystem,
		contracts.WebSocketStreamAiProgress,
		contracts.WebSocketStreamAiStream:
	default:
		return "", "", "", invalidEnvelope("channel stream is unsupported")
	}
	if viewerUserID != "" && id.Validate(viewerUserID) != nil {
		return "", "", "", invalidEnvelope("channel viewer id is invalid")
	}
	return stream, streamID, viewerUserID, nil
}
