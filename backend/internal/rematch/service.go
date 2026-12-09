package rematch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

type Service struct {
	repo  gameRepository
	rooms roomCreator
}

func New(repo gameRepository, rooms roomCreator) *Service {
	return &Service{repo: repo, rooms: rooms}
}

func (s *Service) Create(
	ctx context.Context,
	actorUserID string,
	gameID string,
	idempotencyKey string,
) (Result, error) {
	if idempotencyKey == "" {
		return Result{}, validationError("Idempotency-Key is required")
	}
	if err := id.Validate(gameID); err != nil {
		return Result{}, apperror.New("GAME_NOT_FOUND", "The game does not exist.", false, nil)
	}

	session, err := s.repo.GetGameSession(ctx, gameID)
	if err != nil {
		return Result{}, mapRepositoryError(err, "GAME_NOT_FOUND", "The game does not exist.")
	}
	if session.Status != "completed" && session.Status != "aborted" {
		return Result{}, apperror.New(
			"GAME_NOT_FINISHED",
			"Rematch can only be created after the game has ended.",
			false,
			map[string]string{"game_status": session.Status},
		)
	}
	if _, err := s.repo.GetGameResultBySession(ctx, gameID); err != nil {
		if isNotFound(err) {
			return Result{}, apperror.New(
				"RESULT_NOT_READY",
				"The game result is not ready for rematch.",
				false,
				nil,
			)
		}
		return Result{}, dependencyError()
	}
	if _, err := s.repo.GetGamePlayerByUser(ctx, sqlc.GetGamePlayerByUserParams{
		GameSessionID: gameID,
		UserID:        sql.NullString{String: actorUserID, Valid: true},
	}); err != nil {
		if isNotFound(err) {
			return Result{}, apperror.New(
				"NOT_GAME_PLAYER",
				"Only a participant from the previous game can create a rematch.",
				false,
				nil,
			)
		}
		return Result{}, dependencyError()
	}

	sourceRoom, err := s.repo.GetGameRoom(ctx, session.RoomID)
	if err != nil {
		return Result{}, mapRepositoryError(err, "ROOM_NOT_FOUND", "The source room does not exist.")
	}
	players, err := s.repo.ListGamePlayers(ctx, gameID)
	if err != nil {
		return Result{}, dependencyError()
	}
	modeConfig := map[string]any{}
	if len(sourceRoom.ModeConfigJson) > 0 {
		if err := json.Unmarshal(sourceRoom.ModeConfigJson, &modeConfig); err != nil {
			return Result{}, apperror.New(
				"REMATCH_CONFIG_INVALID",
				"The source room configuration cannot be reused.",
				false,
				nil,
			)
		}
	}
	modeConfig["rematch_of_game_id"] = gameID

	var ruleTemplateID *string
	if sourceRoom.RuleTemplateID.Valid {
		value := sourceRoom.RuleTemplateID.String
		ruleTemplateID = &value
	}
	created, err := s.rooms.CreateRematch(ctx, actorUserID, room.CreateInput{
		ScriptVersionID: sourceRoom.ScriptVersionID,
		GameType:        sourceRoom.GameType,
		RuleTemplateID:  ruleTemplateID,
		Title:           rematchTitle(sourceRoom.Title),
		Visibility:      compatibleVisibility(sourceRoom.Visibility),
		Password:        "",
		Capacity: room.Capacity{
			Min: int(sourceRoom.CapacityMin),
			Max: int(sourceRoom.CapacityMax),
		},
		ModeConfig:       modeConfig,
		PrivacyConfirmed: true,
	}, idempotencyKey, gameID)
	if err != nil {
		return Result{}, err
	}

	candidates := make([]ParticipantCandidate, 0, len(players))
	for _, player := range players {
		status := "candidate"
		if player.UserID.Valid && player.UserID.String == actorUserID {
			status = "host"
		}
		candidates = append(candidates, ParticipantCandidate{
			PlayerID:        player.ID,
			UserID:          player.UserID.String,
			DisplayName:     player.DisplayNameSnapshot,
			PreviousStatus:  player.RuntimeStatus,
			CandidateStatus: status,
		})
	}

	return Result{
		SourceGameID:          gameID,
		Room:                  created.Room,
		Host:                  created.Member,
		ParticipantCandidates: candidates,
		RoomEventSeq:          created.RoomEventSeq,
		Replay:                created.IdempotentReplay,
	}, nil
}

func rematchTitle(source string) string {
	const suffix = " · 再开"
	source = strings.TrimSpace(source)
	maxSourceRunes := 120 - utf8.RuneCountInString(suffix)
	if utf8.RuneCountInString(source) > maxSourceRunes {
		runes := []rune(source)
		source = string(runes[:maxSourceRunes])
	}
	if source == "" {
		source = "新一轮游戏"
	}
	return source + suffix
}

func compatibleVisibility(source string) string {
	if source == "password" || source == "invite_only" {
		return "private"
	}
	if source == "public" || source == "private" {
		return source
	}
	return "private"
}

func validationError(message string) error {
	return apperror.New("VALIDATION_ERROR", message, false, nil)
}

func dependencyError() error {
	return apperror.New(
		"DEPENDENCY_ERROR",
		"The rematch dependency is temporarily unavailable.",
		true,
		nil,
	)
}

func mapRepositoryError(err error, code string, message string) error {
	if isNotFound(err) {
		return apperror.New(code, message, false, nil)
	}
	return dependencyError()
}

func isNotFound(err error) bool {
	var dbErr *database.Error
	if errors.As(err, &dbErr) {
		return dbErr.Code == database.CodeNotFound
	}
	return errors.Is(err, sql.ErrNoRows)
}
