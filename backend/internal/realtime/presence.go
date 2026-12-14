package realtime

import (
	"context"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	platformredis "github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

const (
	// RoomPresenceTTL is how long one member stays online without a renewal.
	// It must comfortably exceed the WebSocket ping interval so a single
	// missed heartbeat does not flip presence. Expired members disappear from
	// listings immediately; the sorted set itself is garbage collected lazily.
	RoomPresenceTTL = 90 * time.Second

	// roomPresenceKeyTTL keeps the sorted set itself from leaking after a
	// room stops being used. It only bounds Redis memory; authority for room
	// membership always remains in MySQL.
	roomPresenceKeyTTL = 24 * time.Hour
)

// RoomPresence tracks live WebSocket members per room in Redis. Redis is a
// lossy, rebuildable index: MySQL remains the only authority for room
// membership, and a missing or stale presence entry never changes any
// authorized projection or permission decision.
type RoomPresence struct {
	client *platformredis.Client
	ttl    time.Duration
	now    func() time.Time
}

func NewRoomPresence(client *platformredis.Client) *RoomPresence {
	return &RoomPresence{
		client: client,
		ttl:    RoomPresenceTTL,
		now:    time.Now,
	}
}

// Enabled reports whether presence tracking is wired to Redis.
func (p *RoomPresence) Enabled() bool {
	return p != nil && p.client != nil
}

// Join registers or renews one member. It is idempotent and safe to call on
// every heartbeat.
func (p *RoomPresence) Join(ctx context.Context, roomID string, userID string) error {
	if !p.Enabled() {
		return nil
	}
	key, err := p.validate(roomID, userID)
	if err != nil {
		return err
	}
	return p.client.AddPresenceMember(ctx, key, userID, p.now().Add(p.ttl), roomPresenceKeyTTL)
}

// Leave removes one member immediately, for example on connection close.
func (p *RoomPresence) Leave(ctx context.Context, roomID string, userID string) error {
	if !p.Enabled() {
		return nil
	}
	key, err := p.validate(roomID, userID)
	if err != nil {
		return err
	}
	return p.client.RemovePresenceMember(ctx, key, userID)
}

// Online lists members whose presence has not expired. Expired entries are
// pruned lazily on read.
func (p *RoomPresence) Online(ctx context.Context, roomID string) ([]string, error) {
	if !p.Enabled() {
		return nil, nil
	}
	key, err := p.key(roomID)
	if err != nil {
		return nil, err
	}
	return p.client.ListPresenceMembers(ctx, key, p.now())
}

func (p *RoomPresence) validate(roomID string, userID string) ([]string, error) {
	if id.Validate(roomID) != nil {
		return nil, invalidEnvelope("room_id must be a valid ULID")
	}
	if id.Validate(userID) != nil {
		return nil, invalidEnvelope("user_id must be a valid ULID")
	}
	return []string{"room", "presence", roomID}, nil
}

func (p *RoomPresence) key(roomID string) ([]string, error) {
	if id.Validate(roomID) != nil {
		return nil, invalidEnvelope("room_id must be a valid ULID")
	}
	return []string{"room", "presence", roomID}, nil
}
