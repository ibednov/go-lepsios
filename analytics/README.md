# analytics

Non-blocking Umami HTTP tracker (`POST {UMAMI_URL}/api/send`). Empty `UMAMI_URL` or
`UMAMI_WEBSITE_ID` yields a no-op client: no goroutine, no network.

```go
import "github.com/ibednov/go-lepsios/analytics"

tracker := analytics.NewFromEnv()
defer tracker.Close()

ctx := analytics.WithPage(ctx, "/signup", "app.example.com")
tracker.Track(ctx, "signup", map[string]any{"plan": "free"})
```

Or load via `github.com/ibednov/go-lepsios/config`:

```go
var cfg analytics.Config
config.MustLoad(&cfg)
tracker := analytics.New(cfg)
```

| Env | Purpose |
|-----|---------|
| `UMAMI_URL` | Umami origin, no trailing path |
| `UMAMI_WEBSITE_ID` | Website UUID from Umami |

`Track` enqueues and returns immediately. A full buffer drops the event. `Close`
flushes the queue. Request context cancellation does not abort a send already
queued. Do not put emails, IPs, tokens, or cookies in event data; matching keys
and values are stripped.
