package room

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

const (
	defaultInvitationMaxUses = 10
	maxInvitationMaxUses     = 100
	defaultInvitationTTL     = time.Hour
	minInvitationTTL         = time.Minute
	maxInvitationTTL         = 7 * 24 * time.Hour
)

type RevokeInvitationsResult struct {
	RevokedCount     int64  `json:"revoked_count"`
	RoomID           string `json:"room_id"`
	IdempotentReplay bool   `json:"-"`
}

func (s *Service) CreateInvitation(
	ctx context.Context,
	actorUserID string,
	roomID string,
	input InvitationInput,
	idempotencyKey string,
) (InvitationResult, error) {
	if idempotencyKey == "" {
		return InvitationResult{}, validationError("Idempotency-Key is required")
	}
	normalized, err := normalizeInvitationInput(input)
	if err != nil {
		return InvitationResult{}, err
	}

	var result InvitationResult
	err = s.repo.WithTransaction(ctx, func(ctx context.Context, tx storage.Repository) error {
		record, replay, err := s.idempotency(
			ctx,
			tx,
			"room.invitation.create",
			"user:"+actorUserID,
			idempotencyKey,
			hashJSON(normalized),
		)
		if err != nil {
			return err
		}
		if replay && record.ResourceID.Valid {
			invitation, err := tx.GetInvitationByID(ctx, record.ResourceID.String)
			if err != nil {
				return mapRoomStorageError(err)
			}
			rawToken, err := s.invitationToken(invitation.ID)
			if err != nil {
				return internalError()
			}
			result = invitationResult(rawToken, invitation.ExpiresAt, invitation.MaxUses)
			return nil
		}

		roomRecord, err := tx.GetGameRoomForUpdate(ctx, roomID)
		if err != nil {
			return mapRoomStorageError(err)
		}
		now := s.now().UTC()
		if isExpired(roomRecord, now) {
			if err := s.expireLockedRoom(ctx, tx, roomRecord); err != nil {
				return err
			}
			return roomClosedError()
		}
		if isClosedStatus(roomRecord.Status) {
			return roomClosedError()
		}
		if roomRecord.Status != "waiting" {
			return roomNotWaitingError()
		}
		if roomRecord.HostUserID != actorUserID {
			return hostRequiredError()
		}

		rawToken, invitationID, err := s.createInvitation(
			ctx,
			tx,
			roomID,
			actorUserID,
			normalized.MaxUses,
			normalized.TTL,
			normalized.InviteeUserIDs,
		)
		if err != nil {
			return err
		}
		if err := tx.CompleteIdempotencyRecord(ctx, sqlc.CompleteIdempotencyRecordParams{
			ResponseStatus: sql.NullInt16{Int16: 201, Valid: true},
			ResourceType:   sql.NullString{String: "invitation", Valid: true},
			ResourceID:     sql.NullString{String: invitationID, Valid: true},
			ID:             record.ID,
		}); err != nil {
			return mapRoomStorageError(err)
		}
		result = invitationResult(rawToken, now.Add(normalized.TTL), normalized.MaxUses)
		return nil
	})
	if err != nil {
		return InvitationResult{}, err
	}
	return result, nil
}

func (s *Service) ResolveInvitation(
	ctx context.Context,
	actorUserID string,
	input ResolveInvitationInput,
) (ResolveInvitationResult, error) {
	token := strings.TrimSpace(input.InvitationToken)
	if token == "" || len(token) > 256 {
		return ResolveInvitationResult{}, invitationInvalidError()
	}

	row, err := s.repo.GetInvitationForResolve(ctx, hashToken(token))
	if err != nil {
		if isStorageCode(err, database.CodeNotFound) {
			return ResolveInvitationResult{}, invitationInvalidError()
		}
		return ResolveInvitationResult{}, mapRoomStorageError(err)
	}

	now := s.now().UTC()
	if !now.Before(row.InvitationExpiresAt) {
		return ResolveInvitationResult{}, invitationExpiredError()
	}
	if row.RevokedAt.Valid || row.UseCount >= row.MaxUses ||
		!invitationAllows(row.InviteeRuleJson, actorUserID) {
		return ResolveInvitationResult{}, invitationInvalidError()
	}

	if isExpired(sqlc.GameRoom{
		ID:        row.ResolvedRoomID,
		Status:    row.RoomStatus,
		ExpiresAt: row.RoomExpiresAt,
	}, now) {
		return ResolveInvitationResult{}, roomClosedError()
	}
	if isClosedStatus(row.RoomStatus) {
		return ResolveInvitationResult{}, roomClosedError()
	}
	if row.RoomStatus != "waiting" {
		return ResolveInvitationResult{}, roomNotWaitingError()
	}
	if row.ActiveMembers >= int64(row.CapacityMax) {
		return ResolveInvitationResult{}, roomFullError()
	}

	return ResolveInvitationResult{
		RoomID:           row.ResolvedRoomID,
		RoomTitle:        row.RoomTitle,
		GameType:         row.GameType,
		ScriptTitle:      row.ScriptTitle,
		RoomStatus:       row.RoomStatus,
		PlayerCount:      row.ActiveMembers,
		Capacity:         Capacity{Min: int(row.CapacityMin), Max: int(row.CapacityMax)},
		RequiresLogin:    actorUserID == "",
		RequiresPassword: row.PasswordHash.Valid,
		Joinable:         true,
		ExpiresAt:        row.InvitationExpiresAt,
	}, nil
}

func (s *Service) RevokeInvitations(
	ctx context.Context,
	actorUserID string,
	roomID string,
	idempotencyKey string,
) (RevokeInvitationsResult, error) {
	if idempotencyKey == "" {
		return RevokeInvitationsResult{}, validationError("Idempotency-Key is required")
	}

	var result RevokeInvitationsResult
	err := s.repo.WithTransaction(ctx, func(ctx context.Context, tx storage.Repository) error {
		record, replay, err := s.idempotency(
			ctx,
			tx,
			"room.invitation.revoke",
			"user:"+actorUserID,
			idempotencyKey,
			hashJSON(map[string]any{"room_id": roomID}),
		)
		if err != nil {
			return err
		}
		if replay {
			result = RevokeInvitationsResult{
				RoomID:           roomID,
				IdempotentReplay: true,
			}
			return nil
		}

		roomRecord, err := tx.GetGameRoomForUpdate(ctx, roomID)
		if err != nil {
			return mapRoomStorageError(err)
		}
		now := s.now().UTC()
		if isExpired(roomRecord, now) {
			if err := s.expireLockedRoom(ctx, tx, roomRecord); err != nil {
				return err
			}
			return roomClosedError()
		}
		if isClosedStatus(roomRecord.Status) {
			return roomClosedError()
		}
		if roomRecord.Status != "waiting" {
			return roomNotWaitingError()
		}
		if roomRecord.HostUserID != actorUserID {
			return hostRequiredError()
		}

		revoked, err := tx.RevokeActiveRoomInvitations(ctx, sqlc.RevokeActiveRoomInvitationsParams{
			RevokedAt: sql.NullTime{Time: now, Valid: true},
			RoomID:    roomID,
		})
		if err != nil {
			return mapRoomStorageError(err)
		}
		if err := tx.CompleteIdempotencyRecord(ctx, sqlc.CompleteIdempotencyRecordParams{
			ResponseStatus: sql.NullInt16{Int16: 200, Valid: true},
			ResourceType:   sql.NullString{String: "room", Valid: true},
			ResourceID:     sql.NullString{String: roomID, Valid: true},
			ID:             record.ID,
		}); err != nil {
			return mapRoomStorageError(err)
		}
		result = RevokeInvitationsResult{
			RevokedCount: revoked,
			RoomID:       roomID,
		}
		return nil
	})
	if err != nil {
		return RevokeInvitationsResult{}, err
	}
	return result, nil
}

func normalizeInvitationInput(input InvitationInput) (InvitationInput, error) {
	maxUses := input.MaxUses
	if maxUses == 0 {
		maxUses = defaultInvitationMaxUses
	}
	if maxUses > maxInvitationMaxUses {
		return InvitationInput{}, validationError("max_uses must be between 1 and 100")
	}
	expiresInSeconds := input.ExpiresInSeconds
	if expiresInSeconds == 0 {
		expiresInSeconds = int(defaultInvitationTTL / time.Second)
	}
	if expiresInSeconds < int(minInvitationTTL/time.Second) ||
		expiresInSeconds > int(maxInvitationTTL/time.Second) {
		return InvitationInput{}, validationError(
			"expires_in_seconds must be between 60 and 604800",
		)
	}

	inviteeUserIDs := make([]string, 0, len(input.InviteeUserIDs))
	seen := make(map[string]bool, len(input.InviteeUserIDs))
	for _, value := range input.InviteeUserIDs {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		if err := id.Validate(value); err != nil {
			return InvitationInput{}, validationError("invitee_user_ids must contain ULIDs")
		}
		if len(inviteeUserIDs) >= 100 {
			return InvitationInput{}, validationError("invitee_user_ids must contain at most 100 users")
		}
		seen[value] = true
		inviteeUserIDs = append(inviteeUserIDs, value)
	}

	return InvitationInput{
		MaxUses:          maxUses,
		ExpiresInSeconds: expiresInSeconds,
		InviteeUserIDs:   inviteeUserIDs,
		TTL:              time.Duration(expiresInSeconds) * time.Second,
	}, nil
}

func invitationResult(rawToken string, expiresAt time.Time, maxUses uint32) InvitationResult {
	return InvitationResult{
		InvitationToken: rawToken,
		ShareURL:        "/invite/" + rawToken,
		ExpiresAt:       expiresAt.UTC(),
		MaxUses:         maxUses,
	}
}

func invitationExpiredError() error {
	return apperror.New(
		"INVITATION_EXPIRED",
		"The invitation has expired or reached its use limit.",
		false,
		nil,
	)
}
