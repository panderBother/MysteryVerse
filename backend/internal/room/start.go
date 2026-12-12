package room

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/game/ports"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

type StartCoordinator struct {
	ids id.Generator
}

func NewStartCoordinator() *StartCoordinator {
	return &StartCoordinator{ids: id.ULIDGenerator{}}
}

func (c *StartCoordinator) LockForStart(
	ctx context.Context,
	repo storage.Repository,
	actorUserID string,
	roomID string,
	expectedRoomEventSeq uint64,
	now time.Time,
) (ports.RoomStartSnapshot, error) {
	roomRecord, err := repo.GetGameRoomForUpdate(ctx, roomID)
	if err != nil {
		return ports.RoomStartSnapshot{}, mapRoomStorageError(err)
	}
	if roomRecord.HostUserID != actorUserID {
		return ports.RoomStartSnapshot{}, hostRequiredError()
	}
	if roomRecord.Status != "waiting" {
		if isClosedStatus(roomRecord.Status) {
			return ports.RoomStartSnapshot{}, roomClosedError()
		}
		return ports.RoomStartSnapshot{}, roomNotWaitingError()
	}
	if isExpired(roomRecord, now) {
		return ports.RoomStartSnapshot{}, roomClosedError()
	}
	if expectedRoomEventSeq != roomRecord.CurrentEventSeq {
		return ports.RoomStartSnapshot{}, versionConflictError()
	}

	members, err := repo.ListActiveRoomMembers(ctx, roomID)
	if err != nil {
		return ports.RoomStartSnapshot{}, mapRoomStorageError(err)
	}
	if len(members) < int(roomRecord.CapacityMin) ||
		len(members) > int(roomRecord.CapacityMax) {
		return ports.RoomStartSnapshot{}, apperror.New(
			"PLAYER_COUNT_MISMATCH",
			"The room player count does not satisfy the content configuration.",
			false,
			nil,
		)
	}
	snapshotMembers := make([]ports.RoomStartMember, 0, len(members))
	for _, member := range members {
		if member.MemberStatus != "ready" {
			return ports.RoomStartSnapshot{}, apperror.New(
				"PLAYERS_NOT_READY",
				"All players must be ready before the game can start.",
				false,
				map[string]any{"member_id": member.ID},
			)
		}
		if !member.SeatNo.Valid || !member.UserID.Valid {
			return ports.RoomStartSnapshot{}, apperror.New(
				"PLAYER_COUNT_MISMATCH",
				"The room contains an invalid player seat.",
				false,
				nil,
			)
		}
		snapshotMembers = append(snapshotMembers, ports.RoomStartMember{
			RoomMemberID: member.ID,
			UserID:       member.UserID.String,
			SeatNo:       int(member.SeatNo.Int16),
			DisplayName:  member.Nickname,
		})
	}

	return ports.RoomStartSnapshot{
		RoomID:          roomRecord.ID,
		HostUserID:      roomRecord.HostUserID,
		ScriptVersionID: roomRecord.ScriptVersionID,
		GameType:        roomRecord.GameType,
		RuleTemplateID:  nullableString(roomRecord.RuleTemplateID),
		CapacityMin:     int(roomRecord.CapacityMin),
		CapacityMax:     int(roomRecord.CapacityMax),
		ModeConfig:      append(json.RawMessage(nil), roomRecord.ModeConfigJson...),
		RoomEventSeq:    roomRecord.CurrentEventSeq,
		Members:         snapshotMembers,
	}, nil
}

func (c *StartCoordinator) MarkStarted(
	ctx context.Context,
	repo storage.Repository,
	roomID string,
	gameID string,
	expectedRoomEventSeq uint64,
	now time.Time,
) ([]ports.RoomEventView, error) {
	roomRecord, err := repo.GetGameRoomForUpdate(ctx, roomID)
	if err != nil {
		return nil, mapRoomStorageError(err)
	}
	if roomRecord.Status != "waiting" {
		return nil, roomNotWaitingError()
	}
	if roomRecord.CurrentEventSeq != expectedRoomEventSeq {
		return nil, versionConflictError()
	}
	seq := roomRecord.CurrentEventSeq + 1
	event, err := c.createRoomEvent(
		ctx,
		repo,
		roomID,
		seq,
		"room.game_started",
		"user",
		roomRecord.HostUserID,
		map[string]any{
			"schema_version": "1.0.0",
			"game_id":        gameID,
		},
		now,
	)
	if err != nil {
		return nil, err
	}
	if err := repo.UpdateGameRoomMutation(ctx, sqlc.UpdateGameRoomMutationParams{
		Status:          "in_game",
		CurrentEventSeq: seq,
		StartedAt:       sql.NullTime{Time: now, Valid: true},
		ClosedAt:        roomRecord.ClosedAt,
		ID:              roomID,
	}); err != nil {
		return nil, mapRoomStorageError(err)
	}
	return []ports.RoomEventView{event}, nil
}

func (c *StartCoordinator) IsHost(
	ctx context.Context,
	repo storage.Repository,
	roomID string,
	userID string,
) (bool, error) {
	roomRecord, err := repo.GetGameRoom(ctx, roomID)
	if err != nil {
		return false, mapRoomStorageError(err)
	}
	return roomRecord.HostUserID == userID, nil
}

func (c *StartCoordinator) LeaveGame(
	ctx context.Context,
	repo storage.Repository,
	roomID string,
	userID string,
	now time.Time,
) (ports.RoomGameLeaveResult, []ports.RoomEventView, error) {
	roomRecord, err := repo.GetGameRoomForUpdate(ctx, roomID)
	if err != nil {
		return ports.RoomGameLeaveResult{}, nil, mapRoomStorageError(err)
	}
	switch roomRecord.Status {
	case "in_game", "paused", "settling":
	case "closed", "cancelled", "aborted":
		return ports.RoomGameLeaveResult{}, nil, roomClosedError()
	default:
		return ports.RoomGameLeaveResult{}, nil, roomNotWaitingError()
	}
	member, err := repo.GetActiveRoomMemberByUser(ctx, sqlc.GetActiveRoomMemberByUserParams{
		RoomID: roomID,
		UserID: sql.NullString{String: userID, Valid: true},
	})
	if err != nil {
		return ports.RoomGameLeaveResult{}, nil, notRoomMemberError()
	}
	if err := repo.UpdateRoomMemberLeave(ctx, sqlc.UpdateRoomMemberLeaveParams{
		LeftAt: sql.NullTime{Time: now, Valid: true},
		ID:     member.ID,
	}); err != nil {
		return ports.RoomGameLeaveResult{}, nil, mapRoomStorageError(err)
	}

	seq := roomRecord.CurrentEventSeq + 1
	events := make([]ports.RoomEventView, 0, 2)
	leaveEvent, err := c.createRoomEvent(
		ctx,
		repo,
		roomID,
		seq,
		"room.member_left",
		"user",
		userID,
		map[string]any{
			"schema_version": "1.0.0",
			"member_id":      member.ID,
			"reason":         "abandoned_game",
		},
		now,
	)
	if err != nil {
		return ports.RoomGameLeaveResult{}, nil, err
	}
	events = append(events, leaveEvent)

	members, err := repo.ListActiveRoomMembers(ctx, roomID)
	if err != nil {
		return ports.RoomGameLeaveResult{}, nil, mapRoomStorageError(err)
	}
	result := ports.RoomGameLeaveResult{
		WasHost:           roomRecord.HostUserID == userID,
		ActiveMemberCount: len(members),
		RoomStatus:        roomRecord.Status,
		RoomEventSeq:      seq,
	}
	roomStatus := roomRecord.Status
	closedAt := roomRecord.ClosedAt
	if len(members) == 0 {
		roomStatus = "aborted"
		closedAt = sql.NullTime{Time: now, Valid: true}
		seq++
		closeEvent, err := c.createRoomEvent(
			ctx,
			repo,
			roomID,
			seq,
			"room.closed",
			"system",
			"",
			map[string]any{
				"schema_version": "1.0.0",
				"reason":         "all_players_left",
			},
			now,
		)
		if err != nil {
			return ports.RoomGameLeaveResult{}, nil, err
		}
		events = append(events, closeEvent)
	} else if result.WasHost {
		target := members[0]
		if err := repo.UpdateRoomMemberRole(ctx, sqlc.UpdateRoomMemberRoleParams{
			RoomRole: "host",
			ID:       target.ID,
		}); err != nil {
			return ports.RoomGameLeaveResult{}, nil, mapRoomStorageError(err)
		}
		if err := repo.UpdateGameRoomHost(ctx, sqlc.UpdateGameRoomHostParams{
			HostUserID:   target.UserID.String,
			ID:           roomID,
			HostUserID_2: userID,
		}); err != nil {
			return ports.RoomGameLeaveResult{}, nil, mapRoomStorageError(err)
		}
		newHostUserID := target.UserID.String
		result.NewHostUserID = &newHostUserID
		seq++
		transferEvent, err := c.createRoomEvent(
			ctx,
			repo,
			roomID,
			seq,
			"room.host_transferred",
			"system",
			"",
			map[string]any{
				"schema_version":   "1.0.0",
				"new_host_user_id": target.UserID.String,
				"reason":           "host_left_game",
			},
			now,
		)
		if err != nil {
			return ports.RoomGameLeaveResult{}, nil, err
		}
		events = append(events, transferEvent)
	}
	if err := repo.UpdateGameRoomMutation(ctx, sqlc.UpdateGameRoomMutationParams{
		Status:          roomStatus,
		CurrentEventSeq: seq,
		StartedAt:       roomRecord.StartedAt,
		ClosedAt:        closedAt,
		ID:              roomID,
	}); err != nil {
		return ports.RoomGameLeaveResult{}, nil, mapRoomStorageError(err)
	}
	result.RoomStatus = roomStatus
	result.RoomEventSeq = seq
	return result, events, nil
}

func (c *StartCoordinator) MarkResultReady(
	ctx context.Context,
	repo storage.Repository,
	roomID string,
	gameID string,
	now time.Time,
) ([]ports.RoomEventView, error) {
	roomRecord, err := repo.GetGameRoomForUpdate(ctx, roomID)
	if err != nil {
		return nil, mapRoomStorageError(err)
	}
	if roomRecord.Status == "result_ready" {
		return nil, nil
	}
	if roomRecord.Status != "in_game" &&
		roomRecord.Status != "paused" &&
		roomRecord.Status != "settling" &&
		roomRecord.Status != "aborted" {
		return nil, roomNotWaitingError()
	}
	seq := roomRecord.CurrentEventSeq + 1
	event, err := c.createRoomEvent(
		ctx,
		repo,
		roomID,
		seq,
		"room.result_ready",
		"system",
		"",
		map[string]any{
			"schema_version": "1.0.0",
			"game_id":        gameID,
		},
		now,
	)
	if err != nil {
		return nil, err
	}
	if err := repo.UpdateGameRoomMutation(ctx, sqlc.UpdateGameRoomMutationParams{
		Status:          "result_ready",
		CurrentEventSeq: seq,
		StartedAt:       roomRecord.StartedAt,
		ClosedAt:        roomRecord.ClosedAt,
		ID:              roomID,
	}); err != nil {
		return nil, mapRoomStorageError(err)
	}
	return []ports.RoomEventView{event}, nil
}

func (c *StartCoordinator) createRoomEvent(
	ctx context.Context,
	repo storage.Repository,
	roomID string,
	seq uint64,
	eventType string,
	actorType string,
	actorID string,
	payload map[string]any,
	now time.Time,
) (ports.RoomEventView, error) {
	raw, _ := json.Marshal(payload)
	eventID := c.ids.New()
	if err := repo.CreateRoomEvent(ctx, sqlc.CreateRoomEventParams{
		ID:              eventID,
		RoomID:          roomID,
		Seq:             seq,
		EventType:       eventType,
		ActorType:       sql.NullString{String: actorType, Valid: actorType != ""},
		ActorID:         sql.NullString{String: actorID, Valid: actorID != ""},
		VisibilityScope: "room",
		PayloadJson:     raw,
		PayloadHash:     hashBytes(raw),
		OccurredAt:      now,
	}); err != nil {
		return ports.RoomEventView{}, mapRoomStorageError(err)
	}
	var actorTypePtr *string
	var actorIDPtr *string
	if actorType != "" {
		value := actorType
		actorTypePtr = &value
	}
	if actorID != "" {
		value := actorID
		actorIDPtr = &value
	}
	return ports.RoomEventView{
		EventID:       eventID,
		EventType:     eventType,
		Stream:        "room",
		StreamID:      roomID,
		Seq:           seq,
		SchemaVersion: 1,
		ActorType:     actorTypePtr,
		ActorID:       actorIDPtr,
		Timestamp:     now,
		Payload:       append(json.RawMessage(nil), raw...),
	}, nil
}
