package realtime

import (
	"context"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

var (
	ticketAIJobID = id.ULIDGenerator{}.New()
	ticketAIRunID = id.ULIDGenerator{}.New()
)

type fakeAIStreamAuthorizer struct {
	allow     bool
	jobUserID string
	jobRoomID string
	jobID     string
	runUserID string
	runRoomID string
	runGameID string
	runID     string
}

func (f *fakeAIStreamAuthorizer) AuthorizeAIJob(_ context.Context, userID, roomID, jobID string) error {
	f.jobUserID, f.jobRoomID, f.jobID = userID, roomID, jobID
	if !f.allow {
		return apperror.New("FORBIDDEN_VIEW", "AI job is not authorized.", false, nil)
	}
	return nil
}

func (f *fakeAIStreamAuthorizer) AuthorizeAIStream(_ context.Context, userID, roomID, gameID, runID string) error {
	f.runUserID, f.runRoomID, f.runGameID, f.runID = userID, roomID, gameID, runID
	if !f.allow {
		return apperror.New("FORBIDDEN_VIEW", "AI stream is not authorized.", false, nil)
	}
	return nil
}

func TestTicketIssueAuthorizesAIStreams(t *testing.T) {
	_, client, service, _ := newPushBridgeTestServer(t)
	defer client.Close()
	authorizer := &fakeAIStreamAuthorizer{allow: true}
	service.WithAIAuthorizer(authorizer)
	ctx := context.Background()

	progress, err := service.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		AIJobID:         ticketAIJobID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue(progress) error = %v", err)
	}
	if progress.ConnectionIDHint == "" {
		t.Fatal("progress ticket result is empty")
	}

	stream, err := service.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		GameID:          ticketGameID,
		AIRunID:         ticketAIRunID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue(stream) error = %v", err)
	}
	if stream.ConnectionIDHint == "" {
		t.Fatal("stream ticket result is empty")
	}

	authorizer.allow = false
	if _, err = service.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		AIJobID:         ticketAIJobID,
		ProtocolVersion: ProtocolVersion,
	}); err == nil {
		t.Fatal("Issue(denied progress) succeeded")
	}
	if _, err = service.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		GameID:          ticketGameID,
		AIRunID:         ticketAIRunID,
		ProtocolVersion: ProtocolVersion,
	}); err == nil {
		t.Fatal("Issue(denied stream) succeeded")
	}
}

func TestWebSocketAISubscriptionAndViewerPush(t *testing.T) {
	server, client, ticketService, apiServer := newPushBridgeTestServer(t)
	authorizer := &fakeAIStreamAuthorizer{allow: true}
	ticketService.WithAIAuthorizer(authorizer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.bridge.Run(ctx)

	streamTicket, err := ticketService.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		GameID:          ticketGameID,
		AIRunID:         ticketAIRunID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue(stream) error = %v", err)
	}
	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+streamTicket.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn) // ready

	snapshot := subscribeAndWait(t, conn, "ai_stream.subscribe", map[string]any{
		"game_id":          ticketGameID,
		"ai_run_id":        ticketAIRunID,
		"protocol_version": ProtocolVersion,
	})
	if snapshot.EventType != "ai_stream.snapshot" || snapshot.Stream != contracts.WebSocketStreamAiStream || snapshot.Seq != 0 {
		t.Fatalf("AI snapshot = %#v", snapshot)
	}

	time.Sleep(100 * time.Millisecond)
	fanout := NewRedisFanout(client)
	err = fanout.PublishAIStreamChunkForViewer(ctx, ticketUserID, ticketGameID, ticketAIRunID, 1, contracts.AIStreamChunkPayload{
		ChunkIndex: 0,
		Text:       aiText("你好"),
		Done:       false,
	})
	if err != nil {
		t.Fatalf("PublishAIStreamChunkForViewer() error = %v", err)
	}
	pushed := readEnvelope(t, conn)
	if pushed.EventType != "ai.stream.chunk" || pushed.Stream != contracts.WebSocketStreamAiStream || pushed.GameID == nil || string(*pushed.GameID) != ticketGameID {
		t.Fatalf("AI push = %#v", pushed)
	}

	// Same run sent for another viewer is never delivered to this connection.
	err = fanout.PublishAIStreamChunkForViewer(ctx, id.ULIDGenerator{}.New(), ticketGameID, ticketAIRunID, 2, contracts.AIStreamChunkPayload{
		ChunkIndex: 1,
		Text:       aiText("private"),
		Done:       false,
	})
	if err != nil {
		t.Fatalf("PublishAIStreamChunkForViewer(foreign) error = %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err = conn.ReadMessage(); err == nil {
		t.Fatal("connection received another viewer's AI chunk")
	}
}

func TestWebSocketAIProgressSubscription(t *testing.T) {
	_, client, ticketService, apiServer := newPushBridgeTestServer(t)
	defer client.Close()
	ticketService.WithAIAuthorizer(&fakeAIStreamAuthorizer{allow: true})
	ctx := context.Background()
	ticket, err := ticketService.Issue(ctx, ticketUserID, TicketIssueInput{
		RoomID:          ticketRoomID,
		AIJobID:         ticketAIJobID,
		ProtocolVersion: ProtocolVersion,
	})
	if err != nil {
		t.Fatalf("Issue(progress) error = %v", err)
	}
	conn, _, err := dialRealtime(t, newWebsocketURL(apiServer), nil, ProtocolVersion, ticketSubprotocolPrefix+ticket.Ticket)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	_ = readEnvelope(t, conn)
	snapshot := subscribeAndWait(t, conn, "ai_progress.subscribe", map[string]any{
		"ai_job_id":        ticketAIJobID,
		"protocol_version": ProtocolVersion,
	})
	if snapshot.EventType != "ai_progress.snapshot" || snapshot.Stream != contracts.WebSocketStreamAiProgress || snapshot.GameID != nil {
		t.Fatalf("AI progress snapshot = %#v", snapshot)
	}
}

func TestAIFanoutPayloadValidation(t *testing.T) {
	_, client, _, _ := newPushBridgeTestServer(t)
	defer client.Close()
	fanout := NewRedisFanout(client)
	ctx := context.Background()
	if err := fanout.PublishAIProgressForViewer(ctx, ticketUserID, ticketAIJobID, 1, contracts.AIProgressEventPayload{Status: "invalid", ProgressPercent: 1}); err == nil {
		t.Fatal("invalid AI progress accepted")
	}
	if err := fanout.PublishAIStreamChunkForViewer(ctx, ticketUserID, ticketGameID, ticketAIRunID, 1, contracts.AIStreamChunkPayload{ChunkIndex: 0, Done: true}); err == nil {
		t.Fatal("final AI chunk without finish reason accepted")
	}
}

func aiText(value string) *string { return &value }
