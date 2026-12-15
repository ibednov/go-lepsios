package scrapling

import (
	"testing"

	"github.com/ibednov/go-lepsios/fetch"
)

func TestFetcherFor(t *testing.T) {
	if _, ok := FetcherFor("http", Options{}).(fetch.HTTP); !ok {
		t.Fatal("http")
	}
	c, ok := FetcherFor("stealth", Options{BaseURL: "http://x"}).(*Client)
	if !ok || c.opts.DefaultMode != ModeStealth {
		t.Fatalf("%T %+v", FetcherFor("stealth", Options{BaseURL: "http://x"}), c)
	}
	if FetcherFor("browser", Options{}) != nil {
		t.Fatal("browser host-only")
	}
}
