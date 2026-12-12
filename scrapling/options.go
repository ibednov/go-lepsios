package scrapling

import (
	"net/http"
	"strings"
	"time"
)

const (
	defaultTimeout = 90 * time.Second
	httpBuffer     = 15 * time.Second
	maxBodyBytes   = 8 << 20
)

// Mode selects the scrapling-fetch backend.
type Mode string

const (
	ModeHTTP    Mode = "http"
	ModeStealth Mode = "stealth"
	ModeDynamic Mode = "dynamic"
)

// Options talks to a scrapling-fetch sidecar. BaseURL and APIKey come from
// config; nothing is hardcoded.
type Options struct {
	BaseURL       string
	APIKey        string
	Timeout       time.Duration
	MaxConcurrent int
	DefaultMode   Mode
	HTTPClient    *http.Client
}

func (o Options) withDefaults() Options {
	o.BaseURL = strings.TrimRight(strings.TrimSpace(o.BaseURL), "/")
	o.APIKey = strings.TrimSpace(o.APIKey)
	if o.Timeout <= 0 {
		o.Timeout = defaultTimeout
	}
	if o.DefaultMode == "" {
		o.DefaultMode = ModeHTTP
	} else {
		o.DefaultMode = Mode(strings.ToLower(strings.TrimSpace(string(o.DefaultMode))))
	}
	if o.MaxConcurrent < 0 {
		o.MaxConcurrent = 0
	}
	return o
}

func (m Mode) valid() bool {
	switch m {
	case ModeHTTP, ModeStealth, ModeDynamic:
		return true
	default:
		return false
	}
}
