package parser

import (
	"os"
	"testing"
)

// Live card parses require an external recipe JSON in PARSER_LIVE_RECIPE + URL.
// Built-in marketplace recipes were removed from the library.
func TestLiveRecipeFromEnv(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if os.Getenv("PARSER_LIVE") == "0" {
		t.Skip("PARSER_LIVE=0")
	}
	if os.Getenv("PARSER_LIVE_RECIPE") == "" || os.Getenv("PARSER_LIVE_URL") == "" {
		t.Skip("set PARSER_LIVE_RECIPE + PARSER_LIVE_URL for live recipe parse")
	}
	t.Skip("wire ParseCard from env recipe when needed")
}
