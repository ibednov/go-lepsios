package telemetry

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
)

const (
	defaultFlushTimeout     = 2 * time.Second
	defaultTracesSampleRate = 0.1
)

// Config is loaded from env via github.com/ibednov/go-lepsios/config.
// Empty GLITCHTIP_DSN disables the client (no sentry.Init, no overhead).
type Config struct {
	DSN              string           `envconfig:"GLITCHTIP_DSN"`
	Environment      string           `envconfig:"APP_ENV"`
	Release          string           `envconfig:"RELEASE"`
	TracesSampleRate float64          `envconfig:"TRACES_SAMPLE_RATE"`
	FlushTimeout     time.Duration    `envconfig:"TELEMETRY_FLUSH_TIMEOUT"`
	Transport        sentry.Transport `ignored:"true"`
}

// Client wraps sentry-go for a GlitchTip (Sentry-compatible) DSN.
type Client struct {
	enabled      bool
	flushTimeout time.Duration
}

// NewFromEnv builds a client from GLITCHTIP_DSN, APP_ENV, and RELEASE.
func NewFromEnv() (*Client, error) {
	rate := 0.0
	if raw := strings.TrimSpace(os.Getenv("TRACES_SAMPLE_RATE")); raw != "" {
		parsed, err := strconv.ParseFloat(raw, 64)
		if err == nil {
			rate = parsed
		}
	}
	return New(Config{
		DSN:              strings.TrimSpace(os.Getenv("GLITCHTIP_DSN")),
		Environment:      strings.TrimSpace(os.Getenv("APP_ENV")),
		Release:          strings.TrimSpace(os.Getenv("RELEASE")),
		TracesSampleRate: rate,
	})
}

// New initializes sentry-go. An empty DSN returns a no-op client.
func New(cfg Config) (*Client, error) {
	dsn := strings.TrimSpace(cfg.DSN)
	if dsn == "" {
		return &Client{}, nil
	}

	rate, tracing := tracesRate(cfg.TracesSampleRate)
	timeout := cfg.FlushTimeout
	if timeout <= 0 {
		timeout = defaultFlushTimeout
	}

	opts := sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      strings.TrimSpace(cfg.Environment),
		Release:          strings.TrimSpace(cfg.Release),
		EnableTracing:    tracing,
		TracesSampleRate: rate,
		AttachStacktrace: true,
		BeforeSend:       scrubEvent,
		BeforeSendTransaction: func(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
			return scrubEvent(event, hint)
		},
		Transport: cfg.Transport,
	}

	if err := sentry.Init(opts); err != nil {
		return nil, err
	}

	return &Client{enabled: true, flushTimeout: timeout}, nil
}

func tracesRate(rate float64) (float64, bool) {
	if rate < 0 {
		return 0, false
	}
	if rate == 0 {
		return defaultTracesSampleRate, true
	}
	return rate, true
}

// Enabled reports whether events are forwarded to GlitchTip.
func (c *Client) Enabled() bool {
	return c != nil && c.enabled
}

// CaptureException reports err when the client is enabled.
func (c *Client) CaptureException(err error) {
	if c == nil || !c.enabled || err == nil {
		return
	}
	sentry.CaptureException(err)
}

// Flush waits for buffered events to be sent. Safe on a no-op client.
func (c *Client) Flush() bool {
	if c == nil || !c.enabled {
		return true
	}
	return sentry.Flush(c.flushTimeout)
}
