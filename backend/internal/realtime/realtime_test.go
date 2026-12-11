package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

var (
	gameID       = "01JZZZZZZZZZZZZZZZZZZZZZZZ"
	connectionID = "01JYYYYYYYYYYYYYYYYYYYYYYY"
	roomID       = "01JXXXXXXXXXXXXXXXXXXXXXXX"
)

func validGameEnvelope() contracts.WebSocketEnvelope {
	gameID := contracts.GameID(gameID)
	return contracts.WebSocketEnvelope{
		EventID:       contracts.EventID("01JWWWWWWWWWWWWWWWWWWWWWWW"),
		EventType:     "game.clue_unlocked",
		Stream:        contracts.WebSocketStreamGame,
		StreamID:      contracts.Ulid(gameID),
		Seq:           7,
		SchemaVersion: 1,
		GameID:        &gameID,
		Timestamp:     contracts.Timestamp(time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC)),
		Payload:       map[string]any{"title": "ticket"},
	}
}

func TestValidateEnvelope(t *testing.T) {
	valid := validGameEnvelope()
	if err := validateEnvelope(valid); err != nil {
		t.Fatalf("validateEnvelope() error = %v", err)
	}

	nonGame := valid
	nonGame.Stream = contracts.WebSocketStreamRoom
	nonGame.StreamID = contracts.Ulid(roomID)
	nonGame.GameID = nil
	if err := validateEnvelope(nonGame); err != nil {
		t.Fatalf("validateEnvelope(room) error = %v", err)
	}

	missingGame := valid
	missingGame.GameID = nil
	if err := validateEnvelope(missingGame); !hasCode(err, "PROTOCOL_UNSUPPORTED") {
		t.Fatalf("validateEnvelope(missing game) error = %v", err)
	}

	gameIDValue := contracts.GameID(gameID)
	gameOnChat := nonGame
	gameOnChat.GameID = &gameIDValue
	if err := validateEnvelope(gameOnChat); !hasCode(err, "PROTOCOL_UNSUPPORTED") {
		t.Fatalf("validateEnvelope(game id on room) error = %v", err)
	}

	mismatchedGame := valid
	mismatchedGame.StreamID = contracts.Ulid(roomID)
	if err := validateEnvelope(mismatchedGame); !hasCode(err, "PROTOCOL_UNSUPPORTED") {
		t.Fatalf("validateEnvelope(stream mismatch) error = %v", err)
	}
}

func TestChannelFor(t *testing.T) {
	channel, err := ChannelFor(contracts.WebSocketStreamGame, gameID)
	if err != nil || channel != "mv:realtime:v1:game:"+gameID {
		t.Fatalf("ChannelFor() = %q, %v", channel, err)
	}
	if _, err = ChannelFor("invalid", roomID); !hasCode(err, "PROTOCOL_UNSUPPORTED") {
		t.Fatalf("ChannelFor(invalid) error = %v", err)
	}
}

func TestRedisFanoutPublishEnvelope(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: server.Addr()}))
	t.Cleanup(func() { _ = client.Close() })

	fanout := NewRedisFanout(client)
	channel, err := ChannelFor(contracts.WebSocketStreamGame, gameID)
	if err != nil {
		t.Fatalf("ChannelFor() error = %v", err)
	}
	subscriber := goredis.NewClient(&goredis.Options{Addr: server.Addr()}).Subscribe(context.Background(), channel)
	t.Cleanup(func() { _ = subscriber.Close() })
	if _, err = subscriber.Receive(context.Background()); err != nil {
		t.Fatalf("subscribe confirmation error = %v", err)
	}

	envelope := validGameEnvelope()
	published, err := fanout.PublishEnvelope(context.Background(), envelope)
	if err != nil {
		t.Fatalf("PublishEnvelope() error = %v", err)
	}
	if published.Channel != channel || published.ReceiverCount != 1 {
		t.Fatalf("published = %+v, want channel %s and 1 receiver", published, channel)
	}
	message, err := subscriber.Receive(context.Background())
	if err != nil {
		t.Fatalf("Receive() error = %v", err)
	}
	payload, ok := message.(*goredis.Message)
	if !ok || payload.Channel != channel {
		t.Fatalf("message type/channel = %T/%s", message, channel)
	}
	var publishedEnvelope contracts.WebSocketEnvelope
	if err = json.Unmarshal([]byte(payload.Payload), &publishedEnvelope); err != nil {
		t.Fatalf("decode payload error = %v", err)
	}
	if publishedEnvelope.EventID != envelope.EventID || publishedEnvelope.Seq != envelope.Seq {
		t.Fatalf("published envelope = %+v", publishedEnvelope)
	}
}

func TestRedisFanoutRejectsInvalidEnvelope(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: server.Addr()}))
	t.Cleanup(func() { _ = client.Close() })
	fanout := NewRedisFanout(client)
	envelope := validGameEnvelope()
	channel, _ := ChannelFor(envelope.Stream, string(envelope.StreamID))
	envelope.GameID = nil
	_, err := fanout.PublishEnvelope(context.Background(), envelope)
	if !hasCode(err, "PROTOCOL_UNSUPPORTED") {
		t.Fatalf("PublishEnvelope() error = %v", err)
	}
	if server.PubSubNumSub(channel)[channel] != 0 {
		t.Fatal("invalid envelope reached Redis")
	}
}

func TestRedisFanoutReady(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: server.Addr()}))
	t.Cleanup(func() { _ = client.Close() })
	fanout := NewRedisFanout(client)
	channel, err := ChannelFor(contracts.WebSocketStreamSystem, connectionID)
	if err != nil {
		t.Fatalf("ChannelFor() error = %v", err)
	}
	subscriber := goredis.NewClient(&goredis.Options{Addr: server.Addr()}).Subscribe(context.Background(), channel)
	t.Cleanup(func() { _ = subscriber.Close() })
	if _, err = subscriber.Receive(context.Background()); err != nil {
		t.Fatalf("subscribe confirmation error = %v", err)
	}
	published, err := fanout.Ready(context.Background(), connectionID, map[string]any{"heartbeat_interval_ms": 25000})
	if err != nil || published.Channel != channel {
		t.Fatalf("Ready() = %+v, %v", published, err)
	}
	message, err := subscriber.Receive(context.Background())
	if err != nil {
		t.Fatalf("Receive() error = %v", err)
	}
	if payload, ok := message.(*goredis.Message); !ok || payload.Channel != channel {
		t.Fatalf("message = %#v", message)
	}
}

func TestGameSnapshotProvider(t *testing.T) {
	source := &fakeGameSource{}
	provider := NewGameSnapshotProvider(source)
	snapshot, err := provider.Snapshot(context.Background(), "user-1", gameID, 4, 100)
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}
	if source.actor != "user-1" || source.after != 4 || source.limit != 100 {
		t.Fatalf("source args = %q/%d/%d", source.actor, source.after, source.limit)
	}
	if snapshot.CurrentSeq != source.page.CurrentSeq || snapshot.StateVersion != source.page.StateVersion {
		t.Fatal("snapshot cursor mismatch")
	}
	if len(snapshot.Events) != len(source.page.Events) {
		t.Fatal("snapshot events mismatch")
	}
}

func TestGameSnapshotProviderRetriesCoherence(t *testing.T) {
	source := &fakeGameSource{changing: true}
	provider := NewGameSnapshotProvider(source)
	_, err := provider.Snapshot(context.Background(), "user-1", gameID, 0, 100)
	if !hasCode(err, "DEPENDENCY_ERROR") {
		t.Fatalf("Snapshot() error = %v, want retryable coherence failure", err)
	}
	if source.calls < 3 {
		t.Fatalf("calls = %d, want coherence retry", source.calls)
	}
}

func TestGameEnvelope(t *testing.T) {
	view := runtime.EventView{
		EventID:       string(validGameEnvelope().EventID),
		EventType:     "game.clue_unlocked",
		Stream:        "game",
		StreamID:      gameID,
		Seq:           7,
		SchemaVersion: 1,
		GameID:        gameID,
		Timestamp:     time.Date(2026, 12, 10, 4, 0, 0, 0, time.UTC),
		Payload:       map[string]any{"title": "ticket"},
	}
	envelope, err := GameEnvelope(view)
	if err != nil {
		t.Fatalf("GameEnvelope() error = %v", err)
	}
	if envelope.Stream != contracts.WebSocketStreamGame || envelope.Seq != 7 {
		t.Fatalf("GameEnvelope() = %+v", envelope)
	}
}

type fakeGameSource struct {
	projection runtime.Projection
	page       runtime.EventPage
	actor      string
	gameID     string
	after      uint64
	limit      int
	calls      int
	changing   bool
}

func (f *fakeGameSource) Projection(_ context.Context, _ string, _ string) (runtime.Projection, error) {
	f.calls++
	if f.changing {
		f.projection = runtime.Projection{
			GameID:       gameID,
			EventSeq:     uint64(f.calls + 10),
			StateVersion: uint64(f.calls),
		}
		return f.projection, nil
	}
	f.projection = runtime.Projection{GameID: gameID, EventSeq: 9, StateVersion: 3}
	return f.projection, nil
}

func (f *fakeGameSource) Events(_ context.Context, actor string, gameIDValue string, after uint64, limit int) (runtime.EventPage, error) {
	f.actor, f.gameID, f.after, f.limit = actor, gameIDValue, after, limit
	if f.changing {
		f.page = runtime.EventPage{CurrentSeq: 99, StateVersion: 99}
		return f.page, nil
	}
	f.page = runtime.EventPage{Events: []runtime.EventView{{Seq: 7}}, CurrentSeq: 9, StateVersion: 3}
	return f.page, nil
}

func hasCode(err error, code string) bool {
	var appErr apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code == code
	}
	return false
}

func TestViewerChannelFor(t *testing.T) {
	viewerID := "01JVVVVVVVVVVVVVVVVVVVVVVV"
	channel, err := ViewerChannelFor(contracts.WebSocketStreamGame, gameID, viewerID)
	if err != nil || channel != "mv:realtime:v1:game:"+gameID+":viewer:"+viewerID {
		t.Fatalf("ViewerChannelFor() = %q, %v", channel, err)
	}
	if _, err = ViewerChannelFor(contracts.WebSocketStreamGame, gameID, "not-a-ulid"); !hasCode(err, "PROTOCOL_UNSUPPORTED") {
		t.Fatalf("ViewerChannelFor(invalid viewer) error = %v", err)
	}
}

func TestRedisFanoutPublishGameEventForViewer(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(goredis.NewClient(&goredis.Options{Addr: server.Addr()}))
	t.Cleanup(func() { _ = client.Close() })
	fanout := NewRedisFanout(client)

	viewerID := "01JVVVVVVVVVVVVVVVVVVVVVVV"
	channel, err := ViewerChannelFor(contracts.WebSocketStreamGame, gameID, viewerID)
	if err != nil {
		t.Fatalf("ViewerChannelFor() error = %v", err)
	}
	subscriber := goredis.NewClient(&goredis.Options{Addr: server.Addr()}).Subscribe(context.Background(), channel)
	t.Cleanup(func() { _ = subscriber.Close() })
	if _, err = subscriber.Receive(context.Background()); err != nil {
		t.Fatalf("subscribe confirmation error = %v", err)
	}

	view := runtime.EventView{
		EventID:       string(validGameEnvelope().EventID),
		EventType:     validGameEnvelope().EventType,
		Stream:        string(validGameEnvelope().Stream),
		StreamID:      string(validGameEnvelope().StreamID),
		Seq:           uint64(validGameEnvelope().Seq),
		SchemaVersion: validGameEnvelope().SchemaVersion,
		GameID:        string(contracts.GameID(gameID)),
		Timestamp:     time.Time(validGameEnvelope().Timestamp),
		Payload:       map[string]any{"title": "ticket"},
	}
	if err := fanout.PublishGameEventForViewer(context.Background(), viewerID, view); err != nil {
		t.Fatalf("PublishGameEventForViewer() error = %v", err)
	}
	if server.PubSubNumSub("mv:realtime:v1:game:" + gameID)["mv:realtime:v1:game:"+gameID] != 0 {
		t.Fatal("viewer event reached the shared game channel")
	}
	message, err := subscriber.Receive(context.Background())
	if err != nil {
		t.Fatalf("Receive() error = %v", err)
	}
	payload, ok := message.(*goredis.Message)
	if !ok || payload.Channel != channel {
		t.Fatalf("message type/channel = %T/%s", message, channel)
	}
}
