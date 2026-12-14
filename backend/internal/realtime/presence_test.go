package realtime

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

func newPresenceForTest(t *testing.T) (*RoomPresence, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: server.Addr()}))
	t.Cleanup(func() { _ = client.Close() })
	return NewRoomPresence(client), server
}

func TestRoomPresenceJoinOnlineLeave(t *testing.T) {
	presence, _ := newPresenceForTest(t)
	ctx := context.Background()

	if err := presence.Join(ctx, roomID, ticketUserID); err != nil {
		t.Fatalf("Join() error = %v", err)
	}
	online, err := presence.Online(ctx, roomID)
	if err != nil {
		t.Fatalf("Online() error = %v", err)
	}
	if len(online) != 1 || online[0] != ticketUserID {
		t.Fatalf("online = %#v, want [%s]", online, ticketUserID)
	}

	// Join is idempotent.
	if err := presence.Join(ctx, roomID, ticketUserID); err != nil {
		t.Fatalf("second Join() error = %v", err)
	}
	online, _ = presence.Online(ctx, roomID)
	if len(online) != 1 {
		t.Fatalf("online after re-join = %#v", online)
	}

	// A second member appears and ordering is deterministic.
	second := "01JXXXXXXXXXXXXXXXXXXXXXX2"
	if err := presence.Join(ctx, roomID, second); err != nil {
		t.Fatalf("second member Join() error = %v", err)
	}
	online, _ = presence.Online(ctx, roomID)
	if len(online) != 2 {
		t.Fatalf("online = %#v", online)
	}
	if !reflect.DeepEqual(sortedStrings(online), sortedStrings([]string{ticketUserID, second})) {
		t.Fatalf("online = %#v", online)
	}

	if err := presence.Leave(ctx, roomID, second); err != nil {
		t.Fatalf("Leave() error = %v", err)
	}
	online, _ = presence.Online(ctx, roomID)
	if len(online) != 1 || online[0] != ticketUserID {
		t.Fatalf("online after leave = %#v", online)
	}
}

func TestRoomPresenceExpiry(t *testing.T) {
	presence, server := newPresenceForTest(t)
	ctx := context.Background()

	other := "01JXXXXXXXXXXXXXXXXXXXXXX3"
	if err := presence.Join(ctx, roomID, ticketUserID); err != nil {
		t.Fatalf("Join() error = %v", err)
	}
	if err := presence.Join(ctx, roomID, other); err != nil {
		t.Fatalf("other Join() error = %v", err)
	}

	// Expire both entries by advancing the presence clock past the TTL, then
	// renew only one member as a heartbeat would.
	presence.now = func() time.Time { return time.Now().Add(RoomPresenceTTL * 2) }
	if err := presence.Join(ctx, roomID, ticketUserID); err != nil {
		t.Fatalf("renew Join() error = %v", err)
	}
	online, err := presence.Online(ctx, roomID)
	if err != nil {
		t.Fatalf("Online() error = %v", err)
	}
	if len(online) != 1 || online[0] != ticketUserID {
		t.Fatalf("online after expiry = %#v, want renewed member only", online)
	}
	_ = server
}

func TestRoomPresenceValidatesIDs(t *testing.T) {
	presence, _ := newPresenceForTest(t)
	ctx := context.Background()
	if err := presence.Join(ctx, "not-a-ulid", ticketUserID); err == nil {
		t.Fatalf("Join(invalid room) error = nil, want validation error")
	}
	if err := presence.Leave(ctx, roomID, "not-a-ulid"); err == nil {
		t.Fatalf("Leave(invalid user) error = nil, want validation error")
	}
	if _, err := presence.Online(ctx, "not-a-ulid"); err == nil {
		t.Fatalf("Online(invalid room) error = nil, want validation error")
	}
}

func TestRoomPresenceDisabled(t *testing.T) {
	var presence *RoomPresence
	if presence.Enabled() {
		t.Fatalf("nil presence must be disabled")
	}
	ctx := context.Background()
	if err := presence.Join(ctx, roomID, ticketUserID); err != nil {
		t.Fatalf("disabled Join() error = %v", err)
	}
	online, err := presence.Online(ctx, roomID)
	if err != nil || online != nil {
		t.Fatalf("disabled Online() = %#v, %v", online, err)
	}
}

func sortedStrings(values []string) []string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	return sorted
}
