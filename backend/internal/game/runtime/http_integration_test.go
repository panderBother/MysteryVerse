package runtime_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	gameruntime "github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/realtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/rematch"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
)

func TestHTTPGameStartAndProjection(t *testing.T) {
	repo, db := openGameIntegrationRepository(t)
	cfg := gameAuthConfig()
	limiter := ratelimit.NewInMemory()
	identityService, err := identity.NewService(repo, cfg, limiter)
	if err != nil {
		t.Fatalf("identity.NewService() error = %v", err)
	}
	identityHandler := identity.NewHandler(identityService)
	roomService := room.NewService(repo, cfg, limiter)
	roomHandler := room.NewHandler(roomService)
	cipher, err := secret.NewCipher("task6-game-secret-key-material", "task6-key")
	if err != nil {
		t.Fatalf("secret.NewCipher() error = %v", err)
	}
	gameService := gameruntime.NewService(repo, room.NewStartCoordinator(), cipher)
	gameHandler := gameruntime.NewHandler(
		gameService,
		gameruntime.WithGameSnapshots(realtime.NewGameSnapshotProvider(gameService)),
	)
	rematchHandler := rematch.NewHandler(rematch.New(repo, roomService))

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	identityHandler.RegisterRoutes(router)
	roomHandler.RegisterRoutes(router, identityHandler)
	gameHandler.RegisterRoutes(router, identityHandler)
	rematchHandler.RegisterRoutes(router, identityHandler)

	host := registerGameHTTPUser(t, router, "GameHTTPHost", "game-http-host")
	player := registerGameHTTPUser(t, router, "GameHTTPPlayer", "game-http-player")
	t.Cleanup(func() {
		cleanupGameHTTPIdentity(t, db, []string{host.userID, player.userID})
	})
	ruleID, scriptID, versionID, phaseIDs := seedMurderGame(t, db, host.userID)
	t.Cleanup(func() {
		cleanupMurderContent(t, db, ruleID, scriptID, versionID, phaseIDs)
	})

	create := performGameHTTP(t, router, http.MethodPost, "/api/v1/rooms", room.CreateInput{
		ScriptVersionID:  versionID,
		GameType:         "script_murder",
		RuleTemplateID:   &ruleID,
		Title:            "HTTP Game",
		Visibility:       "public",
		Capacity:         room.Capacity{Min: 2, Max: 2},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, host.cookie, host.csrf, true)
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", create.Code, create.Body.String())
	}
	var createBody struct {
		Data room.CreateResult `json:"data"`
	}
	decodeGameHTTP(t, create, &createBody)
	roomID := createBody.Data.Room.ID
	t.Cleanup(func() {
		cleanupGameRooms(t, db, []string{roomID})
	})

	join := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/rooms/"+roomID+"/join", room.JoinInput{}, player.cookie, player.csrf, true)
	if join.Code != http.StatusOK {
		t.Fatalf("join status = %d, body = %s", join.Code, join.Body.String())
	}
	var joinBody struct {
		Data room.JoinResult `json:"data"`
	}
	decodeGameHTTP(t, join, &joinBody)

	readyHost := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/rooms/"+roomID+"/ready", room.ReadyInput{
			Ready:                true,
			ExpectedRoomEventSeq: joinBody.Data.RoomEventSeq,
		}, host.cookie, host.csrf, true)
	if readyHost.Code != http.StatusOK {
		t.Fatalf("ready host status = %d, body = %s", readyHost.Code, readyHost.Body.String())
	}
	var readyHostBody struct {
		Data room.ReadyResult `json:"data"`
	}
	decodeGameHTTP(t, readyHost, &readyHostBody)

	readyPlayer := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/rooms/"+roomID+"/ready", room.ReadyInput{
			Ready:                true,
			ExpectedRoomEventSeq: readyHostBody.Data.RoomEventSeq,
		}, player.cookie, player.csrf, true)
	if readyPlayer.Code != http.StatusOK {
		t.Fatalf("ready player status = %d, body = %s", readyPlayer.Code, readyPlayer.Body.String())
	}
	var readyPlayerBody struct {
		Data room.ReadyResult `json:"data"`
	}
	decodeGameHTTP(t, readyPlayer, &readyPlayerBody)

	start := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/rooms/"+roomID+"/start", gameruntime.StartInput{
			ExpectedRoomEventSeq: readyPlayerBody.Data.RoomEventSeq,
			ContentVersionID:     versionID,
			RulesAck:             true,
		}, host.cookie, host.csrf, true)
	if start.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", start.Code, start.Body.String())
	}
	var startBody struct {
		Data gameruntime.StartResult `json:"data"`
	}
	decodeGameHTTP(t, start, &startBody)
	t.Cleanup(func() {
		cleanupGameRuntime(t, db, startBody.Data.GameID)
	})

	projection := performGameHTTP(t, router, http.MethodGet,
		"/api/v1/games/"+startBody.Data.GameID+"/projection", nil, player.cookie, "", false)
	if projection.Code != http.StatusOK {
		t.Fatalf("projection status = %d, body = %s", projection.Code, projection.Body.String())
	}
	var projectionBody struct {
		Data gameruntime.Projection `json:"data"`
	}
	decodeGameHTTP(t, projection, &projectionBody)
	if projectionBody.Data.GameID != startBody.Data.GameID ||
		projectionBody.Data.Viewer.PlayerID == "" {
		t.Fatalf("projection = %#v", projectionBody.Data)
	}

	noAuthSnapshot := performGameHTTP(t, router, http.MethodGet,
		"/api/v1/games/"+startBody.Data.GameID+"/snapshot", nil, nil, "", false)
	if noAuthSnapshot.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated snapshot status = %d, body = %s", noAuthSnapshot.Code, noAuthSnapshot.Body.String())
	}

	outsider := registerGameHTTPUser(t, router, "GameHTTPOutsider", "game-http-outsider")
	t.Cleanup(func() {
		cleanupGameHTTPIdentity(t, db, []string{outsider.userID})
	})
	forbiddenSnapshot := performGameHTTP(t, router, http.MethodGet,
		"/api/v1/games/"+startBody.Data.GameID+"/snapshot", nil, outsider.cookie, "", false)
	if forbiddenSnapshot.Code != http.StatusForbidden {
		t.Fatalf("outsider snapshot status = %d, body = %s", forbiddenSnapshot.Code, forbiddenSnapshot.Body.String())
	}
	var forbiddenBody struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	decodeGameHTTP(t, forbiddenSnapshot, &forbiddenBody)
	if forbiddenBody.Error.Code != "NOT_GAME_PLAYER" {
		t.Fatalf("outsider snapshot error = %#v", forbiddenBody.Error)
	}

	invalidLimit := performGameHTTP(t, router, http.MethodGet,
		"/api/v1/games/"+startBody.Data.GameID+"/snapshot?limit=201", nil, host.cookie, "", false)
	if invalidLimit.Code != http.StatusBadRequest {
		t.Fatalf("invalid limit status = %d, body = %s", invalidLimit.Code, invalidLimit.Body.String())
	}

	missingSnapshot := performGameHTTP(t, router, http.MethodGet,
		"/api/v1/games/"+gameID()+"/snapshot", nil, host.cookie, "", false)
	if missingSnapshot.Code != http.StatusNotFound {
		t.Fatalf("missing game snapshot status = %d, body = %s", missingSnapshot.Code, missingSnapshot.Body.String())
	}

	snapshot := performGameHTTP(t, router, http.MethodGet,
		"/api/v1/games/"+startBody.Data.GameID+"/snapshot?limit=1", nil, host.cookie, "", false)
	if snapshot.Code != http.StatusOK {
		t.Fatalf("snapshot status = %d, body = %s", snapshot.Code, snapshot.Body.String())
	}
	var snapshotBody struct {
		Data gameruntime.SnapshotResult `json:"data"`
	}
	decodeGameHTTP(t, snapshot, &snapshotBody)
	snapshotData := snapshotBody.Data
	if snapshotData.Projection.GameID != startBody.Data.GameID ||
		snapshotData.Projection.Viewer.PlayerID == "" ||
		snapshotData.GeneratedAt.IsZero() ||
		len(snapshotData.Events) != 1 {
		t.Fatalf("snapshot = %#v", snapshotData)
	}
	if snapshotData.Projection.StateVersion != snapshotData.StateVersion ||
		snapshotData.Projection.EventSeq != snapshotData.CurrentSeq {
		t.Fatalf("snapshot cursor mismatch = %#v", snapshotData)
	}
	roleState, _ := snapshotData.Projection.PrivateState["role"].(map[string]any)
	if roleState["role_id"] == "" {
		t.Fatalf("snapshot private role = %#v", snapshotData.Projection.PrivateState)
	}
	if _, leaked := snapshotData.Projection.PrivateState["other_roles"]; leaked {
		t.Fatal("snapshot leaked other role assignments")
	}
	for _, event := range snapshotData.Events {
		if event.EventType == "game.role_assigned" && event.Payload["role_id"] != roleState["role_id"] {
			t.Fatalf("snapshot event leaked another role: %#v", event)
		}
	}

	readingHost := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/games/"+startBody.Data.GameID+"/murder/reading-complete",
		map[string]uint64{"expected_version": projectionBody.Data.StateVersion},
		host.cookie, host.csrf, true)
	if readingHost.Code != http.StatusOK {
		t.Fatalf("reading host status = %d, body = %s", readingHost.Code, readingHost.Body.String())
	}
	var readingHostBody struct {
		Data gameruntime.ActionResult `json:"data"`
	}
	decodeGameHTTP(t, readingHost, &readingHostBody)

	readingPlayer := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/games/"+startBody.Data.GameID+"/murder/reading-complete",
		map[string]uint64{"expected_version": readingHostBody.Data.StateVersion},
		player.cookie, player.csrf, true)
	if readingPlayer.Code != http.StatusOK {
		t.Fatalf("reading player status = %d, body = %s", readingPlayer.Code, readingPlayer.Body.String())
	}
	var readingPlayerBody struct {
		Data gameruntime.ActionResult `json:"data"`
	}
	decodeGameHTTP(t, readingPlayer, &readingPlayerBody)

	advanced := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/games/"+startBody.Data.GameID+"/advance-phase",
		map[string]uint64{"expected_version": readingPlayerBody.Data.StateVersion},
		host.cookie, host.csrf, true)
	if advanced.Code != http.StatusOK {
		t.Fatalf("advance phase status = %d, body = %s", advanced.Code, advanced.Body.String())
	}
	var advancedBody struct {
		Data gameruntime.ActionResult `json:"data"`
	}
	decodeGameHTTP(t, advanced, &advancedBody)
	if advancedBody.Data.ResultCode != "phase_advanced" {
		t.Fatalf("advance phase result = %#v", advancedBody.Data)
	}

	leave := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/games/"+startBody.Data.GameID+"/leave",
		nil, host.cookie, host.csrf, true)
	if leave.Code != http.StatusOK {
		t.Fatalf("leave game status = %d, body = %s", leave.Code, leave.Body.String())
	}
	var leaveBody struct {
		Data gameruntime.LeaveGameResult `json:"data"`
	}
	decodeGameHTTP(t, leave, &leaveBody)
	if leaveBody.Data.NewHostUserID == nil || *leaveBody.Data.NewHostUserID != player.userID {
		t.Fatalf("leave game result = %#v", leaveBody.Data)
	}

	leavePlayer := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/games/"+startBody.Data.GameID+"/leave",
		nil, player.cookie, player.csrf, true)
	if leavePlayer.Code != http.StatusOK {
		t.Fatalf("leave player status = %d, body = %s", leavePlayer.Code, leavePlayer.Body.String())
	}
	var leavePlayerBody struct {
		Data gameruntime.LeaveGameResult `json:"data"`
	}
	decodeGameHTTP(t, leavePlayer, &leavePlayerBody)
	if leavePlayerBody.Data.Status != "aborted" ||
		leavePlayerBody.Data.RoomStatus != "result_ready" {
		t.Fatalf("leave player result = %#v", leavePlayerBody.Data)
	}

	rematch := performGameHTTP(t, router, http.MethodPost,
		"/api/v1/games/"+startBody.Data.GameID+"/rematch",
		nil, player.cookie, player.csrf, true)
	if rematch.Code != http.StatusCreated {
		t.Fatalf("rematch status = %d, body = %s", rematch.Code, rematch.Body.String())
	}
	var rematchBody struct {
		Data struct {
			Room struct {
				ID string `json:"id"`
			} `json:"room"`
			Host struct {
				UserID string `json:"user_id"`
			} `json:"host"`
			ParticipantCandidates []any `json:"participant_candidates"`
		} `json:"data"`
	}
	decodeGameHTTP(t, rematch, &rematchBody)
	if rematchBody.Data.Room.ID == "" ||
		rematchBody.Data.Host.UserID != player.userID ||
		len(rematchBody.Data.ParticipantCandidates) != 2 {
		t.Fatalf("rematch response = %#v", rematchBody.Data)
	}
	t.Cleanup(func() {
		cleanupGameRooms(t, db, []string{rematchBody.Data.Room.ID})
	})
}

type gameHTTPUser struct {
	userID string
	cookie *http.Cookie
	csrf   string
}

func registerGameHTTPUser(
	t *testing.T,
	handler http.Handler,
	nickname string,
	prefix string,
) gameHTTPUser {
	t.Helper()
	email := prefix + "+" + strings.ToLower(id.ULIDGenerator{}.New()) + "@example.com"
	recorder := performGameHTTP(t, handler, http.MethodPost, "/api/v1/auth/register", identity.RegisterInput{
		Provider:       "email",
		Identifier:     email,
		Password:       "correct-password",
		Nickname:       nickname,
		TermsVersion:   "2026-11",
		PrivacyVersion: "2026-11",
	}, nil, "", true)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
			CSRFToken string `json:"csrf_token"`
		} `json:"data"`
	}
	decodeGameHTTP(t, recorder, &response)
	cookies := recorder.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("register response did not set a cookie")
	}
	return gameHTTPUser{
		userID: response.Data.User.ID,
		cookie: cookies[0],
		csrf:   response.Data.CSRFToken,
	}
}

func performGameHTTP(
	t *testing.T,
	handler http.Handler,
	method string,
	path string,
	body any,
	cookie *http.Cookie,
	csrf string,
	write bool,
) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("json.Marshal() error = %v", err)
		}
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(payload))
	request.Header.Set("Origin", "http://localhost:5173")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if write {
		request.Header.Set("Idempotency-Key", gameKey())
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeGameHTTP(t *testing.T, recorder *httptest.ResponseRecorder, destination any) {
	t.Helper()
	if err := json.NewDecoder(recorder.Body).Decode(destination); err != nil {
		t.Fatalf("decode response: %v; body = %s", err, recorder.Body.String())
	}
}

func cleanupGameHTTPIdentity(t *testing.T, db *database.DB, userIDs []string) {
	t.Helper()
	for _, userID := range userIDs {
		queries := []string{
			"DELETE FROM idempotency_records WHERE resource_id = ?",
			"DELETE FROM user_sessions WHERE user_id = ?",
			"DELETE FROM user_statistics WHERE user_id = ?",
			"DELETE FROM user_profiles WHERE user_id = ?",
			"DELETE FROM auth_identities WHERE user_id = ?",
			"DELETE FROM users WHERE id = ?",
		}
		for _, query := range queries {
			deleteGameRows(t, db, query, userID)
		}
	}
}
