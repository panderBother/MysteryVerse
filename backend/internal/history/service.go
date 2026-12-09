package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

const (
	defaultPageSize = 10
	maxPageSize     = 50
	outcomeWin      = "win"
	outcomeLoss     = "loss"
	outcomeDraw     = "draw"
	outcomeUnknown  = "unknown"
	timeLayout      = time.RFC3339Nano
)

// Service serves the current user's game history. It only reads data that
// already exists for finished games and never exposes D2-D4 context,
// private clues, events or prompt/memory content.
type Service struct {
	repo   repository
	cipher cipherIface
}

// cipherIface abstracts secret decryption so tests can stub the cipher. The
// production implementation is *secret.Cipher.
type cipherIface interface {
	Open(secret.Sealed, string) ([]byte, error)
}

func New(repo repository, cipher cipherIface) *Service {
	return &Service{repo: repo, cipher: cipher}
}

// List returns one page of the user's finished games plus basic stats.
func (s *Service) List(ctx context.Context, actorUserID string, page, pageSize int) (ListResponse, error) {
	if page < 1 {
		return ListResponse{}, validationError("page must be at least 1")
	}
	if pageSize < 1 {
		return ListResponse{}, validationError("page_size must be at least 1")
	}
	if pageSize > maxPageSize {
		return ListResponse{}, validationError("page_size must not exceed 50")
	}

	userID := sql.NullString{String: actorUserID, Valid: true}
	rows, err := s.repo.ListGameHistoryByUser(ctx, sqlc.ListGameHistoryByUserParams{
		UserID: userID,
		Limit:  int32(pageSize),
		Offset: int32((page - 1) * pageSize),
	})
	if err != nil {
		return ListResponse{}, dependencyError()
	}
	total, err := s.repo.CountGameHistoryByUser(ctx, userID)
	if err != nil {
		return ListResponse{}, dependencyError()
	}
	stats, err := s.stats(ctx, userID)
	if err != nil {
		return ListResponse{}, err
	}

	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, listItem(row))
	}
	// TotalGames covers every finished game (completed + aborted), while
	// CompletedGames/Wins/Losses/Draws only count settled results.
	stats.TotalGames = total
	return ListResponse{
		Items:    items,
		Page:     page,
		PageSize: pageSize,
		Total:    total,
		Stats:    stats,
	}, nil
}

// Detail returns the settlement view of one historical game. The caller must
// be a participant of the game.
func (s *Service) Detail(ctx context.Context, actorUserID, gameID string) (DetailResponse, error) {
	if err := id.Validate(gameID); err != nil {
		return DetailResponse{}, apperror.New("GAME_NOT_FOUND", "The game does not exist.", false, nil)
	}
	session, err := s.repo.GetGameSession(ctx, gameID)
	if err != nil {
		return DetailResponse{}, mapRepositoryError(err, "GAME_NOT_FOUND", "The game does not exist.")
	}
	if session.Status != "completed" && session.Status != "aborted" {
		return DetailResponse{}, apperror.New(
			"GAME_NOT_FINISHED",
			"The game has not finished yet.",
			false,
			nil,
		)
	}
	player, err := s.repo.GetGamePlayerByUser(ctx, sqlc.GetGamePlayerByUserParams{
		GameSessionID: gameID,
		UserID:        sql.NullString{String: actorUserID, Valid: true},
	})
	if err != nil {
		if isNotFound(err) {
			return DetailResponse{}, apperror.New(
				"NOT_GAME_PLAYER",
				"Only a participant of this game can view its history.",
				false,
				nil,
			)
		}
		return DetailResponse{}, dependencyError()
	}
	result, err := s.repo.GetGameResultBySession(ctx, gameID)
	if err != nil {
		if isNotFound(err) {
			return DetailResponse{}, apperror.New(
				"RESULT_NOT_READY",
				"The game result is not available.",
				false,
				nil,
			)
		}
		return DetailResponse{}, dependencyError()
	}
	scriptInfo, err := s.repo.GetScriptInfoByVersionID(ctx, session.ScriptVersionID)
	if err != nil {
		return DetailResponse{}, mapRepositoryError(err, "GAME_NOT_FOUND", "The game does not exist.")
	}
	players, err := s.repo.ListGamePlayers(ctx, gameID)
	if err != nil {
		return DetailResponse{}, dependencyError()
	}
	roles, err := s.repo.ListGameRoles(ctx, gameID)
	if err != nil {
		return DetailResponse{}, dependencyError()
	}

	var winner string
	var winnerRaw map[string]any
	if len(result.WinnerTeamJson) > 0 {
		_ = json.Unmarshal(result.WinnerTeamJson, &winnerRaw)
		winner, _ = winnerRaw["team"].(string)
	}
	var summary map[string]any
	if len(result.SummaryJson) > 0 {
		_ = json.Unmarshal(result.SummaryJson, &summary)
	}

	playerViews := make([]PlayerView, 0, len(players))
	roleByPlayer := make(map[string]sqlc.GameRole, len(roles))
	for _, role := range roles {
		if role.PlayerID.Valid {
			roleByPlayer[role.PlayerID.String] = role
		}
	}
	var myRole *RoleIdentity
	for _, p := range players {
		view := PlayerView{
			PlayerID:    p.ID,
			DisplayName: p.DisplayNameSnapshot,
			SeatNo:      int(p.SeatNo),
			Status:      p.RuntimeStatus,
			Role:        nil,
		}
		if role, ok := roleByPlayer[p.ID]; ok {
			if identity, err := s.roleIdentity(ctx, role, p.ID == player.ID); err == nil {
				view.Role = identity
				if p.ID == player.ID {
					myRole = identity
				}
			}
		}
		playerViews = append(playerViews, view)
	}

	return DetailResponse{
		GameID:          session.ID,
		RoomID:          session.RoomID,
		GameType:        session.GameType,
		GameStatus:      session.Status,
		ScriptID:        scriptInfo.ScriptID,
		ScriptTitle:     scriptInfo.ScriptTitle,
		ScriptVersionID: session.ScriptVersionID,
		ResultID:        result.ID,
		ResultCode:      result.ResultCode,
		WinnerTeam:      winner,
		Summary:         summary,
		MyPlayerID:      player.ID,
		MyRole:          myRole,
		Players:         playerViews,
		StartedAt:       session.StartedAt.UTC().Format(timeLayout),
		FinishedAt:      finishedAt(session),
		SettledAt:       result.SettledAt.UTC().Format(timeLayout),
		DurationSeconds: durationSeconds(session.StartedAt, session.EndedAt),
		Outcome:         outcome(session.Status, factionOf(roleByPlayer[player.ID]), winner),
	}, nil
}

// stats aggregates completed games only; aborted games are excluded from
// win/loss/draw because the engine does not produce a winner for them.
func (s *Service) stats(ctx context.Context, userID sql.NullString) (Stats, error) {
	rows, err := s.repo.SummarizeGameHistoryByUser(ctx, userID)
	if err != nil {
		return Stats{}, dependencyError()
	}
	var completed int64
	var stats Stats
	for _, row := range rows {
		completed += row.GameCount
		switch outcome("completed", row.MyFaction.String, teamFromJSON(row.WinnerTeam)) {
		case outcomeWin:
			stats.Wins += row.GameCount
		case outcomeLoss:
			stats.Losses += row.GameCount
		case outcomeDraw:
			stats.Draws += row.GameCount
		default:
			// Missing faction or winner team cannot be scored reliably.
		}
	}
	stats.CompletedGames = completed
	return stats, nil
}

// roleIdentity decrypts a role only when display is allowed: the caller's own
// role is always visible; other roles must have been revealed at settlement.
func (s *Service) roleIdentity(ctx context.Context, role sqlc.GameRole, isOwn bool) (*RoleIdentity, error) {
	if !isOwn && role.AssignmentStatus != "revealed" {
		return nil, nil
	}
	payload, err := s.repo.GetSecretPayload(ctx, role.SecretPayloadID)
	if err != nil {
		return nil, err
	}
	plaintext, err := s.cipher.Open(secret.Sealed{
		KeyID:       payload.KeyID,
		Nonce:       payload.Nonce,
		Ciphertext:  payload.Ciphertext,
		ContentHash: payload.ContentHash,
	}, "game:"+role.GameSessionID+":role:"+role.ID)
	if err != nil {
		return nil, err
	}
	var value struct {
		CharacterID string `json:"character_id"`
		DisplayName string `json:"display_name"`
	}
	if err := json.Unmarshal(plaintext, &value); err != nil {
		return nil, err
	}
	return &RoleIdentity{
		CharacterID: value.CharacterID,
		RoleName:    value.DisplayName,
		FactionKey:  role.FactionKey,
	}, nil
}

func listItem(row sqlc.ListGameHistoryByUserRow) ListItem {
	var winner string
	var winnerRaw map[string]any
	if len(row.WinnerTeamJson) > 0 {
		_ = json.Unmarshal(row.WinnerTeamJson, &winnerRaw)
		winner, _ = winnerRaw["team"].(string)
	}
	finished := finishedAtTime(row.SettledAt, row.EndedAt)
	return ListItem{
		GameID:          row.GameID,
		RoomID:          row.RoomID,
		GameType:        row.GameType,
		GameStatus:      row.GameStatus,
		ScriptID:        row.ScriptID,
		ScriptTitle:     row.ScriptTitle,
		ScriptVersionID: row.ScriptVersionID,
		ResultCode:      row.ResultCode,
		WinnerTeam:      winner,
		MyFaction:       nullableString(row.MyFaction),
		MyTeam:          nullableString(row.MyTeam),
		Outcome:         outcome(row.GameStatus, row.MyFaction.String, winner),
		PlayerCount:     int(row.PlayerCount),
		StartedAt:       row.StartedAt.UTC().Format(timeLayout),
		FinishedAt:      finished.UTC().Format(timeLayout),
		DurationSeconds: durationSeconds(row.StartedAt, row.EndedAt),
	}
}

// outcome maps the existing murder engine result to win/loss/draw/unknown.
// The engine settles completed games as winner_team "innocents" (civilian
// side) or "culprit"; "none" only appears for aborted games. No new
// settlement rule is introduced here.
func outcome(gameStatus string, faction string, winnerTeam string) string {
	if gameStatus != "completed" {
		return outcomeUnknown
	}
	switch winnerTeam {
	case "", "none":
		return outcomeDraw
	case "innocents":
		if faction == "civilian" || faction == "innocents" {
			return outcomeWin
		}
		return outcomeLoss
	case "culprit":
		if faction == "culprit" {
			return outcomeWin
		}
		return outcomeLoss
	default:
		if winnerTeam == faction {
			return outcomeWin
		}
		return outcomeUnknown
	}
}

func teamFromJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	team, _ := value["team"].(string)
	return team
}

// nullableString converts a nullable database string into an API-safe pointer.
func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	copied := value.String
	return &copied
}

func factionOf(role sqlc.GameRole) string {
	return role.FactionKey
}

func finishedAt(session sqlc.GameSession) string {
	return finishedAtTime(session.UpdatedAt, session.EndedAt).UTC().Format(timeLayout)
}

func finishedAtTime(settled time.Time, ended sql.NullTime) time.Time {
	if ended.Valid && !ended.Time.IsZero() {
		return ended.Time
	}
	return settled
}

func durationSeconds(started time.Time, ended sql.NullTime) *int64 {
	if !ended.Valid || ended.Time.IsZero() || ended.Time.Before(started) {
		return nil
	}
	seconds := int64(ended.Time.Sub(started).Seconds())
	return &seconds
}

// ParsePagination validates page/page_size query parameters.
func ParsePagination(rawPage, rawPageSize string) (int, int, error) {
	page, pageSize := 1, defaultPageSize
	var err error
	if rawPage != "" {
		page, err = strconv.Atoi(rawPage)
		if err != nil || page < 1 {
			return 0, 0, validationError("page must be a positive integer")
		}
	}
	if rawPageSize != "" {
		pageSize, err = strconv.Atoi(rawPageSize)
		if err != nil || pageSize < 1 {
			return 0, 0, validationError("page_size must be a positive integer")
		}
		if pageSize > maxPageSize {
			return 0, 0, validationError("page_size must not exceed 50")
		}
	}
	return page, pageSize, nil
}

func validationError(message string) error {
	return apperror.New("VALIDATION_ERROR", message, false, nil)
}

func dependencyError() error {
	return apperror.New(
		"DEPENDENCY_ERROR",
		"The history dependency is temporarily unavailable.",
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
