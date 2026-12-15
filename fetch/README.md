# fetch

Shared page-fetch contract for Alepsios backends. A `Fetcher` loads one URL and
returns status, final URL, HTML, and headers.

Shop antibot statuses (403 / 468 / 498) stay in `Result.Status`. They are not
transport errors. Call `Result.StatusError()` when a typed `*StatusError` is
needed.

```go
import (
	"github.com/ibednov/go-lepsios/browser"
	"github.com/ibednov/go-lepsios/fetch"
	"github.com/ibednov/go-lepsios/scrapling"
)

var pages fetch.Fetcher
switch backend {
case "scrapling":
	pages = scrapling.New(scrapling.Options{
		BaseURL: os.Getenv("SCRAPLING_FETCH_URL"),
		APIKey:  os.Getenv("SCRAPLING_FETCH_KEY"),
	})
default:
	pages = browser.NewRemote(os.Getenv("PARSER_BROWSER_URL"), os.Getenv("PARSER_BROWSER_TOKEN"), 90*time.Second)
}

out, err := pages.Fetch(ctx, productURL)
if err != nil {
	return err // sidecar down, auth, decode
}
if shopErr := out.StatusError(); shopErr != nil {
	return shopErr // 403/468/498 in the page status
}
```

| Backend | Module | Notes |
|---------|--------|-------|
| plain HTTP | this module `fetch.HTTP` | stdlib GET; recipe `fetch: http` |
| scrapling-fetch | `github.com/ibednov/go-lepsios/scrapling` | `POST {baseURL}/fetch`; modes stealth/dynamic/http |
| wishimi-browser | `github.com/ibednov/go-lepsios/browser` | `Fetch` uses `FetchInPage(url, url)`; recipe `fetch: browser` |

Recipe/source field **`fetch`**: `http` | `stealth` | `dynamic` | `browser` — see `NormalizeMode` / `ValidMode` / `NeedsRemote`.

URLs and keys come from config. Neither module hardcodes a host or token.
