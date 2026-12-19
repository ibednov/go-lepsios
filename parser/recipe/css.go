package recipe

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var cssPriceNum = regexp.MustCompile(`(\d+(?:[.,]\d+)?)`)

// cssPick returns first match text or attr for selector.
func cssPick(htmlBody, selector, attr string) string {
	selector = strings.TrimSpace(selector)
	if selector == "" || htmlBody == "" {
		return ""
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return ""
	}
	el := doc.Find(selector).First()
	if el.Length() == 0 {
		return ""
	}
	attr = strings.TrimSpace(attr)
	if attr != "" {
		if v, ok := el.Attr(attr); ok {
			return strings.TrimSpace(htmlUnescape(v))
		}
		return ""
	}
	// meta → content; img/source/link → src/href
	tag := ""
	if n := el.Nodes; len(n) > 0 && n[0] != nil {
		tag = strings.ToLower(n[0].Data)
	}
	switch tag {
	case "meta":
		if v, ok := el.Attr("content"); ok {
			return strings.TrimSpace(htmlUnescape(v))
		}
	case "img", "source":
		if v, ok := el.Attr("src"); ok {
			return strings.TrimSpace(v)
		}
	case "link", "a":
		if v, ok := el.Attr("href"); ok {
			return strings.TrimSpace(v)
		}
	}
	return strings.TrimSpace(el.Text())
}

func htmlUnescape(s string) string {
	// local thin wrapper — html.UnescapeString is fine but avoid import cycle noise
	replacer := strings.NewReplacer(
		"&amp;", "&",
		"&lt;", "<",
		"&gt;", ">",
		"&quot;", `"`,
		"&#39;", "'",
		"&nbsp;", " ",
	)
	return replacer.Replace(s)
}

func cssPrice(htmlBody, selector, attr string) (float64, bool) {
	raw := cssPick(htmlBody, selector, attr)
	if raw == "" {
		return 0, false
	}
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\u00a0", " "), " ", "")
	raw = strings.ReplaceAll(raw, ",", ".")
	m := cssPriceNum.FindString(raw)
	if m == "" {
		return 0, false
	}
	p, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0, false
	}
	return p, true
}
