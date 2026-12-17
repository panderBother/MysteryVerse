package ai

import (
	"context"
	"errors"
	"testing"

	aiclient "github.com/mysteryverse/mysteryverse/backend/internal/ai/client"
	"github.com/mysteryverse/mysteryverse/backend/internal/ai/progress"
	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

type fakeAccessSource struct {
	projection GameAccessProjection
	err        error
}

func (f *fakeAccessSource) Projection(
	_ context.Context,
	_ string,
	_ string,
) (GameAccessProjection, error) {
	return f.projection, f.err
}

type fakeRunner struct {
	response contracts.AgentResponse
	err      error
}

func (f *fakeRunner) Run(
	_ context.Context,
	_ contracts.AgentRequest,
	_ string,
) (contracts.AgentResponse, error) {
	return f.response, f.err
}

type fakePublisher struct {
	published []publishedProgress
}

type publishedProgress struct {
	viewerID string
	jobID    string
	seq      uint64
	payload  contracts.AIProgressEventPayload
}

func (f *fakePublisher) PublishAIProgressForViewer(
	_ context.Context,
	viewerUserID string,
	jobID string,
	seq uint64,
	payload contracts.AIProgressEventPayload,
) error {
	f.published = append(f.published, publishedProgress{
		viewerID: viewerUserID,
		jobID:    jobID,
		seq:      seq,
		payload:  payload,
	})
	return nil
}

type fakeStore struct {
	runs        map[string]sqlc.GoAiRunOwner // key: ai_job_id
	runsByRunID map[string]sqlc.GoAiRunOwner // key: ai_run_id
	inserted    []sqlc.InsertGoAgentRunOwnerParams
	statusUpdates []sqlc.UpdateGoAgentRunOwnerStatusParams
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		runs:        make(map[string]sqlc.GoAiRunOwner),
		runsByRunID: make(map[string]sqlc.GoAiRunOwner),
	}
}

func (f *fakeStore) InsertGoAgentRunOwner(_ context.Context, params sqlc.InsertGoAgentRunOwnerParams) error {
	record := sqlc.GoAiRunOwner{
		AiJobID:         params.AiJobID,
		AiRunID:         params.AiRunID,
		GameSessionID:   params.GameSessionID,
		RoomID:          params.RoomID,
		RequesterUserID: params.RequesterUserID,
		Status:          params.Status,
	}
	f.runs[params.AiJobID] = record
	f.runsByRunID[params.AiRunID] = record
	f.inserted = append(f.inserted, params)
	return nil
}

func (f *fakeStore) GetGoAgentRunOwnerByJob(_ context.Context, aiJobID string) (sqlc.GoAiRunOwner, error) {
	record, ok := f.runs[aiJobID]
	if !ok {
		return sqlc.GoAiRunOwner{}, errors.New("NOT_FOUND")
	}
	return record, nil
}

func (f *fakeStore) GetGoAgentRunOwnerByRun(_ context.Context, aiRunID string) (sqlc.GoAiRunOwner, error) {
	record, ok := f.runsByRunID[aiRunID]
	if !ok {
		return sqlc.GoAiRunOwner{}, errors.New("NOT_FOUND")
	}
	return record, nil
}

func (f *fakeStore) UpdateGoAgentRunOwnerStatus(_ context.Context, params sqlc.UpdateGoAgentRunOwnerStatusParams) error {
	if record, ok := f.runs[params.AiJobID]; ok {
		record.Status = params.Status
		f.runs[params.AiJobID] = record
		f.runsByRunID[record.AiRunID] = record
		f.statusUpdates = append(f.statusUpdates, params)
	}
	return nil
}

func (f *fakeStore) ListActiveGoAgentRunOwners(_ context.Context) ([]sqlc.GoAiRunOwner, error) {
	var active []sqlc.GoAiRunOwner
	for _, r := range f.runs {
		if r.Status == "queued" || r.Status == "running" {
			active = append(active, r)
		}
	}
	return active, nil
}

func testBridge(runner progress.AgentRunner, publisher progress.ProgressPublisher) *progress.Bridge {
	return progress.New(runner, publisher)
}

const (
	testUserID  = "01JDASER000000000000000000"
	testGameID  = "01JDGAME00000000000000000"
	testRoomID  = "01JDROOM00000000000000000"
	testPlayerID = "01JDPLA5ER000000000000000"
	testOtherID = "01JDATHER00000000000000000"
	testWrongID = "01JDWRONG00000000000000000"
)

func TestStartAgentRun_Success(t *testing.T) {
	status := contracts.AgentExecutionStatusSucceeded
	runner := &fakeRunner{
		response: contracts.AgentResponse{Status: &status},
	}
	publisher := &fakePublisher{}
	access := &fakeAccessSource{
		projection: GameAccessProjection{
			GameID: testGameID,
			RoomID: testRoomID,
			Status: "active",
			Viewer: testPlayerID,
		},
	}
	store := newFakeStore()
	svc := New(access, testBridge(runner, publisher), store)

	result, err := svc.StartAgentRun(
		context.Background(),
		testUserID,
		testGameID,
		StartInput{TaskGoal: "test"},
		"idem-key-1",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "succeeded" {
		t.Fatalf("expected succeeded, got %s", result.Status)
	}
	if err := id.Validate(result.JobID); err != nil {
		t.Fatalf("job ID is not a valid ULID: %v", err)
	}
	if err := id.Validate(result.RunID); err != nil {
		t.Fatalf("run ID is not a valid ULID: %v", err)
	}

	// Verify run was persisted.
	if len(store.inserted) != 1 {
		t.Fatalf("expected 1 insert, got %d", len(store.inserted))
	}
	if len(store.statusUpdates) != 1 {
		t.Fatalf("expected 1 status update, got %d", len(store.statusUpdates))
	}
	if store.statusUpdates[0].Status != "succeeded" {
		t.Fatalf("expected terminal status succeeded, got %s", store.statusUpdates[0].Status)
	}

	// Verify ticket authorization works for the requester.
	if err := svc.AuthorizeAIJob(context.Background(), testUserID, testRoomID, result.JobID); err != nil {
		t.Fatalf("requester should be authorized for job: %v", err)
	}
	if err := svc.AuthorizeAIStream(context.Background(), testUserID, testRoomID, testGameID, result.RunID); err != nil {
		t.Fatalf("requester should be authorized for stream: %v", err)
	}
	// Non-requester should be denied.
	if err := svc.AuthorizeAIJob(context.Background(), testOtherID, testRoomID, result.JobID); err == nil {
		t.Fatal("non-requester should not be authorized")
	}
	// Wrong room should be denied.
	if err := svc.AuthorizeAIJob(context.Background(), testUserID, testWrongID, result.JobID); err == nil {
		t.Fatal("wrong room should not be authorized")
	}
	// Publisher should have received 3 progress events for requester only.
	if len(publisher.published) != 3 {
		t.Fatalf("expected 3 progress events, got %d", len(publisher.published))
	}
	for _, p := range publisher.published {
		if p.viewerID != testUserID {
			t.Fatalf("unexpected viewer: %s", p.viewerID)
		}
	}
}

func TestStartAgentRun_AccessDenied(t *testing.T) {
	access := &fakeAccessSource{
		err: apperror.New("FORBIDDEN", "not a game player", false, nil),
	}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}), newFakeStore())

	_, err := svc.StartAgentRun(
		context.Background(),
		testUserID,
		testGameID,
		StartInput{TaskGoal: "test"},
		"idem-key-1",
	)
	if err == nil {
		t.Fatal("expected error for unauthorized access")
	}
	var appErr apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != "FORBIDDEN" {
		t.Fatalf("expected FORBIDDEN error, got: %v", err)
	}
}

func TestStartAgentRun_MissingIdempotencyKey(t *testing.T) {
	access := &fakeAccessSource{}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}), newFakeStore())

	_, err := svc.StartAgentRun(
		context.Background(),
		testUserID,
		testGameID,
		StartInput{TaskGoal: "test"},
		"",
	)
	if err == nil {
		t.Fatal("expected error for missing idempotency key")
	}
}

func TestStartAgentRun_EmptyTaskGoal(t *testing.T) {
	access := &fakeAccessSource{}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}), newFakeStore())

	_, err := svc.StartAgentRun(
		context.Background(),
		testUserID,
		testGameID,
		StartInput{TaskGoal: ""},
		"idem-key-1",
	)
	if err == nil {
		t.Fatal("expected error for empty task goal")
	}
}

func TestStartAgentRun_TransportError(t *testing.T) {
	access := &fakeAccessSource{
		projection: GameAccessProjection{
			GameID: testGameID,
			RoomID: testRoomID,
			Viewer: testPlayerID,
		},
	}
	runner := &fakeRunner{
		err: aiclient.Error{Code: "CONNECTION_REFUSED", Message: "cannot connect", Retryable: true},
	}
	store := newFakeStore()
	svc := New(access, testBridge(runner, &fakePublisher{}), store)

	_, err := svc.StartAgentRun(
		context.Background(),
		testUserID,
		testGameID,
		StartInput{TaskGoal: "test"},
		"idem-key-1",
	)
	if err == nil {
		t.Fatal("expected error for transport failure")
	}
	var appErr apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != "AI_SERVICE_UNAVAILABLE" {
		t.Fatalf("expected AI_SERVICE_UNAVAILABLE, got: %v", err)
	}
	// Verify status was updated to failed.
	if len(store.statusUpdates) != 1 || store.statusUpdates[0].Status != "failed" {
		t.Fatal("expected terminal status failed after transport error")
	}
}

func TestLoadActiveRuns(t *testing.T) {
	store := newFakeStore()
	// Pre-populate active runs.
	_ = store.InsertGoAgentRunOwner(context.Background(), sqlc.InsertGoAgentRunOwnerParams{
		AiJobID:         "01JDJOB000000000000000000",
		AiRunID:         "01JDRUN000000000000000000",
		GameSessionID:   testGameID,
		RoomID:          testRoomID,
		RequesterUserID: testUserID,
		Status:          "running",
	})

	access := &fakeAccessSource{}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}), store)
	if err := svc.LoadActiveRuns(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// After load, ticket authorization should work from the in-memory cache.
	if err := svc.AuthorizeAIJob(context.Background(), testUserID, testRoomID, "01JDJOB000000000000000000"); err != nil {
		t.Fatalf("expected authorized after LoadActiveRuns: %v", err)
	}
	if err := svc.AuthorizeAIStream(context.Background(), testUserID, testRoomID, testGameID, "01JDRUN000000000000000000"); err != nil {
		t.Fatalf("expected authorized after LoadActiveRuns: %v", err)
	}
	// Non-requester should still be denied.
	if err := svc.AuthorizeAIJob(context.Background(), testOtherID, testRoomID, "01JDJOB000000000000000000"); err == nil {
		t.Fatal("non-requester should not be authorized")
	}
}

func TestAuthorizeJob_CrossProcessFallback(t *testing.T) {
	store := newFakeStore()
	// Add a run to the persistent store but not to the service in-memory cache.
	_ = store.InsertGoAgentRunOwner(context.Background(), sqlc.InsertGoAgentRunOwnerParams{
		AiJobID:         "01JDJOB100000000000000000",
		AiRunID:         "01JDRUN100000000000000000",
		GameSessionID:   testGameID,
		RoomID:          testRoomID,
		RequesterUserID: testUserID,
		Status:          "running",
	})

	access := &fakeAccessSource{}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}), store)
	// Do NOT call LoadActiveRuns — should still find via DB fallback.
	if err := svc.AuthorizeAIJob(context.Background(), testUserID, testRoomID, "01JDJOB100000000000000000"); err != nil {
		t.Fatalf("expected authorized via DB fallback: %v", err)
	}
	if err := svc.AuthorizeAIStream(context.Background(), testUserID, testRoomID, testGameID, "01JDRUN100000000000000000"); err != nil {
		t.Fatalf("expected authorized via DB fallback: %v", err)
	}
}
