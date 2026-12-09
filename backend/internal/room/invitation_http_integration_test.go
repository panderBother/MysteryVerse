package room

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
)

func TestHTTPRoomInvitationJoinFlow(t *testing.T) {
	repo, db := openRoomIntegrationRepository(t)
	cfg := roomTestConfig(time.Hour)
	limiter := ratelimit.NewInMemory()
	identityService, err := identity.NewService(repo, cfg, limiter)
	if err != nil {
		t.Fatalf("identity.NewService() error = %v", err)
	}
	identityHandler := identity.NewHandler(identityService)
	roomHandler := NewHandler(NewService(repo, cfg, limiter))

	router := chi.NewRouter()
	identityHandler.RegisterRoutes(router)
	roomHandler.RegisterRoutes(router, identityHandler)

	host := registerHTTPUser(t, router, "InviteHost", "invite-host")
	player := registerHTTPUser(t, router, "InvitePlayer", "invite-player")
	outsider := registerHTTPUser(t, router, "InviteOutsider", "invite-outsider")
	t.Cleanup(func() {
		cleanupHTTPIdentity(t, db, host.userID)
		cleanupHTTPIdentity(t, db, player.userID)
		cleanupHTTPIdentity(t, db, outsider.userID)
	})

	scriptID, versionID := seedPlayableScript(t, db, host.userID)
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM script_versions WHERE id = ?", versionID)
		deleteRows(t, db, "DELETE FROM scripts WHERE id = ?", scriptID)
	})

	createRecorder := performJSONRequest(t, router, http.MethodPost, "/api/v1/rooms", CreateInput{
		ScriptVersionID:  versionID,
		GameType:         "script_murder",
		Title:            "HTTP Invitation Room",
		Visibility:       "private",
		Capacity:         Capacity{Min: 1, Max: 2},
		ModeConfig:       map[string]any{},
		PrivacyConfirmed: true,
	}, host.cookie, host.csrf, true)
	if createRecorder.Code != http.StatusCreated {
		t.Fatalf("create room status = %d, body = %s", createRecorder.Code, createRecorder.Body.String())
	}
	var createResponse struct {
		Data CreateResult `json:"data"`
	}
	decodeResponse(t, createRecorder, &createResponse)
	roomID := createResponse.Data.Room.ID
	t.Cleanup(func() {
		deleteRows(t, db, "DELETE FROM idempotency_records WHERE scope LIKE 'room.invitation.%' AND resource_id IN (SELECT id FROM invitation_tokens WHERE room_id = ?)", roomID)
		cleanupRooms(t, db, []string{roomID})
	})

	unauthorizedRecorder := performJSONRequest(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/rooms/%s/invitations", roomID), InvitationInput{},
		player.cookie, player.csrf, true)
	if unauthorizedRecorder.Code != http.StatusForbidden {
		t.Fatalf("non-host invitation status = %d, body = %s", unauthorizedRecorder.Code, unauthorizedRecorder.Body.String())
	}

	invitationRecorder := performJSONRequest(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/rooms/%s/invitations", roomID), InvitationInput{MaxUses: 2},
		host.cookie, host.csrf, true)
	if invitationRecorder.Code != http.StatusCreated {
		t.Fatalf("create invitation status = %d, body = %s", invitationRecorder.Code, invitationRecorder.Body.String())
	}
	var invitationResponse struct {
		Data InvitationResult `json:"data"`
	}
	decodeResponse(t, invitationRecorder, &invitationResponse)

	resolveRecorder := performJSONRequest(t, router, http.MethodPost, "/api/v1/invitations/resolve",
		ResolveInvitationInput{InvitationToken: invitationResponse.Data.InvitationToken},
		nil, "", false)
	if resolveRecorder.Code != http.StatusOK {
		t.Fatalf("resolve invitation status = %d, body = %s", resolveRecorder.Code, resolveRecorder.Body.String())
	}
	var resolveResponse struct {
		Data ResolveInvitationResult `json:"data"`
	}
	decodeResponse(t, resolveRecorder, &resolveResponse)
	if !resolveResponse.Data.RequiresLogin || resolveResponse.Data.RoomID != roomID {
		t.Fatalf("resolve invitation = %#v", resolveResponse.Data)
	}

	joinRecorder := performJSONRequest(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/rooms/%s/join", roomID), JoinInput{
			InvitationToken: invitationResponse.Data.InvitationToken,
		}, player.cookie, player.csrf, true)
	if joinRecorder.Code != http.StatusOK {
		t.Fatalf("join invitation status = %d, body = %s", joinRecorder.Code, joinRecorder.Body.String())
	}

	fullRecorder := performJSONRequest(t, router, http.MethodPost, "/api/v1/invitations/resolve",
		ResolveInvitationInput{InvitationToken: invitationResponse.Data.InvitationToken},
		outsider.cookie, "", false)
	if fullRecorder.Code != http.StatusConflict {
		t.Fatalf("resolve full invitation status = %d, body = %s", fullRecorder.Code, fullRecorder.Body.String())
	}

	revokeRecorder := performJSONRequest(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/rooms/%s/invitations/revoke", roomID), struct{}{},
		host.cookie, host.csrf, true)
	if revokeRecorder.Code != http.StatusOK {
		t.Fatalf("revoke invitations status = %d, body = %s", revokeRecorder.Code, revokeRecorder.Body.String())
	}

	invalidRecorder := performJSONRequest(t, router, http.MethodPost, "/api/v1/invitations/resolve",
		ResolveInvitationInput{InvitationToken: invitationResponse.Data.InvitationToken},
		nil, "", false)
	if invalidRecorder.Code != http.StatusGone {
		t.Fatalf("invalid invitation status = %d, body = %s", invalidRecorder.Code, invalidRecorder.Body.String())
	}
}
