package recipe

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// KindHTML is plain page GET + HTML extractors.
const KindHTML = "html_jsonld"

// KindAPI is path-id → JSON API GET (+ optional HTML fallback).
const KindAPI = "api_json"

// KindListing is category/search listing extract (harvest), not a product card.
const KindListing = "listing"

// Kind is the default/legacy alias for KindHTML.
const Kind = KindHTML

// Job axis: what the recipe runs as (parser engine).
const (
	JobCard    = "card"    // single product URL → card/price
	JobListing = "listing" // harvest/listing page → product rows
)

// Config describes one shop (or host group) without a Go package.
// Three axes: job (card|listing) × fetch (http|stealth|dynamic|browser) × kind (html_jsonld|api_json|listing).
// Host wires RecipeStrategies + fetch.Fetcher for non-http fetch.
type Config struct {
	Version int      `json:"version"`
	Code    string   `json:"code"` // strategy name for gates/logs
	Hosts   []string `json:"hosts"`
	// Job: card | listing. Empty → inferred (listing fields → listing, else card).
	Job string `json:"job,omitempty"`
	// Kind extract: html_jsonld | api_json | listing. Empty → inferred from fields.
	Kind string `json:"kind,omitempty"`
	// Fetch transport: http | stealth | dynamic | browser. Empty → http.
	Fetch string `json:"fetch,omitempty"`

	PathRegex string `json:"path_regex,omitempty"`
	// PathIDGroup — 1-based capture group used by embedded_*_by_id extractors (0 = off).
	PathIDGroup int `json:"path_id_group,omitempty"`
	// RejectPathGroup1 — if PathRegex group 1 is in this list → invalid_input.
	RejectPathGroup1 []string `json:"reject_path_group1,omitempty"`
	// TitleStripSuffixes — strip first matching suffix from og_title (e.g. " - на OZ.by").
	TitleStripSuffixes []string `json:"title_strip_suffixes,omitempty"`
	// RejectPathContains — substring ban on path (e.g. "/opinions").
	RejectPathContains []string `json:"reject_path_contains,omitempty"`
	// Title/Price/ImageRegexes — first capture group; used by title_regex / price_regex / image_regex.
	TitleRegexes []string `json:"title_regexes,omitempty"`
	PriceRegexes []string `json:"price_regexes,omitempty"`
	ImageRegexes []string `json:"image_regexes,omitempty"`
	// ImageFitUpscale — rewrite /fit/N/N/ → /fit/{this}/ (e.g. "500/500").
	ImageFitUpscale string `json:"image_fit_upscale,omitempty"`
	// CurrencyPathPrefix — path prefix → currency before default (e.g. "/ru/"→"RUB").
	CurrencyPathPrefix map[string]string `json:"currency_path_prefix,omitempty"`
	// NextData*: __NEXT_DATA__ walk. StateStringPath = field that is nested JSON string.
	NextDataStateStringPath string   `json:"next_data_state_string_path,omitempty"`
	NextDataNamePath        string   `json:"next_data_name_path,omitempty"`
	NextDataPricePaths      []string `json:"next_data_price_paths,omitempty"`
	NextDataImagePath       string   `json:"next_data_image_path,omitempty"`
	AcceptLanguage          string   `json:"accept_language,omitempty"`
	// --- api_json ---
	// APIURLTemplate: {id}, {page_host}, {path}, {path_q}, {tld}, {curr}, {origin}. Empty = HTML-only.
	APIURLTemplate string `json:"api_url_template,omitempty"`
	// APIURLTemplates: try in order until title+price; overrides single template when non-empty.
	APIURLTemplates []string `json:"api_url_templates,omitempty"`
	// PathKeyMode: ""|"group" = PathIDGroup; "last_segment" = last-segment key.
	PathKeyMode       string   `json:"path_key_mode,omitempty"`
	RejectPathRoots   []string `json:"reject_path_roots,omitempty"`
	StripPathSuffixes []string `json:"strip_path_suffixes,omitempty"`
	// JSON paths; {id} substituted. First hit wins per field.
	// Dot path: a.b.0.c ; map key prefix: ~webPrice (first key webPrice / webPrice-*);
	// nested JSON string values are auto-unmarshaled when walking further.
	APITitlePaths    []string `json:"api_title_paths,omitempty"`
	APIPricePaths    []string `json:"api_price_paths,omitempty"`
	// APIPriceAddPaths: added to the first successful price path before divide (e.g. logistics).
	APIPriceAddPaths  []string          `json:"api_price_add_paths,omitempty"`
	APICurrencyPaths  []string          `json:"api_currency_paths,omitempty"`
	APIImagePaths     []string          `json:"api_image_paths,omitempty"`
	APIFreePath       string            `json:"api_free_path,omitempty"` // bool → price 0 OK
	APIRequireTrue    string            `json:"api_require_true,omitempty"`
	APIPriceDivideBy  float64           `json:"api_price_divide_by,omitempty"` // e.g. 100 steam cents
	APIHTMLFallback   bool              `json:"api_html_fallback,omitempty"`
	// APIHTMLRefine: after API hit, still fetch product HTML; HTML price wins when present.
	APIHTMLRefine bool `json:"api_html_refine,omitempty"`
	// APIHeaders: optional request headers; values expand {origin}/{page_host}/{tld}/{curr}.
	APIHeaders         map[string]string `json:"api_headers,omitempty"`
	CurrencyByPageHost map[string]string `json:"currency_by_page_host,omitempty"`
	UserAgent          string            `json:"user_agent,omitempty"`
	DefaultCurrency    string            `json:"default_currency,omitempty"`
	// Title/Price/Image/Currency: ordered extractor ids (first hit wins).
	// + h1_text, title_regex, price_regex, image_regex
	Title    []string `json:"title,omitempty"`
	Price    []string `json:"price,omitempty"`
	Image    []string `json:"image,omitempty"`
	Currency []string `json:"currency,omitempty"`
	// NoPrice: "error" (default) → no_price; "allow" → nil price OK
	NoPrice string `json:"no_price,omitempty"`

	// Optional goquery CSS (card HTML). Attr empty → element text; meta/img default content/src.
	CSSTitle        string `json:"css_title,omitempty"`
	CSSPrice        string `json:"css_price,omitempty"`
	CSSPriceAttr    string `json:"css_price_attr,omitempty"`
	CSSImage        string `json:"css_image,omitempty"`
	CSSImageAttr    string `json:"css_image_attr,omitempty"`
	CSSCurrency     string `json:"css_currency,omitempty"`
	CSSCurrencyAttr string `json:"css_currency_attr,omitempty"`

	// --- listing (KindListing / dual-mode card recipes that also harvest) ---
	// ListingURLTemplate: {category}, {brand}, {page}, {cursor}. Empty = host builds URL.
	ListingURLTemplate string `json:"listing_url_template,omitempty"`
	// ListingKind: "html_links" | "json_products" (default html_links).
	ListingKind string `json:"listing_kind,omitempty"`
	// ProductLinkRegex: full product URL match; group 1 = product key if set.
	ProductLinkRegex string `json:"product_link_regex,omitempty"`
	// ProductKeyGroup: 1-based capture for product key (0 = last path segment).
	ProductKeyGroup int `json:"product_key_group,omitempty"`
	// Title from nearby text is optional; TitleAttr on <a> when ListingKind=html_links.
	ListingTitleAttr string `json:"listing_title_attr,omitempty"`
	// JSON listing: root array path + field paths (dot notation).
	ListingItemsPath  string   `json:"listing_items_path,omitempty"`
	ListingKeyPaths   []string `json:"listing_key_paths,omitempty"`
	ListingURLPaths   []string `json:"listing_url_paths,omitempty"`
	ListingTitlePaths []string `json:"listing_title_paths,omitempty"`
	ListingImagePaths []string `json:"listing_image_paths,omitempty"`
	ListingBrandPaths []string `json:"listing_brand_paths,omitempty"`
	// Price hints diagnostic only (not for public offers).
	ListingPriceMinPaths []string `json:"listing_price_min_paths,omitempty"`
	ListingPriceMaxPaths []string `json:"listing_price_max_paths,omitempty"`
	// Next page: "page" query increment, or JSON next cursor path.
	ListingPageParam    string `json:"listing_page_param,omitempty"` // default "page"
	ListingNextPagePath string `json:"listing_next_page_path,omitempty"`
}

func ParseConfig(raw json.RawMessage) (Config, error) {
	var c Config
	if len(raw) == 0 {
		return c, fmt.Errorf("recipe: empty config")
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("recipe: %w", err)
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if c.Version != 0 && c.Version != 1 {
		return fmt.Errorf("recipe: unsupported version %d", c.Version)
	}
	if strings.TrimSpace(c.Code) == "" {
		return fmt.Errorf("recipe: code required")
	}
	if len(c.Hosts) == 0 {
		return fmt.Errorf("recipe %q: hosts required", c.Code)
	}
	for _, h := range c.Hosts {
		if strings.TrimSpace(h) == "" {
			return fmt.Errorf("recipe %q: empty host", c.Code)
		}
	}
	if r := strings.TrimSpace(c.PathRegex); r != "" {
		if _, err := regexp.Compile(r); err != nil {
			return fmt.Errorf("recipe %q path_regex: %w", c.Code, err)
		}
	}
	for _, list := range [][]string{c.TitleRegexes, c.PriceRegexes, c.ImageRegexes} {
		for _, r := range list {
			if strings.TrimSpace(r) == "" {
				continue
			}
			if _, err := regexp.Compile(r); err != nil {
				return fmt.Errorf("recipe %q custom regex: %w", c.Code, err)
			}
		}
	}
	if j := strings.TrimSpace(strings.ToLower(c.Job)); j != "" && j != JobCard && j != JobListing {
		return fmt.Errorf("recipe %q: unknown job %q (card|listing)", c.Code, c.Job)
	}
	if k := strings.TrimSpace(strings.ToLower(c.Kind)); k != "" &&
		k != KindHTML && k != KindAPI && k != KindListing {
		return fmt.Errorf("recipe %q: unknown kind %q", c.Code, c.Kind)
	}
	if f := strings.TrimSpace(c.Fetch); f != "" {
		switch strings.ToLower(f) {
		case "http", "stealth", "dynamic", "browser", "scrapling":
		default:
			return fmt.Errorf("recipe %q: unknown fetch %q (http|stealth|dynamic|browser|scrapling)", c.Code, c.Fetch)
		}
	}
	return nil
}

// EffectiveJob returns job axis (default card; listing if listing extract fields set).
func (c Config) EffectiveJob() string {
	switch j := strings.TrimSpace(strings.ToLower(c.Job)); j {
	case JobCard, JobListing:
		return j
	}
	if c.looksListing() {
		return JobListing
	}
	return JobCard
}

// EffectiveKind returns extract kind.
func (c Config) EffectiveKind() string {
	switch k := strings.TrimSpace(strings.ToLower(c.Kind)); k {
	case KindHTML, KindAPI, KindListing:
		return k
	}
	if c.looksListing() && c.EffectiveJob() == JobListing {
		return KindListing
	}
	if strings.TrimSpace(c.APIURLTemplate) != "" || len(c.APIURLTemplates) > 0 {
		return KindAPI
	}
	return KindHTML
}

// EffectiveFetch returns transport mode (default http).
func (c Config) EffectiveFetch() string {
	f := strings.TrimSpace(strings.ToLower(c.Fetch))
	if f == "" {
		return "http"
	}
	return f
}

func (c Config) looksListing() bool {
	return strings.TrimSpace(c.ProductLinkRegex) != "" ||
		strings.TrimSpace(c.ListingURLTemplate) != "" ||
		strings.TrimSpace(c.ListingItemsPath) != "" ||
		strings.EqualFold(strings.TrimSpace(c.ListingKind), "json_products") ||
		strings.EqualFold(strings.TrimSpace(c.ListingKind), "html_links")
}

func (c Config) withDefaults() Config {
	out := c
	if out.Version == 0 {
		out.Version = 1
	}
	out.Job = out.EffectiveJob()
	out.Kind = out.EffectiveKind()
	out.Fetch = out.EffectiveFetch()
	if len(out.Title) == 0 {
		out.Title = []string{"jsonld_product_name", "og_title"}
	}
	if len(out.Price) == 0 {
		out.Price = []string{"jsonld_offer_price", "jsonld_aggregate_low_price"}
	}
	if len(out.Image) == 0 {
		out.Image = []string{"jsonld_product_image", "og_image"}
	}
	if len(out.Currency) == 0 {
		out.Currency = []string{"jsonld_price_currency", "default_currency"}
	}
	if out.DefaultCurrency == "" {
		out.DefaultCurrency = "BYN"
	}
	if out.UserAgent == "" {
		out.UserAgent = "Mozilla/5.0 (compatible; Parser/1.0)"
	}
	if out.NoPrice == "" {
		out.NoPrice = "error"
	}
	return out
}
