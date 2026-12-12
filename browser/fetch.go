package browser

import (
	"context"

	"github.com/ibednov/go-lepsios/fetch"
)

func snapshotResult(pageURL string, snap PageSnapshot) fetch.Result {
	html := string(snap.HTML)
	if html == "" {
		html = string(snap.Body)
	}
	return fetch.Result{
		Status:   snap.Status,
		FinalURL: pageURL,
		HTML:     html,
	}
}

// Fetch implements fetch.Fetcher via FetchInPage(url, url). The sidecar does
// not return response headers or a distinct final URL.
func (c *RemoteClient) Fetch(ctx context.Context, url string) (fetch.Result, error) {
	snap, err := c.FetchInPage(ctx, url, url)
	if err != nil {
		return fetch.Result{}, err
	}
	return snapshotResult(url, snap), nil
}

// Fetch implements fetch.Fetcher via FetchInPage(url, url).
func (c *Client) Fetch(ctx context.Context, url string) (fetch.Result, error) {
	snap, err := c.FetchInPage(ctx, url, url)
	if err != nil {
		return fetch.Result{}, err
	}
	return snapshotResult(url, snap), nil
}

// Fetch implements fetch.Fetcher via FetchInPage(url, url).
func (g *Gate) Fetch(ctx context.Context, url string) (fetch.Result, error) {
	snap, err := g.FetchInPage(ctx, url, url)
	if err != nil {
		return fetch.Result{}, err
	}
	return snapshotResult(url, snap), nil
}

var (
	_ fetch.Fetcher = (*RemoteClient)(nil)
	_ fetch.Fetcher = (*Client)(nil)
	_ fetch.Fetcher = (*Gate)(nil)
)
