package realtime

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	platformredis "github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
)

const ticketKeyNamespace = "realtime:ticket"

type TicketClaims struct {
	UserID    string    `json:"user_id"`
	RoomID    string    `json:"room_id"`
	GameID    string    `json:"game_id,omitempty"`
	AIJobID   string    `json:"ai_job_id,omitempty"`
	AIRunID   string    `json:"ai_run_id,omitempty"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// TicketStore issues short-lived one-time WebSocket tickets. Redis stores only
// the SHA-256 key and claims, never the bearer token itself.
type TicketStore struct {
	ids      id.Generator
	now      func() time.Time
	ttl      time.Duration
	consume  func(context.Context, string, any) error
	set      func(context.Context, string, any, time.Duration) error
	newToken func() (string, error)
}

func NewTicketStore(client *platformredis.Client) *TicketStore {
	if client == nil {
		return &TicketStore{}
	}
	return &TicketStore{
		ids:      id.ULIDGenerator{},
		now:      time.Now,
		ttl:      30 * time.Second,
		consume:  client.ConsumeJSON,
		set:      client.SetJSON,
		newToken: randomTicketToken,
	}
}

func randomTicketToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", apperror.New("INTERNAL_ERROR", "Ticket generation failed.", true, nil)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func ticketRedisKey(token string) (string, error) {
	if len(token) < 32 {
		return "", apperror.New("VALIDATION_ERROR", "Ticket token is invalid.", false, nil)
	}
	sum := sha256.Sum256([]byte(token))
	return ticketKeyNamespace + ":" + hex.EncodeToString(sum[:]), nil
}

func (s *TicketStore) Issue(ctx context.Context, claims TicketClaims) (string, error) {
	if s == nil || s.set == nil {
		return "", dependencyError("Ticket store is unavailable.")
	}
	if claims.UserID == "" || id.Validate(claims.UserID) != nil {
		return "", apperror.New("VALIDATION_ERROR", "Ticket user_id must be a valid ULID.", false, nil)
	}
	if claims.RoomID == "" || id.Validate(claims.RoomID) != nil {
		return "", apperror.New("VALIDATION_ERROR", "Ticket room_id must be a valid ULID.", false, nil)
	}
	if claims.AIJobID != "" && id.Validate(claims.AIJobID) != nil {
		return "", apperror.New("VALIDATION_ERROR", "Ticket ai_job_id must be a valid ULID.", false, nil)
	}
	if claims.AIRunID != "" && id.Validate(claims.AIRunID) != nil {
		return "", apperror.New("VALIDATION_ERROR", "Ticket ai_run_id must be a valid ULID.", false, nil)
	}
	if claims.GameID != "" && id.Validate(claims.GameID) != nil {
		return "", apperror.New("VALIDATION_ERROR", "Ticket game_id must be a valid ULID.", false, nil)
	}

	now := s.now().UTC()
	if claims.IssuedAt.IsZero() {
		claims.IssuedAt = now
	}
	if claims.ExpiresAt.IsZero() {
		claims.ExpiresAt = now.Add(s.ttl)
	}
	if !claims.IssuedAt.Before(claims.ExpiresAt) {
		return "", apperror.New("VALIDATION_ERROR", "Ticket expiry must be after issuance.", false, nil)
	}

	token, err := s.newToken()
	if err != nil {
		return "", err
	}
	key, err := ticketRedisKey(token)
	if err != nil {
		return "", err
	}
	if err := s.set(ctx, key, claims, time.Until(claims.ExpiresAt)); err != nil {
		return "", err
	}
	return token, nil
}

func (s *TicketStore) Consume(ctx context.Context, token string) (TicketClaims, error) {
	if s == nil || s.consume == nil {
		return TicketClaims{}, dependencyError("Ticket store is unavailable.")
	}
	key, err := ticketRedisKey(token)
	if err != nil {
		return TicketClaims{}, apperror.New("TICKET_INVALID", "The realtime ticket is invalid.", false, nil)
	}
	var claims TicketClaims
	if err := s.consume(ctx, key, &claims); err != nil {
		if errors.Is(err, platformredis.ErrNotFound) {
			return TicketClaims{}, apperror.New("TICKET_INVALID", "The realtime ticket is missing, expired, or already used.", false, nil)
		}
		return TicketClaims{}, err
	}
	if claims.UserID == "" || claims.RoomID == "" || claims.ExpiresAt.IsZero() || !s.now().Before(claims.ExpiresAt) {
		return TicketClaims{}, apperror.New("TICKET_INVALID", "The realtime ticket is invalid.", false, nil)
	}
	return claims, nil
}
