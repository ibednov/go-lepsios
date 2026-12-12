// Package retention deletes old rows in batches according to per-table rules.
// Retention days are read from environment variables; the package has no
// built-in table names or day values.
package retention

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// DefaultBatchSize is the number of rows removed per DELETE statement.
const DefaultBatchSize = 5000

var (
	// ErrNilDB is returned when Run is called with a nil db.
	ErrNilDB = errors.New("retention: nil db")
	// ErrInvalidIdent is returned when a table or column name is not a safe identifier.
	ErrInvalidIdent = errors.New("retention: invalid identifier")
	// ErrInvalidDays is returned when DaysEnv is missing or its value is not a non-negative integer.
	ErrInvalidDays = errors.New("retention: invalid retention days")
	// ErrInvalidBatch is returned when WithBatchSize is given a non-positive size.
	ErrInvalidBatch = errors.New("retention: invalid batch size")
	// ErrInvalidCondition is returned when Condition cannot be used as a WHERE fragment.
	ErrInvalidCondition = errors.New("retention: invalid extra condition")
)

var identRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Rule describes one table to prune.
//
// DaysEnv names the environment variable that holds retention in days.
// An empty or "0" value means the rule is skipped (nothing is deleted).
type Rule struct {
	Table           string
	TimestampColumn string
	// Condition is optional extra SQL ANDed into the delete, e.g. status = 'sent'.
	// It is trusted configuration, not user input.
	Condition string
	DaysEnv   string
}

// DB executes SQL. *sql.DB satisfies it.
// For pgxpool.Pool, wrap pool.Exec with Adapt, or use pgx/stdlib.OpenDBFromPool.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Option configures Run.
type Option func(*options)

type options struct {
	batchSize int
}

// WithBatchSize overrides DefaultBatchSize. n must be > 0.
func WithBatchSize(n int) Option {
	return func(o *options) {
		o.batchSize = n
	}
}

// Adapt wraps an Exec function that returns rows affected.
// Use it with pgxpool without importing pgx into this package:
//
//	db := retention.Adapt(func(ctx context.Context, q string, args ...any) (int64, error) {
//		tag, err := pool.Exec(ctx, q, args...)
//		if err != nil {
//			return 0, err
//		}
//		return tag.RowsAffected(), nil
//	})
func Adapt(exec func(ctx context.Context, query string, args ...any) (int64, error)) DB {
	if exec == nil {
		return nil
	}
	return funcDB{exec: exec}
}

type funcDB struct {
	exec func(ctx context.Context, query string, args ...any) (int64, error)
}

func (f funcDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	n, err := f.exec(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return rowsAffected(n), nil
}

type rowsAffected int64

func (r rowsAffected) LastInsertId() (int64, error) {
	return 0, errors.New("retention: LastInsertId is not supported")
}

func (r rowsAffected) RowsAffected() (int64, error) {
	return int64(r), nil
}

// Run deletes rows older than each rule's configured retention.
// It loops in batches until a batch deletes fewer than batch-size rows,
// then logs the total deleted for that rule.
func Run(ctx context.Context, db DB, rules []Rule, logger zerolog.Logger, opts ...Option) error {
	if db == nil {
		return ErrNilDB
	}
	o := options{batchSize: DefaultBatchSize}
	for _, opt := range opts {
		opt(&o)
	}
	if o.batchSize <= 0 {
		return ErrInvalidBatch
	}

	for _, rule := range rules {
		if err := runRule(ctx, db, rule, logger, o.batchSize); err != nil {
			return err
		}
	}
	return nil
}

func runRule(ctx context.Context, db DB, rule Rule, logger zerolog.Logger, batchSize int) error {
	table, err := quoteQualified(rule.Table)
	if err != nil {
		return err
	}
	column, err := quoteColumn(rule.TimestampColumn)
	if err != nil {
		return err
	}
	cond, err := normalizeCondition(rule.Condition)
	if err != nil {
		return err
	}
	days, skip, err := parseDays(rule.DaysEnv)
	if err != nil {
		return err
	}
	if skip {
		logger.Info().
			Str("table", rule.Table).
			Str("env", rule.DaysEnv).
			Msg("retention.skip")
		return nil
	}

	query := buildDeleteSQL(table, column, cond)
	cutoff := time.Now().UTC().AddDate(0, 0, -days)

	var deleted int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		res, err := db.ExecContext(ctx, query, cutoff, batchSize)
		if err != nil {
			logger.Error().Err(err).Str("table", rule.Table).Msg("retention.failed")
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		deleted += n
		if n == 0 || n < int64(batchSize) {
			break
		}
	}

	logger.Info().
		Str("table", rule.Table).
		Str("env", rule.DaysEnv).
		Int("days", days).
		Int64("deleted", deleted).
		Msg("retention.deleted")
	return nil
}

func buildDeleteSQL(table, column, condition string) string {
	var b strings.Builder
	b.WriteString("DELETE FROM ")
	b.WriteString(table)
	b.WriteString(" WHERE ctid IN (SELECT ctid FROM ")
	b.WriteString(table)
	b.WriteString(" WHERE ")
	b.WriteString(column)
	b.WriteString(" < $1")
	if condition != "" {
		b.WriteString(" AND (")
		b.WriteString(condition)
		b.WriteString(")")
	}
	b.WriteString(" LIMIT $2)")
	return b.String()
}

func parseDays(envName string) (days int, skip bool, err error) {
	if strings.TrimSpace(envName) == "" {
		return 0, false, fmt.Errorf("%w: empty env name", ErrInvalidDays)
	}
	if !identRE.MatchString(envName) {
		return 0, false, fmt.Errorf("%w: env name %q", ErrInvalidDays, envName)
	}
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		return 0, true, nil
	}
	n, convErr := strconv.Atoi(raw)
	if convErr != nil || n < 0 {
		return 0, false, fmt.Errorf("%w: %s=%q", ErrInvalidDays, envName, raw)
	}
	if n == 0 {
		return 0, true, nil
	}
	return n, false, nil
}

func normalizeCondition(raw string) (string, error) {
	c := strings.TrimSpace(raw)
	if c == "" {
		return "", nil
	}
	if strings.Contains(c, ";") {
		return "", fmt.Errorf("%w: must not contain ';'", ErrInvalidCondition)
	}
	return c, nil
}

func quoteQualified(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("%w: empty table name", ErrInvalidIdent)
	}
	parts := strings.Split(name, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("%w: %q", ErrInvalidIdent, name)
	}
	quoted := make([]string, len(parts))
	for i, p := range parts {
		if !identRE.MatchString(p) {
			return "", fmt.Errorf("%w: %q", ErrInvalidIdent, name)
		}
		quoted[i] = quoteIdent(p)
	}
	return strings.Join(quoted, "."), nil
}

func quoteColumn(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !identRE.MatchString(name) {
		return "", fmt.Errorf("%w: %q", ErrInvalidIdent, name)
	}
	return quoteIdent(name), nil
}

func quoteIdent(p string) string {
	return `"` + strings.ReplaceAll(p, `"`, `""`) + `"`
}
