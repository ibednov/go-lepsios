package fetch

import "context"

// Result is a fetched page. Non-2xx shop statuses (403/468/498 antibot) stay
// in Status; they are not transport errors. Use StatusError() to opt into a
// typed error.
type Result struct {
	Status   int
	FinalURL string
	HTML     string
	Headers  map[string]string
	Mode     string
}

// Fetcher loads a URL and returns the final page. Implementations are the
// scrapling-fetch client and the browser sidecar remote client.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (Result, error)
}

// OK reports a 2xx shop status. Status 0 (unknown) is not OK.
func (r Result) OK() bool {
	return r.Status >= 200 && r.Status < 300
}

// StatusError returns a typed *StatusError when Status is a known non-2xx
// shop status. Transport failures are returned by Fetch itself, not here.
func (r Result) StatusError() error {
	if r.OK() || r.Status == 0 {
		return nil
	}
	return &StatusError{Status: r.Status, FinalURL: r.FinalURL, Mode: r.Mode}
}
