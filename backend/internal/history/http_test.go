package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

func newAuthHandler() *identity.Handler {
	service, err := identity.NewService(nil, config.AuthConfig{CookieName: "mv_session_test"}, nil)
	if err != nil {
		panic(err)
	}
	return identity.NewHandler(service)
}

// newDirectRouter registers the handler routes without the auth middleware so
// tests can inject a session through the request context.
func newDirectRouter(repo *fakeRepository) chi.Router {
	service := New(repo, &stubCipher{})
	handler := NewHandler(service)
	router := chi.NewRouter()
	router.Get("/api/v1/me/history", handler.list)
	router.Get("/api/v1/me/history/{game_id}", handler.detail)
	return router
}

func withSession(ctx context.Context, userID string) context.Context {
	return identity.WithSessionForContext(ctx, identity.AuthenticatedSession{
		SessionID: "session-1",
		UserID:    userID,
		ExpiresAt: time.Now().Add(time.Hour),
	})
}

func perform(router chi.Router, r *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, r)
	return recorder
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v\nbody: %s", err, recorder.Body.String())
	}
	return envelope
}

func dataOf(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	envelope := decodeEnvelope(t, recorder)
	data, ok := envelope["data"].(map[string]any)
	if !ok {
		t.Fatalf("response has no data object: %s", recorder.Body.String())
	}
	return data
}

func errorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	envelope := decodeEnvelope(t, recorder)
	errValue, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("response has no error object: %s", recorder.Body.String())
	}
	code, _ := errValue["code"].(string)
	return code
}

func TestListRequiresAuthentication(t *testing.T) {
	router := chi.NewRouter()
	NewHandler(New(&fakeRepository{}, &stubCipher{})).RegisterRoutes(router, newAuthHandler())

	recorder := perform(router, httptest.NewRequest(http.MethodGet, "/api/v1/me/history", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body: %s", recorder.Code, recorder.Body.String())
	}
	if code := errorCode(t, recorder); code != "AUTH_REQUIRED" {
		t.Fatalf("error code = %q, want AUTH_REQUIRED", code)
	}
}

func TestListReturnsEnvelope(t *testing.T) {
	repo := &fakeRepository{
		historyRows: []sqlc.ListGameHistoryByUserRow{
			historyRow(testGameID, "completed", "civilian", "innocents"),
		},
		total: 1,
	}
	router := newDirectRouter(repo)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me/history?page=2&page_size=5", nil).
		WithContext(withSession(context.Background(), "user-1"))
	recorder := perform(router, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", recorder.Code, recorder.Body.String())
	}

	data := dataOf(t, recorder)
	if data["page"] != float64(2) || data["page_size"] != float64(5) || data["total"] != float64(1) {
		t.Fatalf("pagination = %#v", data)
	}
	items, ok := data["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %#v", data["items"])
	}
	if repo.historyParams.Limit != 5 || repo.historyParams.Offset != 5 {
		t.Fatalf("query params = %#v", repo.historyParams)
	}
	if _, ok := data["stats"].(map[string]any); !ok {
		t.Fatalf("stats missing: %s", recorder.Body.String())
	}
}

func TestListRejectsInvalidPagination(t *testing.T) {
	router := newDirectRouter(&fakeRepository{})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me/history?page=0", nil).
		WithContext(withSession(context.Background(), "user-1"))
	recorder := perform(router, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if code := errorCode(t, recorder); code != "VALIDATION_ERROR" {
		t.Fatalf("error code = %q, want VALIDATION_ERROR", code)
	}
}

func detailFixture() *fakeRepository {
	now := time.Now()
	return &fakeRepository{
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
		},
		scriptInfo: sqlc.GetScriptInfoByVersionIDRow{
			ScriptVersionID: "version-1",
			ScriptID:        "script-1",
			ScriptTitle:     "Night Train",
			ScriptGameType:  "script_murder",
		},
		players: []sqlc.GamePlayer{
			{ID: "player-me", GameSessionID: testGameID, SeatNo: 1, DisplayNameSnapshot: "Me", RuntimeStatus: "active"},
			{ID: "player-other", GameSessionID: testGameID, SeatNo: 2, DisplayNameSnapshot: "Other", RuntimeStatus: "active"},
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
}

func TestDetailReturnsEnvelope(t *testing.T) {
	router := newDirectRouter(detailFixture())

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me/history/"+testGameID, nil).
		WithContext(withSession(context.Background(), "user-1"))
	recorder := perform(router, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", recorder.Code, recorder.Body.String())
	}
	data := dataOf(t, recorder)
	if data["game_id"] != testGameID || data["script_title"] != "Night Train" {
		t.Fatalf("detail = %#v", data)
	}
	if data["outcome"] != "win" {
		t.Fatalf("outcome = %#v", data["outcome"])
	}
	if _, ok := data["players"].([]any); !ok {
		t.Fatalf("players missing: %s", recorder.Body.String())
	}
}

func TestDetailNonParticipantIsForbidden(t *testing.T) {
	repo := detailFixture()
	repo.playerErr = notFoundErr()
	router := newDirectRouter(repo)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me/history/"+testGameID, nil).
		WithContext(withSession(context.Background(), "user-2"))
	recorder := perform(router, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403, body: %s", recorder.Code, recorder.Body.String())
	}
	if code := errorCode(t, recorder); code != "NOT_GAME_PLAYER" {
		t.Fatalf("error code = %q, want NOT_GAME_PLAYER", code)
	}
}

func TestDetailUnknownGameIsNotFound(t *testing.T) {
	repo := detailFixture()
	repo.sessionErr = &database.Error{Code: database.CodeNotFound}
	router := newDirectRouter(repo)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me/history/"+testGameID, nil).
		WithContext(withSession(context.Background(), "user-1"))
	recorder := perform(router, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if code := errorCode(t, recorder); code != "GAME_NOT_FOUND" {
		t.Fatalf("error code = %q, want GAME_NOT_FOUND", code)
	}
}

func TestDetailMissingResultConflicts(t *testing.T) {
	repo := detailFixture()
	repo.resultErr = notFoundErr()
	router := newDirectRouter(repo)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/me/history/"+testGameID, nil).
		WithContext(withSession(context.Background(), "user-1"))
	recorder := perform(router, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409, body: %s", recorder.Code, recorder.Body.String())
	}
	if code := errorCode(t, recorder); code != "RESULT_NOT_READY" {
		t.Fatalf("error code = %q, want RESULT_NOT_READY", code)
	}
}
