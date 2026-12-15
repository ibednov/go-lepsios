package scrapling

import (
	"strings"

	"github.com/ibednov/go-lepsios/fetch"
)

// FetcherFor returns a fetch.Fetcher for recipe/source fetch mode.
// http → fetch.HTTP; stealth|dynamic → Client with DefaultMode; browser → nil
// (host must inject browser.Client separately — no browser dep in this leaf).
// Empty base URL still returns a Client (Fetch → ErrUnavailable).
func FetcherFor(mode string, opts Options) fetch.Fetcher {
	m := fetch.NormalizeMode(mode)
	switch m {
	case fetch.ModeHTTP:
		return fetch.HTTP{}
	case fetch.ModeStealth, fetch.ModeDynamic:
		o := opts
		o.DefaultMode = Mode(m)
		return New(o)
	case fetch.ModeBrowser:
		return nil // ponytail: browser leaf is host-wired
	default:
		// unknown → try scrapling mode string if valid for sidecar
		if strings.TrimSpace(mode) != "" {
			o := opts
			o.DefaultMode = Mode(fetch.NormalizeMode(mode))
			return New(o)
		}
		return fetch.HTTP{}
	}
}
