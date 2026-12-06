package logging_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/audit"
)

// covers: F-logging-002, F-logging-009
func TestAuditSQLSinkRecordInTransaction(t *testing.T) {
	app := harness.New(t)
	sink := audit.NewSQLSink(app.DB)
	ctx := context.Background()
	if err := sink.EnsureSchema(ctx); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	// Record inside a transaction that commits.
	tx, err := app.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTx: %v", err)
	}
	ev := audit.Event{
		ActorID:       "user-1",
		ActorKind:     "user",
		Operation:     "create",
		Model:         "order",
		ObjectID:      "42",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: "corr-1",
		Source:        "test",
	}
	if err := audit.Record(ctx, sink, tx, ev, audit.FailClosed, audit.Options{}); err != nil {
		_ = tx.Rollback()
		t.Fatalf("Record: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	var count int
	row := app.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_audit_events WHERE correlation_id = $1 AND operation = $2 AND object_id = $3", "corr-1", "create", "42")
	if err := row.Scan(&count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1 committed audit row", count)
	}

	// Record inside a transaction that rolls back - event must not persist.
	tx2, err := app.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTx2: %v", err)
	}
	ev2 := ev
	ev2.CorrelationID = "corr-rollback"
	ev2.ObjectID = "99"
	if err := sink.Record(ctx, tx2, ev2); err != nil {
		_ = tx2.Rollback()
		t.Fatalf("Record in tx2: %v", err)
	}
	if err := tx2.Rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	var count2 int
	row2 := app.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_audit_events WHERE correlation_id = $1", "corr-rollback")
	if err := row2.Scan(&count2); err != nil {
		t.Fatalf("query2: %v", err)
	}
	if count2 != 0 {
		t.Fatalf("rolled back audit row persisted, count=%d", count2)
	}
}

type failingSink struct{ err error }

func (f failingSink) Record(ctx context.Context, tx audit.DBTX, event audit.Event) error {
	return f.err
}

// covers: F-logging-002, F-logging-010
func TestAuditRecordFailClosedAndFailOpen(t *testing.T) {
	ctx := context.Background()
	sinkErr := errors.New("sink broken")
	ev := audit.Event{Operation: "delete", Outcome: audit.OutcomeFailed, CorrelationID: "corr-fail"}

	// FailClosed (default zero value) returns the error.
	err := audit.Record(ctx, failingSink{err: sinkErr}, nil, ev, audit.FailClosed, audit.Options{})
	if err == nil {
		t.Fatalf("expected error on FailClosed")
	}
	if !errors.Is(err, sinkErr) {
		t.Fatalf("error = %v, want wrapped sink error", err)
	}

	// FailOpen logs and counts sink failures while allowing the operation to continue.
	counter := &audit.Counter{}
	var logBuf stringsBuilder
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	err = audit.Record(ctx, failingSink{err: sinkErr}, nil, ev, audit.FailOpen, audit.Options{Logger: logger, Counter: counter})
	if err != nil {
		t.Fatalf("FailOpen should not return error, got: %v", err)
	}
	if counter.Count() != 1 {
		t.Fatalf("counter = %d, want 1", counter.Count())
	}
	logged := logBuf.String()
	if !strings.Contains(logged, "corr-fail") {
		t.Fatalf("FailOpen log missing correlation_id: %s", logged)
	}
	if !strings.Contains(logged, "audit write failed") {
		t.Fatalf("FailOpen log missing message: %s", logged)
	}

	// Second failure increments counter.
	err = audit.Record(ctx, failingSink{err: sinkErr}, nil, ev, audit.FailOpen, audit.Options{Logger: logger, Counter: counter})
	if err != nil {
		t.Fatalf("FailOpen second: %v", err)
	}
	if counter.Count() != 2 {
		t.Fatalf("counter = %d, want 2", counter.Count())
	}
}

type stringsBuilder struct{ b []byte }

func (s *stringsBuilder) Write(p []byte) (int, error) { s.b = append(s.b, p...); return len(p), nil }
func (s *stringsBuilder) String() string              { return string(s.b) }
