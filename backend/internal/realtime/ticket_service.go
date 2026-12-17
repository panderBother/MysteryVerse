package realtime

import (
	"context"
	"strings"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
)

const ProtocolVersion = "mvws.v1"

type AIStreamAuthorizer interface {
	AuthorizeAIJob(ctx context.Context, userID, roomID, jobID string) error
	AuthorizeAIStream(ctx context.Context, userID, roomID, gameID, runID string) error
}

type RoomTicketSource interface {
	Projection(ctx context.Context, actorUserID string, roomID string) (room.Projection, error)
}

type TicketService struct {
	ai        AIStreamAuthorizer
	rooms     RoomTicketSource
	games     GameSource
	gameRooms GameRoomSource
	store     *TicketStore
	limiter   ratelimit.Limiter
	ids       id.Generator
	now       func() time.Time
	newConnID func() string
	wsURL     string
}

type TicketIssueInput struct {
	RoomID          string `json:"room_id"`
	GameID          string `json:"game_id,omitempty"`
	AIJobID         string `json:"ai_job_id,omitempty"`
	AIRunID         string `json:"ai_run_id,omitempty"`
	LastRoomSeq     uint64 `json:"last_room_seq"`
	LastGameSeq     uint64 `json:"last_game_seq"`
	ProtocolVersion string `json:"protocol_version"`
}

type TicketIssueResult struct {
	Ticket           string    `json:"ticket"`
	WsURL            string    `json:"ws_url"`
	ExpiresAt        time.Time `json:"expires_at"`
	ConnectionIDHint string    `json:"connection_id_hint"`
}

func NewTicketService(
	rooms RoomTicketSource,
	games GameSource,
	gameRooms GameRoomSource,
	store *TicketStore,
	limiter ratelimit.Limiter,
	wsURL string,
) *TicketService {
	return &TicketService{
		rooms:     rooms,
		games:     games,
		gameRooms: gameRooms,
		store:     store,
		limiter:   limiter,
		ids:       id.ULIDGenerator{},
		now:       time.Now,
		newConnID: id.ULIDGenerator{}.New,
		wsURL:     strings.TrimRight(wsURL, "/"),
	}
}

// WithAIAuthorizer wires the trusted source that proves a user owns an AI
// generation job or is an authorized viewer of a game AI run.
func (s *TicketService) WithAIAuthorizer(authorizer AIStreamAuthorizer) *TicketService {
	if s != nil {
		s.ai = authorizer
	}
	return s
}

func (s *TicketService) Issue(ctx context.Context, userID string, input TicketIssueInput) (TicketIssueResult, error) {
	if s == nil || s.rooms == nil || s.games == nil || s.gameRooms == nil || s.store == nil {
		return TicketIssueResult{}, dependencyError("Realtime ticket service is unavailable.")
	}
	if input.ProtocolVersion != ProtocolVersion {
		return TicketIssueResult{}, apperror.New("PROTOCOL_UNSUPPORTED", "The realtime protocol version is unsupported.", false, nil)
	}
	if input.RoomID == "" || id.Validate(input.RoomID) != nil {
		return TicketIssueResult{}, apperror.New("VALIDATION_ERROR", "room_id must be a valid ULID.", false, nil)
	}
	if input.GameID != "" && id.Validate(input.GameID) != nil {
		return TicketIssueResult{}, apperror.New("VALIDATION_ERROR", "game_id must be a valid ULID.", false, nil)
	}
	if input.AIJobID != "" && id.Validate(input.AIJobID) != nil {
		return TicketIssueResult{}, apperror.New("VALIDATION_ERROR", "ai_job_id must be a valid ULID.", false, nil)
	}
	if input.AIRunID != "" && id.Validate(input.AIRunID) != nil {
		return TicketIssueResult{}, apperror.New("VALIDATION_ERROR", "ai_run_id must be a valid ULID.", false, nil)
	}
	if input.AIJobID != "" && (input.AIRunID != "" || input.GameID != "") {
		return TicketIssueResult{}, apperror.New("VALIDATION_ERROR", "AI progress tickets cannot include a game or stream run.", false, nil)
	}
	if err := s.allowTicket(ctx, userID); err != nil {
		return TicketIssueResult{}, err
	}

	projection, err := s.rooms.Projection(ctx, userID, input.RoomID)
	if err != nil {
		return TicketIssueResult{}, err
	}
	if projection.Room.ID != input.RoomID {
		return TicketIssueResult{}, apperror.New("ROOM_NOT_FOUND", "The room does not exist or is not visible.", false, nil)
	}
	if projection.Room.Status == "closed" || projection.Room.Status == "cancelled" || projection.Room.Status == "aborted" {
		return TicketIssueResult{}, apperror.New("ROOM_CLOSED", "The room is closed or expired.", false, nil)
	}
	if !hasActiveMember(projection.Members, userID) {
		return TicketIssueResult{}, apperror.New("NOT_ROOM_MEMBER", "The user is not an active room member.", false, nil)
	}

	claims := TicketClaims{
		UserID:   userID,
		RoomID:   input.RoomID,
		IssuedAt: s.now().UTC(),
	}
	if input.GameID != "" {
		actualRoomID, err := s.gameRooms.GameRoomID(ctx, input.GameID)
		if err != nil {
			return TicketIssueResult{}, err
		}
		if actualRoomID != input.RoomID {
			return TicketIssueResult{}, apperror.New("GAME_NOT_FOUND", "The game does not exist in this room.", false, nil)
		}
		gameProjection, err := s.games.Projection(ctx, userID, input.GameID)
		if err != nil {
			return TicketIssueResult{}, err
		}
		if gameProjection.GameID != input.GameID {
			return TicketIssueResult{}, apperror.New("GAME_NOT_FOUND", "The game does not exist.", false, nil)
		}
		claims.GameID = input.GameID
	}
	if input.AIJobID != "" {
		if s.ai == nil {
			return TicketIssueResult{}, apperror.New("DEPENDENCY_ERROR", "AI authorization is unavailable.", true, nil)
		}
		if err := s.ai.AuthorizeAIJob(ctx, userID, input.RoomID, input.AIJobID); err != nil {
			return TicketIssueResult{}, err
		}
		claims.AIJobID = input.AIJobID
	}
	if input.AIRunID != "" {
		if input.GameID == "" {
			return TicketIssueResult{}, apperror.New("VALIDATION_ERROR", "ai_run_id requires game_id.", false, nil)
		}
		if s.ai == nil {
			return TicketIssueResult{}, apperror.New("DEPENDENCY_ERROR", "AI authorization is unavailable.", true, nil)
		}
		if err := s.ai.AuthorizeAIStream(ctx, userID, input.RoomID, input.GameID, input.AIRunID); err != nil {
			return TicketIssueResult{}, err
		}
		claims.AIRunID = input.AIRunID
	}
	claims.ExpiresAt = claims.IssuedAt.Add(s.store.ttl)

	token, err := s.store.Issue(ctx, claims)
	if err != nil {
		return TicketIssueResult{}, err
	}
	return TicketIssueResult{
		Ticket:           token,
		WsURL:            s.wsURL,
		ExpiresAt:        claims.ExpiresAt,
		ConnectionIDHint: s.newConnID(),
	}, nil
}

func (s *TicketService) allowTicket(ctx context.Context, userID string) error {
	if s.limiter == nil {
		return nil
	}
	decision, err := s.limiter.Allow(
		ctx,
		"realtime-ticket:"+userID,
		30,
		time.Minute,
	)
	if err != nil {
		return apperror.New("DEPENDENCY_ERROR", "The realtime ticket limiter failed.", true, nil)
	}
	if !decision.Allowed {
		return apperror.New("RATE_LIMITED", "Too many realtime ticket requests.", true, nil)
	}
	return nil
}

func hasActiveMember(members []room.MemberView, userID string) bool {
	for _, member := range members {
		if member.UserID != userID {
			continue
		}
		return member.MemberStatus == "joined" || member.MemberStatus == "ready"
	}
	return false
}
