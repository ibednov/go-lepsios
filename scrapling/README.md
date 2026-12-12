# scrapling

HTTP client for the self-hosted [scrapling-fetch](https://github.com/ibednov/scrapling-fetch)
sidecar (`POST {baseURL}/fetch`). Products call it over internal HTTP instead of
embedding Scrapling in an API image.

| Import path | Description |
|-------------|-------------|
| `github.com/ibednov/go-lepsios/scrapling` | Remote client (`X-API-Key`, optional concurrency cap) |

Implements `github.com/ibednov/go-lepsios/fetch.Fetcher` so wishimi/api (and later
aggr-api) can switch this backend and the browser sidecar by config.

## HTTP API

- `POST /fetch` — fetch a URL in `http` / `stealth` / `dynamic` mode
- Auth: `X-API-Key: <key>` (the sidecar also accepts `Authorization: Bearer`)

Upstream shop statuses (403 / 468 / 498 antibot) arrive in the JSON `status`
field with HTTP 200 from the sidecar. They are returned on `Result.Status`, not
as transport errors. Use `Result.StatusError()` for a typed `*fetch.StatusError`.

Stealth mode can take ~30s. The client default timeout is **90s** and is
configurable. Server concurrency is 4; set `MaxConcurrent` to cap in-flight
calls on the client (0 = no cap).

## Consumer

```go
c := scrapling.NewFromEnv()
out, err := c.Fetch(ctx, productURL)
if err != nil {
	return err
}
if shopErr := out.StatusError(); shopErr != nil {
	return shopErr
}

full, err := c.FetchRequest(ctx, scrapling.Request{
	URL:      productURL,
	Mode:     scrapling.ModeStealth,
	Selector: ".product",
	Wait:     1500,
})
```

Do not hardcode the sidecar URL or key.

```go
var cfg scrapling.Config
config.MustLoad(&cfg)
c := scrapling.New(cfg.Options())
```

Env:

| Key | Default |
|-----|---------|
| `SCRAPLING_FETCH_URL` | empty (Fetch returns `ErrUnavailable`) |
| `SCRAPLING_FETCH_KEY` | empty (open sidecar / `SCRAPLING_FETCH_API_KEY` alias) |
| `SCRAPLING_FETCH_TIMEOUT` | `90s` |
| `SCRAPLING_FETCH_MAX_CONCURRENT` | `0` (unlimited; sidecar itself caps at 4) |
| `SCRAPLING_FETCH_MODE` | `http` |
