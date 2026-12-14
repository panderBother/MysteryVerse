package outbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
	"log/slog"
	"time"
)

// Handler dispatches one already-leased MySQL outbox row. Handlers must only
// publish committed data and must be idempotent: a worker crash after publish
// but before success accounting can repeat delivery.
type Handler interface {
	DispatchOutboxEvent(ctx context.Context, event sqlc.OutboxEvent) error
}

// HandlerFunc adapts a function to Handler.
type HandlerFunc func(ctx context.Context, event sqlc.OutboxEvent) error

// DispatchOutboxEvent implements Handler.
func (fn HandlerFunc) DispatchOutboxEvent(ctx context.Context, event sqlc.OutboxEvent) error {
	return fn(ctx, event)
}

// Metrics receives coarse lifecycle counters. It deliberately does not carry
// payload contents; private game data must not enter logs or metrics labels.
type Metrics interface {
	Dispatched(aggregateType string)
	Retried(aggregateType string)
	DeadLettered(aggregateType string)
	UnknownAggregate(aggregateType string)
}

// NopMetrics is the default no-op implementation.
type NopMetrics struct{}

func (NopMetrics) Dispatched(string)       {}
func (NopMetrics) Retried(string)          {}
func (NopMetrics) DeadLettered(string)     {}
func (NopMetrics) UnknownAggregate(string) {}

type Option func(*Worker)

// WithMetrics injects lifecycle counters.
func WithMetrics(metrics Metrics) Option {
	return func(w *Worker) {
		if metrics != nil {
			w.metrics = metrics
		}
	}
}

// WithLogger injects a structured logger.
func WithLogger(logger *slog.Logger) Option {
	return func(w *Worker) {
		if logger != nil {
			w.logger = logger
		}
	}
}

// WithBatchSize limits events claimed in one run.
func WithBatchSize(size int) Option {
	return func(w *Worker) {
		if size > 0 {
			w.batchSize = size
		}
	}
}

// WithLeaseDuration controls how long a claimed event is unavailable to peers.
func WithLeaseDuration(duration time.Duration) Option {
	return func(w *Worker) {
		if duration > 0 {
			w.leaseDuration = duration
		}
	}
}

// WithRetryPolicy configures bounded exponential backoff and the dead-letter
// attempt threshold.
func WithRetryPolicy(baseDelay time.Duration, maxDelay time.Duration, maxAttempts uint32) Option {
	return func(w *Worker) {
		if baseDelay > 0 {
			w.retryBaseDelay = baseDelay
		}
		if maxDelay < baseDelay {
			maxDelay = baseDelay
		}
		w.retryMaxDelay = maxDelay
		if maxAttempts > 0 {
			w.maxAttempts = maxAttempts
		}
	}
}

// WithNow overrides the clock in tests.
func WithNow(now func() time.Time) Option {
	return func(w *Worker) {
		if now != nil {
			w.now = now
		}
	}
}

// Worker is a generic MySQL outbox compensator. MySQL remains the authority;
// Redis and any external delivery are best-effort at-least-once consumers.
type Worker struct {
	repo           storage.Repository
	handlers       map[string]Handler
	metrics        Metrics
	logger         *slog.Logger
	batchSize      int
	leaseDuration  time.Duration
	retryBaseDelay time.Duration
	retryMaxDelay  time.Duration
	maxAttempts    uint32
	now            func() time.Time
}

// NewWorker constructs a worker. Aggregate types without a handler are left
// untouched so future producers do not get silently dead-lettered.
func NewWorker(repo storage.Repository, handlers map[string]Handler, options ...Option) *Worker {
	w := &Worker{
		repo:           repo,
		handlers:       handlers,
		metrics:        NopMetrics{},
		logger:         slog.Default(),
		batchSize:      100,
		leaseDuration:  30 * time.Second,
		retryBaseDelay: 5 * time.Second,
		retryMaxDelay:  2 * time.Minute,
		maxAttempts:    5,
		now:            time.Now,
	}
	for _, option := range options {
		if option != nil {
			option(w)
		}
	}
	return w
}

// RunResult describes one worker tick.
type RunResult struct {
	Claimed      int
	Dispatched   int
	Retried      int
	DeadLettered int
	Unknown      int
}

// RunOnce leases due rows with FOR UPDATE SKIP LOCKED, dispatches them after
// commit, and records success, retry or dead-letter outside the lease tx.
func (w *Worker) RunOnce(ctx context.Context) (RunResult, error) {
	if w == nil || w.repo == nil {
		return RunResult{}, errors.New("outbox worker repository is required")
	}
	now := w.now().UTC()
	var events []sqlc.OutboxEvent
	unknownCount := 0
	if err := w.repo.WithTransaction(ctx, func(ctx context.Context, tx storage.Repository) error {
		claimed, err := tx.LeaseDueOutboxEvents(ctx, sqlc.LeaseDueOutboxEventsParams{
			AvailableAt: now,
			LockedUntil: sql.NullTime{Time: now, Valid: true},
			Limit:       int32(w.batchSize),
		})
		if err != nil {
			return err
		}
		events = make([]sqlc.OutboxEvent, 0, len(claimed))
		for _, event := range claimed {
			if _, ok := w.handlers[event.AggregateType]; !ok {
				unknownCount++
				continue
			}
			if err := tx.MarkOutboxLeased(ctx, sqlc.MarkOutboxLeasedParams{
				LockedBy:    sql.NullString{String: fmt.Sprintf("outbox-worker:%s", event.ID), Valid: true},
				LockedUntil: sql.NullTime{Time: now.Add(w.leaseDuration), Valid: true},
				ID:          event.ID,
			}); err != nil {
				return fmt.Errorf("lease outbox event %s: %w", event.ID, err)
			}
			event.Attempts++
			event.LockedBy = sql.NullString{String: fmt.Sprintf("outbox-worker:%s", event.ID), Valid: true}
			event.LockedUntil = sql.NullTime{Time: now.Add(w.leaseDuration), Valid: true}
			events = append(events, event)
		}
		return nil
	}); err != nil {
		return RunResult{}, err
	}

	result := RunResult{Claimed: len(events), Unknown: unknownCount}
	for _, event := range events {
		if err := w.dispatch(ctx, event, &result); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (w *Worker) dispatch(ctx context.Context, event sqlc.OutboxEvent, result *RunResult) error {
	handler, ok := w.handlers[event.AggregateType]
	if !ok {
		w.metrics.UnknownAggregate(event.AggregateType)
		return nil
	}
	now := w.now().UTC()
	if err := handler.DispatchOutboxEvent(ctx, event); err != nil {
		delay := w.retryBaseDelay << min(uint(event.Attempts-1), 8)
		if delay > w.retryMaxDelay {
			delay = w.retryMaxDelay
		}
		deadLettered := event.Attempts >= w.maxAttempts
		if err := w.repo.MarkOutboxRetryWithLease(ctx, sqlc.MarkOutboxRetryWithLeaseParams{
			Attempts:    w.maxAttempts,
			AvailableAt: now.Add(delay),
			ID:          event.ID,
			LockedBy:    event.LockedBy,
			LockedUntil: sql.NullTime{Time: now, Valid: true},
		}); err != nil {
			return fmt.Errorf("record outbox retry %s: %w", event.ID, err)
		}
		if deadLettered {
			result.DeadLettered++
			w.metrics.DeadLettered(event.AggregateType)
			w.logger.Warn("outbox event dead-lettered",
				"aggregate_type", event.AggregateType,
				"aggregate_id", event.AggregateID,
				"event_type", event.EventType,
				"attempts", event.Attempts,
			)
		} else {
			result.Retried++
			w.metrics.Retried(event.AggregateType)
		}
		return nil
	}
	if err := w.repo.MarkOutboxPublishedWithLease(ctx, sqlc.MarkOutboxPublishedWithLeaseParams{
		PublishedAt: sql.NullTime{Time: now, Valid: true},
		ID:          event.ID,
		LockedBy:    event.LockedBy,
		LockedUntil: sql.NullTime{Time: now, Valid: true},
	}); err != nil {
		return fmt.Errorf("record outbox publication %s: %w", event.ID, err)
	}
	result.Dispatched++
	w.metrics.Dispatched(event.AggregateType)
	return nil
}
