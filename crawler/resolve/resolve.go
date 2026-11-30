// Package resolve picks a first-party product URL from shop candidates
// (sitemap refs or search hits) by identity. Host fetches pages; this package
// only scores and ranks. Category crawl is out of scope (P3-4).
package resolve

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/ibednov/go-lepsios/productmatch"
)

// Methods written to product_source_urls.resolve_method / crawl_shop_link.
const (
	MethodSitemapIdentity = "sitemap_identity"
	MethodSearchTemplate  = "search_template"
	MethodNoSource        = "no_source"
)

// Statuses for one resolve attempt.
const (
	StatusOK            = "ok"
	StatusLowConfidence = "low_confidence"
	StatusNoMatch       = "no_match"
	StatusNoSource      = "no_source"
)

// Identity is the catalogue product we are looking for on a shop.
type Identity struct {
	Brand   string
	Model   string
	Title   string
	GTIN    string
	MPN     string
	// Axes are variant discriminators (e.g. storage=256gb, color=black).
	// A candidate that contradicts a required axis is rejected even if the title is similar.
	Axes map[string]string
}

// Candidate is one shop-side product pointer (sitemap loc, search hit, Discover ref).
type Candidate struct {
	URL      string
	Title    string
	SourceID string // shop SKU / path id when known
}

// Result is the best match for one identity against a candidate set.
type Result struct {
	URL        string
	SourceID   string
	Method     string
	Confidence float64
	Status     string
	Reasons    []string
}

// MatchInput is one resolve attempt.
type MatchInput struct {
	Identity Identity
	// Method is MethodSitemapIdentity or MethodSearchTemplate (caller chooses).
	Method     string
	Candidates []Candidate
	// AcceptMin: confidence floor for StatusOK (default 0.90).
	AcceptMin float64
	// ReviewMin: below AcceptMin but ≥ ReviewMin → StatusLowConfidence (default 0.72).
	ReviewMin float64
}

// Match scores candidates against identity and returns the best outcome.
// Empty candidates → no_match (caller maps missing shop source → no_source).
func Match(in MatchInput) Result {
	method := strings.TrimSpace(in.Method)
	if method == "" {
		method = MethodSitemapIdentity
	}
	accept := in.AcceptMin
	if accept <= 0 {
		accept = 0.90
	}
	review := in.ReviewMin
	if review <= 0 {
		review = 0.72
	}

	target := productmatch.NormalizeProduct(productmatch.RawProductInput{
		Title: prefer(in.Identity.Title, strings.TrimSpace(in.Identity.Brand+" "+in.Identity.Model)),
		Brand: in.Identity.Brand,
		Model: in.Identity.Model,
	})
	wantAxes := normalizeAxes(in.Identity.Axes)

	var best Result
	best.Method = method
	best.Status = StatusNoMatch
	best.Confidence = 0

	for _, c := range in.Candidates {
		u := strings.TrimSpace(c.URL)
		if u == "" {
			continue
		}
		candTitle := strings.TrimSpace(c.Title)
		if candTitle == "" {
			candTitle = titleFromURL(u)
		}
		cand := productmatch.NormalizeProduct(productmatch.RawProductInput{
			Title: candTitle,
			Brand: in.Identity.Brand, // brand rarely present on sitemap loc alone
			URL:   u,
		})
		// Prefer explicit model from identity when scoring brand+model.
		if target.Model != "" {
			cand.Model = extractModelHint(candTitle, target.Model)
		}

		sim := productmatch.CompareProducts(target, cand)
		score := sim.Score
		reasons := productmatch.StringMatchReasons(sim.Reasons)

		if gtin := digitsOnly(in.Identity.GTIN); gtin != "" && strings.Contains(digitsOnly(candTitle+u+c.SourceID), gtin) {
			score = max(score, 0.98)
			reasons = append(reasons, "gtin")
		}
		if mpn := strings.ToLower(strings.TrimSpace(in.Identity.MPN)); mpn != "" {
			hay := strings.ToLower(candTitle + " " + u + " " + c.SourceID)
			if strings.Contains(hay, mpn) {
				score = max(score, 0.96)
				reasons = append(reasons, "mpn")
			}
		}

		gotAxes := axesFromText(candTitle + " " + u)
		if conflict, axis := axisConflict(wantAxes, gotAxes); conflict {
			// Wrong storage/model axis — reject regardless of fuzzy title score.
			_ = axis
			continue
		}
		if len(wantAxes) > 0 && axesSatisfied(wantAxes, gotAxes) {
			score = max(score, min(1, score+0.05))
			reasons = append(reasons, "axes")
		}
		// Strong identity: model present + no tier conflict + storage axis ok → sitemap-grade hit.
		if target.Model != "" && modelPresent(candTitle+" "+u, target.Model) &&
			!modelTierConflict(candTitle+" "+u, target.Model) &&
			(len(wantAxes) == 0 || axesSatisfied(wantAxes, gotAxes) || len(gotAxes) == 0) {
			if score < 0.92 && (sim.Breakdown.BrandModelScore >= 1 || modelPresent(candTitle, target.Model)) {
				score = max(score, 0.92)
				reasons = append(reasons, "model_identity")
			}
		}

		// Model token must appear when identity has a model (blocks "iPhone 15" vs "iPhone 16").
		if target.Model != "" && !modelPresent(candTitle+" "+u, target.Model) {
			continue
		}
		// Reject tier upgrades not in identity model (15 vs 15 Pro / Max / Plus).
		if target.Model != "" && modelTierConflict(candTitle+" "+u, target.Model) {
			continue
		}

		if score > best.Confidence {
			best = Result{
				URL:        u,
				SourceID:   strings.TrimSpace(c.SourceID),
				Method:     method,
				Confidence: score,
				Reasons:    reasons,
			}
			switch {
			case score >= accept:
				best.Status = StatusOK
			case score >= review:
				best.Status = StatusLowConfidence
			default:
				best.Status = StatusNoMatch
			}
		}
	}

	if best.Status == StatusNoMatch {
		best.URL = ""
		best.SourceID = ""
		best.Confidence = 0
		best.Reasons = nil
	}
	return best
}

// BuildSearchURL fills searchUrlTemplate. Placeholders: {query}, {q}, {sku}, {gtin}.
// query is URL-query-escaped. Empty template → "".
func BuildSearchURL(template, query, sku, gtin string) string {
	t := strings.TrimSpace(template)
	if t == "" {
		return ""
	}
	q := url.QueryEscape(strings.TrimSpace(query))
	repl := strings.NewReplacer(
		"{query}", q,
		"{q}", q,
		"{sku}", url.QueryEscape(strings.TrimSpace(sku)),
		"{gtin}", url.QueryEscape(digitsOnly(gtin)),
	)
	out := repl.Replace(t)
	if strings.Contains(out, "{") {
		// unresolved placeholder — treat as unusable
		return ""
	}
	return out
}

// SearchQuery builds a conservative shop search string from identity.
func SearchQuery(id Identity) string {
	parts := make([]string, 0, 4)
	if b := strings.TrimSpace(id.Brand); b != "" {
		parts = append(parts, b)
	}
	if m := strings.TrimSpace(id.Model); m != "" {
		parts = append(parts, m)
	}
	for _, v := range id.Axes {
		if v = strings.TrimSpace(v); v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return strings.TrimSpace(id.Title)
	}
	return strings.Join(parts, " ")
}

var (
	nonAlnumRE = regexp.MustCompile(`[^a-z0-9а-яё]+`)
	spaceRE    = regexp.MustCompile(`\s+`)
	storageRE  = regexp.MustCompile(`(?i)\b(\d+)\s*(tb|gb|гб|тб)\b`)
)

func prefer(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func titleFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return ""
	}
	segs := strings.Split(path, "/")
	last := segs[len(segs)-1]
	last = strings.TrimSuffix(last, ".html")
	last = strings.ReplaceAll(last, "-", " ")
	last = strings.ReplaceAll(last, "_", " ")
	return last
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeAxes(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		k = strings.ToLower(strings.TrimSpace(k))
		v = normalizeAxisValue(v)
		if k == "" || v == "" {
			continue
		}
		out[k] = v
	}
	return out
}

func normalizeAxisValue(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.ReplaceAll(v, " ", "")
	// 256 GB → 256gb
	if m := storageRE.FindStringSubmatch(v); len(m) == 3 {
		unit := strings.ToLower(m[2])
		switch unit {
		case "гб":
			unit = "gb"
		case "тб":
			unit = "tb"
		}
		return m[1] + unit
	}
	return nonAlnumRE.ReplaceAllString(v, "")
}

func axesFromText(text string) map[string]string {
	text = strings.ToLower(text)
	out := map[string]string{}
	for _, m := range storageRE.FindAllStringSubmatch(text, -1) {
		if len(m) != 3 {
			continue
		}
		unit := m[2]
		switch unit {
		case "гб":
			unit = "gb"
		case "тб":
			unit = "tb"
		}
		// last storage token wins (URLs often end with capacity)
		out["storage"] = m[1] + unit
	}
	return out
}

func axisConflict(want, got map[string]string) (bool, string) {
	if len(want) == 0 || len(got) == 0 {
		return false, ""
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok {
			continue
		}
		if gv != wv {
			return true, k
		}
	}
	return false, ""
}

func axesSatisfied(want, got map[string]string) bool {
	if len(want) == 0 {
		return true
	}
	for k, wv := range want {
		if got[k] != wv {
			return false
		}
	}
	return true
}

func modelPresent(hay, model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return true
	}
	hay = strings.ToLower(hay)
	// allow "iphone 15 pro" model "15 pro" or "iphone-15-pro"
	normHay := " " + spaceRE.ReplaceAllString(nonAlnumRE.ReplaceAllString(hay, " "), " ") + " "
	normModel := strings.TrimSpace(spaceRE.ReplaceAllString(nonAlnumRE.ReplaceAllString(model, " "), " "))
	if normModel == "" {
		return true
	}
	// Whole-word tokens only — "air" must not match inside "airpods".
	allWords := true
	for _, tok := range strings.Fields(normModel) {
		if !strings.Contains(normHay, " "+tok+" ") {
			allWords = false
			break
		}
	}
	if allWords {
		return true
	}
	// Compact form: iphone15pro — reject when a model token is a proper
	// substring of a longer hay token (air ⊂ airpods).
	compactHay := strings.ReplaceAll(strings.TrimSpace(normHay), " ", "")
	compactModel := strings.ReplaceAll(normModel, " ", "")
	if compactModel == "" || !strings.Contains(compactHay, compactModel) {
		return false
	}
	hayToks := strings.Fields(strings.TrimSpace(normHay))
	for _, tok := range strings.Fields(normModel) {
		for _, ht := range hayToks {
			if ht != tok && strings.Contains(ht, tok) && len(ht) > len(tok) {
				return false
			}
		}
	}
	return true
}

func extractModelHint(title, model string) string {
	if modelPresent(title, model) {
		return strings.ToLower(strings.TrimSpace(model))
	}
	return ""
}

var modelTierTokens = []string{"pro", "max", "plus", "mini", "ultra", "air"}

// modelTierConflict is true when hay has a tier token that identity model lacks.
func modelTierConflict(hay, model string) bool {
	hayN := " " + spaceRE.ReplaceAllString(nonAlnumRE.ReplaceAllString(strings.ToLower(hay), " "), " ") + " "
	modelN := " " + spaceRE.ReplaceAllString(nonAlnumRE.ReplaceAllString(strings.ToLower(model), " "), " ") + " "
	for _, tok := range modelTierTokens {
		needle := " " + tok + " "
		if strings.Contains(hayN, needle) && !strings.Contains(modelN, needle) {
			return true
		}
	}
	return false
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
