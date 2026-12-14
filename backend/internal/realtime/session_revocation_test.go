package realtime

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

func TestSessionRevokedEnvelopeAndControlChannel(t *testing.T) {
	timestamp := time.Date(2026, 12, 12, 8, 30, 0, 0, time.UTC)
	envelope, err := SessionRevokedEnvelope(timestamp, ticketUserID)
	if err != nil {
		t.Fatalf("SessionRevokedEnvelope() error = %v", err)
	}
	if envelope.EventType != "session.revoked" ||
		envelope.Stream != contracts.WebSocketStreamSystem ||
		string(envelope.StreamID) != ticketUserID ||
		envelope.Seq != 1 || envelope.GameID != nil ||
		!time.Time(envelope.Timestamp).Equal(timestamp) {
		t.Fatalf("envelope = %#v", envelope)
	}
	payload, ok := envelope.Payload.(map[string]any)
	if !ok || payload["reason"] != "logout" || len(payload) != 1 {
		t.Fatalf("payload = %#v", envelope.Payload)
	}

	channel, err := SystemControlChannel(ticketUserID)
	if err != nil || channel != "mv:realtime:v1:system:"+ticketUserID+":viewer:"+ticketUserID {
		t.Fatalf("SystemControlChannel() = %q, %v", channel, err)
	}
	if _, err = SystemControlChannel("not-a-ulid"); err == nil {
		t.Fatal("SystemControlChannel(invalid user) error = nil")
	}
}

func TestRedisFanoutPublishesSessionRevocation(t *testing.T) {
	client, server := newTicketTestRedis(t)
	defer client.Close()
	fanout := NewRedisFanout(client)
	channel, err := SystemControlChannel(ticketUserID)
	if err != nil {
		t.Fatalf("SystemControlChannel() error = %v", err)
	}
	subscriber := goredis.NewClient(&goredis.Options{Addr: server.Addr()}).Subscribe(context.Background(), channel)
	t.Cleanup(func() { _ = subscriber.Close() })
	if _, err = subscriber.Receive(context.Background()); err != nil {
		t.Fatalf("subscribe confirmation error = %v", err)
	}

	if err = fanout.PublishSessionRevocation(context.Background(), ticketUserID); err != nil {
		t.Fatalf("PublishSessionRevocation() error = %v", err)
	}
	message, err := subscriber.Receive(context.Background())
	if err != nil {
		t.Fatalf("Receive() error = %v", err)
	}
	payload, ok := message.(*goredis.Message)
	if !ok || payload.Channel != channel {
		t.Fatalf("message = %#v", message)
	}
	var envelope contracts.WebSocketEnvelope
	if err = json.Unmarshal([]byte(payload.Payload), &envelope); err != nil {
		t.Fatalf("decode payload error = %v", err)
	}
	if envelope.EventType != "session.revoked" || string(envelope.StreamID) != ticketUserID {
		t.Fatalf("published envelope = %#v", envelope)
	}
}

func TestRegistryRevokeUserClosesMatchingConnections(t *testing.T) {
	registry := NewConnectionRegistry()
	writer := &recordingWriter{}
	otherWriter := &recordingWriter{}
	_ = registry.Register("conn-owned", validClaimsForGame(), writer)
	otherClaims := validClaimsForGame()
	otherClaims.UserID = id.ULIDGenerator{}.New()
	_ = registry.Register("conn-other", otherClaims, otherWriter)

	delivered, channels := registry.RevokeUser(ticketUserID, mustSessionRevokedEnvelope(t))
	if delivered != 1 || len(channels) != 1 {
		t.Fatalf("RevokeUser() = %d/%#v", delivered, channels)
	}
	waitForWriterCount(t, writer, 1)
	if writer.count() != 1 || otherWriter.count() != 0 {
		t.Fatalf("writers = %d/%d", writer.count(), otherWriter.count())
	}
	if _, registered := registry.cons["conn-owned"]; registered {
		t.Fatal("revoked connection stayed registered")
	}
	if _, registered := registry.cons["conn-other"]; !registered {
		t.Fatal("unrelated connection was removed")
	}
}

func mustSessionRevokedEnvelope(t *testing.T) contracts.WebSocketEnvelope {
	t.Helper()
	envelope, err := SessionRevokedEnvelope(time.Now().UTC(), ticketUserID)
	if err != nil {
		t.Fatalf("SessionRevokedEnvelope() error = %v", err)
	}
	return envelope
}
func TestPushBridgeClosesAuthorizedUser(t *testing.T) {
	server, client, ticketService, apiServer := newPushBridgeTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.bridge.Run(ctx)

	firstIssue, err := ticketService.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue(first) error = %v", err)
	}
	secondIssue, err := ticketService.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue(second) error = %v", err)
	}

	first, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+firstIssue.Ticket)
	if err != nil {
		t.Fatalf("Dial(first) error = %v", err)
	}
	defer first.Close()
	second, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+secondIssue.Ticket)
	if err != nil {
		t.Fatalf("Dial(second) error = %v", err)
	}
	defer second.Close()
	for _, conn := range []*websocket.Conn{first, second} {
		if envelope := readEnvelope(t, conn); envelope.EventType != "server.ready" {
			t.Fatalf("ready event = %#v", envelope)
		}
	}

	// Allow the process-local bridge to subscribe to the auto-attached user
	// control topic before the API emits the cross-instance signal.
	time.Sleep(100 * time.Millisecond)
	if err = NewRedisFanout(client).PublishSessionRevocation(ctx, ticketUserID); err != nil {
		t.Fatalf("PublishSessionRevocation() error = %v", err)
	}
	for index, conn := range []*websocket.Conn{first, second} {
		envelope := readEnvelope(t, conn)
		if envelope.EventType != "session.revoked" || envelope.Stream != contracts.WebSocketStreamSystem ||
			string(envelope.StreamID) != ticketUserID {
			t.Fatalf("connection %d event = %#v", index, envelope)
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, readErr := conn.ReadMessage(); readErr == nil {
			t.Fatalf("connection %d was not closed", index)
		}
	}
}
func TestSessionRevocationAcrossRealtimeInstances(t *testing.T) {
	client, _ := newTicketTestRedis(t)
	defer client.Close()
	ctx := context.Background()

	rooms := &fakeRoomTicketSource{projection: validRoomProjection(ticketUserID)}
	games := &fakeTicketGameSource{projection: validGameProjection()}
	type instance struct {
		api *httptest.Server
	}
	instances := make([]instance, 0, 2)
	for range 2 {
		store := NewTicketStore(client)
		_ = NewTicketService(
			rooms,
			games,
			&fakeGameRoomSource{roomID: ticketRoomID},
			store,
			nil,
			"ws://127.0.0.1:8081/ws/v1",
		)
		registry := NewConnectionRegistry()
		bridge := NewPushBridge(client, registry)
		wsServer := NewWebSocketServer(
			store,
			NewGameSnapshotProvider(games),
			NewRoomSnapshotProvider(rooms),
			registry,
			bridge,
			nil,
			nil,
		)
		api := httptest.NewServer(wsServer)
		t.Cleanup(func() {
			api.Close()
			_ = bridge.Close()
		})
		go bridge.Run(ctx)
		instances = append(instances, instance{api: api})
	}

	connections := make([]*websocket.Conn, 0, len(instances))
	for index, runtime := range instances {
		ticket, err := NewTicketService(
			rooms,
			games,
			&fakeGameRoomSource{roomID: ticketRoomID},
			NewTicketStore(client),
			nil,
			"ws://127.0.0.1:8081/ws/v1",
		).Issue(ctx, ticketUserID, TicketIssueInput{
			RoomID:          ticketRoomID,
			ProtocolVersion: ProtocolVersion,
		})
		if err != nil {
			t.Fatalf("Issue(instance %d) error = %v", index, err)
		}
		conn, _, err := dialRealtime(t, newWebsocketURL(runtime.api), nil, ProtocolVersion, ticketSubprotocolPrefix+ticket.Ticket)
		if err != nil {
			t.Fatalf("Dial(instance %d) error = %v", index, err)
		}
		defer conn.Close()
		connections = append(connections, conn)
	}

	time.Sleep(100 * time.Millisecond)
	if err := NewRedisFanout(client).PublishSessionRevocation(ctx, ticketUserID); err != nil {
		t.Fatalf("PublishSessionRevocation() error = %v", err)
	}
	for index, conn := range connections {
		if envelope := readEnvelope(t, conn); envelope.EventType != "server.ready" {
			t.Fatalf("instance %d ready event = %#v", index, envelope)
		}
		envelope := readEnvelope(t, conn)
		if envelope.EventType != "session.revoked" || envelope.Stream != contracts.WebSocketStreamSystem ||
			string(envelope.StreamID) != ticketUserID {
			t.Fatalf("instance %d event = %#v", index, envelope)
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, readErr := conn.ReadMessage(); readErr == nil {
			t.Fatalf("instance %d connection was not closed", index)
		}
	}
}
