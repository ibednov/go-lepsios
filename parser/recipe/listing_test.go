package recipe_test

import (
	"testing"

	"github.com/ibednov/go-lepsios/parser/recipe"
)

func TestParseListingHTMLLinks(t *testing.T) {
	cfg := recipe.Config{
		Code: "ex", ListingKind: "html_links",
		ProductLinkRegex: `https://catalog\.example\.test/[a-z0-9_-]+/[a-z0-9_-]+/[a-z0-9_-]+`,
	}
	body := []byte(`
<html><body>
<a href="https://catalog.example.test/mobile/apple/iphone16">iPhone 16</a>
<a href="https://catalog.example.test/mobile/apple/iphone16pro">iPhone 16 Pro</a>
<a href="https://catalog.example.test/mobile">category</a>
</body></html>`)
	res, err := recipe.ParseListing(cfg, "https://catalog.example.test/mobile?mfr=apple&page=1", body)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("items=%d %+v", len(res.Items), res.Items)
	}
	if res.Items[0].Key != "iphone16" {
		t.Fatalf("key=%q", res.Items[0].Key)
	}
	if res.NextCursor != "2" {
		t.Fatalf("next=%q", res.NextCursor)
	}
}

func TestParseListingJSON(t *testing.T) {
	cfg := recipe.Config{
		Code: "x", ListingKind: "json_products",
		ListingItemsPath:     "products",
		ListingKeyPaths:      []string{"key"},
		ListingURLPaths:      []string{"html_url"},
		ListingTitlePaths:    []string{"name"},
		ListingPriceMinPaths: []string{"price_min"},
	}
	body := []byte(`{"products":[{"key":"a1","html_url":"https://ex/a1","name":"Phone A","price_min":10.5},{"key":"b2","html_url":"https://ex/b2","name":"Phone B"}]}`)
	res, err := recipe.ParseListing(cfg, "https://ex/list", body)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 || res.Items[0].Title != "Phone A" {
		t.Fatalf("%+v", res.Items)
	}
	if res.Items[0].PriceMin == nil || *res.Items[0].PriceMin != 10.5 {
		t.Fatalf("price hint %+v", res.Items[0].PriceMin)
	}
}

func TestBuildListingURL(t *testing.T) {
	cfg := recipe.Config{Code: "ex", ListingURLTemplate: "https://catalog.example.test/{category}?mfr={brand}&page={page}"}
	u, err := recipe.BuildListingURL(cfg, "mobile", "apple", "1")
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://catalog.example.test/mobile?mfr=apple&page=1" {
		t.Fatalf("url=%q", u)
	}
}
