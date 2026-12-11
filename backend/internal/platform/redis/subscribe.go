package redis

import (
	"context"
	"strings"

	goredis "github.com/redis/go-redis/v9"
)

// Message is a decoded Pub/Sub payload. Realtime channels keep their protocol
// namespace and never receive cache key prefixes.
type Message struct {
	Channel string
	Payload []byte
}

// Subscription is a long-lived Pub/Sub handle shared by one process. go-redis
// reconnects and replays subscriptions automatically; delivery remains
// at-least-once and lossy under failure, so it is never authoritative.
type Subscription struct {
	pubsub *goredis.PubSub
}

// NewSubscription returns an empty subscription handle, or nil when the client
// is unavailable. Callers must treat nil as "push disabled" and fall back to
// snapshot + REST compensation.
func (c *Client) NewSubscription() *Subscription {
	if c == nil || c.client == nil {
		return nil
	}
	return &Subscription{pubsub: c.client.Subscribe(context.Background())}
}

// Add subscribes the shared handle to additional channels. go-redis replays
// the full subscription set after a reconnect.
func (s *Subscription) Add(ctx context.Context, channels ...string) error {
	if s == nil || s.pubsub == nil {
		return &Error{Code: CodeDependencyUnavailable, Message: "Redis subscription is unavailable.", Retryable: true}
	}
	for _, channel := range channels {
		if strings.TrimSpace(channel) == "" || strings.ContainsAny(channel, "\r\n\t ") {
			return &Error{Code: CodeRedisError, Message: "Redis channel contains an unsupported character."}
		}
	}
	if len(channels) == 0 {
		return nil
	}
	if err := s.pubsub.Subscribe(ctx, channels...); err != nil {
		return mapError(err)
	}
	return nil
}

// Remove unsubscribes channels the handle no longer needs.
func (s *Subscription) Remove(ctx context.Context, channels ...string) error {
	if s == nil || s.pubsub == nil {
		return &Error{Code: CodeDependencyUnavailable, Message: "Redis subscription is unavailable.", Retryable: true}
	}
	if len(channels) == 0 {
		return nil
	}
	if err := s.pubsub.Unsubscribe(ctx, channels...); err != nil {
		return mapError(err)
	}
	return nil
}

// Messages streams decoded messages until Close is called.
func (s *Subscription) Messages() <-chan Message {
	out := make(chan Message, 128)
	if s == nil || s.pubsub == nil {
		close(out)
		return out
	}
	source := s.pubsub.Channel()
	go func() {
		for raw := range source {
			out <- Message{Channel: raw.Channel, Payload: []byte(raw.Payload)}
		}
		close(out)
	}()
	return out
}

// Close stops the subscription and its forwarding goroutine.
func (s *Subscription) Close() error {
	if s == nil || s.pubsub == nil {
		return nil
	}
	return s.pubsub.Close()
}