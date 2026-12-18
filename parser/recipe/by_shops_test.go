package recipe

import (
	"os"
	"path/filepath"
	"testing"
)

func loadFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBelchipExtract(t *testing.T) {
	t.Parallel()
	cfg := Config{
		Version: 1, Code: "belchip", Hosts: []string{"www.belchip.by"},
		DefaultCurrency: "BYN",
		Title:           []string{"jsonld_product_name", "og_title"},
		Price:           []string{"jsonld_offer_price"},
		Image:           []string{"jsonld_product_image", "og_image"},
		Currency:        []string{"jsonld_price_currency", "default_currency"},
	}
	s := Extract(loadFixture(t, "belchip_product.html"), cfg)
	if s.Title == "" {
		t.Fatalf("empty title: %+v", s)
	}
	if !s.HasPrice || s.Price <= 0 {
		t.Fatalf("price %+v", s)
	}
	if s.ImageURL == "" {
		t.Fatalf("no image %+v", s)
	}
}

func TestEasycraftPricedExtract(t *testing.T) {
	t.Parallel()
	cfg := Config{
		Version: 1, Code: "easycraft", Hosts: []string{"easycraft.by"},
		DefaultCurrency: "BYN",
		Title:           []string{"jsonld_product_name", "og_title"},
		Price:           []string{"jsonld_offer_price"},
		Image:           []string{"jsonld_product_image", "og_image"},
		Currency:        []string{"default_currency"},
		NoPrice:         "allow",
	}
	s := Extract(loadFixture(t, "easycraft_priced.html"), cfg)
	if s.Title == "" {
		t.Fatalf("empty title %+v", s)
	}
	if !s.HasPrice || s.Price < 10 {
		t.Fatalf("price %+v", s)
	}
	if s.ImageURL == "" {
		t.Fatalf("no image %+v", s)
	}
}

func TestEasycraftNoPriceExtract(t *testing.T) {
	t.Parallel()
	cfg := Config{
		Version: 1, Code: "easycraft", Hosts: []string{"easycraft.by"},
		DefaultCurrency: "BYN",
		Title:           []string{"jsonld_product_name", "og_title"},
		Price:           []string{"jsonld_offer_price"},
		Image:           []string{"jsonld_product_image", "og_image"},
		Currency:        []string{"default_currency"},
		NoPrice:         "allow",
	}
	s := Extract(loadFixture(t, "easycraft_noprice.html"), cfg)
	if s.Title == "" {
		t.Fatalf("empty title %+v", s)
	}
	// price 0 in ld+json → HasPrice false (parseOfferMap requires >0)
	if s.HasPrice && s.Price > 0 {
		t.Fatalf("expected no real price, got %+v", s)
	}
	if s.ImageURL == "" {
		t.Fatalf("no image %+v", s)
	}
}

func TestChipbyExtract(t *testing.T) {
	t.Parallel()
	cfg := Config{
		Version: 1, Code: "chipby", Hosts: []string{"chip.by"},
		DefaultCurrency: "BYN",
		Title:           []string{"og_title"},
		Price:           []string{"price_regex"},
		PriceRegexes: []string{
			`(?is)<ins[^>]*>\s*<span[^>]*woocommerce-Price-amount[^>]*>\s*<bdi>\s*([0-9]+(?:[.,][0-9]{2})?)`,
			`(?is)"price"\s*:\s*"([0-9]+(?:\.[0-9]{2})?)"`,
		},
		Image:    []string{"og_image"},
		Currency: []string{"default_currency"},
	}
	s := Extract(loadFixture(t, "chipby_product.html"), cfg)
	if s.Title == "" {
		t.Fatalf("empty title %+v", s)
	}
	if !s.HasPrice || s.Price != 75 {
		t.Fatalf("price %+v", s)
	}
	if s.ImageURL == "" {
		t.Fatalf("no image %+v", s)
	}
}
