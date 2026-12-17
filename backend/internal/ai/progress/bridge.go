// Package progress bridges the internal AI Agent Run lifecycle to the
// already-authorized realtime AI progress stream. Go remains the publisher;
// progress is non-authoritative, viewer-directed and never replayed.
package progress

import (
	"context"
	"errors"

	"github.com/mysteryverse/mysteryverse/backend/internal/ai/client"
	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/realtime"
)

// AgentRunner is the minimal transport used to execute an AI Agent Run.
type AgentRunner interface {
	Run(context.Context, contracts.AgentRequest, string) (contracts.AgentResponse, error)
}

// ProgressPublisher receives viewer-projected progress. The realtime package
// performs the final authorization-sensitive validation before Redis fanout.
type ProgressPublisher interface {
	PublishAIProgressForViewer(
		context.Context,
		string,
		string,
		uint64,
		contracts.AIProgressEventPayload,
	) error
}

// Compile-time guards keep this bridge compatible with the production client
// and Redis fanout without coupling application code to either concrete type.
var (
	_ AgentRunner       = (*client.Client)(nil)
	_ ProgressPublisher = (*realtime.RedisFanout)(nil)
)

// Input identifies one authorized generation job and the viewer allowlist for
// its progress stream. Viewers are owned by the calling Go application layer;
// this package never derives authorization from client input.
type Input struct {
	JobID          string
	ViewerUserIDs  []string
	Request        contracts.AgentRequest
	IdempotencyKey string
}

// Option adjusts non-authoritative progress behavior.
type Option func(*Bridge)

// WithPublishErrorHandler observes best-effort fanout failures. A progress
// error must never turn into a business write failure or AI transport failure.
func WithPublishErrorHandler(handler func(error)) Option {
	return func(b *Bridge) {
		if handler != nil {
			b.publishErrorHandler = handler
		}
	}
}

// Bridge wraps an AI Agent Run and emits safe lifecycle progress before and
// after the call. It does not expose prompts, raw provider output or secrets.
type Bridge struct {
	runner              AgentRunner
	publisher           ProgressPublisher
	publishErrorHandler func(error)
}

// New creates a progress bridge. Both dependencies are required.
func New(runner AgentRunner, publisher ProgressPublisher, options ...Option) *Bridge {
	bridge := &Bridge{
		runner:    runner,
		publisher: publisher,
	}
	for _, option := range options {
		if option != nil {
			option(bridge)
		}
	}
	return bridge
}

// Run executes one Agent Run and publishes queued, running and terminal
// progress events. Publishing is best-effort: Redis failures are observed but
// never alter the authoritative AI response or business transaction result.
func (b *Bridge) Run(
	ctx context.Context,
	input Input,
) (contracts.AgentResponse, error) {
	if b == nil || b.runner == nil || b.publisher == nil {
		return contracts.AgentResponse{}, errors.New("AI progress bridge is not initialized")
	}
	if err := validateInput(input); err != nil {
		return contracts.AgentResponse{}, err
	}

	seq := uint64(1)
	b.publishStatus(ctx, input, seq, contracts.AIProgressStatusQueued, 10)
	seq++
	b.publishStatus(ctx, input, seq, contracts.AIProgressStatusRunning, 20)

	response, runErr := b.runner.Run(ctx, input.Request, input.IdempotencyKey)
	seq++
	b.publishStatus(ctx, input, seq, statusForRun(ctx, response, runErr), 100)
	return response, runErr
}

func (b *Bridge) publishStatus(
	ctx context.Context,
	input Input,
	seq uint64,
	status contracts.AIProgressStatus,
	percent int,
) {
	payload := contracts.AIProgressEventPayload{
		Status:          status,
		ProgressPercent: percent,
	}
	for _, viewerUserID := range input.ViewerUserIDs {
		if err := b.publisher.PublishAIProgressForViewer(
			ctx,
			viewerUserID,
			input.JobID,
			seq,
			payload,
		); err != nil {
			b.handlePublishError(err)
		}
	}
}

func (b *Bridge) handlePublishError(err error) {
	if err == nil || b.publishErrorHandler == nil {
		return
	}
	b.publishErrorHandler(err)
}

func statusForRun(
	ctx context.Context,
	response contracts.AgentResponse,
	runErr error,
) contracts.AIProgressStatus {
	// A transport/validation failure must never be mislabeled as completed,
	// even when a malformed response carries a success marker.
	if runErr != nil {
		if errors.Is(runErr, context.Canceled) {
			return contracts.AIProgressStatusCancelled
		}
		return contracts.AIProgressStatusFailed
	}
	if response.Status != nil {
		switch *response.Status {
		case contracts.AgentExecutionStatusSucceeded:
			return contracts.AIProgressStatusCompleted
		case contracts.AgentExecutionStatusCancelled:
			return contracts.AIProgressStatusCancelled
		case contracts.AgentExecutionStatusFailed,
			contracts.AgentExecutionStatusTimeout:
			return contracts.AIProgressStatusFailed
		}
	}
	return contracts.AIProgressStatusFailed
}

func validateInput(input Input) error {
	if id.Validate(input.JobID) != nil {
		return errors.New("AI progress job ID must be a valid ULID")
	}
	if len(input.ViewerUserIDs) == 0 {
		return errors.New("AI progress requires at least one authorized viewer")
	}
	seen := make(map[string]struct{}, len(input.ViewerUserIDs))
	for _, viewerUserID := range input.ViewerUserIDs {
		if id.Validate(viewerUserID) != nil {
			return errors.New("AI progress viewer ID must be a valid ULID")
		}
		if _, exists := seen[viewerUserID]; exists {
			return errors.New("AI progress viewer IDs must be unique")
		}
		seen[viewerUserID] = struct{}{}
	}
	if input.IdempotencyKey == "" {
		return errors.New("AI progress idempotency key is required")
	}
	return nil
}
