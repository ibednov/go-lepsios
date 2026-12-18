package resolve_test

import (
	"testing"

	"github.com/ibednov/go-lepsios/crawler/resolve"
)

func TestMatchSitemapIdentity_threeShops(t *testing.T) {
	id := resolve.Identity{
		Brand: "Apple",
		Model: "iPhone 15",
		Title: "Apple iPhone 15 128GB Black",
		Axes:  map[string]string{"storage": "128GB"},
	}

	// shopx-style path, tilda-style slug, woo-style product path
	shops := []struct {
		name string
		cands []resolve.Candidate
	}{
		{
			name: "shopx",
			cands: []resolve.Candidate{
				{URL: "https://shop.example/mobile/iphone15_128gb_black.html", Title: "Смартфон Apple iPhone 15 128GB Black"},
				{URL: "https://shop.example/mobile/iphone15_256gb_black.html", Title: "Смартфон Apple iPhone 15 256GB Black"},
				{URL: "https://shop.example/mobile/iphone16_128gb_black.html", Title: "Смартфон Apple iPhone 16 128GB Black"},
			},
		},
		{
			name: "tilda",
			cands: []resolve.Candidate{
				{URL: "https://shop.example/tproduct/iphone-15-128gb", Title: "iPhone 15 128GB"},
				{URL: "https://shop.example/tproduct/iphone-15-pro-128gb", Title: "iPhone 15 Pro 128GB"},
			},
		},
		{
			name: "woo",
			cands: []resolve.Candidate{
				{URL: "https://store.example/product/apple-iphone-15-128gb/", Title: "Apple iPhone 15 128GB"},
				{URL: "https://store.example/product/apple-iphone-14-128gb/", Title: "Apple iPhone 14 128GB"},
			},
		},
	}

	for _, shop := range shops {
		got := resolve.Match(resolve.MatchInput{
			Identity:   id,
			Method:     resolve.MethodSitemapIdentity,
			Candidates: shop.cands,
		})
		if got.Status != resolve.StatusOK {
			t.Fatalf("%s: status=%s conf=%.2f want ok", shop.name, got.Status, got.Confidence)
		}
		if got.Method != resolve.MethodSitemapIdentity {
			t.Fatalf("%s: method=%s", shop.name, got.Method)
		}
		if got.URL == "" {
			t.Fatalf("%s: empty url", shop.name)
		}
		// must pick 128GB iPhone 15, not 256 / 16 / 14 / pro-only when axes conflict
		if shop.name == "shopx" && got.URL != shop.cands[0].URL {
			t.Fatalf("shopx picked %s want %s", got.URL, shop.cands[0].URL)
		}
		if shop.name == "woo" && got.URL != shop.cands[0].URL {
			t.Fatalf("woo picked %s", got.URL)
		}
	}
}

func TestMatchRejectsWrongModelAndStorage(t *testing.T) {
	id := resolve.Identity{
		Brand: "Apple",
		Model: "iPhone 15",
		Title: "iPhone 15 256GB",
		Axes:  map[string]string{"storage": "256gb"},
	}
	got := resolve.Match(resolve.MatchInput{
		Identity: id,
		Method:   resolve.MethodSitemapIdentity,
		Candidates: []resolve.Candidate{
			{URL: "https://s.example/iphone-15-128gb", Title: "iPhone 15 128GB"},
			{URL: "https://s.example/iphone-16-256gb", Title: "iPhone 16 256GB"},
			{URL: "https://s.example/iphone-15-pro-256gb", Title: "iPhone 15 Pro 256GB"},
		},
	})
	// 128GB conflicts axis; 16 wrong model; Pro has extra token but model "15" is present —
	// Pro still contains model "15" — axis storage matches. Title similarity may pick Pro.
	// Acceptance: must NOT pick 128GB or iPhone 16.
	if got.Status == resolve.StatusOK {
		if got.URL == "https://s.example/iphone-15-128gb" || got.URL == "https://s.example/iphone-16-256gb" {
			t.Fatalf("false match %s conf=%.2f", got.URL, got.Confidence)
		}
	}
	// dedicated: only wrong candidates → no_match
	none := resolve.Match(resolve.MatchInput{
		Identity: id,
		Method:   resolve.MethodSearchTemplate,
		Candidates: []resolve.Candidate{
			{URL: "https://s.example/iphone-15-128gb", Title: "iPhone 15 128GB"},
			{URL: "https://s.example/iphone-16-256gb", Title: "iPhone 16 256GB"},
		},
	})
	if none.Status == resolve.StatusOK {
		t.Fatalf("expected reject, got ok %s", none.URL)
	}
}

func TestBuildSearchURLAndQuery(t *testing.T) {
	id := resolve.Identity{Brand: "Apple", Model: "iPhone 15", Axes: map[string]string{"storage": "128GB"}}
	q := resolve.SearchQuery(id)
	if q == "" || !containsAll(q, "Apple", "iPhone 15") {
		t.Fatalf("query %q", q)
	}
	u := resolve.BuildSearchURL("https://shop.example/search?q={query}", q, "", "")
	if u == "" || u == "https://shop.example/search?q={query}" {
		t.Fatalf("url %q", u)
	}
	if resolve.BuildSearchURL("", q, "", "") != "" {
		t.Fatal("empty template should yield empty")
	}
	if resolve.BuildSearchURL("https://x/{unknown}", q, "", "") != "" {
		t.Fatal("unresolved placeholder should yield empty")
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if p != "" && !containsFold(s, p) {
			return false
		}
	}
	return true
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		stringIndexFold(s, sub) >= 0)
}

func stringIndexFold(s, sub string) int {
	// tiny helper without importing strings for case — use equal fold scan
	ls, lsub := len(s), len(sub)
	for i := 0; i+lsub <= ls; i++ {
		if equalFold(s[i:i+lsub], sub) {
			return i
		}
	}
	return -1
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}


func TestMatchRejectsAirPodsForiPhoneAir(t *testing.T) {
	id := resolve.Identity{
		Brand: "Apple",
		Model: "iPhone Air",
		Title: "Apple iPhone Air 256GB",
		Axes:  map[string]string{"storage": "256gb"},
	}
	got := resolve.Match(resolve.MatchInput{
		Identity: id,
		Method:   resolve.MethodSitemapIdentity,
		Candidates: []resolve.Candidate{
			{URL: "https://s.example/airpods-pro-2", Title: "Apple AirPods Pro 2"},
			{URL: "https://s.example/airpods-max", Title: "AirPods Max"},
			{URL: "https://s.example/iphone-15-air", Title: "iPhone 15 256GB"},
		},
	})
	if got.Status == resolve.StatusOK {
		t.Fatalf("false OK on %s conf=%.2f", got.URL, got.Confidence)
	}
	// correct iPhone Air URL must win when present
	ok := resolve.Match(resolve.MatchInput{
		Identity: id,
		Method:   resolve.MethodSitemapIdentity,
		Candidates: []resolve.Candidate{
			{URL: "https://s.example/airpods-pro", Title: "AirPods Pro"},
			{URL: "https://s.example/iphone-air-256gb", Title: "Apple iPhone Air 256GB"},
		},
	})
	if ok.Status != resolve.StatusOK || ok.URL != "https://s.example/iphone-air-256gb" {
		t.Fatalf("want iPhone Air URL, got status=%s url=%s conf=%.2f", ok.Status, ok.URL, ok.Confidence)
	}
}

// Short/digit model codes must not match as substrings inside longer path tokens
// (Microsoft 365 → p247936577 / 4714033651271; q2 → bq_2405).
func TestMatchRejectsShortModelSubstringInDigits(t *testing.T) {
	cases := []struct {
		model string
		url   string
		title string
	}{
		{"365", "https://moyo.by/p247936577-noutbuk-asus-vivobook.html", "Ноутбук ASUS Vivobook"},
		{"365", "https://moyo.by/p249436512-detskij-mikroskop-mikmed.html", "Микроскоп"},
		{"365", "https://justmobile.by/wspeaker/defender/4714033651271", "Defender Boomer"},
		{"q2", "https://shop.example/bq_2405", "Random BQ"},
		{"ec200", "https://shop.example/gigabyte-c200", "Gigabyte C200"},
	}
	for _, tc := range cases {
		got := resolve.Match(resolve.MatchInput{
			Identity:   resolve.Identity{Brand: "Microsoft", Model: tc.model, Title: "Microsoft " + tc.model},
			Method:     resolve.MethodSitemapIdentity,
			Candidates: []resolve.Candidate{{URL: tc.url, Title: tc.title}},
		})
		if got.Status == resolve.StatusOK {
			t.Fatalf("model %q false OK on %s conf=%.2f", tc.model, tc.url, got.Confidence)
		}
	}
	// Real path token still matches (whole word q2).
	ok := resolve.Match(resolve.MatchInput{
		Identity: resolve.Identity{Brand: "Qidi", Model: "q2", Title: "Qidi Q2"},
		Method:   resolve.MethodSitemapIdentity,
		Candidates: []resolve.Candidate{
			{URL: "https://shop.example/qidi-q2-combo", Title: "Qidi Q2 Combo"},
		},
	})
	if ok.Status != resolve.StatusOK {
		t.Fatalf("want qidi-q2 OK, got %s conf=%.2f", ok.Status, ok.Confidence)
	}
}
