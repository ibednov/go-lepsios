# go-lepsios

Multi-module Go infrastructure library for Alepsios backend services.

## Modules

| Module | Import path | Description |
|--------|-------------|-------------|
| `log` | `github.com/ibednov/go-lepsios/log` | Structured logging (`zerolog`) |
| `i18n` | `github.com/ibednov/go-lepsios/i18n` | Localization bundle |
| `httpx` | `github.com/ibednov/go-lepsios/httpx` | Gin engine, middleware, API responses |
| `currency` | `github.com/ibednov/go-lepsios/currency` | ISO codes, official rates, BYN-hub converter |
| `exchange` | `github.com/ibednov/go-lepsios/exchange` | Country → FX provider registry (NBRB for BY) + day cache |
| `money` | `github.com/ibednov/go-lepsios/money` | Parse/format amounts in integer cents |
| `dates` | `github.com/ibednov/go-lepsios/dates` | DD.MM.YYYY parse + named period bounds |
| `files` | `github.com/ibednov/go-lepsios/files` | File storage adapter (local / S3-MinIO; optional object Content-Type and Cache-Control on create) |
| `mailer` | `github.com/ibednov/go-lepsios/mailer` | Transactional email strategy router (SMTP, Resend) |
| `crypto` | `github.com/ibednov/go-lepsios/crypto` | AES-GCM, token hash, backup codes |
| `auth` | `github.com/ibednov/go-lepsios/auth` | Authentication mechanisms, sessions, and product-neutral recovery-link orchestration (`auth/recovery`) |
| `redis` | `github.com/ibednov/go-lepsios/redis` | Redis client from small Config |
| `migrate` | `github.com/ibednov/go-lepsios/migrate` | Pre-migrate `pg_dump` backup via `files.Adapter` |
| `retention` | `github.com/ibednov/go-lepsios/retention` | Batched deletion of old rows; days from env, no hardcoded tables |
| `apperr` | `github.com/ibednov/go-lepsios/apperr` | Structured app error + HTTP mapper hook |
| `audit` | `github.com/ibednov/go-lepsios/audit` | Actor-action audit log (`who did what`) |
| `analytics` | `github.com/ibednov/go-lepsios/analytics` | Umami HTTP event tracker (async queue; no-op if unset) |
| `telemetry` | `github.com/ibednov/go-lepsios/telemetry` | GlitchTip/Sentry errors, panics, traces (no-op if unset) |
| `billing` | `github.com/ibednov/go-lepsios/billing` | Payment intents, strategies (`admin_confirm`), subscription/purchase/entitlements |
| `browser` | `github.com/ibednov/go-lepsios/browser` | Headless Chromium sidecar (fetch-in-page / capture-json over internal HTTP); implements `fetch.Fetcher` |
| `fetch` | `github.com/ibednov/go-lepsios/fetch` | Shared page-fetch contract (`Fetcher`: status, final URL, HTML, headers) |
| `scrapling` | `github.com/ibednov/go-lepsios/scrapling` | scrapling-fetch sidecar client (`POST /fetch`; http/stealth/dynamic) |
| `featureflags` | `github.com/ibednov/go-lepsios/featureflags` | Per-subject flag key helpers (normalize/merge) |
| `chat` | `github.com/ibednov/go-lepsios/chat` | Chat rooms, members, soft-deletable messages |
| `centrifugo` | `github.com/ibednov/go-lepsios/centrifugo` | Centrifugo HTTP API publisher client |
| `mcpx` | `github.com/ibednov/go-lepsios/mcpx` | Reusable MCP server building blocks: key secrets, scopes, auth middleware, stateless Streamable HTTP handler, read/write tool registration, coded errors, date-range + pagination helpers |
| `geoip` | `github.com/ibednov/go-lepsios/geoip` | Local MaxMind GeoLite2 country lookup for public IP addresses |

| `parser` | `github.com/ibednov/go-lepsios/parser` | Universal product URL parsers (card/price/image; recipe + native strategies) |
| `crawler` | `github.com/ibednov/go-lepsios/crawler` | Catalog crawlers (Discover/Fetch); optional reuse of parser for page extract |


`search.Index.Search` and `search.Index.Suggest` accept `RequireAllTerms` to
require every query term. The Meilisearch adapter maps it to
`matchingStrategy: "all"`. The default remains unchanged for requests that do
not set the option, including `MultiSearch`.

Prefix rule: SaaS billing lives under `billing/*`. Future goods shop → `commerce/*` (never a bare `catalog`).

## Local development

```bash
make tools   # once: installs golangci-lint (needs $GOPATH/bin in PATH)
make tidy
make test
make lint
```

### Consumer `replace` (dev)

```go
// eco-back/go.mod
replace github.com/ibednov/go-lepsios/log => ../go-lepsios/log
```

Or add both repos to a shared `go.work`.

## Versioning

Semver tags per module: `log/v0.1.0`, `httpx/v0.1.0`, etc.

## License

[PolyForm Noncommercial License 1.0.0](LICENSE). Free for noncommercial use; commercial use requires the author's written permission — contact via [alexbednov.dev](https://alexbednov.dev). See [CONTRIBUTING.md](CONTRIBUTING.md).
