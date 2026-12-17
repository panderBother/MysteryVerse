// Package ai provides the minimal Go-side Agent Run application service.
// Go remains the sole authorizer and publisher; the Python runtime stays
// non-authoritative. Run ownership is process-local and is not production
// durable state.
package ai

import (
	"context"
	"errors"
	"sync"

	aiclient "github.com/mysteryverse/mysteryverse/backend/internal/ai/client"
	"github.com/mysteryverse/mysteryverse/backend/internal/ai/progress"
	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

// GameAccessSource verifies that a user is an active game player and returns
// the room ID plus viewer projection fields needed to scope the run.
type GameAccessSource interface {
	Projection(ctx context.Context, actorUserID string, gameID string) (GameAccessProjection, error)
}

// GameAccessProjection is the minimal projection the AI service needs. It is
// satisfied by game runtime Projection without importing the game package.
type GameAccessProjection struct {
	GameID  string
	RoomID  string
	Status  string
	Phase   string
	Viewer  string
	Players []GameAccessPlayer
}

type GameAccessPlayer struct {
	PlayerID string
	UserID   string
}

// RunRecord tracks one locally initiated Agent Run for realtime ticket
// authorization. It is process-local and intentionally small.
type RunRecord struct {
	JobID          string
	RunID          string
	GameID         string
	RoomID         string
	RequesterID    string
	IdempotencyKey string
}

// StartInput is the public request shape for starting one Agent Run.
type StartInput struct {
	TaskGoal string `json:"task_goal"`
}

// StartResult is the minimal public response shape.
type StartResult struct {
	JobID            string         `json:"ai_job_id"`
	RunID            string         `json:"ai_run_id"`
	Status           string         `json:"status"`
	StructuredOutput map[string]any `json:"structured_output,omitempty"`
	SchemaVersion    int            `json:"schema_version"`
}

// Service manages local Agent Run authorization and invocation.
type Service struct {
	access   GameAccessSource
	bridge   *progress.Bridge
	ids      id.Generator
	mu       sync.RWMutex
	runs     map[string]RunRecord
	jobToRun map[string]string
}

// New creates an AI Agent Run service. Both dependencies are required.
func New(access GameAccessSource, bridge *progress.Bridge) *Service {
	return &Service{
		access:   access,
		bridge:   bridge,
		ids:      id.ULIDGenerator{},
		runs:     make(map[string]RunRecord),
		jobToRun: make(map[string]string),
	}
}

// StartAgentRun authorizes the caller, builds a scoped AgentRequest, and
// executes the run through the progress bridge. Viewer allowlist is
// requester-only for R10.
func (s *Service) StartAgentRun(
	ctx context.Context,
	actorUserID string,
	gameID string,
	input StartInput,
	idempotencyKey string,
) (StartResult, error) {
	if s == nil || s.access == nil || s.bridge == nil {
		return StartResult{}, apperror.New("AI_SERVICE_UNAVAILABLE", "AI service is not configured.", false, nil)
	}
	if idempotencyKey == "" {
		return StartResult{}, apperror.New("IDEMPOTENCY_KEY_REQUIRED", "Idempotency-Key is required.", false, nil)
	}
	if len(input.TaskGoal) == 0 || len(input.TaskGoal) > 2000 {
		return StartResult{}, apperror.New("VALIDATION_FAILED", "task_goal must be between 1 and 2000 characters.", false, nil)
	}
	projection, err := s.access.Projection(ctx, actorUserID, gameID)
	if err != nil {
		return StartResult{}, err
	}
	if projection.RoomID == "" || projection.Viewer == "" {
		return StartResult{}, apperror.New("FORBIDDEN", "You do not have access to this game.", false, nil)
	}

	jobID := s.ids.New()
	runID := s.ids.New()
	request := contracts.AgentRequest{
		ActorID:       actorUserID,
		ActorType:     contracts.ActorTypePlayerContext,
		GameID:        (*contracts.GameID)(&projection.GameID),
		RunID:         contracts.RunID(runID),
		SchemaVersion: 1,
	}
	taskGoal := input.TaskGoal
	request.TaskGoal = &taskGoal

	record := RunRecord{
		JobID:          jobID,
		RunID:          runID,
		GameID:         projection.GameID,
		RoomID:         projection.RoomID,
		RequesterID:    actorUserID,
		IdempotencyKey: idempotencyKey,
	}
	s.storeRun(record)

	bridgeInput := progress.Input{
		JobID:          jobID,
		ViewerUserIDs:  []string{actorUserID},
		Request:        request,
		IdempotencyKey: idempotencyKey,
	}
	response, runErr := s.bridge.Run(ctx, bridgeInput)

	result := StartResult{
		JobID:         jobID,
		RunID:         runID,
		SchemaVersion: 1,
	}
	if runErr != nil {
		result.Status = "failed"
		return result, mapRunError(runErr)
	}
	if response.Status != nil {
		result.Status = string(*response.Status)
	} else {
		result.Status = "failed"
	}
	if output, ok := response.Output.(map[string]any); ok {
		result.StructuredOutput = output
	}
	return result, nil
}

// storeRun registers a run for later ticket authorization.
func (s *Service) storeRun(record RunRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[record.RunID] = record
	s.jobToRun[record.JobID] = record.RunID
}

// lookupByJob finds a run record by job ID.
func (s *Service) lookupByJob(jobID string) (RunRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	runID, ok := s.jobToRun[jobID]
	if !ok {
		return RunRecord{}, false
	}
	record, ok := s.runs[runID]
	return record, ok
}

// lookupByRun finds a run record by run ID.
func (s *Service) lookupByRun(runID string) (RunRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, ok := s.runs[runID]
	return record, ok
}

// AuthorizeAIJob verifies that the user may subscribe to ai_progress for the
// given room+job combination. Only the original requester is authorized.
func (s *Service) AuthorizeAIJob(
	_ context.Context,
	userID string,
	roomID string,
	jobID string,
) error {
	record, ok := s.lookupByJob(jobID)
	if !ok || record.RoomID != roomID || record.RequesterID != userID {
		return apperror.New("FORBIDDEN", "You are not authorized for this AI progress stream.", false, nil)
	}
	return nil
}

// AuthorizeAIStream verifies that the user may subscribe to ai_stream for the
// given room+game+run combination. Only the original requester is authorized.
func (s *Service) AuthorizeAIStream(
	_ context.Context,
	userID string,
	roomID string,
	gameID string,
	runID string,
) error {
	record, ok := s.lookupByRun(runID)
	if !ok || record.RoomID != roomID || record.GameID != gameID || record.RequesterID != userID {
		return apperror.New("FORBIDDEN", "You are not authorized for this AI stream.", false, nil)
	}
	return nil
}

func mapRunError(err error) error {
	if err == nil {
		return nil
	}
	var clientErr aiclient.Error
	if errors.As(err, &clientErr) {
		if clientErr.Retryable {
			return apperror.New("AI_SERVICE_UNAVAILABLE", "AI service is temporarily unavailable. Try again later.", true, nil)
		}
		return apperror.New("AI_RUN_FAILED", "AI run did not complete.", false, nil)
	}
	return apperror.New("AI_RUN_FAILED", "AI run did not complete.", false, nil)
}
