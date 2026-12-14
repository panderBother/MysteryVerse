package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage/sqlc"
)

type countingMetrics struct {
	dispatched   int
	retried      int
	deadLettered int
	unknown      int
}

func (m *countingMetrics) Dispatched(string)       { m.dispatched++ }
func (m *countingMetrics) Retried(string)          { m.retried++ }
func (m *countingMetrics) DeadLettered(string)     { m.deadLettered++ }
func (m *countingMetrics) UnknownAggregate(string) { m.unknown++ }

func openOutboxIntegrationDB(t *testing.T) *database.DB {
	t.Helper()

	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN is not set")
	}

	db, err := database.Open(context.Background(), config.MySQLConfig{
		DSN:             dsn,
		MaxOpenConns:    8,
		MaxIdleConns:    4,
		ConnMaxLifetime: time.Minute,
		ConnMaxIdleTime: time.Minute,
		PingTimeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// Remove fixtures left by an aborted prior run. These event types are
	// reserved for this integration suite.
	if _, err := db.SQL().ExecContext(context.Background(), "DELETE FROM outbox_events WHERE event_type IN ('test_outbox_dispatch', 'room_event_dispatch')"); err != nil {
		t.Fatalf("clean stale outbox fixtures error = %v", err)
	}
	// Park unrelated pending rows owned by other suites on this shared test
	// database so this worker cannot claim them, then restore their original
	// availability afterwards. Only aggregates handled by this suite are
	// parked; rows for other aggregates are skipped without being leased.
	parkedRows := map[string]time.Time{}
	parkRows, err := db.SQL().QueryContext(context.Background(),
		"SELECT id, available_at FROM outbox_events WHERE status = 'pending' AND aggregate_type IN ('generation_job', 'room')")
	if err != nil {
		t.Fatalf("select stale pending outbox rows error = %v", err)
	}
	for parkRows.Next() {
		var id string
		var availableAt time.Time
		if err := parkRows.Scan(&id, &availableAt); err != nil {
			parkRows.Close()
			t.Fatalf("scan stale pending outbox row error = %v", err)
		}
		parkedRows[id] = availableAt
	}
	if err := parkRows.Err(); err != nil {
		parkRows.Close()
		t.Fatalf("iterate stale pending outbox rows error = %v", err)
	}
	parkRows.Close()
	for id := range parkedRows {
		if _, err := db.SQL().ExecContext(context.Background(),
			"UPDATE outbox_events SET available_at = UTC_TIMESTAMP(3) + INTERVAL 1 YEAR WHERE id = ?", id); err != nil {
			t.Fatalf("park stale pending outbox row error = %v", err)
		}
	}
	t.Cleanup(func() {
		for id, availableAt := range parkedRows {
			if _, err := db.SQL().ExecContext(context.Background(),
				"UPDATE outbox_events SET available_at = ? WHERE id = ?", availableAt, id); err != nil {
				t.Fatalf("restore parked outbox row error = %v", err)
			}
		}
	})
	return db
}

func insertOutboxEvent(
	t *testing.T,
	db *database.DB,
	eventID string,
	aggregateType string,
	aggregateID string,
	eventType string,
	dedupeKey string,
	status string,
	attempts int,
) {
	t.Helper()

	payload, err := json.Marshal(map[string]any{"ok": true})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	_, err = db.SQL().ExecContext(context.Background(), "DELETE FROM outbox_events WHERE id = ?", eventID)
	if err != nil {
		t.Fatalf("delete stale outbox event error = %v", err)
	}
	_, err = db.SQL().ExecContext(context.Background(), `
INSERT INTO outbox_events (
    id, aggregate_type, aggregate_id, event_type, dedupe_key,
    payload_json, status, attempts, available_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(3))`,
		eventID, aggregateType, aggregateID, eventType, dedupeKey, payload, status, attempts)
	if err != nil {
		t.Fatalf("insert outbox event error = %v", err)
	}
	t.Cleanup(func() {
		_, err := db.SQL().ExecContext(context.Background(), "DELETE FROM outbox_events WHERE id = ?", eventID)
		if err != nil {
			t.Fatalf("delete outbox event error = %v", err)
		}
	})
}

func outboxEventRow(t *testing.T, db *database.DB, eventID string) sqlc.OutboxEvent {
	t.Helper()

	var event sqlc.OutboxEvent
	err := db.SQL().QueryRowContext(context.Background(), `
SELECT id, aggregate_type, aggregate_id, event_type, dedupe_key, payload_json,
       status, attempts, available_at, locked_by, locked_until, published_at,
       created_at, updated_at
FROM outbox_events WHERE id = ?`, eventID).Scan(
		&event.ID,
		&event.AggregateType,
		&event.AggregateID,
		&event.EventType,
		&event.DedupeKey,
		&event.PayloadJson,
		&event.Status,
		&event.Attempts,
		&event.AvailableAt,
		&event.LockedBy,
		&event.LockedUntil,
		&event.PublishedAt,
		&event.CreatedAt,
		&event.UpdatedAt,
	)
	if err != nil {
		t.Fatalf("select outbox event error = %v", err)
	}
	return event
}

func TestOutboxWorkerDispatchesLeasedEvent(t *testing.T) {
	db := openOutboxIntegrationDB(t)
	repo := storage.NewMySQLRepository(db)
	ctx := context.Background()
	eventID := testOutboxID(1001)

	insertOutboxEvent(t, db, eventID, "generation_job", testOutboxID(1002), "test_outbox_dispatch", "test:"+eventID, "pending", 0)

	called := 0
	worker := NewWorker(repo, map[string]Handler{
		"generation_job": HandlerFunc(func(ctx context.Context, event sqlc.OutboxEvent) error {
			called++
			if event.ID != eventID {
				t.Fatalf("event.ID = %s, want %s", event.ID, eventID)
			}
			return nil
		}),
	})

	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce() error = %v end=%s", err, time.Now().UTC().Format(time.RFC3339Nano))
	}
	if result.Claimed != 1 || result.Dispatched != 1 {
		t.Fatalf("result = %#v", result)
	}
	if called != 1 {
		t.Fatalf("called = %d, want 1", called)
	}
	row := outboxEventRow(t, db, eventID)
	if row.Status != "published" || row.Attempts != 1 {
		t.Fatalf("row status/attempts = %s/%d", row.Status, row.Attempts)
	}

	// A published event must never be leased again. Any other pre-existing
	// aggregate is ignored so this assertion remains valid on a shared test DB.
	if _, err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("second RunOnce() error = %v", err)
	}
	row = outboxEventRow(t, db, eventID)
	if row.Status != "published" || row.Attempts != 1 {
		t.Fatalf("second row status/attempts = %s/%d", row.Status, row.Attempts)
	}
}

func TestOutboxWorkerRetriesAndDeadLetters(t *testing.T) {
	db := openOutboxIntegrationDB(t)
	repo := storage.NewMySQLRepository(db)
	ctx := context.Background()
	eventID := testOutboxID(2001)

	insertOutboxEvent(t, db, eventID, "generation_job", testOutboxID(2002), "test_outbox_dispatch", "test:"+eventID, "pending", 0)

	metrics := &countingMetrics{}
	worker := NewWorker(repo, map[string]Handler{
		"generation_job": HandlerFunc(func(ctx context.Context, event sqlc.OutboxEvent) error {
			return errors.New("intentional dispatch failure")
		}),
	}, WithRetryPolicy(time.Millisecond, time.Millisecond, 2), WithMetrics(metrics))

	first, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("first RunOnce() error = %v", err)
	}
	if first.Retried != 1 || first.DeadLettered != 0 {
		t.Fatalf("first result = %#v", first)
	}
	if metrics.retried != 1 || metrics.deadLettered != 0 {
		t.Fatalf("first metrics = %#v", metrics)
	}
	row := outboxEventRow(t, db, eventID)
	if row.Status != "pending" || row.Attempts != 1 {
		t.Fatalf("first row status/attempts = %s/%d", row.Status, row.Attempts)
	}

	time.Sleep(10 * time.Millisecond)
	second, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("second RunOnce() error = %v", err)
	}
	if second.Retried != 0 || second.DeadLettered != 1 {
		t.Fatalf("second result = %#v", second)
	}
	if metrics.retried != 1 || metrics.deadLettered != 1 {
		t.Fatalf("second metrics = %#v", metrics)
	}
	row = outboxEventRow(t, db, eventID)
	if row.Status != "failed" || row.Attempts != 2 {
		t.Fatalf("second row status/attempts = %s/%d", row.Status, row.Attempts)
	}
}

func TestOutboxWorkerConcurrentLeaseDispatchesOnce(t *testing.T) {
	db := openOutboxIntegrationDB(t)
	repo := storage.NewMySQLRepository(db)
	ctx := context.Background()
	eventID := testOutboxID(3001)

	insertOutboxEvent(t, db, eventID, "generation_job", testOutboxID(3002), "test_outbox_dispatch", "test:"+eventID, "pending", 0)

	var mutex sync.Mutex
	called := 0
	handler := HandlerFunc(func(ctx context.Context, event sqlc.OutboxEvent) error {
		mutex.Lock()
		called++
		mutex.Unlock()
		time.Sleep(20 * time.Millisecond)
		return nil
	})
	workers := []*Worker{
		NewWorker(repo, map[string]Handler{"generation_job": handler}),
		NewWorker(repo, map[string]Handler{"generation_job": handler}),
	}

	results := make([]RunResult, len(workers))
	errs := make(chan error, len(workers))
	var waitGroup sync.WaitGroup
	for index, worker := range workers {
		waitGroup.Add(1)
		go func(index int, worker *Worker) {
			defer waitGroup.Done()
			result, err := worker.RunOnce(ctx)
			results[index] = result
			errs <- err
		}(index, worker)
	}
	waitGroup.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("RunOnce() error = %v", err)
		}
	}

	claimedTotal := 0
	for _, result := range results {
		claimedTotal += result.Claimed
	}
	if called != 1 || claimedTotal != 1 {
		t.Fatalf("called/claimedTotal = %d/%d, results=%#v", called, claimedTotal, results)
	}
	row := outboxEventRow(t, db, eventID)
	if row.Status != "published" || row.Attempts != 1 {
		t.Fatalf("row status/attempts = %s/%d", row.Status, row.Attempts)
	}
}

func TestOutboxWorkerLeavesUnknownAggregatePending(t *testing.T) {
	db := openOutboxIntegrationDB(t)
	repo := storage.NewMySQLRepository(db)
	ctx := context.Background()
	eventID := testOutboxID(4001)

	insertOutboxEvent(t, db, eventID, "room", testOutboxID(4002), "room_event_dispatch", "test:"+eventID, "pending", 0)

	worker := NewWorker(repo, map[string]Handler{
		"generation_job": HandlerFunc(func(ctx context.Context, event sqlc.OutboxEvent) error {
			t.Fatal("unknown aggregate should not be dispatched")
			return nil
		}),
	})

	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce() error = %v end=%s", err, time.Now().UTC().Format(time.RFC3339Nano))
	}
	if result.Unknown < 1 || result.Claimed != 0 || result.Dispatched != 0 {
		t.Fatalf("result = %#v", result)
	}
	row := outboxEventRow(t, db, eventID)
	if row.Status != "pending" || row.Attempts != 0 {
		t.Fatalf("row status/attempts = %s/%d", row.Status, row.Attempts)
	}
}

func TestOutboxWorkerRecoversExpiredLease(t *testing.T) {
	db := openOutboxIntegrationDB(t)
	repo := storage.NewMySQLRepository(db)
	ctx := context.Background()
	eventID := testOutboxID(5001)

	insertOutboxEvent(t, db, eventID, "generation_job", testOutboxID(5002), "test_outbox_dispatch", "test:"+eventID, "pending", 0)
	if _, err := db.SQL().ExecContext(ctx, `
UPDATE outbox_events
SET locked_by = 'expired-worker',
    locked_until = UTC_TIMESTAMP(3) - INTERVAL 1 SECOND,
    attempts = 0
WHERE id = ?`, eventID); err != nil {
		t.Fatalf("expire lease error = %v", err)
	}

	called := 0
	worker := NewWorker(repo, map[string]Handler{
		"generation_job": HandlerFunc(func(ctx context.Context, event sqlc.OutboxEvent) error {
			if event.ID == eventID {
				called++
			}
			return nil
		}),
	})
	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if result.Claimed < 1 || result.Dispatched < 1 {
		t.Fatalf("result = %#v", result)
	}
	if called != 1 {
		t.Fatalf("called = %d, want 1", called)
	}
	row := outboxEventRow(t, db, eventID)
	if row.Status != "published" || row.Attempts != 1 {
		t.Fatalf("row status/attempts = %s/%d", row.Status, row.Attempts)
	}
}
func testOutboxID(seed int) string {
	return fmt.Sprintf("01HW%022d", seed)
}
