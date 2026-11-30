package parser

import (
	"testing"

	"github.com/ibednov/go-lepsios/parser/recipe"
)

func TestRecipeStrategiesFromConfig(t *testing.T) {
	cfgs := []recipe.Config{
		{Version: 1, Code: "a", Hosts: []string{"a.example"}, DefaultCurrency: "BYN", Title: []string{"og_title"}, Price: []string{"jsonld_offer_price"}, Currency: []string{"default_currency"}, NoPrice: "error"},
		{Version: 1, Code: "b", Hosts: []string{"b.example"}, DefaultCurrency: "BYN", Title: []string{"og_title"}, Price: []string{"jsonld_offer_price"}, Currency: []string{"default_currency"}, NoPrice: "error"},
	}
	strats, err := RecipeStrategies(cfgs...)
	if err != nil {
		t.Fatal(err)
	}
	if len(strats) != 2 {
		t.Fatalf("len=%d", len(strats))
	}
}

func TestLastSegmentKey(t *testing.T) {
	s, err := NewRecipeStrategy(recipe.Config{
		Code: "ex", Hosts: []string{"catalog.example.test"},
		PathKeyMode:       "last_segment",
		RejectPathRoots:   []string{"cat", "search"},
		StripPathSuffixes: []string{"prices", "reviews"},
		APIURLTemplate:    "https://x/{id}",
		APITitlePaths:     []string{"name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := s.pathProductID("https://catalog.example.test/mobile/apple/iphone15")
	if id != "iphone15" {
		t.Fatalf("id=%q", id)
	}
	id = s.pathProductID("https://catalog.example.test/mobile/apple/iphone15/prices")
	if id != "iphone15" {
		t.Fatalf("prices id=%q", id)
	}
	if err := s.validateURL("https://catalog.example.test/cat/foo"); err == nil {
		t.Fatal("expected reject cat")
	}
}
