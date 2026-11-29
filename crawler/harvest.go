package crawler

import (
	"context"
	"errors"
	"time"
)

// Harvester walks an aggregator catalog for one brand and returns product candidates.
// Hosts checkpoint Cursor between calls so a restart continues instead of restarting.
type Harvester interface {
	Harvest(ctx context.Context, req HarvestRequest) (HarvestPage, error)
}

// HarvestRequest is one page of brand harvest.
type HarvestRequest struct {
	Brand      string
	Keywords   []string
	Categories []string // aggregator category keys; empty = all mapped
	// Limits: MaxPages/MaxItems apply to this call's page budget when > 0.
	MaxPages int
	MaxItems int
	// Cursor opaque page token from the previous HarvestPage (empty = start).
	Cursor string
	// MinGap is courtesy spacing between fetches (host may raise; leaf treats 0 as no wait).
	MinGap time.Duration
}

// HarvestCandidate is one aggregator product row (staging only — not a public offer).
type HarvestCandidate struct {
	AggProductKey string
	URL           string
	Title         string
	BrandRaw      string
	ModelRaw      string
	CategoryRaw   string
	GTIN          string
	MPN           string
	ImageURL      string
	Specs         map[string]string
	// PriceHintMin/Max are diagnostic only; hosts must not publish them.
	PriceHintMin *float64
	PriceHintMax *float64
	OffersCount  int
}

// HarvestPage is one Harvest response.
type HarvestPage struct {
	Candidates []HarvestCandidate
	// NextCursor empty means no further pages for the current category set.
	NextCursor string
	// Done is true when the harvest for this request scope is complete.
	Done bool
	// CategoryKey is the aggregator category just harvested (optional).
	CategoryKey string
}

// ErrBlocked means the remote refused with a challenge/WAF and must not be retried immediately.
var ErrBlocked = errors.New("harvest: blocked")

// BlockedError carries backoff until the host should try again.
type BlockedError struct {
	Reason        string
	BlockedUntil  time.Time
	Backoff       time.Duration
	HTTPStatus    int
	RetryAfterHint string
}

func (e *BlockedError) Error() string {
	if e == nil {
		return "harvest: blocked"
	}
	if e.Reason != "" {
		return "harvest: blocked: " + e.Reason
	}
	return ErrBlocked.Error()
}

func (e *BlockedError) Unwrap() error { return ErrBlocked }

// IsBlocked reports whether err is or wraps ErrBlocked / *BlockedError.
func IsBlocked(err error) bool {
	return errors.Is(err, ErrBlocked)
}
