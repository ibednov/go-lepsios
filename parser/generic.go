package parser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ibednov/go-lepsios/currency"
	"github.com/ibednov/go-lepsios/fetch"
	"github.com/ibednov/go-lepsios/parser/recipe"
)

// GenericJSONLD is a catch-all for unknown hosts: bare HTTP → optional stealth fallback,
// then JSON-LD → microdata → og/h1 (default BYN for .by).
// Must be registered last so named recipes win.
type GenericJSONLD struct {
	client  *http.Client
	stealth fetch.Fetcher // optional scrapling ModeHTTP/stealth
}

// NewGenericJSONLD builds the fallback strategy.
func NewGenericJSONLD(stealth fetch.Fetcher) *GenericJSONLD {
	return &GenericJSONLD{
		client:  &http.Client{Timeout: 20 * time.Second},
		stealth: stealth,
	}
}

func (g *GenericJSONLD) Name() string { return "generic" }

func (g *GenericJSONLD) CanHandle(host string) bool {
	return strings.TrimSpace(host) != ""
}

func (g *GenericJSONLD) defaultCfg(pageURL string) recipe.Config {
	cur := "BYN"
	if u, err := url.Parse(pageURL); err == nil {
		h := strings.ToLower(u.Hostname())
		if strings.HasSuffix(h, ".ru") {
			cur = "RUB"
		} else if strings.HasSuffix(h, ".kz") {
			cur = "KZT"
		} else if !strings.HasSuffix(h, ".by") && !strings.HasSuffix(h, ".бел") {
			// leave BYN as soft default for unknown
		}
	}
	return recipe.Config{
		Version:         1,
		Code:            "generic",
		Hosts:           []string{"*"},
		DefaultCurrency: cur,
		NoPrice:         "allow",
		Title:           []string{"jsonld_product_name", "microdata_name", "og_title", "h1_text"},
		Price:           []string{"jsonld_offer_price", "microdata_price"},
		Image:           []string{"jsonld_product_image", "microdata_image", "og_image"},
		Currency:        []string{"jsonld_price_currency", "microdata_currency", "default_currency"},
	}
}

func (g *GenericJSONLD) Parse(ctx context.Context, normalizedURL string) (RawParseResult, error) {
	snap, err := g.extract(ctx, normalizedURL)
	if err != nil {
		return RawParseResult{}, &SidecarError{Code: "parse_failed", Source: "parser.generic.parse", Err: err}
	}
	out, err := g.cardFromSnap(snap)
	if err != nil {
		return RawParseResult{}, err
	}
	if img := strings.TrimSpace(snap.ImageURL); img != "" {
		out.ImageURL = &img
	}
	return out, nil
}

func (g *GenericJSONLD) ParseCard(ctx context.Context, normalizedURL string) (RawParseResult, error) {
	snap, err := g.extract(ctx, normalizedURL)
	if err != nil {
		return RawParseResult{}, &SidecarError{Code: "parse_failed", Source: "parser.generic.parse_card", Err: err}
	}
	return g.cardFromSnap(snap)
}

func (g *GenericJSONLD) ParseProductImageURL(ctx context.Context, normalizedURL string) (*string, error) {
	snap, err := g.extract(ctx, normalizedURL)
	if err != nil {
		return nil, &SidecarError{Code: "parse_failed", Source: "parser.generic.parse_product_image", Err: err}
	}
	if snap.ImageURL == "" {
		return nil, nil
	}
	u := snap.ImageURL
	return &u, nil
}

func (g *GenericJSONLD) cardFromSnap(snap recipe.Snapshot) (RawParseResult, error) {
	if strings.TrimSpace(snap.Title) == "" {
		return RawParseResult{}, &SidecarError{
			Code: "parse_failed", Source: "parser.generic.parse_card",
			Err: fmt.Errorf("title not found"),
		}
	}
	out := RawParseResult{
		Title:    snap.Title,
		Currency: currency.Normalize(currency.Code(snap.Currency), currency.BYN),
	}
	if snap.HasPrice {
		p := snap.Price
		out.Price = &p
	}
	return out, nil
}

func (g *GenericJSONLD) extract(ctx context.Context, pageURL string) (recipe.Snapshot, error) {
	body, err := g.fetchHTML(ctx, pageURL)
	if err != nil {
		return recipe.Snapshot{}, err
	}
	return recipe.ExtractPage(body, g.defaultCfg(pageURL), ""), nil
}

func (g *GenericJSONLD) fetchHTML(ctx context.Context, pageURL string) (string, error) {
	body, status, err := g.bareGET(ctx, pageURL)
	if err == nil && status >= 200 && status < 400 && looksLikeProductHTML(body) {
		return body, nil
	}
	// 403/429/503/empty/antibot → stealth/scrapling if available
	if g.stealth != nil {
		res, ferr := g.stealth.Fetch(ctx, pageURL)
		if ferr != nil {
			if err != nil {
				return "", err
			}
			return "", ferr
		}
		if strings.TrimSpace(res.HTML) != "" {
			return res.HTML, nil
		}
	}
	if err != nil {
		return "", err
	}
	if status >= 400 {
		return "", fmt.Errorf("http %d", status)
	}
	if !looksLikeProductHTML(body) {
		return "", fmt.Errorf("empty or antibot html")
	}
	return body, nil
}

func (g *GenericJSONLD) bareGET(ctx context.Context, pageURL string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ProductParser/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "ru,en;q=0.8")
	resp, err := g.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", resp.StatusCode, err
	}
	return string(b), resp.StatusCode, nil
}

func looksLikeProductHTML(body string) bool {
	if len(body) < 200 {
		return false
	}
	low := strings.ToLower(body)
	if strings.Contains(low, "access denied") || strings.Contains(low, "captcha") {
		return false
	}
	return strings.Contains(low, "application/ld+json") ||
		strings.Contains(low, "og:title") ||
		strings.Contains(low, "itemprop") ||
		strings.Contains(low, "<h1")
}

var (
	_ Strategy            = (*GenericJSONLD)(nil)
	_ CardParser          = (*GenericJSONLD)(nil)
	_ ProductImageParser  = (*GenericJSONLD)(nil)
	_ Named               = (*GenericJSONLD)(nil)
)
