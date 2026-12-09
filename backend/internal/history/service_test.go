package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

const testGameID = "01M8GQGJ9N7M5FJ5KDQEMEPBE8"

type fakeRepository struct {
	historyRows   []sqlc.ListGameHistoryByUserRow
	historyErr    error
	historyParams sqlc.ListGameHistoryByUserParams
	total         int64
	summary       []sqlc.SummarizeGameHistoryByUserRow
	session       sqlc.GameSession
	sessionErr    error
	player        sqlc.GamePlayer
	playerErr     error
	result        sqlc.GameResult
	resultErr     error
	scriptInfo    sqlc.GetScriptInfoByVersionIDRow
	scriptErr     error
	players       []sqlc.GamePlayer
	roles         []sqlc.GameRole
	payload       sqlc.SecretPayload
	payloadErr    error
}

func (f *fakeRepository) ListGameHistoryByUser(
	_ context.Context,
	params sqlc.ListGameHistoryByUserParams,
) ([]sqlc.ListGameHistoryByUserRow, error) {
	f.historyParams = params
	if f.historyErr != nil {
		return nil, f.historyErr
	}
	return f.historyRows, nil
}

func (f *fakeRepository) CountGameHistoryByUser(context.Context, sql.NullString) (int64, error) {
	return f.total, nil
}

func (f *fakeRepository) SummarizeGameHistoryByUser(
	context.Context,
	sql.NullString,
) ([]sqlc.SummarizeGameHistoryByUserRow, error) {
	return f.summary, nil
}

func (f *fakeRepository) GetGameSession(context.Context, string) (sqlc.GameSession, error) {
	return f.session, f.sessionErr
}

func (f *fakeRepository) GetGamePlayerByUser(
	context.Context,
	sqlc.GetGamePlayerByUserParams,
) (sqlc.GamePlayer, error) {
	return f.player, f.playerErr
}

func (f *fakeRepository) GetGameResultBySession(context.Context, string) (sqlc.GameResult, error) {
	return f.result, f.resultErr
}

func (f *fakeRepository) GetScriptInfoByVersionID(
	context.Context,
	string,
) (sqlc.GetScriptInfoByVersionIDRow, error) {
	return f.scriptInfo, f.scriptErr
}

func (f *fakeRepository) ListGamePlayers(context.Context, string) ([]sqlc.GamePlayer, error) {
	return f.players, nil
}

func (f *fakeRepository) ListGameRoles(context.Context, string) ([]sqlc.GameRole, error) {
	return f.roles, nil
}

func (f *fakeRepository) GetSecretPayload(context.Context, string) (sqlc.SecretPayload, error) {
	return f.payload, f.payloadErr
}

// stubCipher satisfies cipherIface without touching the real secret store.
// It decrypts every payload into a deterministic role identity.
type stubCipher struct{}

func (stubCipher) Open(_ secret.Sealed, _ string) ([]byte, error) {
	return []byte(`{"character_id":"character-me","display_name":"Detective"}`), nil
}
func notFoundErr() error {
	return &database.Error{Code: database.CodeNotFound}
}

func winnerJSON(team string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"team":%q}`, team))
}

func historyRow(gameID string, status string, faction string, team string) sqlc.ListGameHistoryByUserRow {
	return sqlc.ListGameHistoryByUserRow{
		GameID:          gameID,
		RoomID:          "room-1",
		GameType:        "script_murder",
		GameStatus:      status,
		ScriptVersionID: "version-1",
		ScriptID:        "script-1",
		ScriptTitle:     "Night Train",
		ResultCode:      "murder_solved",
		WinnerTeamJson:  winnerJSON(team),
		SettledAt:       time.Now(),
		MyFaction:       sql.NullString{String: faction, Valid: faction != ""},
		PlayerCount:     2,
	}
}

func TestListReturnsItemsAndStats(t *testing.T) {
	repo := &fakeRepository{
		historyRows: []sqlc.ListGameHistoryByUserRow{
			historyRow(testGameID, "completed", "civilian", "innocents"),
		},
		total: 1,
		summary: []sqlc.SummarizeGameHistoryByUserRow{
			{MyFaction: sql.NullString{String: "civilian", Valid: true}, WinnerTeam: winnerJSON("innocents"), GameCount: 1},
		},
	}
	service := New(repo, nil)

	result, err := service.List(context.Background(), "user-1", 1, 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Items) != 1 || result.Items[0].GameID != testGameID {
		t.Fatalf("items = %#v", result.Items)
	}
	if result.Items[0].Outcome != outcomeWin {
		t.Fatalf("outcome = %q, want win", result.Items[0].Outcome)
	}
	if result.Stats.TotalGames != 1 || result.Stats.CompletedGames != 1 || result.Stats.Wins != 1 {
		t.Fatalf("stats = %#v", result.Stats)
	}
	if repo.historyParams.UserID.String != "user-1" || repo.historyParams.Limit != 10 {
		t.Fatalf("query params = %#v", repo.historyParams)
	}
}

func TestListPaginationBounds(t *testing.T) {
	service := New(&fakeRepository{}, nil)
	if _, err := service.List(context.Background(), "user-1", 0, 10); err == nil {
		t.Fatal("page 0 must fail")
	}
	if _, err := service.List(context.Background(), "user-1", 1, 0); err == nil {
		t.Fatal("page_size 0 must fail")
	}
	if _, err := service.List(context.Background(), "user-1", 1, 51); err == nil {
		t.Fatal("page_size 51 must fail")
	}
	page, size, err := ParsePagination("3", "25")
	if err != nil || page != 3 || size != 25 {
		t.Fatalf("ParsePagination() = %d, %d, %v", page, size, err)
	}
	if _, _, err := ParsePagination("abc", ""); err == nil {
		t.Fatal("non-numeric page must fail")
	}
	if _, _, err := ParsePagination("", "-1"); err == nil {
		t.Fatal("negative page_size must fail")
	}
}

func TestListEmptyHistory(t *testing.T) {
	service := New(&fakeRepository{total: 0}, nil)
	result, err := service.List(context.Background(), "user-1", 1, 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if result.Items == nil || len(result.Items) != 0 {
		t.Fatalf("items = %#v, want empty slice", result.Items)
	}
	if result.Stats.CompletedGames != 0 || result.Stats.Wins != 0 {
		t.Fatalf("stats = %#v", result.Stats)
	}
}

func TestListAbortedGameIsNotWin(t *testing.T) {
	repo := &fakeRepository{
		historyRows: []sqlc.ListGameHistoryByUserRow{
			historyRow(testGameID, "aborted", "civilian", "none"),
		},
		total: 1,
	}
	service := New(repo, nil)
	result, err := service.List(context.Background(), "user-1", 1, 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if result.Items[0].Outcome != outcomeUnknown {
		t.Fatalf("outcome = %q, want unknown", result.Items[0].Outcome)
	}
	if result.Stats.CompletedGames != 0 {
		t.Fatalf("aborted game counted as completed: %#v", result.Stats)
	}
}

func TestListRepositoryErrorMapsToDependency(t *testing.T) {
	service := New(&fakeRepository{historyErr: errors.New("boom")}, nil)
	_, err := service.List(context.Background(), "user-1", 1, 10)
	var appErr apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != "DEPENDENCY_ERROR" {
		t.Fatalf("error = %v", err)
	}
}

func TestDetailReturnsSettlementView(t *testing.T) {
	now := time.Now()
	repo := &fakeRepository{
		session: sqlc.GameSession{
			ID:              testGameID,
			RoomID:          "room-1",
			GameType:        "script_murder",
			Status:          "completed",
			ScriptVersionID: "version-1",
			StartedAt:       now.Add(-2 * time.Hour),
			EndedAt:         sql.NullTime{Time: now, Valid: true},
		},
		player: sqlc.GamePlayer{
			ID:                  "player-me",
			GameSessionID:       testGameID,
			UserID:              sql.NullString{String: "user-1", Valid: true},
			DisplayNameSnapshot: "Me",
			RuntimeStatus:       "active",
		},
		result: sqlc.GameResult{
			ID:             "result-1",
			ResultCode:     "murder_solved",
			WinnerTeamJson: winnerJSON("innocents"),
			SummaryJson:    json.RawMessage(`{"rounds":3}`),
		},
		scriptInfo: sqlc.GetScriptInfoByVersionIDRow{
			ScriptVersionID: "version-1",
			ScriptID:        "script-1",
			ScriptTitle:     "Night Train",
			ScriptGameType:  "script_murder",
		},
		players: []sqlc.GamePlayer{
			{
				ID:                  "player-me",
				GameSessionID:       testGameID,
				SeatNo:              1,
				DisplayNameSnapshot: "Me",
				RuntimeStatus:       "active",
			},
			{
				ID:                  "player-other",
				GameSessionID:       testGameID,
				SeatNo:              2,
				DisplayNameSnapshot: "Other",
				RuntimeStatus:       "active",
			},
		},
		roles: []sqlc.GameRole{
			{
				ID:               "role-me",
				GameSessionID:    testGameID,
				PlayerID:         sql.NullString{String: "player-me", Valid: true},
				FactionKey:       "civilian",
				AssignmentStatus: "revealed",
				SecretPayloadID:  "payload-me",
			},
			{
				ID:               "role-other",
				GameSessionID:    testGameID,
				PlayerID:         sql.NullString{String: "player-other", Valid: true},
				FactionKey:       "culprit",
				AssignmentStatus: "revealed",
				SecretPayloadID:  "payload-other",
			},
		},
	}
	service := New(repo, &stubCipher{})

	detail, err := service.Detail(context.Background(), "user-1", testGameID)
	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}
	if detail.ScriptTitle != "Night Train" || detail.WinnerTeam != "innocents" {
		t.Fatalf("detail = %#v", detail)
	}
	if detail.Outcome != outcomeWin {
		t.Fatalf("outcome = %q, want win", detail.Outcome)
	}
	if detail.MyRole == nil || detail.MyRole.CharacterID != "character-me" {
		t.Fatalf("my_role = %#v", detail.MyRole)
	}
	if len(detail.Players) != 2 {
		t.Fatalf("players = %#v", detail.Players)
	}
	if detail.Players[0].Role == nil || detail.Players[1].Role == nil {
		t.Fatalf("revealed roles must be visible: %#v", detail.Players)
	}
	if detail.DurationSeconds == nil || *detail.DurationSeconds != 7200 {
		t.Fatalf("duration = %v", detail.DurationSeconds)
	}
}

func TestDetailHidesUnrevealedRolesExceptOwn(t *testing.T) {
	now := time.Now()
	repo := &fakeRepository{
		session: sqlc.GameSession{
			ID:              testGameID,
			RoomID:          "room-1",
			Status:          "aborted",
			ScriptVersionID: "version-1",
			StartedAt:       now.Add(-time.Hour),
			EndedAt:         sql.NullTime{Time: now, Valid: true},
		},
		player: sqlc.GamePlayer{
			ID:            "player-me",
			GameSessionID: testGameID,
			UserID:        sql.NullString{String: "user-1", Valid: true},
		},
		result: sqlc.GameResult{
			ID:             "result-1",
			ResultCode:     "aborted_player_exit",
			WinnerTeamJson: winnerJSON("none"),
		},
		scriptInfo: sqlc.GetScriptInfoByVersionIDRow{ScriptID: "script-1", ScriptTitle: "Night Train"},
		players: []sqlc.GamePlayer{
			{ID: "player-me", GameSessionID: testGameID, SeatNo: 1, DisplayNameSnapshot: "Me"},
			{ID: "player-other", GameSessionID: testGameID, SeatNo: 2, DisplayNameSnapshot: "Other"},
		},
		roles: []sqlc.GameRole{
			{
				ID:               "role-me",
				GameSessionID:    testGameID,
				PlayerID:         sql.NullString{String: "player-me", Valid: true},
				FactionKey:       "civilian",
				AssignmentStatus: "assigned",
				SecretPayloadID:  "payload-me",
			},
			{
				ID:               "role-other",
				GameSessionID:    testGameID,
				PlayerID:         sql.NullString{String: "player-other", Valid: true},
				FactionKey:       "culprit",
				AssignmentStatus: "assigned",
				SecretPayloadID:  "payload-other",
			},
		},
	}
	service := New(repo, &stubCipher{})

	detail, err := service.Detail(context.Background(), "user-1", testGameID)
	if err != nil {
		t.Fatalf("Detail() error = %v", err)
	}
	if detail.Players[0].Role == nil {
		t.Fatal("own role must stay visible")
	}
	if detail.Players[1].Role != nil {
		t.Fatalf("unrevealed other role must stay hidden: %#v", detail.Players[1].Role)
	}
	if detail.Players[1].DisplayName != "Other" || detail.Players[1].SeatNo != 2 {
		t.Fatalf("public player info must stay visible: %#v", detail.Players[1])
	}
}

func TestDetailAuthorizationAndValidation(t *testing.T) {
	baseSession := func() *fakeRepository {
		return &fakeRepository{
			session: sqlc.GameSession{
				ID: testGameID, RoomID: "room-1", Status: "completed",
				ScriptVersionID: "version-1", StartedAt: time.Now(),
			},
			player:     sqlc.GamePlayer{ID: "player-me"},
			result:     sqlc.GameResult{ID: "result-1"},
			scriptInfo: sqlc.GetScriptInfoByVersionIDRow{ScriptID: "script-1"},
		}
	}

	// Invalid game id.
	service := New(baseSession(), nil)
	if _, err := service.Detail(context.Background(), "user-1", "not-ulid"); err == nil {
		t.Fatal("invalid game id must fail")
	}

	// Unknown game.
	missing := baseSession()
	missing.sessionErr = notFoundErr()
	service = New(missing, nil)
	if _, err := service.Detail(context.Background(), "user-1", testGameID); err == nil {
		t.Fatal("unknown game must fail")
	} else if code(err) != "GAME_NOT_FOUND" {
		t.Fatalf("code = %q", code(err))
	}

	// Running game.
	running := baseSession()
	running.session.Status = "running"
	service = New(running, nil)
	if _, err := service.Detail(context.Background(), "user-1", testGameID); err == nil || code(err) != "GAME_NOT_FINISHED" {
		t.Fatalf("running game must be rejected, got %v", err)
	}

	// Non-participant.
	outsider := baseSession()
	outsider.playerErr = notFoundErr()
	service = New(outsider, nil)
	if _, err := service.Detail(context.Background(), "user-2", testGameID); err == nil || code(err) != "NOT_GAME_PLAYER" {
		t.Fatalf("non-participant must be rejected, got %v", err)
	}

	// Missing result.
	noResult := baseSession()
	noResult.resultErr = notFoundErr()
	service = New(noResult, nil)
	if _, err := service.Detail(context.Background(), "user-1", testGameID); err == nil || code(err) != "RESULT_NOT_READY" {
		t.Fatalf("missing result must be rejected, got %v", err)
	}
}

func code(err error) string {
	var appErr apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}
