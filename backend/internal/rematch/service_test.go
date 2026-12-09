package rematch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

type fakeGameRepository struct {
	session    sqlc.GameSession
	sessionErr error
	result     sqlc.GameResult
	resultErr  error
	player     sqlc.GamePlayer
	playerErr  error
	room       sqlc.GameRoom
	roomErr    error
	players    []sqlc.GamePlayer
	playersErr error
}

func (f *fakeGameRepository) GetGameSession(context.Context, string) (sqlc.GameSession, error) {
	return f.session, f.sessionErr
}

func (f *fakeGameRepository) GetGamePlayerByUser(
	context.Context,
	sqlc.GetGamePlayerByUserParams,
) (sqlc.GamePlayer, error) {
	return f.player, f.playerErr
}

func (f *fakeGameRepository) GetGameResultBySession(context.Context, string) (sqlc.GameResult, error) {
	return f.result, f.resultErr
}

func (f *fakeGameRepository) GetGameRoom(context.Context, string) (sqlc.GameRoom, error) {
	return f.room, f.roomErr
}

func (f *fakeGameRepository) ListGamePlayers(context.Context, string) ([]sqlc.GamePlayer, error) {
	return f.players, f.playersErr
}

type fakeRoomCreator struct {
	mu       sync.Mutex
	byKey    map[string]room.CreateResult
	requests []room.CreateInput
}

func (f *fakeRoomCreator) CreateRematch(
	_ context.Context,
	_ string,
	input room.CreateInput,
	idempotencyKey string,
	_ string,
) (room.CreateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byKey == nil {
		f.byKey = map[string]room.CreateResult{}
	}
	if existing, ok := f.byKey[idempotencyKey]; ok {
		existing.IdempotentReplay = true
		return existing, nil
	}
	f.requests = append(f.requests, input)
	result := room.CreateResult{
		Room: room.RoomView{
			ID:              "new-room",
			GameType:        input.GameType,
			ScriptVersionID: input.ScriptVersionID,
			Title:           input.Title,
			HostUserID:      "host-user",
			Visibility:      input.Visibility,
			Capacity:        input.Capacity,
			Status:          "waiting",
		},
		Member: room.MemberView{
			ID:           "new-member",
			UserID:       "host-user",
			Nickname:     "Host",
			RoomRole:     "host",
			MemberStatus: "joined",
		},
		RoomEventSeq: 1,
	}
	f.byKey[idempotencyKey] = result
	return result, nil
}

const testSourceGameID = "01M8GQGJ9N7M5FJ5KDQEMEPBE8"

func completedRematchFixture() (*fakeGameRepository, *fakeRoomCreator) {
	ruleTemplateID := "rule-template"
	repo := &fakeGameRepository{
		session: sqlc.GameSession{
			ID:              testSourceGameID,
			RoomID:          "source-room",
			Status:          "completed",
			ScriptVersionID: "script-version",
		},
		result: sqlc.GameResult{ID: "result"},
		player: sqlc.GamePlayer{
			ID:            "source-player",
			GameSessionID: testSourceGameID,
			UserID:        sql.NullString{String: "host-user", Valid: true},
			RuntimeStatus: "active",
		},
		room: sqlc.GameRoom{
			ID:              "source-room",
			ScriptVersionID: "script-version",
			GameType:        "script_murder",
			RuleTemplateID:  sql.NullString{String: ruleTemplateID, Valid: true},
			Title:           "Original Case",
			Visibility:      "password",
			CapacityMin:     2,
			CapacityMax:     2,
			ModeConfigJson:  json.RawMessage(`{"schema_version":"1.0.0","difficulty":"standard"}`),
		},
		players: []sqlc.GamePlayer{
			{
				ID:                  "source-player",
				GameSessionID:       testSourceGameID,
				UserID:              sql.NullString{String: "host-user", Valid: true},
				DisplayNameSnapshot: "Host",
				RuntimeStatus:       "active",
			},
			{
				ID:                  "second-player",
				GameSessionID:       testSourceGameID,
				UserID:              sql.NullString{String: "second-user", Valid: true},
				DisplayNameSnapshot: "Second",
				RuntimeStatus:       "left",
			},
		},
	}
	return repo, &fakeRoomCreator{}
}

func TestRematchCreatesNewRoomFromEndedGame(t *testing.T) {
	repo, rooms := completedRematchFixture()
	service := New(repo, rooms)

	result, err := service.Create(context.Background(), "host-user", testSourceGameID, "rematch-key")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if result.SourceGameID != testSourceGameID ||
		result.Room.ID != "new-room" ||
		result.Host.UserID != "host-user" {
		t.Fatalf("Create() result = %#v", result)
	}
	if len(rooms.requests) != 1 {
		t.Fatalf("CreateRematch calls = %d", len(rooms.requests))
	}
	input := rooms.requests[0]
	if input.ScriptVersionID != "script-version" ||
		input.Visibility != "private" ||
		input.Capacity.Min != 2 ||
		input.Capacity.Max != 2 ||
		!input.PrivacyConfirmed {
		t.Fatalf("rematch room input = %#v", input)
	}
	if input.RuleTemplateID == nil || *input.RuleTemplateID != "rule-template" {
		t.Fatalf("rule template = %#v", input.RuleTemplateID)
	}
	if input.ModeConfig["rematch_of_game_id"] != testSourceGameID {
		t.Fatalf("mode config = %#v", input.ModeConfig)
	}
	if len(result.ParticipantCandidates) != 2 ||
		result.ParticipantCandidates[0].CandidateStatus != "host" ||
		result.ParticipantCandidates[1].CandidateStatus != "candidate" {
		t.Fatalf("candidates = %#v", result.ParticipantCandidates)
	}
}

func TestRematchRejectsUnfinishedGame(t *testing.T) {
	repo, rooms := completedRematchFixture()
	repo.session.Status = "running"
	service := New(repo, rooms)

	_, err := service.Create(context.Background(), "host-user", testSourceGameID, "rematch-key")
	if !hasCode(err, "GAME_NOT_FINISHED") {
		t.Fatalf("Create() error = %v", err)
	}
	if len(rooms.requests) != 0 {
		t.Fatal("room was created for unfinished game")
	}
}

func TestRematchRejectsNonParticipant(t *testing.T) {
	repo, rooms := completedRematchFixture()
	repo.playerErr = &database.Error{Code: database.CodeNotFound, Message: "not found"}
	service := New(repo, rooms)

	_, err := service.Create(context.Background(), "outsider", testSourceGameID, "rematch-key")
	if !hasCode(err, "NOT_GAME_PLAYER") {
		t.Fatalf("Create() error = %v", err)
	}
	if len(rooms.requests) != 0 {
		t.Fatal("room was created for nonparticipant")
	}
}

func TestRematchSameIdempotencyKeyIsReplay(t *testing.T) {
	repo, rooms := completedRematchFixture()
	service := New(repo, rooms)

	first, err := service.Create(context.Background(), "host-user", testSourceGameID, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Create(context.Background(), "host-user", testSourceGameID, "same-key")
	if err != nil {
		t.Fatal(err)
	}
	if first.Replay || !second.Replay || first.Room.ID != second.Room.ID {
		t.Fatalf("first = %#v, second = %#v", first, second)
	}
	if len(rooms.requests) != 1 {
		t.Fatalf("room creation count = %d", len(rooms.requests))
	}
}

func TestRematchConcurrentSameKeyCreatesOneRoom(t *testing.T) {
	repo, rooms := completedRematchFixture()
	service := New(repo, rooms)

	const workers = 8
	results := make(chan Result, workers)
	errs := make(chan error, workers)
	var wait sync.WaitGroup
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			result, err := service.Create(
				context.Background(),
				"host-user",
				testSourceGameID,
				"concurrent-key",
			)
			results <- result
			errs <- err
		}()
	}
	wait.Wait()
	close(results)
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Create() error = %v", err)
		}
	}
	roomIDs := map[string]struct{}{}
	for result := range results {
		roomIDs[result.Room.ID] = struct{}{}
	}
	if len(roomIDs) != 1 || len(rooms.requests) != 1 {
		t.Fatalf("rooms = %#v, creation requests = %d", roomIDs, len(rooms.requests))
	}
}

func hasCode(err error, code string) bool {
	var appErr apperror.Error
	return errors.As(err, &appErr) && appErr.Code == code
}
