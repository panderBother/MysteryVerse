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

func testBridge(runner progress.AgentRunner, publisher progress.ProgressPublisher) *progress.Bridge {
	return progress.New(runner, publisher)
}

func TestStartAgentRun_Success(t *testing.T) {
	status := contracts.AgentExecutionStatusSucceeded
	runner := &fakeRunner{
		response: contracts.AgentResponse{Status: &status},
	}
	publisher := &fakePublisher{}
	access := &fakeAccessSource{
		projection: GameAccessProjection{
			GameID: "01JDGAME00000000000000000",
			RoomID: "01JDROOM00000000000000000",
			Status: "active",
			Viewer: "01JDPLAYER000000000000000",
		},
	}
	svc := New(access, testBridge(runner, publisher))

	result, err := svc.StartAgentRun(
		context.Background(),
		"01JDASER000000000000000000",
		"01JDGAME00000000000000000",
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

	// Verify ticket authorization works for the requester.
	if err := svc.AuthorizeAIJob(context.Background(), "01JDASER000000000000000000", "01JDROOM00000000000000000", result.JobID); err != nil {
		t.Fatalf("requester should be authorized for job: %v", err)
	}
	if err := svc.AuthorizeAIStream(context.Background(), "01JDASER000000000000000000", "01JDROOM00000000000000000", "01JDGAME00000000000000000", result.RunID); err != nil {
		t.Fatalf("requester should be authorized for stream: %v", err)
	}
	// Non-requester should be denied.
	if err := svc.AuthorizeAIJob(context.Background(), "01JDATHER0000000000000000", "01JDROOM00000000000000000", result.JobID); err == nil {
		t.Fatal("non-requester should not be authorized")
	}
	// Wrong room should be denied.
	if err := svc.AuthorizeAIJob(context.Background(), "01JDASER000000000000000000", "01JDWRONG0000000000000000", result.JobID); err == nil {
		t.Fatal("wrong room should not be authorized")
	}
	// Publisher should have received 3 progress events for requester only.
	if len(publisher.published) != 3 {
		t.Fatalf("expected 3 progress events, got %d", len(publisher.published))
	}
	for _, p := range publisher.published {
		if p.viewerID != "01JDASER000000000000000000" {
			t.Fatalf("unexpected viewer: %s", p.viewerID)
		}
	}
}

func TestStartAgentRun_AccessDenied(t *testing.T) {
	access := &fakeAccessSource{
		err: apperror.New("FORBIDDEN", "not a game player", false, nil),
	}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}))

	_, err := svc.StartAgentRun(
		context.Background(),
		"01JDASER000000000000000000",
		"01JDGAME00000000000000000",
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
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}))

	_, err := svc.StartAgentRun(
		context.Background(),
		"01JDASER000000000000000000",
		"01JDGAME00000000000000000",
		StartInput{TaskGoal: "test"},
		"",
	)
	if err == nil {
		t.Fatal("expected error for missing idempotency key")
	}
}

func TestStartAgentRun_EmptyTaskGoal(t *testing.T) {
	access := &fakeAccessSource{}
	svc := New(access, testBridge(&fakeRunner{}, &fakePublisher{}))

	_, err := svc.StartAgentRun(
		context.Background(),
		"01JDASER000000000000000000",
		"01JDGAME00000000000000000",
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
			GameID: "01JDGAME00000000000000000",
			RoomID: "01JDROOM00000000000000000",
			Viewer: "01JDPLAYER000000000000000",
		},
	}
	runner := &fakeRunner{
		err: aiclient.Error{Code: "CONNECTION_REFUSED", Message: "cannot connect", Retryable: true},
	}
	svc := New(access, testBridge(runner, &fakePublisher{}))

	_, err := svc.StartAgentRun(
		context.Background(),
		"01JDASER000000000000000000",
		"01JDGAME00000000000000000",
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
}
