package recipe

import "testing"

const jsonldProductHTML = `<!DOCTYPE html>
<head>
<meta property="og:title" content="Whey protein">
<meta property="og:image" content="https://cdn.example.test/img.png">
<script type="application/ld+json">{
  "@type": "Product",
  "name": "Whey protein Milk World",
  "image": [{"@type":"ImageObject","url":"https://cdn.example.test/product.png"}],
  "offers": {"@type":"Offer","priceCurrency":"BYN","price":"59.99"}
}</script>
</head>`

const aggregateOfferHTML = `<head>
<meta property="og:title" content="Apple TV 4K buy">
<script type="application/ld+json">{"@graph":[{"@type":"Product","name":"Smart box Apple TV 4K","image":["https://cdn.example.test/tv.webp"],"offers":{"@type":"AggregateOffer","lowPrice":590,"priceCurrency":"BYN"}}]}</script>
</head>`

const microdataHTML = `<!DOCTYPE html>
<html><head>
<meta property="og:title" content="Ceramic mug - shop">
<meta property="og:image" content="https://cdn.example.test/img.jpg">
</head><body>
<div itemtype="https://schema.org/Product">
<h1 itemprop="name">Ceramic mug</h1>
<span itemprop="price" content="12.50"></span>
<meta itemprop="priceCurrency" content="BYN">
<div itemprop="image"><link itemprop="contentUrl" href="https://cdn.example.test/cup.jpg"></div>
</div>
</body></html>`

func jsonldCfg() Config {
	return Config{
		Version: 1, Code: "ex_jsonld", Hosts: []string{"shop.example.test"},
		DefaultCurrency: "BYN",
		Title:           []string{"jsonld_product_name", "og_title"},
		Price:           []string{"jsonld_offer_price", "jsonld_aggregate_low_price"},
		Image:           []string{"jsonld_product_image", "og_image"},
		Currency:        []string{"jsonld_price_currency", "default_currency"},
		NoPrice:         "error",
	}
}

func aggregateCfg() Config {
	c := jsonldCfg()
	c.Code = "ex_agg"
	c.Price = []string{"jsonld_aggregate_low_price", "jsonld_offer_price"}
	return c
}

func microdataCfg() Config {
	return Config{
		Version: 1, Code: "ex_md", Hosts: []string{"shop.example.test"},
		DefaultCurrency: "BYN",
		Title:           []string{"microdata_name", "og_title"},
		Price:           []string{"microdata_price"},
		Image:           []string{"microdata_image", "og_image"},
		Currency:        []string{"microdata_currency", "default_currency"},
		NoPrice:         "error",
	}
}

func TestExtractJSONLD(t *testing.T) {
	s := Extract(jsonldProductHTML, jsonldCfg())
	if s.Title != "Whey protein Milk World" {
		t.Fatalf("title=%q", s.Title)
	}
	if !s.HasPrice || s.Price != 59.99 {
		t.Fatalf("price=%v", s.Price)
	}
}

func TestExtractAggregateOffer(t *testing.T) {
	s := Extract(aggregateOfferHTML, aggregateCfg())
	if s.Title != "Smart box Apple TV 4K" || s.Price != 590 {
		t.Fatalf("got title=%q price=%v", s.Title, s.Price)
	}
}

func TestExtractMicrodata(t *testing.T) {
	s := ExtractPage(microdataHTML, microdataCfg(), "12345")
	if s.Title != "Ceramic mug" {
		t.Fatalf("title=%q", s.Title)
	}
	if !s.HasPrice || s.Price != 12.50 {
		t.Fatalf("price=%v", s.Price)
	}
}

func TestExtractEmbedded(t *testing.T) {
	html := `<script>"name":"Item","id":"999","price":3.5</script>`
	cfg := Config{
		Code: "t", Hosts: []string{"x"}, PathIDGroup: 2,
		Title: []string{"embedded_name_by_id"},
		Price: []string{"embedded_price_by_id"},
		Currency: []string{"default_currency"}, DefaultCurrency: "BYN",
	}
	s := ExtractPage(html, cfg, "999")
	if s.Title != "Item" || s.Price != 3.5 {
		t.Fatalf("got %+v", s)
	}
}

func TestExtractPriceRegexAndImageRegex(t *testing.T) {
	html := `<script type="application/ld+json">{"@graph":[{"@type":"Product","name":"Keyboard X","offers":{"price":263.9,"priceCurrency":"BYN"},"image":["https://cdn.example.test/thumb/st4/fit/45/45/abc.jpg"]}]}</script>
<link rel="preload" href="https://cdn.example.test/thumb/st4/fit/500/500/preload.jpg" as="image">
<h1>Keyboard wired</h1>
<div class="product-card-purchase__current-price ">263.90</div>`
	cfg := Config{
		Version: 1, Code: "ex_dns", Hosts: []string{"shop.example.test"},
		DefaultCurrency: "BYN",
		ImageFitUpscale: "500/500",
		PriceRegexes:    []string{`product-card-purchase__current-price[^>]*>\s*([\d\s]+(?:[.,]\d+)?)`},
		ImageRegexes: []string{
			`<link rel="preload" href="(https://cdn\.example\.test/[^"]+)" as="image">`,
		},
		Title:    []string{"jsonld_product_name", "h1_text"},
		Price:    []string{"jsonld_offer_price", "price_regex"},
		Image:    []string{"image_regex", "jsonld_product_image", "og_image"},
		Currency: []string{"jsonld_price_currency", "default_currency"},
		NoPrice:  "error",
	}
	s := Extract(html, cfg)
	if s.Title != "Keyboard X" || s.Price != 263.9 {
		t.Fatalf("got title=%q price=%v", s.Title, s.Price)
	}
	if s.ImageURL == "" {
		t.Fatal("image empty")
	}
}

func TestBuiltinEmpty(t *testing.T) {
	if len(Builtin()) != 0 {
		t.Fatalf("Builtin must be empty, got %d", len(Builtin()))
	}
}

func TestExtractNextData(t *testing.T) {
	html := `<script id="__NEXT_DATA__" type="application/json">{"props": {"pageProps": {"initialState": "{\"productCard\": {\"fullProductData\": {\"name\": \"Fridge\", \"prices\": {\"salePrice\": 999.5, \"price\": 1100}, \"gallery\": [{\"type\": \"image\", \"preview\": \"https://cdn.example.test/a.jpg\"}]}}}"}}}</script>`
	cfg := Config{
		Version: 1, Code: "ex_next", Hosts: []string{"shop.example.test"},
		DefaultCurrency:         "BYN",
		NextDataStateStringPath: "props.pageProps.initialState",
		NextDataNamePath:        "productCard.fullProductData.name",
		NextDataPricePaths:      []string{"productCard.fullProductData.prices.salePrice", "productCard.fullProductData.prices.price"},
		NextDataImagePath:       "productCard.fullProductData.gallery.0.preview",
		Title:                   []string{"next_data_name"},
		Price:                   []string{"next_data_price"},
		Image:                   []string{"next_data_image"},
		Currency:                []string{"default_currency"},
		NoPrice:                 "error",
	}
	s := Extract(html, cfg)
	if s.Title != "Fridge" || s.Price != 999.5 {
		t.Fatalf("got title=%q price=%v", s.Title, s.Price)
	}
	if s.ImageURL != "https://cdn.example.test/a.jpg" {
		t.Fatalf("image=%q", s.ImageURL)
	}
}

func TestExtractJSONLDOnly(t *testing.T) {
	html := `<script type="application/ld+json">{"@type":"Product","name":"FromLD","offers":{"price":10,"priceCurrency":"BYN"},"image":"https://cdn.example.test/ld.jpg"}</script>`
	s := Extract(html, jsonldCfg())
	if s.Title != "FromLD" || s.Price != 10 {
		t.Fatalf("got title=%q price=%v", s.Title, s.Price)
	}
}
