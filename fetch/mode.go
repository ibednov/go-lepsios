package fetch

import "strings"

// Transport modes for recipe/source config "fetch" field.
const (
	ModeHTTP      = "http"
	ModeStealth   = "stealth"
	ModeDynamic   = "dynamic"
	ModeBrowser   = "browser"
	ModeScrapling = "scrapling" // sidecar HTTP (TLS stack), not bare net/http
)

// NormalizeMode lowercases and maps empty → ModeHTTP. Unknown values returned as-is
// (callers Validate).
func NormalizeMode(s string) string {
	m := strings.TrimSpace(strings.ToLower(s))
	if m == "" {
		return ModeHTTP
	}
	return m
}

// ValidMode reports a known transport mode.
func ValidMode(s string) bool {
	switch NormalizeMode(s) {
	case ModeHTTP, ModeStealth, ModeDynamic, ModeBrowser, ModeScrapling:
		return true
	default:
		return false
	}
}

// NeedsRemote reports modes that require scrapling/browser sidecar.
func NeedsRemote(s string) bool {
	switch NormalizeMode(s) {
	case ModeStealth, ModeDynamic, ModeBrowser, ModeScrapling:
		return true
	default:
		return false
	}
}
