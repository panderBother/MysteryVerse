package progress

import (
	"context"
	"errors"
	"testing"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

type fakeRunner struct {
	request        contracts.AgentRequest
	idempotencyKey string
	response       contracts.AgentResponse
	err            error
}

func (f *fakeRunner) Run(
	_ context.Context,
	request contracts.AgentRequest,
	idempotencyKey string,
) (contracts.AgentResponse, error) {
	f.request = request
	f.idempotencyKey = idempotencyKey
	return f.response, f.err
}

type fakePublisher struct {
	err   error
	calls []progressCall
}

type progressCall struct {
	viewerUserID string
	jobID        string
	seq          uint64
	payload      contracts.AIProgressEventPayload
}

func (f *fakePublisher) PublishAIProgressForViewer(
	_ context.Context,
	viewerUserID string,
	jobID string,
	seq uint64,
	payload contracts.AIProgressEventPayload,
) error {
	f.calls = append(f.calls, progressCall{
		viewerUserID: viewerUserID,
		jobID:        jobID,
		seq:          seq,
		payload:      payload,
	})
	return f.err
}

func TestBridgeRunPublishesLifecycleToEachViewer(t *testing.T) {
	jobID := id.ULIDGenerator{}.New()
	viewerA := id.ULIDGenerator{}.New()
	viewerB := id.ULIDGenerator{}.New()
	request := newAgentRequest()
	runner := &fakeRunner{response: succeededResponse(request.RunID)}
	publisher := &fakePublisher{}
	bridge := New(runner, publisher)

	response, err := bridge.Run(context.Background(), Input{
		JobID:          jobID,
		ViewerUserIDs:  []string{viewerA, viewerB},
		Request:        request,
		IdempotencyKey: "idem-1",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if response.RunID != request.RunID {
		t.Fatalf("Run() response = %#v", response)
	}
	if runner.request.RunID != request.RunID || runner.idempotencyKey != "idem-1" {
		t.Fatalf("runner input = %#v, key %q", runner.request, runner.idempotencyKey)
	}

	wantStatuses := []contracts.AIProgressStatus{
		contracts.AIProgressStatusQueued,
		contracts.AIProgressStatusRunning,
		contracts.AIProgressStatusCompleted,
	}
	for _, viewerUserID := range []string{viewerA, viewerB} {
		viewerCalls := make([]progressCall, 0)
		for _, call := range publisher.calls {
			if call.viewerUserID == viewerUserID {
				viewerCalls = append(viewerCalls, call)
			}
		}
		if len(viewerCalls) != len(wantStatuses) {
			t.Fatalf("viewer %s calls = %#v", viewerUserID, viewerCalls)
		}
		for index, call := range viewerCalls {
			if call.jobID != jobID || call.seq != uint64(index+1) {
				t.Fatalf("call %d = %#v", index, call)
			}
			if call.payload.Status != wantStatuses[index] {
				t.Fatalf("call %d status = %q", index, call.payload.Status)
			}
			if call.payload.Detail != nil || call.payload.Node != nil {
				t.Fatalf("call %d leaked detail/node = %#v", index, call.payload)
			}
		}
	}
}

func TestBridgeRunMapsTransportFailureToFailed(t *testing.T) {
	jobID := id.ULIDGenerator{}.New()
	viewerUserID := id.ULIDGenerator{}.New()
	runErr := errors.New("AI service unavailable")
	runner := &fakeRunner{err: runErr}
	publisher := &fakePublisher{err: runErr}
	publishErrors := make([]error, 0)
	bridge := New(runner, publisher, WithPublishErrorHandler(func(err error) {
		publishErrors = append(publishErrors, err)
	}))

	_, err := bridge.Run(context.Background(), Input{
		JobID:          jobID,
		ViewerUserIDs:  []string{viewerUserID},
		Request:        newAgentRequest(),
		IdempotencyKey: "idem-1",
	})
	if !errors.Is(err, runErr) {
		t.Fatalf("Run() error = %v", err)
	}
	if len(publisher.calls) != 3 {
		t.Fatalf("publish calls = %#v", publisher.calls)
	}
	terminal := publisher.calls[2].payload
	if terminal.Status != contracts.AIProgressStatusFailed {
		t.Fatalf("terminal progress = %#v", terminal)
	}
	if len(publishErrors) != 3 {
		t.Fatalf("publish errors = %#v", publishErrors)
	}
}

func TestBridgeRunCompletesWhenPublisherFails(t *testing.T) {
	jobID := id.ULIDGenerator{}.New()
	viewerUserID := id.ULIDGenerator{}.New()
	request := newAgentRequest()
	runner := &fakeRunner{response: succeededResponse(request.RunID)}
	publisher := &fakePublisher{err: errors.New("Redis unavailable")}
	publishErrors := make([]error, 0)
	bridge := New(runner, publisher, WithPublishErrorHandler(func(err error) {
		publishErrors = append(publishErrors, err)
	}))

	response, err := bridge.Run(context.Background(), Input{
		JobID:          jobID,
		ViewerUserIDs:  []string{viewerUserID},
		Request:        request,
		IdempotencyKey: "idem-1",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if response.RunID != request.RunID {
		t.Fatalf("Run() response = %#v", response)
	}
	if len(publisher.calls) != 3 || len(publishErrors) != 3 {
		t.Fatalf("publish calls/errors = %d/%d", len(publisher.calls), len(publishErrors))
	}
	if publisher.calls[2].payload.Status != contracts.AIProgressStatusCompleted {
		t.Fatalf("terminal progress = %#v", publisher.calls[2].payload)
	}
}
func TestBridgeRunMapsAgentStatuses(t *testing.T) {
	jobID := id.ULIDGenerator{}.New()
	viewerUserID := id.ULIDGenerator{}.New()
	status := contracts.AgentExecutionStatusCancelled
	runner := &fakeRunner{response: contracts.AgentResponse{RunID: contracts.RunID(id.ULIDGenerator{}.New()), Status: &status}}
	publisher := &fakePublisher{}
	bridge := New(runner, publisher)

	_, err := bridge.Run(context.Background(), Input{
		JobID:          jobID,
		ViewerUserIDs:  []string{viewerUserID},
		Request:        newAgentRequest(),
		IdempotencyKey: "idem-1",
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	terminal := publisher.calls[2].payload
	if terminal.Status != contracts.AIProgressStatusCancelled {
		t.Fatalf("terminal progress = %#v", terminal)
	}
}

func TestBridgeRejectsInvalidInputWithoutRunningAgent(t *testing.T) {
	jobID := id.ULIDGenerator{}.New()
	viewerUserID := id.ULIDGenerator{}.New()
	tests := []struct {
		name string
		set  func(*Input)
	}{
		{name: "invalid job", set: func(input *Input) { input.JobID = "not-a-ulid" }},
		{name: "no viewer", set: func(input *Input) { input.ViewerUserIDs = nil }},
		{name: "invalid viewer", set: func(input *Input) { input.ViewerUserIDs = []string{"not-a-ulid"} }},
		{name: "duplicate viewer", set: func(input *Input) {
			input.ViewerUserIDs = []string{viewerUserID, viewerUserID}
		}},
		{name: "missing idempotency key", set: func(input *Input) { input.IdempotencyKey = "" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &fakeRunner{}
			publisher := &fakePublisher{}
			input := Input{
				JobID:          jobID,
				ViewerUserIDs:  []string{viewerUserID},
				Request:        newAgentRequest(),
				IdempotencyKey: "idem-1",
			}
			test.set(&input)

			_, err := New(runner, publisher).Run(context.Background(), input)
			if err == nil {
				t.Fatalf("Run(%s) succeeded", test.name)
			}
			if runner.request.RunID != "" {
				t.Fatalf("runner was called: %#v", runner.request)
			}
			if len(publisher.calls) != 0 {
				t.Fatalf("publisher calls = %#v", publisher.calls)
			}
		})
	}
}

func newAgentRequest() contracts.AgentRequest {
	taskType := contracts.AgentTaskTypeDemo
	return contracts.AgentRequest{
		RunID:     contracts.RunID(id.ULIDGenerator{}.New()),
		RequestID: "request-1",
		ActorType: contracts.ActorTypeDm,
		ActorID:   "dm:1",
		TaskType:  &taskType,
		AllowedEntityIds: []contracts.Ulid{
			contracts.Ulid(id.ULIDGenerator{}.New()),
		},
		RequestedTopics:    []string{"demo"},
		AllowedTools:       []string{"mock_context_lookup"},
		AllowedPermissions: []string{"context:read"},
		SchemaVersion:      1,
	}
}

func succeededResponse(runID contracts.RunID) contracts.AgentResponse {
	status := contracts.AgentExecutionStatusSucceeded
	return contracts.AgentResponse{
		RunID:         runID,
		SchemaVersion: 1,
		Status:        &status,
		StructuredOutput: map[string]any{
			"answer": "ok",
		},
		SafetyFlags: []string{},
	}
}
