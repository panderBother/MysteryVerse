package realtime

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

func waitForWriterCount(t *testing.T, writer *recordingWriter, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if writer.count() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("writer count = %d, want %d", writer.count(), want)
}

type recordingWriter struct {
	mu    sync.Mutex
	items []contracts.WebSocketEnvelope
	fail  bool
}

func (w *recordingWriter) WriteJSON(value any) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fail {
		return context.Canceled
	}
	w.items = append(w.items, value.(contracts.WebSocketEnvelope))
	return nil
}

func (w *recordingWriter) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.items)
}

type blockingWriter struct {
	release chan struct{}
	begun   chan struct{}
	once    sync.Once
}

func (w *blockingWriter) WriteJSON(value any) error {
	w.once.Do(func() { close(w.begun) })
	<-w.release
	return nil
}

func validClaimsForGame() TicketClaims {
	return TicketClaims{UserID: ticketUserID, RoomID: ticketRoomID, GameID: ticketGameID}
}

func TestRegistryEnqueueClosesSlowConsumer(t *testing.T) {
	registry := NewConnectionRegistry()
	writer := &blockingWriter{release: make(chan struct{}), begun: make(chan struct{})}
	state := registry.Register("conn-1", validClaimsForGame(), writer)
	defer registry.Unregister("conn-1")

	state.Subscribe(contracts.WebSocketStreamGame, ticketGameID)
	envelope := validGameEnvelope()

	// The pump drains one envelope and blocks inside the writer; keep pushing
	// until the bounded queue overflows and the connection is closed.
	failures := 0
	for index := 0; index < connectionQueueSize+200; index++ {
		if !state.enqueue(envelope) {
			failures++
		}
	}
	if failures == 0 {
		t.Fatal("slow consumer was never closed")
	}
	if !state.enqueue(envelope) {
		// All later enqueues must fail: the connection is closed.
	} else {
		t.Fatal("enqueue succeeded after close")
	}
	close(writer.release)
	registry.Unregister("conn-1")
}

func TestRegistryMatchesClaimsAndSubscriptions(t *testing.T) {
	registry := NewConnectionRegistry()
	writer := &recordingWriter{}
	state := registry.Register("conn-1", validClaimsForGame(), writer)
	defer registry.Unregister("conn-1")
	state.Subscribe(contracts.WebSocketStreamRoom, ticketRoomID)
	state.Subscribe(contracts.WebSocketStreamGame, ticketGameID)

	// Room stream: matching claims and subscription are delivered.
	delivered := registry.Enqueue(contracts.WebSocketStreamRoom, ticketRoomID, "", validGameEnvelope())
	if delivered != 1 {
		t.Fatalf("room delivery = %d", delivered)
	}
	waitForWriterCount(t, writer, 1)

	// Room stream for another room is not delivered to this connection.
	otherRoom := id.ULIDGenerator{}.New()
	if delivered = registry.Enqueue(contracts.WebSocketStreamRoom, otherRoom, "", validGameEnvelope()); delivered != 0 {
		t.Fatalf("foreign room delivery = %d", delivered)
	}

	// Game events are viewer-directed: only the matching viewer receives them.
	if delivered = registry.Enqueue(contracts.WebSocketStreamGame, ticketGameID, "01JUUUUUUUUUUUUUUUUUUUUUUU", validGameEnvelope()); delivered != 0 {
		t.Fatalf("foreign viewer delivery = %d", delivered)
	}
	if delivered = registry.Enqueue(contracts.WebSocketStreamGame, ticketGameID, ticketUserID, validGameEnvelope()); delivered != 1 {
		t.Fatalf("viewer delivery = %d", delivered)
	}
	waitForWriterCount(t, writer, 2)

	// Unsubscribed streams never receive push.
	state2 := registry.Register("conn-2", validClaimsForGame(), writer)
	defer registry.Unregister("conn-2")
	if delivered = registry.Enqueue(contracts.WebSocketStreamGame, ticketGameID, ticketUserID, validGameEnvelope()); delivered != 1 {
		t.Fatalf("unsubscribed game delivery = %d", delivered)
	}
	_ = state2
}

func TestParseRealtimeChannel(t *testing.T) {
	stream, streamID, viewer, err := parseRealtimeChannel("mv:realtime:v1:room:" + ticketRoomID)
	if err != nil || stream != contracts.WebSocketStreamRoom || streamID != ticketRoomID || viewer != "" {
		t.Fatalf("parse room channel = %#v, %v", stream, err)
	}
	stream, streamID, viewer, err = parseRealtimeChannel(
		"mv:realtime:v1:game:" + ticketGameID + ":viewer:" + ticketUserID)
	if err != nil || stream != contracts.WebSocketStreamGame || streamID != ticketGameID || viewer != ticketUserID {
		t.Fatalf("parse viewer channel = %#v, %v", stream, err)
	}
	if _, _, _, err = parseRealtimeChannel("other:namespace:room:" + ticketRoomID); err == nil {
		t.Fatal("foreign namespace accepted")
	}
	if _, _, _, err = parseRealtimeChannel("mv:realtime:v1:room:not-an-ulid"); err == nil {
		t.Fatal("invalid stream id accepted")
	}
	if _, _, _, err = parseRealtimeChannel("mv:realtime:v1:bogus:" + ticketRoomID); err == nil {
		t.Fatal("unsupported stream accepted")
	}
	if _, _, _, err = parseRealtimeChannel("mv:realtime:v1:game:" + ticketGameID + ":viewer:not-an-ulid"); err == nil {
		t.Fatal("invalid viewer id accepted")
	}
}

func TestPushBridgeDisabled(t *testing.T) {
	bridge := NewPushBridge(nil, NewConnectionRegistry())
	if bridge.Enabled() {
		t.Fatal("nil client bridge must be disabled")
	}
	if err := bridge.Subscribe(context.Background(), "any"); err != nil {
		t.Fatalf("disabled Subscribe error = %v", err)
	}
	bridge.Unsubscribe(context.Background(), "any")
	bridge.Run(context.Background())
	if err := bridge.Close(); err != nil {
		t.Fatalf("disabled Close error = %v", err)
	}
}

func TestPushBridgeRefCountsSharedChannels(t *testing.T) {
	client, _ := newTicketTestRedis(t)
	defer client.Close()
	defer client.Close()
	registry := NewConnectionRegistry()
	bridge := NewPushBridge(client, registry)
	defer bridge.Close()
	channel := "mv:realtime:v1:room:" + ticketRoomID

	if err := bridge.Subscribe(context.Background(), channel); err != nil {
		t.Fatalf("Subscribe error = %v", err)
	}
	if err := bridge.Subscribe(context.Background(), channel); err != nil {
		t.Fatalf("second Subscribe error = %v", err)
	}
	bridge.Unsubscribe(context.Background(), channel)
	bridge.Unsubscribe(context.Background(), channel)
	// Extra unsubscribe is a no-op, not an error.
	bridge.Unsubscribe(context.Background(), channel)

	// All operations are no-ops against miniredis once the subscription was
	// released; ref-counting must not panic or double-close.
}
