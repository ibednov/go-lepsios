package recipe

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ListingItem is one product row from a category/search listing page.
type ListingItem struct {
	Key      string
	URL      string
	Title    string
	Brand    string
	ImageURL string
	// PriceMin/Max are diagnostic hints only — hosts must not publish as offers.
	PriceMin *float64
	PriceMax *float64
}

// ListingResult is ParseListing output.
type ListingResult struct {
	Items      []ListingItem
	NextCursor string // empty = no more pages
	Done       bool
}

// ParseListing extracts product candidates from a listing body using cfg listing fields.
// Supports ListingKind "html_links" (default) and "json_products".
func ParseListing(cfg Config, pageURL string, body []byte) (ListingResult, error) {
	kind := strings.TrimSpace(cfg.ListingKind)
	if kind == "" {
		kind = "html_links"
	}
	switch kind {
	case "html_links":
		return parseListingHTML(cfg, pageURL, body)
	case "json_products":
		return parseListingJSON(cfg, pageURL, body)
	default:
		return ListingResult{}, fmt.Errorf("recipe %q: unknown listing_kind %q", cfg.Code, kind)
	}
}

func parseListingHTML(cfg Config, pageURL string, body []byte) (ListingResult, error) {
	reSrc := strings.TrimSpace(cfg.ProductLinkRegex)
	if reSrc == "" {
		return ListingResult{}, fmt.Errorf("recipe %q: product_link_regex required for html_links", cfg.Code)
	}
	re, err := regexp.Compile(reSrc)
	if err != nil {
		return ListingResult{}, fmt.Errorf("recipe %q product_link_regex: %w", cfg.Code, err)
	}
	base, _ := url.Parse(pageURL)
	seen := map[string]bool{}
	var items []ListingItem
	for _, m := range re.FindAllStringSubmatch(string(body), -1) {
		raw := m[0]
		if len(m) > 1 && m[1] != "" && cfg.ProductKeyGroup == 1 {
			// full match may be URL; group 1 key handled below
		}
		ref, err := url.Parse(raw)
		if err != nil {
			continue
		}
		if base != nil {
			ref = base.ResolveReference(ref)
		}
		ref.Fragment = ""
		// keep query only if needed — harvest keys usually path-only
		canonical := ref.String()
		if seen[canonical] {
			continue
		}
		key := ""
		if cfg.ProductKeyGroup > 0 && cfg.ProductKeyGroup < len(m) {
			key = m[cfg.ProductKeyGroup]
		}
		if key == "" {
			parts := strings.Split(strings.Trim(ref.Path, "/"), "/")
			if len(parts) > 0 {
				key = parts[len(parts)-1]
			}
		}
		if key == "" {
			continue
		}
		seen[canonical] = true
		items = append(items, ListingItem{Key: key, URL: canonical})
	}
	// page cursor: if body has next page markers host may set; default page bump
	next := ""
	if len(items) > 0 {
		next = nextPageCursor(pageURL, cfg.ListingPageParam)
	}
	return ListingResult{Items: items, NextCursor: next, Done: len(items) == 0 || next == ""}, nil
}

func nextPageCursor(pageURL, pageParam string) string {
	if pageParam == "" {
		pageParam = "page"
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		return "2"
	}
	q := u.Query()
	cur := q.Get(pageParam)
	n := 1
	if cur != "" {
		if v, err := strconv.Atoi(cur); err == nil {
			n = v
		}
	}
	return strconv.Itoa(n + 1)
}

func parseListingJSON(cfg Config, pageURL string, body []byte) (ListingResult, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return ListingResult{}, fmt.Errorf("recipe %q listing json: %w", cfg.Code, err)
	}
	itemsNode := root
	if p := strings.TrimSpace(cfg.ListingItemsPath); p != "" {
		v, ok := dig(root, p)
		if !ok {
			return ListingResult{Done: true}, nil
		}
		itemsNode = v
	}
	arr, ok := itemsNode.([]any)
	if !ok {
		return ListingResult{}, fmt.Errorf("recipe %q: listing items not an array", cfg.Code)
	}
	base, _ := url.Parse(pageURL)
	var items []ListingItem
	for _, el := range arr {
		it := ListingItem{}
		it.Key = firstString(el, cfg.ListingKeyPaths)
		rawURL := firstString(el, cfg.ListingURLPaths)
		it.Title = firstString(el, cfg.ListingTitlePaths)
		it.Brand = firstString(el, cfg.ListingBrandPaths)
		it.ImageURL = firstString(el, cfg.ListingImagePaths)
		if rawURL != "" {
			if u, err := url.Parse(rawURL); err == nil {
				if base != nil {
					u = base.ResolveReference(u)
				}
				it.URL = u.String()
			} else {
				it.URL = rawURL
			}
		}
		if it.Key == "" && it.URL != "" {
			if u, err := url.Parse(it.URL); err == nil {
				parts := strings.Split(strings.Trim(u.Path, "/"), "/")
				if len(parts) > 0 {
					it.Key = parts[len(parts)-1]
				}
			}
		}
		if min := firstFloat(el, cfg.ListingPriceMinPaths); min != nil {
			it.PriceMin = min
		}
		if max := firstFloat(el, cfg.ListingPriceMaxPaths); max != nil {
			it.PriceMax = max
		}
		if it.Key == "" && it.URL == "" {
			continue
		}
		items = append(items, it)
	}
	next := ""
	if p := strings.TrimSpace(cfg.ListingNextPagePath); p != "" {
		if v, ok := dig(root, p); ok {
			next = fmt.Sprint(v)
			if next == "<nil>" || next == "" {
				next = ""
			}
		}
	} else if len(items) > 0 {
		next = nextPageCursor(pageURL, cfg.ListingPageParam)
	}
	return ListingResult{Items: items, NextCursor: next, Done: len(items) == 0 && next == ""}, nil
}

func dig(v any, path string) (any, bool) {
	cur := v
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func firstString(el any, paths []string) string {
	for _, p := range paths {
		if v, ok := dig(el, p); ok {
			switch t := v.(type) {
			case string:
				if s := strings.TrimSpace(t); s != "" {
					return s
				}
			case float64:
				return strconv.FormatFloat(t, 'f', -1, 64)
			case json.Number:
				return t.String()
			}
		}
	}
	return ""
}

func firstFloat(el any, paths []string) *float64 {
	for _, p := range paths {
		if v, ok := dig(el, p); ok {
			switch t := v.(type) {
			case float64:
				x := t
				return &x
			case string:
				if f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(t), ",", "."), 64); err == nil {
					return &f
				}
			case json.Number:
				if f, err := t.Float64(); err == nil {
					return &f
				}
			}
		}
	}
	return nil
}

// BuildListingURL fills ListingURLTemplate with category, brand, page, cursor.
func BuildListingURL(cfg Config, category, brand, pageOrCursor string) (string, error) {
	tpl := strings.TrimSpace(cfg.ListingURLTemplate)
	if tpl == "" {
		return "", fmt.Errorf("recipe %q: listing_url_template required", cfg.Code)
	}
	page := pageOrCursor
	if page == "" {
		page = "1"
	}
	s := tpl
	s = strings.ReplaceAll(s, "{category}", url.PathEscape(category))
	s = strings.ReplaceAll(s, "{brand}", url.QueryEscape(brand))
	s = strings.ReplaceAll(s, "{page}", url.QueryEscape(page))
	s = strings.ReplaceAll(s, "{cursor}", url.QueryEscape(pageOrCursor))
	if _, err := url.ParseRequestURI(strings.Split(s, "?")[0]); err != nil {
		// still return — host may use relative
		return s, nil
	}
	return s, nil
}
