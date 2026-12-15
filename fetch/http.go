package fetch

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultHTTPTimeout = 25 * time.Second
const maxHTTPBody = 8 << 20

// HTTP is a plain GET Fetcher (no antibot). Implements Fetcher.
type HTTP struct {
	Client    *http.Client
	UserAgent string
	Timeout   time.Duration
}

// Fetch GETs url and returns status + body as HTML field.
func (h HTTP) Fetch(ctx context.Context, raw string) (Result, error) {
	client := h.Client
	if client == nil {
		to := h.Timeout
		if to <= 0 {
			to = defaultHTTPTimeout
		}
		client = &http.Client{Timeout: to}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return Result{}, err
	}
	if ua := strings.TrimSpace(h.UserAgent); ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBody))
	if err != nil {
		return Result{}, err
	}
	final := raw
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	headers := map[string]string{}
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			headers[k] = vals[0]
		}
	}
	return Result{
		Status:   resp.StatusCode,
		FinalURL: final,
		HTML:     string(body),
		Headers:  headers,
		Mode:     ModeHTTP,
	}, nil
}

var _ Fetcher = HTTP{}
