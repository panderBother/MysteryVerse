package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/game/ports"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

const (
	outboxAggregateType = "game"
	outboxEventType     = "game_event_dispatch"
	outboxMaxAttempts   = 5
	outboxRetryDelay    = 5 * time.Second
)

// RealtimePublisher receives one viewer-projected event at a time. The Game
// Runtime never passes raw private events to a shared channel.
type RealtimePublisher interface {
	PublishGameEventForViewer(ctx context.Context, viewerUserID string, event EventView) error
}

type gameEventOutboxPayload struct {
	EventID string `json:"event_id"`
	Seq     uint64 `json:"seq"`
}

// SetRealtimePublisher is called by process wiring. A nil publisher leaves
// jobs pending in MySQL so they can be compensated later.
func (s *Service) SetRealtimePublisher(publisher RealtimePublisher) {
	s.publisher = publisher
}

func (s *Service) enqueueOutboxEvent(
	ctx context.Context,
	repo storage.Repository,
	gameID string,
	eventID string,
	seq uint64,
	now time.Time,
) error {
	payload, err := json.Marshal(gameEventOutboxPayload{EventID: eventID, Seq: seq})
	if err != nil {
		return internalError()
	}
	return mapGameStorageError(repo.CreateOutboxEvent(ctx, sqlc.CreateOutboxEventParams{
		ID:            s.ids.New(),
		AggregateType: outboxAggregateType,
		AggregateID:   gameID,
		EventType:     outboxEventType,
		DedupeKey:     "game-event:" + gameID + ":" + strconv.FormatUint(seq, 10),
		PayloadJson:   payload,
		AvailableAt:   now.UTC(),
	}))
}

// DispatchPendingRealtimeOutbox is the worker compensation entry point.
func (s *Service) DispatchPendingRealtimeOutbox(ctx context.Context) error {
	if s.publisher == nil {
		return nil
	}
	gameIDs, err := s.repo.ListPendingOutboxAggregates(ctx, sqlc.ListPendingOutboxAggregatesParams{
		AggregateType: outboxAggregateType,
		AvailableAt:   s.now().UTC(),
		Limit:         100,
	})
	if err != nil {
		return mapGameStorageError(err)
	}
	for _, gameID := range gameIDs {
		if err := s.DispatchGameOutbox(ctx, gameID); err != nil {
			return err
		}
	}
	return nil
}

// DispatchOutboxEvent implements the generic outbox worker contract for the
// game aggregate. It reuses the same authorized viewer projection as direct
// fanout; Redis only receives viewer-projected envelopes.
func (s *Service) DispatchOutboxEvent(
	ctx context.Context,
	job sqlc.OutboxEvent,
) error {
	if job.AggregateType != outboxAggregateType || job.EventType != outboxEventType {
		return fmt.Errorf("unsupported outbox aggregate/event type")
	}
	if s.publisher == nil {
		return fmt.Errorf("realtime publisher is not configured")
	}
	var payload gameEventOutboxPayload
	if err := json.Unmarshal(job.PayloadJson, &payload); err != nil ||
		payload.EventID == "" || payload.Seq == 0 {
		return fmt.Errorf("invalid game outbox payload")
	}
	viewers, err := s.repo.ListActiveGameViewerIDs(ctx, job.AggregateID)
	if err != nil {
		return mapGameStorageError(err)
	}
	return s.publishOutboxToViewers(ctx, job.AggregateID, payload, viewers)
}

// DispatchGameOutbox projects each pending authoritative event for each active
// viewer and sends it to that viewer's directed Redis channel. Delivery is
// at-least-once; clients deduplicate by event_id and recover from snapshots.
func (s *Service) DispatchGameOutbox(ctx context.Context, gameID string) error {
	if s.publisher == nil {
		return nil
	}
	events, err := s.repo.ListPendingOutboxByAggregate(ctx, sqlc.ListPendingOutboxByAggregateParams{
		AggregateType: outboxAggregateType,
		AggregateID:   gameID,
		AvailableAt:   s.now().UTC(),
		Limit:         200,
	})
	if err != nil {
		return mapGameStorageError(err)
	}
	viewers, err := s.repo.ListActiveGameViewerIDs(ctx, gameID)
	if err != nil {
		return mapGameStorageError(err)
	}
	for _, job := range events {
		var payload gameEventOutboxPayload
		if err := json.Unmarshal(job.PayloadJson, &payload); err != nil ||
			payload.EventID == "" || payload.Seq == 0 {
			if markErr := s.failOutboxEvent(ctx, job.ID); markErr != nil {
				return markErr
			}
			continue
		}
		if err := s.publishOutboxToViewers(ctx, gameID, payload, viewers); err != nil {
			if markErr := s.failOutboxEvent(ctx, job.ID); markErr != nil {
				return markErr
			}
			return err
		}
		if err := s.markOutboxPublished(ctx, job.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) publishOutboxToViewers(
	ctx context.Context,
	gameID string,
	job gameEventOutboxPayload,
	viewers []sql.NullString,
) error {
	for _, viewer := range viewers {
		viewerID := viewer.String
		if viewerID == "" {
			continue
		}
		page, err := s.Events(ctx, viewerID, gameID, job.Seq-1, 1)
		if err != nil {
			return err
		}
		for _, event := range page.Events {
			if event.EventID != job.EventID || event.Seq != job.Seq {
				continue
			}
			if err := s.publisher.PublishGameEventForViewer(ctx, viewerID, event); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) markOutboxPublished(ctx context.Context, id string) error {
	return mapGameStorageError(s.repo.MarkOutboxPublished(ctx, sqlc.MarkOutboxPublishedParams{
		PublishedAt: sql.NullTime{Time: s.now().UTC(), Valid: true},
		ID:          id,
	}))
}

func (s *Service) failOutboxEvent(ctx context.Context, id string) error {
	return mapGameStorageError(s.repo.MarkOutboxFailure(ctx, sqlc.MarkOutboxFailureParams{
		Attempts:    outboxMaxAttempts,
		AvailableAt: s.now().UTC().Add(outboxRetryDelay),
		ID:          id,
	}))
}

// publishAfterCommit never fails the authoritative operation. Redis is
// non-authoritative; failed work remains in the MySQL outbox for the worker.
func (s *Service) publishAfterCommit(ctx context.Context, gameID string) {
	_ = s.DispatchGameOutbox(ctx, gameID)
}

// publishRoomEvents sends committed room events produced by the Game Runtime
// room state transitions. Fanout is best-effort; REST remains compensation.
func (s *Service) publishRoomEvents(ctx context.Context, events ...ports.RoomEventView) {
	if s == nil || s.roomEventPublisher == nil {
		return
	}
	for _, event := range events {
		_ = s.roomEventPublisher.PublishRoomEvent(ctx, event)
	}
}
