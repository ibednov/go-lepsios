package recipe

import "testing"

func TestCSSExtractors(t *testing.T) {
	html := `<html><body>
	  <h1 class="pp-head__title">AMD Filament 1kg</h1>
	  <a id="btn-cart-1" data-product_price="45.90">buy</a>
	  <meta property="og:image" content="https://cdn.example/p.jpg">
	  <img class="main" src="https://cdn.example/main.jpg">
	</body></html>`
	cfg := Config{
		Version: 1, Code: "cssdemo", Hosts: []string{"example.test"},
		DefaultCurrency: "BYN",
		CSSTitle:        "h1.pp-head__title",
		CSSPrice:        "a[id^='btn-cart-']",
		CSSPriceAttr:    "data-product_price",
		CSSImage:        "img.main",
		Title:           []string{"css_title"},
		Price:           []string{"css_price"},
		Image:           []string{"css_image", "og_image"},
		Currency:        []string{"default_currency"},
	}
	s := ExtractPage(html, cfg, "")
	if s.Title != "AMD Filament 1kg" {
		t.Fatalf("title %q", s.Title)
	}
	if !s.HasPrice || s.Price != 45.90 {
		t.Fatalf("price %v has=%v", s.Price, s.HasPrice)
	}
	if s.ImageURL != "https://cdn.example/main.jpg" {
		t.Fatalf("image %q", s.ImageURL)
	}
}

func TestGenericCascadeJSONLD(t *testing.T) {
	html := `<html><head>
	<script type="application/ld+json">
	{"@context":"https://schema.org","@type":"Product","name":"Sila Phone",
	 "offers":{"@type":"Offer","price":"999.00","priceCurrency":"BYN"},
	 "image":"https://cdn.example/sila.jpg"}
	</script>
	</head><body><h1>ignored</h1></body></html>`
	cfg := Config{
		Version: 1, Code: "generic", Hosts: []string{"*"}, DefaultCurrency: "BYN", NoPrice: "allow",
		Title:    []string{"jsonld_product_name", "microdata_name", "og_title", "h1_text"},
		Price:    []string{"jsonld_offer_price", "microdata_price"},
		Image:    []string{"jsonld_product_image", "microdata_image", "og_image"},
		Currency: []string{"jsonld_price_currency", "microdata_currency", "default_currency"},
	}
	s := ExtractPage(html, cfg, "")
	if s.Title != "Sila Phone" || !s.HasPrice || s.Price != 999 || s.ImageURL == "" {
		t.Fatalf("snap %+v", s)
	}
}
