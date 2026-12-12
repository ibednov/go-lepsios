package analytics

import (
	"os"
	"regexp"
	"strings"
)

var (
	emailRe = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	ipv4Re  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
)

func getenv(key string) string {
	return strings.TrimSpace(os.Getenv(key))
}

func cloneData(data map[string]any) map[string]any {
	if len(data) == 0 {
		return nil
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		out[k] = v
	}
	return out
}

func scrubData(data map[string]any) map[string]any {
	if len(data) == 0 {
		return nil
	}
	out := make(map[string]any, len(data))
	for k, v := range data {
		if sensitiveKey(k) {
			continue
		}
		switch val := v.(type) {
		case string:
			out[k] = scrubText(val)
		default:
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sensitiveKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch {
	case k == "email", k == "e-mail", k == "ip", k == "ip_address", k == "ipaddress":
		return true
	case k == "authorization", k == "cookie", k == "cookies", k == "token", k == "access_token":
		return true
	case k == "refresh_token", k == "api_key", k == "apikey", k == "password", k == "secret":
		return true
	case strings.Contains(k, "email"), strings.Contains(k, "token"), strings.Contains(k, "secret"):
		return true
	case strings.Contains(k, "password"), strings.Contains(k, "cookie"), strings.Contains(k, "auth"):
		return true
	default:
		return false
	}
}

func scrubText(s string) string {
	s = emailRe.ReplaceAllString(s, "[email]")
	s = ipv4Re.ReplaceAllString(s, "[ip]")
	return s
}
