# telemetry

GlitchTip error and performance reporting via `sentry-go`. Empty `GLITCHTIP_DSN`
skips `sentry.Init`: middleware is a pass-through and `CaptureException` is a
no-op.

go-lepsios HTTP servers use Gin (`httpx`). This package also wraps `net/http`.

```go
import "github.com/ibednov/go-lepsios/telemetry"

tel, err := telemetry.NewFromEnv()
if err != nil { return err }
defer tel.Flush()

engine := httpx.ProvideEngine(cfg, bundle, logger)
engine.Use(tel.Gin())

http.ListenAndServe(":8080", tel.Middleware(mux))

tel.CaptureException(err)
```

Or load via `github.com/ibednov/go-lepsios/config`:

```go
var cfg telemetry.Config
config.MustLoad(&cfg)
tel, err := telemetry.New(cfg)
```

| Env | Purpose |
|-----|---------|
| `GLITCHTIP_DSN` | GlitchTip DSN (Sentry-compatible) |
| `APP_ENV` | Environment name (`local`, `prod`, …) |
| `RELEASE` | Build/release identifier |
| `TRACES_SAMPLE_RATE` | Optional; default `0.1` when DSN is set. Negative disables traces |

`BeforeSend` strips emails, IPs, auth headers, tokens, and cookies. Flush on
process shutdown so in-flight events are delivered.
