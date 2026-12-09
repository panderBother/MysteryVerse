package seed_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/game/compile"
	gameruntime "github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/script"
	"github.com/mysteryverse/mysteryverse/backend/internal/seed"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
)

func TestDemoSeedIsIdempotentAndPlayable(t *testing.T) {
	db := openSeedTestDB(t)
	ctx := context.Background()
	cleanupDemoSeed(t, db)
	t.Cleanup(func() {
		cleanupDemoSeed(t, db)
	})

	first, err := seed.New(db).Run(ctx)
	if err != nil {
		t.Fatalf("first seed Run() error = %v", err)
	}
	if first.AlreadyPresent {
		t.Fatal("first seed Run() unexpectedly reported an existing seed")
	}

	second, err := seed.New(db).Run(ctx)
	if err != nil {
		t.Fatalf("second seed Run() error = %v", err)
	}
	if !second.AlreadyPresent {
		t.Fatal("second seed Run() did not report idempotent replay")
	}
	if second.ScriptVersionID != first.ScriptVersionID {
		t.Fatalf("seed version changed: %q != %q", second.ScriptVersionID, first.ScriptVersionID)
	}

	repo := storage.NewMySQLRepository(db)
	catalog, err := script.NewService(repo).ListPublic(
		ctx,
		"",
		"script_murder",
		0,
		0,
		0,
		"",
		"",
		20,
	)
	if err != nil {
		t.Fatalf("ListPublic() error = %v", err)
	}
	foundDemo := false
	for _, item := range catalog.Items {
		if item.ScriptID == seed.DemoScriptID &&
			item.ScriptVersionID == seed.DemoScriptVersionID {
			foundDemo = true
			break
		}
	}
	if !foundDemo {
		t.Fatalf("public catalog does not contain demo script: %#v", catalog.Items)
	}

	loaded, err := script.NewLoader().LoadPlayable(
		ctx,
		repo,
		seed.DemoScriptVersionID,
		script.LoadModeStart,
	)
	if err != nil {
		t.Fatalf("LoadPlayable() error = %v", err)
	}
	compiled, err := compile.NewCompiler().Compile(loaded)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	if len(compiled.Config.Characters) != 2 || len(compiled.Config.Phases) != 4 {
		t.Fatalf("compiled demo config = %#v", compiled.Config)
	}
	if len(compiled.Config.Clues) != 2 ||
		len(compiled.Config.SearchPoints) != 2 ||
		len(compiled.Config.PointClues) != 2 {
		t.Fatalf(
			"demo search content = clues:%d points:%d mappings:%d, want 2/2/2",
			len(compiled.Config.Clues),
			len(compiled.Config.SearchPoints),
			len(compiled.Config.PointClues),
		)
	}

	hostID := id.ULIDGenerator{}.New()
	playerID := id.ULIDGenerator{}.New()
	seedTestUser(t, db, hostID, "DemoHost")
	seedTestUser(t, db, playerID, "DemoPlayer")
	roomIDs := make([]string, 0, 1)
	t.Cleanup(func() {
		cleanupSeedTestUsers(t, db, []string{hostID, playerID})
	})

	authCfg := seedTestAuthConfig()
	limiter := ratelimit.NewInMemory()
	roomService := room.NewService(repo, authCfg, limiter)
	created, err := roomService.Create(ctx, hostID, room.CreateInput{
		ScriptVersionID:  seed.DemoScriptVersionID,
		GameType:         "script_murder",
		RuleTemplateID:   stringPointer(seed.DemoRuleTemplateID),
		Title:            "Demo Seed Room",
		Visibility:       "public",
		Capacity:         room.Capacity{Min: 2, Max: 2},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, id.ULIDGenerator{}.New())
	if err != nil {
		t.Fatalf("room Create() error = %v", err)
	}
	roomIDs = append(roomIDs, created.Room.ID)
	t.Cleanup(func() {
		cleanupSeedRooms(t, db, roomIDs)
	})

	joined, err := roomService.Join(
		ctx,
		playerID,
		created.Room.ID,
		room.JoinInput{},
		id.ULIDGenerator{}.New(),
	)
	if err != nil {
		t.Fatalf("room Join() error = %v", err)
	}
	hostReady, err := roomService.Ready(ctx, hostID, created.Room.ID, room.ReadyInput{
		Ready:                true,
		ExpectedRoomEventSeq: joined.RoomEventSeq,
	}, id.ULIDGenerator{}.New())
	if err != nil {
		t.Fatalf("host Ready() error = %v", err)
	}
	playerReady, err := roomService.Ready(ctx, playerID, created.Room.ID, room.ReadyInput{
		Ready:                true,
		ExpectedRoomEventSeq: hostReady.RoomEventSeq,
	}, id.ULIDGenerator{}.New())
	if err != nil {
		t.Fatalf("player Ready() error = %v", err)
	}
	if !playerReady.CanStart {
		t.Fatal("demo room did not become startable")
	}

	cipher, err := secret.NewCipher("mysteryverse-demo-seed-test-key", "demo-seed-test")
	if err != nil {
		t.Fatalf("secret.NewCipher() error = %v", err)
	}
	gameService := gameruntime.NewService(repo, room.NewStartCoordinator(), cipher)
	started, err := gameService.Start(
		ctx,
		hostID,
		created.Room.ID,
		gameruntime.StartInput{
			ExpectedRoomEventSeq: playerReady.RoomEventSeq,
			ContentVersionID:     seed.DemoScriptVersionID,
			RulesAck:             true,
		},
		id.ULIDGenerator{}.New(),
	)
	if err != nil {
		t.Fatalf("game Start() error = %v", err)
	}
	t.Cleanup(func() {
		cleanupSeedGame(t, db, started.GameID)
	})

	projection, err := gameService.Projection(ctx, hostID, started.GameID)
	if err != nil {
		t.Fatalf("game Projection() error = %v", err)
	}
	if projection.Phase.Key != "read" || len(projection.Players) != 2 {
		t.Fatalf("demo game projection = %#v", projection)
	}
}

func openSeedTestDB(t *testing.T) *database.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN is not set")
	}
	db, err := database.Open(context.Background(), config.MySQLConfig{
		DSN:             dsn,
		MaxOpenConns:    4,
		MaxIdleConns:    2,
		ConnMaxLifetime: 5 * time.Minute,
		ConnMaxIdleTime: time.Minute,
		PingTimeout:     3 * time.Second,
	})
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func seedTestUser(t *testing.T, db *database.DB, userID string, nickname string) {
	t.Helper()
	publicNo := "T" + userID[len(userID)-10:]
	if _, err := db.SQL().Exec(
		`INSERT INTO users (
			id, public_no, status, risk_level, terms_version, privacy_version
		) VALUES (?, ?, 'active', 0, '2026-11', '2026-11')`,
		userID,
		publicNo,
	); err != nil {
		t.Fatalf("seed test user: %v", err)
	}
	if _, err := db.SQL().Exec(
		`INSERT INTO user_profiles (
			id, user_id, nickname, avatar_uri, bio, locale, timezone,
			preferences_json, privacy_json, moderation_status, row_version
		) VALUES (?, ?, ?, NULL, NULL, 'zh-CN', 'Asia/Shanghai',
			?, ?, 'approved', 1)`,
		id.ULIDGenerator{}.New(),
		userID,
		nickname,
		[]byte(`{"schema_version":"1.0.0"}`),
		[]byte(`{"history_visibility":"private","online_visibility":"friends","profile_visibility":"public","friend_request_policy":"friends_of_friends"}`),
	); err != nil {
		t.Fatalf("seed test profile: %v", err)
	}
}

func seedTestAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		IdentityHMACKey:    "seed-integration-hmac-key-32-bytes",
		CookieName:         "mv_session",
		SecureCookie:       false,
		SessionTTL:         time.Hour,
		RememberSessionTTL: 24 * time.Hour,
		AllowedOrigins:     []string{"http://localhost:5173"},
		RegisterRateLimit:  100,
		RegisterRateWindow: time.Minute,
		LoginRateLimit:     100,
		LoginRateWindow:    time.Minute,
		ChatRateLimit:      100,
		ChatRateWindow:     time.Minute,
		ChatMaxLength:      4000,
		RoomWaitingTTL:     time.Hour,
	}
}

func cleanupDemoSeed(t *testing.T, db *database.DB) {
	t.Helper()
	// Rooms, games and invitations may be created against the demo script
	// version by API/E2E flows sharing this database. They must be removed
	// before the seed rows, otherwise FK RESTRICT constraints block cleanup
	// and the idempotency check refuses to re-seed.
	roomSub := "(SELECT id FROM game_rooms WHERE script_version_id = ?)"
	sessionSub := "(SELECT gs.id FROM game_sessions gs JOIN game_rooms r ON r.id = gs.room_id WHERE r.script_version_id = ?)"
	invitationSub := "(SELECT id FROM invitation_tokens WHERE room_id IN " + roomSub + ")"
	queries := []string{
		`DELETE FROM idempotency_records WHERE resource_type = 'invitation' AND resource_id IN ` + invitationSub,
		`DELETE FROM invitation_tokens WHERE room_id IN ` + roomSub,
		`DELETE FROM idempotency_records WHERE resource_type = 'room' AND resource_id IN ` + roomSub,
		`DELETE FROM room_messages WHERE room_id IN ` + roomSub,
		`DELETE FROM npc_memories WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_npcs WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_votes WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_search_claims WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_timers WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM replay_reports WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_results WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_events WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_intents WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_states WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_roles WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM game_players WHERE game_session_id IN ` + sessionSub,
		`DELETE FROM secret_payloads WHERE scope_type = 'game' AND scope_id IN ` + sessionSub,
		`UPDATE game_rooms SET rematch_of_game_id = NULL WHERE script_version_id = ?`,
		`DELETE FROM game_sessions WHERE room_id IN ` + roomSub,
		`DELETE FROM room_members WHERE room_id IN ` + roomSub,
		`DELETE FROM room_events WHERE room_id IN ` + roomSub,
		`DELETE FROM game_rooms WHERE script_version_id = ?`,
		`DELETE FROM script_publications WHERE id = ?`,
		`DELETE FROM script_search_point_clues WHERE script_version_id = ?`,
		`DELETE FROM script_search_points WHERE script_version_id = ?`,
		`DELETE FROM script_clues WHERE script_version_id = ?`,
		`DELETE FROM script_phases WHERE script_version_id = ?`,
		`DELETE FROM script_characters WHERE script_version_id = ?`,
		`DELETE FROM script_chapters WHERE script_version_id = ?`,
		`DELETE FROM script_versions WHERE id = ?`,
		`DELETE FROM scripts WHERE id = ?`,
		`DELETE FROM rule_templates WHERE id = ?`,
		`DELETE FROM user_profiles WHERE user_id = ?`,
		`DELETE FROM users WHERE id = ?`,
	}
	demoVersion := seed.DemoScriptVersionID
	args := []any{
		demoVersion, // idempotency invitation
		demoVersion, // invitation_tokens
		demoVersion, // idempotency room
		demoVersion, // room_messages
		demoVersion, // npc_memories
		demoVersion, // game_npcs
		demoVersion, // game_votes
		demoVersion, // game_search_claims
		demoVersion, // game_timers
		demoVersion, // replay_reports
		demoVersion, // game_results
		demoVersion, // game_events
		demoVersion, // game_intents
		demoVersion, // game_states
		demoVersion, // game_roles
		demoVersion, // game_players
		demoVersion, // secret_payloads
		demoVersion, // rematch_of_game_id update
		demoVersion, // game_sessions
		demoVersion, // room_members
		demoVersion, // room_events
		demoVersion, // game_rooms
		seed.DemoPublicationID,
		seed.DemoScriptVersionID,
		seed.DemoScriptVersionID,
		seed.DemoScriptVersionID,
		seed.DemoScriptVersionID,
		seed.DemoScriptVersionID,
		seed.DemoScriptVersionID,
		seed.DemoScriptVersionID,
		seed.DemoScriptID,
		seed.DemoRuleTemplateID,
		seed.DemoOwnerUserID,
		seed.DemoOwnerUserID,
	}
	if len(queries) != len(args) {
		t.Fatalf("cleanup demo seed misconfigured: %d queries vs %d args", len(queries), len(args))
	}
	for index, query := range queries {
		if _, err := db.SQL().Exec(query, args[index]); err != nil {
			t.Errorf("cleanup demo seed query %d: %v", index, err)
		}
	}
}

func cleanupSeedGame(t *testing.T, db *database.DB, gameID string) {
	t.Helper()
	queries := []string{
		`DELETE FROM replay_reports WHERE game_session_id = ?`,
		`DELETE FROM game_results WHERE game_session_id = ?`,
		`DELETE FROM game_search_claims WHERE game_session_id = ?`,
		`DELETE FROM game_votes WHERE game_session_id = ?`,
		`DELETE FROM game_timers WHERE game_session_id = ?`,
		`DELETE FROM game_events WHERE game_session_id = ?`,
		`DELETE FROM game_intents WHERE game_session_id = ?`,
		`DELETE FROM game_states WHERE game_session_id = ?`,
		`DELETE FROM game_roles WHERE game_session_id = ?`,
		`DELETE FROM game_players WHERE game_session_id = ?`,
		`DELETE FROM game_sessions WHERE id = ?`,
		`DELETE FROM secret_payloads WHERE scope_type = 'game' AND scope_id = ?`,
	}
	for _, query := range queries {
		if _, err := db.SQL().Exec(query, gameID); err != nil {
			t.Errorf("cleanup seed game: %v", err)
		}
	}
}

func cleanupSeedRooms(t *testing.T, db *database.DB, roomIDs []string) {
	t.Helper()
	for _, roomID := range roomIDs {
		queries := []string{
			`DELETE FROM idempotency_records WHERE resource_id = ?`,
			`DELETE FROM room_messages WHERE room_id = ?`,
			`DELETE FROM invitation_tokens WHERE room_id = ?`,
			`DELETE FROM room_events WHERE room_id = ?`,
			`DELETE FROM room_members WHERE room_id = ?`,
			`DELETE FROM game_rooms WHERE id = ?`,
		}
		for _, query := range queries {
			if _, err := db.SQL().Exec(query, roomID); err != nil {
				t.Errorf("cleanup seed room: %v", err)
			}
		}
	}
}

func cleanupSeedTestUsers(t *testing.T, db *database.DB, userIDs []string) {
	t.Helper()
	for _, userID := range userIDs {
		queries := []string{
			`DELETE FROM idempotency_records WHERE actor_scope = ?`,
			`DELETE FROM user_sessions WHERE user_id = ?`,
			`DELETE FROM user_statistics WHERE user_id = ?`,
			`DELETE FROM user_profiles WHERE user_id = ?`,
			`DELETE FROM users WHERE id = ?`,
		}
		for _, query := range queries {
			if _, err := db.SQL().Exec(query, userID); err != nil {
				t.Errorf("cleanup seed test user: %v", err)
			}
		}
	}
}

func stringPointer(value string) *string {
	return &value
}
