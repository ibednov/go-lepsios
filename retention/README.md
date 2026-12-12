# retention

Batched deletion of old PostgreSQL rows. Each rule names a table, a timestamp
column, an optional extra `WHERE` fragment, and an environment variable that
holds retention in days. Empty or `0` env value means the rule is skipped.

There are no built-in table names or day values.

```go
import (
	"github.com/ibednov/go-lepsios/db"
	"github.com/ibednov/go-lepsios/log"
	"github.com/ibednov/go-lepsios/retention"
	"github.com/rs/zerolog"
)

sqlDB, err := db.ProvideDB(db.DBConfig{URL: os.Getenv("DATABASE_URL")})
if err != nil {
	return err
}

rules := []retention.Rule{
	{
		Table:           "scraper_run_events",
		TimestampColumn: "created_at",
		DaysEnv:         "RETENTION_SCRAPER_RUN_EVENTS_DAYS",
	},
	{
		Table:           "search_sync_outbox",
		TimestampColumn: "updated_at",
		Condition:       "status = 'sent'",
		DaysEnv:         "RETENTION_SEARCH_SYNC_OUTBOX_DAYS",
	},
}

logger := log.FromContext(ctx) // zerolog.Logger
err = retention.Run(ctx, sqlDB, rules, logger) // batches of 5000
// err = retention.Run(ctx, sqlDB, rules, logger, retention.WithBatchSize(1000))
```

`Run` loops until a batch deletes fewer rows than the batch size, then logs
`retention.deleted` with the total for that rule (`retention.skip` when the
env is empty or `0`).

Table and column names are validated and quoted; they must be PostgreSQL
identifiers (`schema.table` is allowed). Extra conditions are trusted config
and must not contain `;`.

## pgxpool

`*sql.DB` implements `retention.DB`. A `*pgxpool.Pool` can be adapted without
a pgx import in this module:

```go
db := retention.Adapt(func(ctx context.Context, q string, args ...any) (int64, error) {
	tag, err := pool.Exec(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
})
err := retention.Run(ctx, db, rules, zerolog.Nop())
```

Or open `*sql.DB` from the pool with `pgx/stdlib.OpenDBFromPool`.
