package parser

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/ibednov/go-lepsios/browser"
	"github.com/ibednov/go-lepsios/fetch"
	"github.com/ibednov/go-lepsios/parser/fetchretry"
	"github.com/ibednov/go-lepsios/parser/recipe"
)

type stubRecipePages struct {
	html string
}

func (s stubRecipePages) FetchInPage(context.Context, string, string) (browser.PageSnapshot, error) {
	return browser.PageSnapshot{HTML: []byte(s.html), Status: 200}, nil
}

type stubRecipeFetcher struct {
	status int
	html   string
	err    error
}

func (s stubRecipeFetcher) Fetch(context.Context, string) (fetch.Result, error) {
	if s.err != nil {
		return fetch.Result{}, s.err
	}
	st := s.status
	if st == 0 {
		st = 200
	}
	return fetch.Result{Status: st, HTML: s.html}, nil
}

func TestRecipeStrategySetFetcherUsesInjectedTransport(t *testing.T) {
	t.Parallel()
	const html = `<html><head>
<script type="application/ld+json">{"@type":"Product","name":"Via fetcher","offers":{"@type":"Offer","price":12.5,"priceCurrency":"BYN"}}</script>
</head></html>`
	s, err := NewRecipeStrategy(recipe.Config{
		Version: 1, Code: "x", Hosts: []string{"x.example"},
		DefaultCurrency: "BYN",
		Title:           []string{"jsonld_product_name"},
		Price:           []string{"jsonld_offer_price"},
		Currency:        []string{"default_currency"},
		NoPrice:         "error",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.SetFetcher(stubRecipeFetcher{html: html})
	got, err := s.ParseCard(context.Background(), "https://x.example/p/1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Via fetcher" {
		t.Fatalf("title=%q", got.Title)
	}
	if got.Price == nil || *got.Price != 12.5 {
		t.Fatalf("price=%v", got.Price)
	}
}

func TestRecipeStrategy468FallsBackToFetchInPage(t *testing.T) {
	const html = `<html><head>
<script type="application/ld+json">{"@graph":[{"@type":"Product","name":"Smart box Apple TV 4K","offers":{"@type":"AggregateOffer","lowPrice":590,"priceCurrency":"BYN"}}]}</script>
</head><body></body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(468)
	}))
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewRecipeStrategy(recipe.Config{
		Version:         1,
		Code:            "shopby",
		Hosts:           []string{u.Hostname()},
		DefaultCurrency: "BYN",
		Title:           []string{"jsonld_product_name", "og_title"},
		Price:           []string{"jsonld_offer_price"},
		Currency:        []string{"default_currency"},
		NoPrice:         "error",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.client = srv.Client()
	pageURL := srv.URL + "/product/x"

	_, err = s.ParseCard(context.Background(), pageURL)
	if err == nil {
		t.Fatal("expected 468 without pages")
	}
	var st *fetchretry.HTTPStatusError
	if !errors.As(err, &st) || st.StatusCode != 468 {
		t.Fatalf("want HTTP 468, got %v", err)
	}

	s.SetPages(stubRecipePages{html: html})
	got, err := s.ParseCard(context.Background(), pageURL)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Smart box Apple TV 4K" {
		t.Fatalf("title=%q", got.Title)
	}
	if got.Price == nil || *got.Price != 590 {
		t.Fatalf("price=%v", got.Price)
	}
}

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
