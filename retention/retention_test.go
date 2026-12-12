package retention

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/rs/zerolog"
)

func TestQuoteQualified(t *testing.T) {
	got, err := quoteQualified("public.events")
	if err != nil {
		t.Fatal(err)
	}
	if got != `"public"."events"` {
		t.Fatalf("got %s", got)
	}
}

func TestRejectsUnsafeIdentifiers(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	cases := []Rule{
		{Table: `events;DROP TABLE events`, TimestampColumn: "created_at", DaysEnv: "RETENTION_X_DAYS"},
		{Table: `events" --`, TimestampColumn: "created_at", DaysEnv: "RETENTION_X_DAYS"},
		{Table: "", TimestampColumn: "created_at", DaysEnv: "RETENTION_X_DAYS"},
		{Table: "events", TimestampColumn: "created_at;1", DaysEnv: "RETENTION_X_DAYS"},
		{Table: "a.b.c", TimestampColumn: "created_at", DaysEnv: "RETENTION_X_DAYS"},
		{Table: "events", TimestampColumn: "public.created_at", DaysEnv: "RETENTION_X_DAYS"},
	}
	t.Setenv("RETENTION_X_DAYS", "7")
	for _, rule := range cases {
		err := Run(context.Background(), db, []Rule{rule}, zerolog.Nop())
		if !errors.Is(err, ErrInvalidIdent) {
			t.Fatalf("table=%q col=%q: got %v, want ErrInvalidIdent", rule.Table, rule.TimestampColumn, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsStackedCondition(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	t.Setenv("RETENTION_X_DAYS", "7")

	err = Run(context.Background(), db, []Rule{{
		Table:           "events",
		TimestampColumn: "created_at",
		Condition:       "status = 'sent'; DROP TABLE events",
		DaysEnv:         "RETENTION_X_DAYS",
	}}, zerolog.Nop())
	if !errors.Is(err, ErrInvalidCondition) {
		t.Fatalf("got %v, want ErrInvalidCondition", err)
	}
}

func TestSkipEmptyAndZeroEnv(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	t.Setenv("RETENTION_EMPTY_DAYS", "")
	t.Setenv("RETENTION_ZERO_DAYS", "0")

	var buf bytes.Buffer
	logger := zerolog.New(&buf)
	err = Run(context.Background(), db, []Rule{
		{Table: "events", TimestampColumn: "created_at", DaysEnv: "RETENTION_EMPTY_DAYS"},
		{Table: "audit_log", TimestampColumn: "created_at", DaysEnv: "RETENTION_ZERO_DAYS"},
	}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Count(out, "retention.skip") != 2 {
		t.Fatalf("expected 2 skip logs, got %s", out)
	}
}

func TestInvalidDays(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	rule := Rule{Table: "events", TimestampColumn: "created_at", DaysEnv: "RETENTION_BAD_DAYS"}

	err = Run(context.Background(), db, []Rule{{Table: "events", TimestampColumn: "created_at", DaysEnv: ""}}, zerolog.Nop())
	if !errors.Is(err, ErrInvalidDays) {
		t.Fatalf("empty env name: got %v", err)
	}

	t.Setenv("RETENTION_BAD_DAYS", "nope")
	err = Run(context.Background(), db, []Rule{rule}, zerolog.Nop())
	if !errors.Is(err, ErrInvalidDays) {
		t.Fatalf("non-int: got %v", err)
	}

	t.Setenv("RETENTION_BAD_DAYS", "-3")
	err = Run(context.Background(), db, []Rule{rule}, zerolog.Nop())
	if !errors.Is(err, ErrInvalidDays) {
		t.Fatalf("negative: got %v", err)
	}
}

func TestRunBatchesUntilDone(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	t.Setenv("RETENTION_EVENTS_DAYS", "30")

	query := `DELETE FROM "events" WHERE ctid IN (SELECT ctid FROM "events" WHERE "created_at" < $1 LIMIT $2)`
	mock.ExpectExec(query).WithArgs(sqlmock.AnyArg(), 5000).WillReturnResult(sqlmock.NewResult(0, 5000))
	mock.ExpectExec(query).WithArgs(sqlmock.AnyArg(), 5000).WillReturnResult(sqlmock.NewResult(0, 100))

	var buf bytes.Buffer
	logger := zerolog.New(&buf)
	err = Run(context.Background(), db, []Rule{{
		Table:           "events",
		TimestampColumn: "created_at",
		DaysEnv:         "RETENTION_EVENTS_DAYS",
	}}, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"deleted":5100`) {
		t.Fatalf("expected deleted=5100 in %s", out)
	}
	if !strings.Contains(out, "retention.deleted") {
		t.Fatalf("expected retention.deleted in %s", out)
	}
}

func TestRunWithConditionAndBatchSize(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	t.Setenv("RETENTION_OUTBOX_DAYS", "7")

	query := `DELETE FROM "public"."search_sync_outbox" WHERE ctid IN (SELECT ctid FROM "public"."search_sync_outbox" WHERE "updated_at" < $1 AND (status = 'sent') LIMIT $2)`
	mock.ExpectExec(query).WithArgs(sqlmock.AnyArg(), 2).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(query).WithArgs(sqlmock.AnyArg(), 2).WillReturnResult(sqlmock.NewResult(0, 0))

	err = Run(context.Background(), db, []Rule{{
		Table:           "public.search_sync_outbox",
		TimestampColumn: "updated_at",
		Condition:       "status = 'sent'",
		DaysEnv:         "RETENTION_OUTBOX_DAYS",
	}}, zerolog.Nop(), WithBatchSize(2))
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNilDBAndBadBatch(t *testing.T) {
	err := Run(context.Background(), nil, nil, zerolog.Nop())
	if !errors.Is(err, ErrNilDB) {
		t.Fatalf("got %v", err)
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	err = Run(context.Background(), db, nil, zerolog.Nop(), WithBatchSize(0))
	if !errors.Is(err, ErrInvalidBatch) {
		t.Fatalf("got %v", err)
	}
}

func TestAdaptAndContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Setenv("RETENTION_EVENTS_DAYS", "1")

	calls := 0
	db := Adapt(func(ctx context.Context, query string, args ...any) (int64, error) {
		calls++
		return 0, nil
	})
	err := Run(ctx, db, []Rule{{
		Table:           "events",
		TimestampColumn: "created_at",
		DaysEnv:         "RETENTION_EVENTS_DAYS",
	}}, zerolog.Nop())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if calls != 0 {
		t.Fatalf("exec called %d times, want 0", calls)
	}

	if Adapt(nil) != nil {
		t.Fatal("Adapt(nil) should return nil")
	}

	var gotQuery string
	var gotArgs []any
	live := Adapt(func(_ context.Context, query string, args ...any) (int64, error) {
		gotQuery = query
		gotArgs = args
		return 3, nil
	})
	t.Setenv("RETENTION_EVENTS_DAYS", "9")
	var buf bytes.Buffer
	err = Run(context.Background(), live, []Rule{{
		Table:           "events",
		TimestampColumn: "created_at",
		DaysEnv:         "RETENTION_EVENTS_DAYS",
	}}, zerolog.New(&buf), WithBatchSize(10))
	if err != nil {
		t.Fatal(err)
	}
	want := `DELETE FROM "events" WHERE ctid IN (SELECT ctid FROM "events" WHERE "created_at" < $1 LIMIT $2)`
	if gotQuery != want {
		t.Fatalf("query=%s", gotQuery)
	}
	if len(gotArgs) != 2 {
		t.Fatalf("args=%v", gotArgs)
	}
	if gotArgs[1] != 10 {
		t.Fatalf("batch arg=%v", gotArgs[1])
	}
	if !strings.Contains(buf.String(), `"deleted":3`) {
		t.Fatalf("log=%s", buf.String())
	}
}
