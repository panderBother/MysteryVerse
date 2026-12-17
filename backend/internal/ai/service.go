// Package ai provides the minimal Go-side Agent Run application service.
// Go remains the sole authorizer and publisher; the Python runtime stays
// non-authoritative. Run ownership is persisted in MySQL so realtime ticket
// authorization survives restarts.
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
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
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

// RunOwnershipStore persists and reloads Agent Run ownership records.
type RunOwnershipStore interface {
	InsertGoAgentRunOwner(ctx context.Context, params sqlc.InsertGoAgentRunOwnerParams) error
	GetGoAgentRunOwnerByJob(ctx context.Context, aiJobID string) (sqlc.GoAiRunOwner, error)
	GetGoAgentRunOwnerByRun(ctx context.Context, aiRunID string) (sqlc.GoAiRunOwner, error)
	UpdateGoAgentRunOwnerStatus(
		ctx context.Context,
		params sqlc.UpdateGoAgentRunOwnerStatusParams,
	) error
	ListActiveGoAgentRunOwners(ctx context.Context) ([]sqlc.GoAiRunOwner, error)
}

// RunRecord tracks one Agent Run for realtime ticket authorization.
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

// Service manages Agent Run authorization, invocation and ownership.
type Service struct {
	access   GameAccessSource
	bridge   *progress.Bridge
	store    RunOwnershipStore
	ids      id.Generator
	mu       sync.RWMutex
	runs     map[string]RunRecord
	jobToRun map[string]string
}

// New creates an AI Agent Run service. All dependencies are required.
func New(access GameAccessSource, bridge *progress.Bridge, store RunOwnershipStore) *Service {
	return &Service{
		access:   access,
		bridge:   bridge,
		store:    store,
		ids:      id.ULIDGenerator{},
		runs:     make(map[string]RunRecord),
		jobToRun: make(map[string]string),
	}
}

// LoadActiveRuns restores active run records from persistent storage so that
// realtime ticket authorization works across restarts.
func (s *Service) LoadActiveRuns(ctx context.Context) error {
	if s == nil || s.store == nil {
		return nil
	}
	records, err := s.store.ListActiveGoAgentRunOwners(ctx)
	if err != nil {
		return err
	}
	for _, record := range records {
		s.storeRun(RunRecord{
			JobID:          record.AiJobID,
			RunID:          record.AiRunID,
			GameID:         record.GameSessionID,
			RoomID:         record.RoomID,
			RequesterID:    record.RequesterUserID,
			IdempotencyKey: "",
		})
	}
	return nil
}

// StartAgentRun authorizes the caller, builds a scoped AgentRequest,
// persists run ownership, and executes the run through the progress bridge.
// Viewer allowlist is requester-only.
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

	if s.store != nil {
		if err := s.store.InsertGoAgentRunOwner(ctx, sqlc.InsertGoAgentRunOwnerParams{
			AiJobID:         jobID,
			AiRunID:         runID,
			GameSessionID:   projection.GameID,
			RoomID:          projection.RoomID,
			RequesterUserID: actorUserID,
			Status:          "running",
		}); err != nil {
			return StartResult{}, apperror.New("AI_RUN_PERSIST_FAILED", "AI run ownership could not be persisted.", false, nil)
		}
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
	terminalStatus := "failed"
	if runErr == nil && response.Status != nil {
		terminalStatus = string(*response.Status)
	}
	if s.store != nil {
		_ = s.store.UpdateGoAgentRunOwnerStatus(ctx, sqlc.UpdateGoAgentRunOwnerStatusParams{
			Status:  terminalStatus,
			AiJobID: jobID,
		})
	}

	if runErr != nil {
		result.Status = "failed"
		return result, mapRunError(runErr)
	}
	result.Status = terminalStatus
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

// lookupByJob finds a run record by job ID, falling back to persistent storage.
func (s *Service) lookupByJob(ctx context.Context, jobID string) (RunRecord, bool) {
	s.mu.RLock()
	runID, ok := s.jobToRun[jobID]
	var record RunRecord
	var found bool
	if ok {
		record, found = s.runs[runID]
	}
	s.mu.RUnlock()
	if found {
		return record, true
	}
	// Fall back to persistent storage for runs loaded on another process.
	if s.store != nil {
		persisted, err := s.store.GetGoAgentRunOwnerByJob(ctx, jobID)
		if err == nil {
			return RunRecord{
				JobID:       persisted.AiJobID,
				RunID:       persisted.AiRunID,
				GameID:      persisted.GameSessionID,
				RoomID:      persisted.RoomID,
				RequesterID: persisted.RequesterUserID,
			}, true
		}
	}
	return RunRecord{}, false
}

// lookupByRun finds a run record by run ID, falling back to persistent storage.
func (s *Service) lookupByRun(ctx context.Context, runID string) (RunRecord, bool) {
	s.mu.RLock()
	record, ok := s.runs[runID]
	s.mu.RUnlock()
	if ok {
		return record, true
	}
	if s.store != nil {
		persisted, err := s.store.GetGoAgentRunOwnerByRun(ctx, runID)
		if err == nil {
			return RunRecord{
				JobID:       persisted.AiJobID,
				RunID:       persisted.AiRunID,
				GameID:      persisted.GameSessionID,
				RoomID:      persisted.RoomID,
				RequesterID: persisted.RequesterUserID,
			}, true
		}
	}
	return RunRecord{}, false
}

// AuthorizeAIJob verifies that the user may subscribe to ai_progress for the
// given room+job combination. Only the original requester is authorized.
func (s *Service) AuthorizeAIJob(
	ctx context.Context,
	userID string,
	roomID string,
	jobID string,
) error {
	record, ok := s.lookupByJob(ctx, jobID)
	if !ok || record.RoomID != roomID || record.RequesterID != userID {
		return apperror.New("FORBIDDEN", "You are not authorized for this AI progress stream.", false, nil)
	}
	return nil
}

// AuthorizeAIStream verifies that the user may subscribe to ai_stream for the
// given room+game+run combination. Only the original requester is authorized.
func (s *Service) AuthorizeAIStream(
	ctx context.Context,
	userID string,
	roomID string,
	gameID string,
	runID string,
) error {
	record, ok := s.lookupByRun(ctx, runID)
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
