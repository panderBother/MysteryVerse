package room

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"time"
)

func TestNormalizeInvitationInput(t *testing.T) {
	tests := []struct {
		name    string
		input   InvitationInput
		wantMax uint32
		wantTTL time.Duration
		errCode string
	}{
		{name: "defaults", input: InvitationInput{}, wantMax: 10, wantTTL: time.Hour},
		{
			name:    "custom valid",
			input:   InvitationInput{MaxUses: 25, ExpiresInSeconds: 120},
			wantMax: 25,
			wantTTL: 2 * time.Minute,
		},
		{
			name:    "max uses too high",
			input:   InvitationInput{MaxUses: 101},
			errCode: "VALIDATION_ERROR",
		},
		{
			name:    "too short",
			input:   InvitationInput{ExpiresInSeconds: 59},
			errCode: "VALIDATION_ERROR",
		},
		{
			name:    "invalid invitee",
			input:   InvitationInput{InviteeUserIDs: []string{"not-ulid"}},
			errCode: "VALIDATION_ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			normalized, err := normalizeInvitationInput(tt.input)
			if tt.errCode != "" {
				if err == nil {
					t.Fatalf("normalizeInvitationInput() = %#v, want %s", normalized, tt.errCode)
				}
				if !hasRoomAppCode(err, tt.errCode) {
					t.Fatalf("normalizeInvitationInput() error = %v, want %s", err, tt.errCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeInvitationInput() error = %v", err)
			}
			if normalized.MaxUses != tt.wantMax || normalized.TTL != tt.wantTTL {
				t.Fatalf("normalizeInvitationInput() = %#v", normalized)
			}
		})
	}
}

func TestInvitationAllows(t *testing.T) {
	allowed := []string{"01J9Z3K4M7Q2R8T5V6W1XB0000"}
	raw := []byte(`{"user_ids": ["01J9Z3K4M7Q2R8T5V6W1XB0000"]}`)
	rule := func(raw []byte) *json.RawMessage {
		value := json.RawMessage(raw)
		return &value
	}
	if !invitationAllows(nil, "any-user") {
		t.Fatal("nil rule did not allow user")
	}
	if invitationAllows(rule([]byte(`{"user_ids":[]}`)), "any-user") {
		t.Fatal("empty rule allowed user")
	}
	if !invitationAllows(rule(raw), allowed[0]) {
		t.Fatal("rule did not allow listed user")
	}
	if invitationAllows(rule(raw), "other-user") {
		t.Fatal("rule allowed unlisted user")
	}
}

func TestInvitationTokenDeterministic(t *testing.T) {
	service := NewService(nil, roomTestConfig(time.Hour), nil)
	invitationID := id.ULIDGenerator{}.New()
	first, err := service.invitationToken(invitationID)
	if err != nil {
		t.Fatalf("invitationToken() error = %v", err)
	}
	second, err := service.invitationToken(invitationID)
	if err != nil {
		t.Fatalf("invitationToken(second) error = %v", err)
	}
	if first != second {
		t.Fatalf("invitationToken changed: %s != %s", first, second)
	}
	if first == "" || len(first) < 40 {
		t.Fatalf("invitationToken = %q", first)
	}
}

func TestRoomInvitationFlow(t *testing.T) {
	repo, db := openRoomIntegrationRepository(t)
	service := NewService(repo, roomTestConfig(time.Hour), nil)
	ctx := context.Background()

	hostID := integrationRoomID()
	playerID := integrationRoomID()
	outsiderID := integrationRoomID()
	for index, userID := range []string{hostID, playerID, outsiderID} {
		seedRoomUser(t, db, userID, "InvitationPlayer"+string(rune('A'+index)))
	}
	t.Cleanup(func() {
		cleanupRoomUsers(t, db, []string{hostID, playerID, outsiderID})
	})

	scriptID, versionID := seedPlayableScript(t, db, hostID)
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM script_versions WHERE id = ?", versionID)
		deleteRows(t, db, "DELETE FROM scripts WHERE id = ?", scriptID)
	})

	created, err := service.Create(ctx, hostID, CreateInput{
		ScriptVersionID:  versionID,
		GameType:         "script_murder",
		Title:            "Invitation Room",
		Visibility:       "private",
		Capacity:         Capacity{Min: 1, Max: 2},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, integrationKey())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	roomID := created.Room.ID
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM idempotency_records WHERE scope LIKE 'room.invitation.%' AND resource_id IN (SELECT id FROM invitation_tokens WHERE room_id = ?)", roomID)
		cleanupRooms(t, db, []string{roomID})
	})

	_, err = service.CreateInvitation(ctx, outsiderID, roomID, InvitationInput{}, integrationKey())
	if !hasRoomAppCode(err, "HOST_REQUIRED") {
		t.Fatalf("CreateInvitation(non-host) error = %v", err)
	}

	idempotencyKey := integrationKey()
	first, err := service.CreateInvitation(ctx, hostID, roomID, InvitationInput{}, idempotencyKey)
	if err != nil {
		t.Fatalf("CreateInvitation() error = %v", err)
	}
	replay, err := service.CreateInvitation(ctx, hostID, roomID, InvitationInput{}, idempotencyKey)
	if err != nil {
		t.Fatalf("CreateInvitation(replay) error = %v", err)
	}
	if replay.InvitationToken != first.InvitationToken {
		t.Fatal("idempotent CreateInvitation returned a different token")
	}

	anonymous, err := service.ResolveInvitation(ctx, "", ResolveInvitationInput{
		InvitationToken: first.InvitationToken,
	})
	if err != nil {
		t.Fatalf("ResolveInvitation(anonymous) error = %v", err)
	}
	if !anonymous.RequiresLogin || anonymous.RoomID != roomID || !anonymous.Joinable {
		t.Fatalf("ResolveInvitation(anonymous) = %#v", anonymous)
	}

	authed, err := service.ResolveInvitation(ctx, playerID, ResolveInvitationInput{
		InvitationToken: first.InvitationToken,
	})
	if err != nil {
		t.Fatalf("ResolveInvitation(authed) error = %v", err)
	}
	if authed.RequiresLogin {
		t.Fatal("authed ResolveInvitation required login")
	}

	joined, err := service.Join(ctx, playerID, roomID, JoinInput{
		InvitationToken: first.InvitationToken,
	}, integrationKey())
	if err != nil {
		t.Fatalf("Join(invitation) error = %v", err)
	}
	replayJoin, err := service.Join(ctx, playerID, roomID, JoinInput{
		InvitationToken: first.InvitationToken,
	}, integrationKey())
	if err != nil || !replayJoin.IdempotentReplay || replayJoin.Member.ID != joined.Member.ID {
		t.Fatalf("duplicate Join() = %#v, want %s, %v", replayJoin, joined.Member.ID, err)
	}

	_, err = service.ResolveInvitation(ctx, outsiderID, ResolveInvitationInput{
		InvitationToken: first.InvitationToken,
	})
	if !hasRoomAppCode(err, "ROOM_FULL") {
		t.Fatalf("ResolveInvitation(full) error = %v", err)
	}

	revoked, err := service.RevokeInvitations(ctx, hostID, roomID, integrationKey())
	if err != nil || revoked.RevokedCount != 2 {
		t.Fatalf("RevokeInvitations() = %#v, %v", revoked, err)
	}
	_, err = service.ResolveInvitation(ctx, outsiderID, ResolveInvitationInput{
		InvitationToken: first.InvitationToken,
	})
	if !hasRoomAppCode(err, "INVITATION_INVALID") {
		t.Fatalf("ResolveInvitation(revoked) error = %v", err)
	}

	second, err := service.CreateInvitation(ctx, hostID, roomID, InvitationInput{MaxUses: 1}, integrationKey())
	if err != nil {
		t.Fatalf("CreateInvitation(second) error = %v", err)
	}
	var secondInvitationID string
	if err := db.SQL().QueryRow(
		"SELECT id FROM invitation_tokens WHERE token_hash = ?",
		hashToken(second.InvitationToken),
	).Scan(&secondInvitationID); err != nil {
		t.Fatalf("find invitation: %v", err)
	}
	if _, err := db.SQL().Exec(
		"UPDATE invitation_tokens SET expires_at = DATE_SUB(UTC_TIMESTAMP(3), INTERVAL 1 SECOND) WHERE id = ?",
		secondInvitationID,
	); err != nil {
		t.Fatalf("expire invitation: %v", err)
	}
	_, err = service.ResolveInvitation(ctx, outsiderID, ResolveInvitationInput{
		InvitationToken: second.InvitationToken,
	})
	if !hasRoomAppCode(err, "INVITATION_EXPIRED") {
		t.Fatalf("ResolveInvitation(expired) error = %v", err)
	}
	_, err = service.Join(ctx, outsiderID, roomID, JoinInput{
		InvitationToken: second.InvitationToken,
	}, integrationKey())
	if !hasRoomAppCode(err, "INVITATION_INVALID") {
		t.Fatalf("Join(expired invitation) error = %v", err)
	}

	_, err = service.ResolveInvitation(ctx, outsiderID, ResolveInvitationInput{InvitationToken: "bad-token"})
	if !hasRoomAppCode(err, "INVITATION_INVALID") {
		t.Fatalf("ResolveInvitation(invalid) error = %v", err)
	}
}


func TestRoomInvitationConcurrency(t *testing.T) {
	repo, db := openRoomIntegrationRepository(t)
	service := NewService(repo, roomTestConfig(time.Hour), nil)
	ctx := context.Background()

	hostID := integrationRoomID()
	const joiners = 4
	joinerIDs := make([]string, joiners)
	for index := range joinerIDs {
		joinerIDs[index] = integrationRoomID()
	}
	allUsers := append([]string{hostID}, joinerIDs...)
	for index, userID := range allUsers {
		seedRoomUser(t, db, userID, "InvitationConcurrent"+string(rune('A'+index)))
	}
	t.Cleanup(func() {
		cleanupRoomUsers(t, db, allUsers)
	})

	scriptID, versionID := seedPlayableScript(t, db, hostID)
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM script_versions WHERE id = ?", versionID)
		deleteRows(t, db, "DELETE FROM scripts WHERE id = ?", scriptID)
	})

	created, err := service.Create(ctx, hostID, CreateInput{
		ScriptVersionID:  versionID,
		GameType:         "script_murder",
		Title:            "Invitation Concurrency",
		Visibility:       "private",
		Capacity:         Capacity{Min: 1, Max: joiners + 1},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, integrationKey())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	roomID := created.Room.ID
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM idempotency_records WHERE scope LIKE 'room.invitation.%' AND resource_id IN (SELECT id FROM invitation_tokens WHERE room_id = ?)", roomID)
		cleanupRooms(t, db, []string{roomID})
	})

	// 1) Concurrent joins must consume a single-use invitation exactly once.
	singleUse, err := service.CreateInvitation(ctx, hostID, roomID, InvitationInput{MaxUses: 1}, integrationKey())
	if err != nil {
		t.Fatalf("CreateInvitation(single-use) error = %v", err)
	}
	joinErrors := make([]error, joiners)
	var joinWG sync.WaitGroup
	for index := range joinerIDs {
		joinWG.Add(1)
		go func(index int) {
			defer joinWG.Done()
			_, err := service.Join(ctx, joinerIDs[index], roomID, JoinInput{
				InvitationToken: singleUse.InvitationToken,
			}, integrationKey())
			joinErrors[index] = err
		}(index)
	}
	joinWG.Wait()
	winnerIndex := -1
	for index, err := range joinErrors {
		if err == nil {
			winnerIndex = index
			continue
		}
		if !hasRoomAppCode(err, "INVITATION_INVALID") {
			t.Fatalf("concurrent Join() unexpected error = %v (index %d)", err, index)
		}
	}
	if winnerIndex < 0 {
		t.Fatal("concurrent single-use join: no joiner succeeded, want exactly 1")
	}
	var useCount, maxUses uint32
	if err := db.SQL().QueryRow(
		"SELECT use_count, max_uses FROM invitation_tokens WHERE token_hash = ?",
		hashToken(singleUse.InvitationToken),
	).Scan(&useCount, &maxUses); err != nil {
		t.Fatalf("read single-use invitation counters: %v", err)
	}
	if useCount != 1 || maxUses != 1 {
		t.Fatalf("single-use invitation counters = (%d, %d), want (1, 1)", useCount, maxUses)
	}

	// 2) The same idempotency key concurrently creates exactly one invitation.
	const creators = 4
	sharedKey := integrationKey()
	tokens := make([]string, creators)
	createErrs := make([]error, creators)
	var createWG sync.WaitGroup
	for index := 0; index < creators; index++ {
		createWG.Add(1)
		go func(index int) {
			defer createWG.Done()
			result, err := service.CreateInvitation(ctx, hostID, roomID, InvitationInput{}, sharedKey)
			tokens[index] = result.InvitationToken
			createErrs[index] = err
		}(index)
	}
	createWG.Wait()
	for index, err := range createErrs {
		if err != nil {
			t.Fatalf("concurrent CreateInvitation() error = %v (index %d)", err, index)
		}
		if tokens[index] != tokens[0] {
			t.Fatalf("same idempotency key returned different tokens (index %d)", index)
		}
	}
	// room creation auto-invite + single-use invitation + shared-key invitation
	var invitationCount int
	if err := db.SQL().QueryRow(
		"SELECT COUNT(*) FROM invitation_tokens WHERE room_id = ?",
		roomID,
	).Scan(&invitationCount); err != nil {
		t.Fatalf("count invitations: %v", err)
	}
	if invitationCount != 3 {
		t.Fatalf("invitation rows = %d, want 3 (no duplicate for one idempotency key)", invitationCount)
	}

	// 3) Different idempotency keys create distinct invitations.
	third, err := service.CreateInvitation(ctx, hostID, roomID, InvitationInput{}, integrationKey())
	if err != nil {
		t.Fatalf("CreateInvitation(third) error = %v", err)
	}
	if third.InvitationToken == tokens[0] {
		t.Fatal("different idempotency keys returned the same invitation token")
	}

	// 4) After revoke, no concurrent join may succeed.
	if _, err := service.RevokeInvitations(ctx, hostID, roomID, integrationKey()); err != nil {
		t.Fatalf("RevokeInvitations() error = %v", err)
	}
	var revokeWG sync.WaitGroup
	for index := range joinerIDs {
		revokeWG.Add(1)
		go func(index int) {
			defer revokeWG.Done()
			_, err := service.Join(ctx, joinerIDs[index], roomID, JoinInput{
				InvitationToken: third.InvitationToken,
			}, integrationKey())
			joinErrors[index] = err
		}(index)
	}
	revokeWG.Wait()
	for index, err := range joinErrors {
		if index == winnerIndex {
			// The existing member replay path intentionally succeeds without
			// touching the revoked invitation or taking another seat.
			continue
		}
		if !hasRoomAppCode(err, "INVITATION_INVALID") {
			t.Fatalf("Join(after revoke) error = %v (index %d), want INVITATION_INVALID", err, index)
		}
	}

	var joinedMembers int
	if err := db.SQL().QueryRow(
		"SELECT COUNT(*) FROM room_members WHERE room_id = ? AND member_status = 'joined'",
		roomID,
	).Scan(&joinedMembers); err != nil {
		t.Fatalf("count joined members: %v", err)
	}
	if joinedMembers != 2 {
		t.Fatalf("joined members = %d, want 2 (host + single-use winner)", joinedMembers)
	}
}
