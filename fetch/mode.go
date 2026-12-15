package fetch

import "strings"

// Transport modes for recipe/source config "fetch" field.
const (
	ModeHTTP    = "http"
	ModeStealth = "stealth"
	ModeDynamic = "dynamic"
	ModeBrowser = "browser"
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
	case ModeHTTP, ModeStealth, ModeDynamic, ModeBrowser:
		return true
	default:
		return false
	}
}

// NeedsRemote reports stealth/dynamic/browser (not plain local HTTP).
func NeedsRemote(s string) bool {
	switch NormalizeMode(s) {
	case ModeStealth, ModeDynamic, ModeBrowser:
		return true
	default:
		return false
	}
}
