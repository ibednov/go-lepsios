package parser

import (
	"testing"

	"github.com/ibednov/go-lepsios/parser/recipe"
)

func TestCurrencyForURL_hostMapBeatsExtracted(t *testing.T) {
	s := &RecipeStrategy{cfg: recipe.Config{
		DefaultCurrency: "BYN",
		CurrencyByPageHost: map[string]string{
			"detmir.ru": "RUB",
			"detmir.by": "BYN",
		},
	}}
	if got := s.currencyForURL("https://www.detmir.ru/product/index/id/1/", "BYN"); got != "RUB" {
		t.Fatalf("detmir.ru: got %q want RUB", got)
	}
	if got := s.currencyForURL("https://detmir.by/product/index/id/1/", "RUB"); got != "BYN" {
		t.Fatalf("detmir.by: got %q want BYN", got)
	}
	if got := s.currencyForURL("https://example.com/x", "USD"); got != "USD" {
		t.Fatalf("extracted: got %q want USD", got)
	}
}
