package recipe_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ibednov/go-lepsios/parser/recipe"
)

func TestParseListingOnlinerHTML(t *testing.T) {
	cfg := recipe.Config{
		Code: "onliner", ListingKind: "html_links",
		ProductLinkRegex: `https://catalog\.onliner\.by/[a-z0-9_-]+/[a-z0-9_-]+/[a-z0-9_-]+`,
	}
	body := []byte(`
<html><body>
<a href="https://catalog.onliner.by/mobile/apple/iphone16">iPhone 16</a>
<a href="https://catalog.onliner.by/mobile/apple/iphone16pro">iPhone 16 Pro</a>
<a href="https://catalog.onliner.by/mobile">category</a>
</body></html>`)
	res, err := recipe.ParseListing(cfg, "https://catalog.onliner.by/mobile?mfr=apple&page=1", body)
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

func TestParseListingShopbyFixture(t *testing.T) {
	path := filepath.Join("testdata", "shopby_listing.html")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := recipe.Config{
		Code: "shopby", ListingKind: "html_links",
		ProductLinkRegex: `https://shop\.by/[a-z0-9_]+/[a-z0-9_./-]+`,
	}
	res, err := recipe.ParseListing(cfg, "https://shop.by/telefony_mobilnye/", body)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) < 2 {
		t.Fatalf("want >=2 items, got %d", len(res.Items))
	}
}

func TestParseListingJSON(t *testing.T) {
	cfg := recipe.Config{
		Code: "x", ListingKind: "json_products",
		ListingItemsPath: "products",
		ListingKeyPaths:  []string{"key"},
		ListingURLPaths:  []string{"html_url"},
		ListingTitlePaths: []string{"name"},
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
	cfg := recipe.Config{Code: "onliner", ListingURLTemplate: "https://catalog.onliner.by/{category}?mfr={brand}&page={page}"}
	u, err := recipe.BuildListingURL(cfg, "mobile", "apple", "1")
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://catalog.onliner.by/mobile?mfr=apple&page=1" {
		t.Fatalf("url=%q", u)
	}
}
