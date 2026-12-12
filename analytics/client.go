package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultTimeout   = 2 * time.Second
	defaultQueueSize = 1024
	defaultUserAgent = "Mozilla/5.0 (compatible; go-lepsios-analytics/1.0)"
)

type ctxKey struct{}

type page struct {
	URL      string
	Hostname string
}

// Config is loaded from env via github.com/ibednov/go-lepsios/config
// (UMAMI_URL, UMAMI_WEBSITE_ID). Empty URL or website id disables tracking.
type Config struct {
	URL        string        `envconfig:"UMAMI_URL"`
	WebsiteID  string        `envconfig:"UMAMI_WEBSITE_ID"`
	Hostname   string        `envconfig:"UMAMI_HOSTNAME"`
	UserAgent  string        `envconfig:"UMAMI_USER_AGENT"`
	Timeout    time.Duration `envconfig:"UMAMI_TIMEOUT"`
	QueueSize  int           `envconfig:"UMAMI_QUEUE_SIZE"`
	HTTPClient *http.Client  `ignored:"true"`
}

// Client sends Umami events asynchronously. A disabled client is a no-op.
type Client struct {
	enabled    bool
	endpoint   string
	websiteID  string
	hostname   string
	userAgent  string
	timeout    time.Duration
	httpClient *http.Client

	mu      sync.RWMutex
	stopped bool
	events  chan queued
	wg      sync.WaitGroup
}

type queued struct {
	Name     string
	Data     map[string]any
	URL      string
	Hostname string
}

type sendBody struct {
	Type    string      `json:"type"`
	Payload sendPayload `json:"payload"`
}

type sendPayload struct {
	Website  string         `json:"website"`
	Name     string         `json:"name,omitempty"`
	Data     map[string]any `json:"data,omitempty"`
	URL      string         `json:"url,omitempty"`
	Hostname string         `json:"hostname,omitempty"`
}

// NewFromEnv builds a client from UMAMI_URL and UMAMI_WEBSITE_ID.
func NewFromEnv() *Client {
	return New(Config{
		URL:       getenv("UMAMI_URL"),
		WebsiteID: getenv("UMAMI_WEBSITE_ID"),
		Hostname:  getenv("UMAMI_HOSTNAME"),
		UserAgent: getenv("UMAMI_USER_AGENT"),
	})
}

// New returns a tracker. Empty URL or website id yields a no-op client
// with no background work.
func New(cfg Config) *Client {
	base := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	websiteID := strings.TrimSpace(cfg.WebsiteID)
	if base == "" || websiteID == "" {
		return &Client{}
	}
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return &Client{}
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		userAgent = defaultUserAgent
	}

	c := &Client{
		enabled:    true,
		endpoint:   base + "/api/send",
		websiteID:  websiteID,
		hostname:   strings.TrimSpace(cfg.Hostname),
		userAgent:  userAgent,
		timeout:    timeout,
		httpClient: httpClient,
		events:     make(chan queued, queueSize),
	}
	c.wg.Add(1)
	go c.loop()
	return c
}

// Enabled reports whether events are forwarded to Umami.
func (c *Client) Enabled() bool {
	return c != nil && c.enabled
}

// WithPage stores url/hostname used by the next Track call on ctx.
func WithPage(ctx context.Context, pageURL, hostname string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKey{}, page{URL: pageURL, Hostname: hostname})
}

// Track queues an Umami event and returns immediately. Overflow drops the event.
func (c *Client) Track(ctx context.Context, name string, data map[string]any) {
	if c == nil || !c.enabled {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}

	ev := queued{
		Name:     name,
		Data:     scrubData(cloneData(data)),
		Hostname: c.hostname,
	}
	if ctx != nil {
		if p, ok := ctx.Value(ctxKey{}).(page); ok {
			ev.URL = p.URL
			if p.Hostname != "" {
				ev.Hostname = p.Hostname
			}
		}
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.stopped {
		return
	}
	select {
	case c.events <- ev:
	default:
	}
}

// Close stops the sender and flushes queued events.
func (c *Client) Close() error {
	if c == nil || !c.enabled {
		return nil
	}
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return nil
	}
	c.stopped = true
	close(c.events)
	c.mu.Unlock()

	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-time.After(c.timeout + time.Second):
		return context.DeadlineExceeded
	}
}

func (c *Client) loop() {
	defer c.wg.Done()
	for ev := range c.events {
		c.send(ev)
	}
}

func (c *Client) send(ev queued) {
	body, err := json.Marshal(sendBody{
		Type: "event",
		Payload: sendPayload{
			Website:  c.websiteID,
			Name:     ev.Name,
			Data:     ev.Data,
			URL:      ev.URL,
			Hostname: ev.Hostname,
		},
	})
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}
