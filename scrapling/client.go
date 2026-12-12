package scrapling

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/ibednov/go-lepsios/fetch"
)

const remotePathFetch = "/fetch"

// Client talks to a scrapling-fetch sidecar over HTTP. It does not start
// Chromium or Scrapling.
type Client struct {
	opts Options
	http *http.Client
	sem  chan struct{}
}

// Request is the scrapling-fetch POST /fetch body. Timeout and Wait are
// milliseconds. Zero values are omitted so the sidecar default applies,
// except Timeout: the client sends its own deadline in ms when unset.
type Request struct {
	URL        string
	Mode       Mode
	Wait       int
	Selector   string
	Timeout    int
	Headers    map[string]string
	Cookies    map[string]string
	Proxy      string
	RenderJSON bool
}

// Response is the sidecar JSON plus fields the common Fetcher does not need.
type Response struct {
	fetch.Result
	Text      string
	ProxyUsed string
}

type fetchRequest struct {
	URL        string            `json:"url"`
	Mode       string            `json:"mode,omitempty"`
	Wait       *int              `json:"wait,omitempty"`
	Selector   string            `json:"selector,omitempty"`
	Timeout    *int              `json:"timeout,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Cookies    map[string]string `json:"cookies,omitempty"`
	Proxy      string            `json:"proxy,omitempty"`
	RenderJSON bool              `json:"render_json,omitempty"`
}

type fetchResponse struct {
	Status    int               `json:"status"`
	FinalURL  string            `json:"final_url"`
	HTML      *string           `json:"html"`
	Text      *string           `json:"text"`
	Headers   map[string]string `json:"headers"`
	Mode      string            `json:"mode"`
	ProxyUsed *string           `json:"proxy_used"`
}

type remoteErrorResponse struct {
	Detail json.RawMessage `json:"detail"`
	Error  string          `json:"error"`
}

// New builds a client. Empty BaseURL is allowed; Fetch then returns
// ErrUnavailable. MaxConcurrent <= 0 means no client-side cap (server is 4).
func New(opts Options) *Client {
	opts = opts.withDefaults()
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: opts.Timeout + httpBuffer}
	}
	c := &Client{opts: opts, http: httpClient}
	if opts.MaxConcurrent > 0 {
		c.sem = make(chan struct{}, opts.MaxConcurrent)
	}
	return c
}

// NewFromEnv builds a client from SCRAPLING_FETCH_* env keys.
func NewFromEnv() *Client {
	return New(ConfigFromEnv().Options())
}

// Fetch implements fetch.Fetcher using DefaultMode from options.
func (c *Client) Fetch(ctx context.Context, url string) (fetch.Result, error) {
	out, err := c.FetchRequest(ctx, Request{URL: url})
	if err != nil {
		return fetch.Result{}, err
	}
	return out.Result, nil
}

// FetchRequest posts the full scrapling-fetch body. A non-2xx shop status is
// returned on Response.Result.Status with a nil error.
func (c *Client) FetchRequest(ctx context.Context, req Request) (Response, error) {
	if c == nil || c.opts.BaseURL == "" {
		return Response{}, ErrUnavailable
	}
	url := strings.TrimSpace(req.URL)
	if url == "" {
		return Response{}, ErrEmptyURL
	}
	mode := req.Mode
	if mode == "" {
		mode = c.opts.DefaultMode
	}
	if !mode.valid() {
		return Response{}, fmt.Errorf("%w: %s", ErrInvalidMode, mode)
	}

	if err := c.acquire(ctx); err != nil {
		return Response{}, err
	}
	defer c.release()

	timeoutMS := req.Timeout
	if timeoutMS <= 0 {
		timeoutMS = int(c.opts.Timeout.Milliseconds())
	}
	payload := fetchRequest{
		URL:        url,
		Mode:       string(mode),
		Selector:   strings.TrimSpace(req.Selector),
		Timeout:    intPtr(timeoutMS),
		Headers:    req.Headers,
		Cookies:    req.Cookies,
		Proxy:      strings.TrimSpace(req.Proxy),
		RenderJSON: req.RenderJSON,
	}
	if req.Wait > 0 {
		payload.Wait = intPtr(req.Wait)
	}

	var out fetchResponse
	if err := c.post(ctx, payload, &out); err != nil {
		return Response{}, err
	}

	html := deref(out.HTML)
	text := deref(out.Text)
	if html == "" {
		html = text
	}
	headers := out.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	return Response{
		Result: fetch.Result{
			Status:   out.Status,
			FinalURL: out.FinalURL,
			HTML:     html,
			Headers:  headers,
			Mode:     out.Mode,
		},
		Text:      text,
		ProxyUsed: deref(out.ProxyUsed),
	}, nil
}

func (c *Client) post(ctx context.Context, payload fetchRequest, dest *fetchResponse) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.opts.BaseURL+remotePathFetch, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.opts.APIKey != "" {
		req.Header.Set("X-API-Key", c.opts.APIKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return fmt.Errorf("%w: read body: %v", ErrUnavailable, err)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode == http.StatusUnprocessableEntity {
		return fmt.Errorf("%w: %s", ErrInvalidRequest, remoteDetail(body))
	}
	if resp.StatusCode >= 400 {
		detail := remoteDetail(body)
		if detail != "" {
			return fmt.Errorf("%w: HTTP %d: %s", ErrUnavailable, resp.StatusCode, detail)
		}
		return fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("scrapling-fetch decode: %w", err)
	}
	return nil
}

func (c *Client) acquire(ctx context.Context) error {
	if c.sem == nil {
		return nil
	}
	select {
	case c.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) release() {
	if c.sem == nil {
		return
	}
	select {
	case <-c.sem:
	default:
	}
}

func remoteDetail(body []byte) string {
	var wrapped remoteErrorResponse
	if err := json.Unmarshal(body, &wrapped); err != nil {
		return strings.TrimSpace(string(body))
	}
	if wrapped.Error != "" {
		return wrapped.Error
	}
	if len(wrapped.Detail) == 0 {
		return strings.TrimSpace(string(body))
	}
	var asString string
	if err := json.Unmarshal(wrapped.Detail, &asString); err == nil {
		return asString
	}
	return strings.TrimSpace(string(wrapped.Detail))
}

func intPtr(v int) *int { return &v }

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

var _ fetch.Fetcher = (*Client)(nil)
