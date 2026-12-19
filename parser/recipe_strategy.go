package parser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ibednov/go-lepsios/browser"
	"github.com/ibednov/go-lepsios/currency"
	"github.com/ibednov/go-lepsios/fetch"
	"github.com/ibednov/go-lepsios/log"
	"github.com/ibednov/go-lepsios/parser/fetchretry"
	"github.com/ibednov/go-lepsios/parser/recipe"
	"golang.org/x/sync/singleflight"
)

// RecipeStrategy is a config-driven Strategy (html_jsonld and/or api_json).
type RecipeStrategy struct {
	cfg     recipe.Config
	path    *regexp.Regexp
	client  *http.Client
	fetcher fetch.Fetcher // optional; scrapling/browser — nil = plain http.Client
	pages   browser.PageFetcher
}

// F2-7: one HTML/API extract shared by ParseCard + ParseProductImageURL (90s TTL).
const extractCacheTTL = 90 * time.Second

type extractCacheEntry struct {
	snap recipe.Snapshot
	err  error
	at   time.Time
}

var (
	extractFlight singleflight.Group
	extractCache  sync.Map // key code\0url → extractCacheEntry
)

// SetFetcher replaces plain http GET with an injected transport (scrapling, …).
// nil restores http.Client. Extract path unchanged.
func (s *RecipeStrategy) SetFetcher(f fetch.Fetcher) {
	s.fetcher = f
}

// Config returns the recipe (job × fetch × kind).
func (s *RecipeStrategy) Config() recipe.Config { return s.cfg }

// SetPages enables 468→FetchInPage fallback (same sidecar path as Ozon/WB).
func (s *RecipeStrategy) SetPages(pages browser.PageFetcher) {
	s.pages = pages
}

// FetchFactory builds a transport for recipe.Fetch (stealth|dynamic|browser|http).
// Return nil to keep plain http.Client. Host typically wraps scrapling/browser.
type FetchFactory func(mode string) fetch.Fetcher

// ApplyFetchers sets SetFetcher from each recipe's EffectiveFetch via factory.
func ApplyFetchers(strats []Strategy, factory FetchFactory) {
	if factory == nil {
		return
	}
	for _, st := range strats {
		rs, ok := st.(*RecipeStrategy)
		if !ok {
			continue
		}
		mode := rs.cfg.EffectiveFetch()
		if mode == "" || mode == "http" {
			// optional: still allow factory to inject plain fetch.HTTP
			if f := factory(mode); f != nil {
				rs.SetFetcher(f)
			}
			continue
		}
		if f := factory(mode); f != nil {
			rs.SetFetcher(f)
		}
	}
}

// RecipeStrategiesWithFetch builds strategies and applies factory from recipe.fetch.
func RecipeStrategiesWithFetch(factory FetchFactory, cfgs ...recipe.Config) ([]Strategy, error) {
	out, err := RecipeStrategies(cfgs...)
	if err != nil {
		return nil, err
	}
	ApplyFetchers(out, factory)
	return out, nil
}

func NewRecipeStrategy(cfg recipe.Config) (*RecipeStrategy, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	var path *regexp.Regexp
	if r := strings.TrimSpace(cfg.PathRegex); r != "" {
		re, err := regexp.Compile(r)
		if err != nil {
			return nil, fmt.Errorf("recipe %q path_regex: %w", cfg.Code, err)
		}
		path = re
	}
	return &RecipeStrategy{
		cfg:    cfg,
		path:   path,
		client: &http.Client{Timeout: 20 * time.Second}, // ponytail: bare GET; scrapling has own timeout
	}, nil
}

func RecipeStrategies(cfgs ...recipe.Config) ([]Strategy, error) {
	out := make([]Strategy, 0, len(cfgs))
	for _, c := range cfgs {
		s, err := NewRecipeStrategy(c)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (s *RecipeStrategy) Name() string { return s.cfg.Code }

func (s *RecipeStrategy) CanHandle(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.TrimPrefix(h, "www.")
	for _, allowed := range s.cfg.Hosts {
		a := strings.ToLower(strings.TrimSpace(allowed))
		a = strings.TrimPrefix(a, "www.")
		if h == a {
			return true
		}
	}
	return false
}

func (s *RecipeStrategy) Parse(ctx context.Context, normalizedURL string) (RawParseResult, error) {
	if err := s.validateURL(normalizedURL); err != nil {
		return RawParseResult{}, &SidecarError{Code: "invalid_input", Source: "parser." + s.cfg.Code + ".parse", Err: err}
	}
	// one extract for card+image (avoid ParseCard+ParseProductImageURL double fetch)
	snap, err := s.extract(ctx, normalizedURL)
	if err != nil {
		return RawParseResult{}, sidecarFromExtract("parse_failed", "parser."+s.cfg.Code+".parse", err)
	}
	out, err := s.cardFromSnap(normalizedURL, snap)
	if err != nil {
		return RawParseResult{}, err
	}
	if img := strings.TrimSpace(snap.ImageURL); img != "" {
		out.ImageURL = &img
	}
	return out, nil
}

func (s *RecipeStrategy) ParseCard(ctx context.Context, normalizedURL string) (RawParseResult, error) {
	if err := s.validateURL(normalizedURL); err != nil {
		return RawParseResult{}, &SidecarError{Code: "invalid_input", Source: "parser." + s.cfg.Code + ".parse_card", Err: err}
	}
	snap, err := s.extract(ctx, normalizedURL)
	if err != nil {
		return RawParseResult{}, sidecarFromExtract("parse_failed", "parser."+s.cfg.Code+".parse_card", err)
	}
	out, err := s.cardFromSnap(normalizedURL, snap)
	if err != nil {
		return RawParseResult{}, err
	}
	// ponytail: Parse already set image; ParseCard was missing it → empty product photos
	if img := strings.TrimSpace(snap.ImageURL); img != "" {
		out.ImageURL = &img
	}
	return out, nil
}

func (s *RecipeStrategy) cardFromSnap(pageURL string, snap recipe.Snapshot) (RawParseResult, error) {
	if strings.TrimSpace(snap.Title) == "" {
		return RawParseResult{}, &SidecarError{Code: "parse_failed", Source: "parser." + s.cfg.Code + ".parse_card", Err: fmt.Errorf("title not found")}
	}
	def := s.currencyForURL(pageURL, snap.Currency)
	out := RawParseResult{
		Title:    snap.Title,
		Currency: currency.Normalize(def, currency.Code(s.cfg.DefaultCurrency)),
	}
	if snap.HasPrice && snap.Price > 0 {
		p := snap.Price
		out.Price = &p
	} else if snap.HasPrice && snap.Price == 0 && s.cfg.NoPrice == "allow" {
		p := snap.Price
		out.Price = &p
	} else if s.cfg.NoPrice == "allow" {
		// title-only OK
	} else if snap.HasPrice && snap.Price == 0 {
		// free product with price 0 (steam) — still set pointer
		p := snap.Price
		out.Price = &p
	} else {
		return RawParseResult{}, &SidecarError{
			Code: "no_price", Source: "parser." + s.cfg.Code + ".parse_card",
			Err: fmt.Errorf("no priced offers for %s", snap.Title),
		}
	}
	return out, nil
}

func (s *RecipeStrategy) ParseProductImageURL(ctx context.Context, normalizedURL string) (*string, error) {
	if err := s.validateURL(normalizedURL); err != nil {
		return nil, &SidecarError{Code: "invalid_input", Source: "parser." + s.cfg.Code + ".parse_product_image", Err: err}
	}
	snap, err := s.extract(ctx, normalizedURL)
	if err != nil {
		return nil, sidecarFromExtract("parse_failed", "parser."+s.cfg.Code+".parse_product_image", err)
	}
	if snap.ImageURL == "" {
		return nil, nil
	}
	u := snap.ImageURL
	return &u, nil
}

func (s *RecipeStrategy) extract(ctx context.Context, pageURL string) (snap recipe.Snapshot, err error) {
	// F2-7: panic → structured error (was INTERNAL_ERROR 500 on bad HTML)
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("extract panic: %v", r)
			snap = recipe.Snapshot{}
			log.Error("parser.recipe.extract.panic", "strategy", s.cfg.Code, "url", pageURL, "panic", fmt.Sprint(r))
		}
	}()

	// ozon /t/share → composer needs /product/... path (short composer = empty widgets)
	pageURL = s.resolveShareURL(ctx, pageURL)
	key := s.cfg.Code + "\x00" + pageURL
	if v, ok := extractCache.Load(key); ok {
		e := v.(extractCacheEntry)
		if time.Since(e.at) < extractCacheTTL {
			return e.snap, e.err
		}
	}

	type result struct {
		snap recipe.Snapshot
		err  error
	}
	v, _, _ := extractFlight.Do(key, func() (interface{}, error) {
		start := time.Now()
		// detach cancel so concurrent waiters aren't poisoned by first client cancel
		// ponytail: honor caller deadline (card/scrapling timeout); default 90s
		wall := 90 * time.Second
		if dl, ok := ctx.Deadline(); ok {
			if rem := time.Until(dl); rem > 0 {
				wall = rem
			}
		}
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), wall)
		defer cancel()
		s2, e2 := s.extractUncached(bg, pageURL)
		// do not cache client cancel / short-lived timeouts
		if e2 == nil || isCacheableExtractErr(e2) {
			extractCache.Store(key, extractCacheEntry{snap: s2, err: e2, at: time.Now()})
		}
		log.Info("parser.recipe.extract",
			"strategy", s.cfg.Code,
			"url", pageURL,
			"duration_ms", time.Since(start).Milliseconds(),
			"ok", e2 == nil,
			"has_title", strings.TrimSpace(s2.Title) != "",
			"has_price", s2.HasPrice,
			"has_image", strings.TrimSpace(s2.ImageURL) != "",
		)
		return result{snap: s2, err: e2}, nil
	})
	r := v.(result)
	return r.snap, r.err
}

func isCacheableExtractErr(err error) bool {
	// ponytail: only success is shared; 468/5xx can recover after SetPages/scrapling
	return false
}

// sidecarFromExtract maps transport/shop failures to stable codes (F2-7 OZ opaque 500).
func sidecarFromExtract(code, source string, err error) *SidecarError {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return &SidecarError{Code: "timeout", Source: source, Err: err}
	}
	var st *fetchretry.HTTPStatusError
	if errors.As(err, &st) {
		return &SidecarError{Code: "shop_unavailable", Source: source, Err: err}
	}
	if fetchretry.Retryable(err) {
		return &SidecarError{Code: "shop_unavailable", Source: source, Err: err}
	}
	return &SidecarError{Code: code, Source: source, Err: err}
}

func (s *RecipeStrategy) extractUncached(ctx context.Context, pageURL string) (recipe.Snapshot, error) {
	id := s.pathProductID(pageURL)
	templates := s.apiTemplates()
	var apiSnap recipe.Snapshot
	var apiOK bool
	var lastErr error
	fetchStart := time.Now()
	for _, tpl := range templates {
		apiURL, err := s.expandURLTemplate(tpl, pageURL, id)
		if err != nil {
			lastErr = err
			continue
		}
		body, err := s.fetchURL(ctx, pageURL, apiURL, "application/json")
		if err != nil {
			lastErr = err
			continue
		}
		snap := recipe.ExtractAPI(body, s.cfg, id)
		if strings.TrimSpace(snap.Title) == "" {
			lastErr = fmt.Errorf("api extract empty")
			continue
		}
		apiSnap, apiOK = snap, true
		if snap.HasPrice && snap.Price > 0 {
			break
		}
		// keep first titled snap; try next template for better price
	}
	if apiOK && s.cfg.APIHTMLRefine {
		if htmlBody, err := s.fetchURL(ctx, pageURL, pageURL, "text/html,application/xhtml+xml"); err == nil {
			apiSnap = mergeHTMLRefine(apiSnap, recipe.ExtractPage(htmlBody, s.cfg, id))
		}
		log.Info("parser.recipe.extract.steps", "strategy", s.cfg.Code, "path", "api+html_refine", "fetch_ms", time.Since(fetchStart).Milliseconds())
		return apiSnap, nil
	}
	if apiOK {
		log.Info("parser.recipe.extract.steps", "strategy", s.cfg.Code, "path", "api", "fetch_ms", time.Since(fetchStart).Milliseconds())
		return apiSnap, nil
	}
	if len(templates) > 0 && !s.cfg.APIHTMLFallback {
		if lastErr != nil {
			return recipe.Snapshot{}, lastErr
		}
		return recipe.Snapshot{}, fmt.Errorf("api extract empty")
	}
	body, err := s.fetchURL(ctx, pageURL, pageURL, "text/html,application/xhtml+xml")
	if err != nil {
		if lastErr != nil {
			return recipe.Snapshot{}, lastErr
		}
		return recipe.Snapshot{}, err
	}
	log.Info("parser.recipe.extract.steps", "strategy", s.cfg.Code, "path", "html", "fetch_ms", time.Since(fetchStart).Milliseconds())
	return recipe.ExtractPage(body, s.cfg, id), nil
}

func mergeHTMLRefine(api, html recipe.Snapshot) recipe.Snapshot {
	out := api
	if html.HasPrice && html.Price > 0 {
		// ponytail: site final (WB) beats JSON product(+logistics)
		out.Price = html.Price
		out.HasPrice = true
		if html.Currency != "" {
			out.Currency = html.Currency
		}
	}
	if strings.TrimSpace(out.Title) == "" {
		out.Title = html.Title
	}
	if strings.TrimSpace(out.ImageURL) == "" {
		out.ImageURL = html.ImageURL
	}
	if out.Currency == "" {
		out.Currency = html.Currency
	}
	return out
}

// resolveShareURL follows marketplace short links when fetcher is set.
// Uses FinalURL even on antibot status (403/498) — scrapling still returns landing URL.
func (s *RecipeStrategy) resolveShareURL(ctx context.Context, pageURL string) string {
	if s.fetcher == nil {
		return pageURL
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		return pageURL
	}
	path := strings.ToLower(u.Path)
	// ozon share: /t/AbCd12
	if !strings.HasPrefix(path, "/t/") {
		return pageURL
	}
	res, err := s.fetcher.Fetch(ctx, pageURL)
	if err != nil {
		return pageURL
	}
	final := strings.TrimSpace(res.FinalURL)
	if final == "" || final == pageURL {
		return pageURL
	}
	fu, err := url.Parse(final)
	if err != nil {
		return pageURL
	}
	// drop tracking query; keep product path
	fu.RawQuery = ""
	fu.Fragment = ""
	out := fu.String()
	if out == "" {
		return pageURL
	}
	return out
}

func (s *RecipeStrategy) apiTemplates() []string {
	if len(s.cfg.APIURLTemplates) > 0 {
		out := make([]string, 0, len(s.cfg.APIURLTemplates))
		for _, t := range s.cfg.APIURLTemplates {
			if strings.TrimSpace(t) != "" {
				out = append(out, t)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if t := strings.TrimSpace(s.cfg.APIURLTemplate); t != "" {
		return []string{t}
	}
	return nil
}

func (s *RecipeStrategy) expandURLTemplate(tpl, pageURL, id string) (string, error) {
	if id == "" && strings.Contains(tpl, "{id}") {
		return "", fmt.Errorf("missing path id for api url")
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		return "", err
	}
	hostFull := strings.ToLower(u.Hostname())
	host := strings.TrimPrefix(hostFull, "www.")
	scheme := u.Scheme
	if scheme == "" {
		scheme = "https"
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	if !strings.HasSuffix(path, "/") && (strings.Contains(tpl, "{path}") || strings.Contains(tpl, "{path_q}")) {
		// ozon composer wants trailing slash
		path += "/"
	}
	tld := "by"
	curr := "byn"
	if strings.HasSuffix(host, ".ru") {
		tld, curr = "ru", "rub"
	} else if strings.HasSuffix(host, ".kz") {
		tld, curr = "kz", "kzt"
	}
	origin := scheme + "://www." + host
	if strings.HasPrefix(hostFull, "www.") {
		origin = scheme + "://" + hostFull
	}
	out := tpl
	out = strings.ReplaceAll(out, "{id}", url.PathEscape(id))
	out = strings.ReplaceAll(out, "{page_host}", host)
	out = strings.ReplaceAll(out, "{path}", path)
	out = strings.ReplaceAll(out, "{path_q}", url.QueryEscape(path))
	out = strings.ReplaceAll(out, "{tld}", tld)
	out = strings.ReplaceAll(out, "{curr}", curr)
	out = strings.ReplaceAll(out, "{origin}", origin)
	return out, nil
}

func (s *RecipeStrategy) buildAPIURL(pageURL, id string) (string, error) {
	tpls := s.apiTemplates()
	if len(tpls) == 0 {
		return "", fmt.Errorf("no api url template")
	}
	return s.expandURLTemplate(tpls[0], pageURL, id)
}

func (s *RecipeStrategy) validateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if !s.CanHandle(u.Hostname()) {
		return fmt.Errorf("host not in recipe %s", s.cfg.Code)
	}
	pathLower := strings.ToLower(u.Path)
	for _, bad := range s.cfg.RejectPathContains {
		if bad != "" && strings.Contains(pathLower, strings.ToLower(bad)) {
			return fmt.Errorf("path contains rejected %q", bad)
		}
	}
	mode := strings.ToLower(strings.TrimSpace(s.cfg.PathKeyMode))
	if mode == "last_segment" {
		if s.pathProductID(raw) == "" {
			return fmt.Errorf("path %q has no product key", u.Path)
		}
		return nil
	}
	if s.path != nil {
		m := s.path.FindStringSubmatch(u.Path)
		if m == nil {
			return fmt.Errorf("path %q does not match path_regex", u.Path)
		}
		if len(s.cfg.RejectPathGroup1) > 0 && len(m) > 1 {
			g1 := strings.ToLower(m[1])
			for _, bad := range s.cfg.RejectPathGroup1 {
				if g1 == strings.ToLower(strings.TrimSpace(bad)) {
					return fmt.Errorf("path group1 %q rejected", m[1])
				}
			}
		}
	}
	return nil
}

func (s *RecipeStrategy) currencyForURL(pageURL, extracted string) string {
	u, err := url.Parse(pageURL)
	if err == nil {
		host := strings.ToLower(u.Hostname())
		host = strings.TrimPrefix(host, "www.")
		// Multi-TLD recipes (detmir.ru/by/kz): host map wins over wrong JSON-LD/API default.
		if s.cfg.CurrencyByPageHost != nil {
			if c, ok := s.cfg.CurrencyByPageHost[host]; ok && c != "" {
				return c
			}
		}
		path := strings.ToLower(u.Path)
		type kv struct{ k, v string }
		var pairs []kv
		for k, v := range s.cfg.CurrencyPathPrefix {
			pairs = append(pairs, kv{k, v})
		}
		for i := 0; i < len(pairs); i++ {
			for j := i + 1; j < len(pairs); j++ {
				if len(pairs[j].k) > len(pairs[i].k) {
					pairs[i], pairs[j] = pairs[j], pairs[i]
				}
			}
		}
		for _, p := range pairs {
			if p.k != "" && strings.HasPrefix(path, strings.ToLower(p.k)) {
				return p.v
			}
		}
		if strings.HasSuffix(host, ".ru") {
			return "RUB"
		}
		if strings.HasSuffix(host, ".kz") {
			return "KZT"
		}
	}
	if c := strings.TrimSpace(extracted); c != "" {
		if _, err := currency.Parse(c); err == nil {
			return c
		}
	}
	if s.cfg.DefaultCurrency != "" {
		return s.cfg.DefaultCurrency
	}
	return "BYN"
}

func (s *RecipeStrategy) needsPathID() bool {
	for _, t := range s.apiTemplates() {
		if strings.Contains(t, "{id}") {
			return true
		}
	}
	return strings.Contains(s.cfg.APIURLTemplate, "{id}")
}

func (s *RecipeStrategy) pathProductID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	mode := strings.ToLower(strings.TrimSpace(s.cfg.PathKeyMode))
	if mode == "last_segment" {
		return lastSegmentKey(u.Path, s.cfg.RejectPathRoots, s.cfg.StripPathSuffixes)
	}
	if s.path == nil || s.cfg.PathIDGroup <= 0 {
		// still try group 1 if path matches and PathIDGroup unset but {id} needed
		if s.path != nil {
			m := s.path.FindStringSubmatch(u.Path)
			if len(m) >= 2 && s.cfg.PathIDGroup == 0 && s.needsPathID() {
				return m[1]
			}
			if m != nil && s.cfg.PathIDGroup > 0 && s.cfg.PathIDGroup < len(m) {
				return m[s.cfg.PathIDGroup]
			}
		}
		return ""
	}
	m := s.path.FindStringSubmatch(u.Path)
	if m == nil || s.cfg.PathIDGroup >= len(m) {
		return ""
	}
	return m[s.cfg.PathIDGroup]
}

func lastSegmentKey(path string, rejectRoots, stripSuffixes []string) string {
	path = strings.Trim(path, "/")
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return ""
	}
	root := strings.ToLower(parts[0])
	for _, bad := range rejectRoots {
		if root == strings.ToLower(strings.TrimSpace(bad)) {
			return ""
		}
	}
	last := parts[len(parts)-1]
	for _, suf := range stripSuffixes {
		if strings.EqualFold(last, strings.TrimSpace(suf)) {
			if len(parts) < 3 {
				return ""
			}
			last = parts[len(parts)-2]
			break
		}
	}
	return last
}

func (s *RecipeStrategy) requestHeaders(pageURL, accept string) map[string]string {
	h := map[string]string{"Accept": accept}
	if ua := strings.TrimSpace(s.cfg.UserAgent); ua != "" {
		h["User-Agent"] = ua
	}
	if al := strings.TrimSpace(s.cfg.AcceptLanguage); al != "" {
		h["Accept-Language"] = al
	}
	for k, v := range s.cfg.APIHeaders {
		if exp, err := s.expandURLTemplate(v, pageURL, s.pathProductID(pageURL)); err == nil {
			h[k] = exp
		} else {
			h[k] = v
		}
	}
	return h
}

func (s *RecipeStrategy) fetchURL(ctx context.Context, warmupURL, targetURL, accept string) (string, error) {
	if s.fetcher != nil {
		return s.fetchViaFetcher(ctx, warmupURL, targetURL, accept)
	}
	ua := s.cfg.UserAgent
	if ua == "" {
		ua = "Mozilla/5.0 (compatible; Parser/1.0)"
	}
	headers := s.requestHeaders(warmupURL, accept)
	// F2-7: max 1 retry (2 attempts)
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", ua)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			last = err
			if fetchretry.Retryable(err) && attempt < 1 {
				_ = fetchretry.Wait(ctx, attempt+1, 0)
				continue
			}
			return "", err
		}
		b, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			last = readErr
			continue
		}
		body, err := s.finishFetch(ctx, warmupURL, targetURL, accept, resp.StatusCode, string(b))
		if err != nil {
			last = err
			if (resp.StatusCode >= 500 || resp.StatusCode == 429) && attempt < 1 {
				_ = fetchretry.Wait(ctx, attempt+1, 0)
				continue
			}
			return "", err
		}
		return body, nil
	}
	if last != nil {
		return "", last
	}
	return "", fmt.Errorf("fetch failed")
}

// RequestFetcher is optional: scrapling JSON + custom headers.
type RequestFetcher interface {
	FetchRequest(ctx context.Context, rawURL string, headers map[string]string, preferJSON bool) (fetch.Result, error)
}

// fetchViaFetcher: scrapling/browser transport.
func (s *RecipeStrategy) fetchViaFetcher(ctx context.Context, warmupURL, targetURL, accept string) (string, error) {
	headers := s.requestHeaders(warmupURL, accept)
	preferJSON := strings.Contains(strings.ToLower(accept), "json")
	// F2-7: max 1 retry (2 attempts)
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		var res fetch.Result
		var err error
		if rf, ok := s.fetcher.(RequestFetcher); ok {
			res, err = rf.FetchRequest(ctx, targetURL, headers, preferJSON)
		} else {
			res, err = s.fetcher.Fetch(ctx, targetURL)
		}
		if err != nil {
			last = err
			if fetchretry.Retryable(err) && attempt < 1 {
				_ = fetchretry.Wait(ctx, attempt+1, 0)
				continue
			}
			return "", err
		}
		body, err := s.finishFetch(ctx, warmupURL, targetURL, accept, res.Status, res.HTML)
		if err != nil {
			last = err
			if (res.Status >= 500 || res.Status == 429) && attempt < 1 {
				_ = fetchretry.Wait(ctx, attempt+1, 0)
				continue
			}
			return "", err
		}
		return body, nil
	}
	if last != nil {
		return "", last
	}
	return "", fmt.Errorf("fetch failed")
}

func (s *RecipeStrategy) finishFetch(ctx context.Context, warmupURL, targetURL, accept string, status int, body string) (string, error) {
	if status >= 500 || status == 429 {
		return "", &fetchretry.HTTPStatusError{StatusCode: status, URL: targetURL}
	}
	if status == 468 && s.pages != nil {
		warm := strings.TrimSpace(warmupURL)
		if warm == "" {
			warm = targetURL
		}
		snap, err := s.pages.FetchInPage(ctx, warm, targetURL)
		if err != nil {
			return "", err
		}
		if snap.Status == 468 {
			return "", &fetchretry.HTTPStatusError{StatusCode: 468, URL: targetURL}
		}
		wantJSON := strings.Contains(strings.ToLower(accept), "json")
		if wantJSON && len(snap.Body) > 0 && !browser.LooksLikeChallenge(string(snap.Body)) {
			return string(snap.Body), nil
		}
		if len(snap.HTML) > 0 && !browser.LooksLikeChallenge(string(snap.HTML)) {
			return string(snap.HTML), nil
		}
		if len(snap.Body) > 0 && !browser.LooksLikeChallenge(string(snap.Body)) {
			return string(snap.Body), nil
		}
		return "", &fetchretry.HTTPStatusError{StatusCode: 468, URL: targetURL}
	}
	if status >= 400 {
		return "", &fetchretry.HTTPStatusError{StatusCode: status, URL: targetURL}
	}
	if browser.LooksLikeChallenge(body) {
		// ponytail: treat challenge HTML as block even on 200
		return "", &fetchretry.HTTPStatusError{StatusCode: 403, URL: targetURL}
	}
	return body, nil
}
