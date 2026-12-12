package telemetry

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/getsentry/sentry-go"
)

var (
	emailRe = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	ipv4Re  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
)

func scrubEvent(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	if event == nil {
		return nil
	}

	event.User.Email = ""
	event.User.IPAddress = ""
	event.User.Username = ""
	event.User.Name = ""
	event.User.Data = scrubStringMap(event.User.Data)
	if looksSensitive(event.User.ID) {
		event.User.ID = ""
	}

	event.Message = scrubText(event.Message)
	event.Tags = scrubStringMap(event.Tags)

	if event.Request != nil {
		event.Request.Cookies = ""
		event.Request.Data = scrubText(event.Request.Data)
		event.Request.QueryString = scrubQuery(event.Request.QueryString)
		event.Request.Headers = scrubHeaders(event.Request.Headers)
		if event.Request.Env != nil {
			delete(event.Request.Env, "REMOTE_ADDR")
			delete(event.Request.Env, "REMOTE_PORT")
		}
	}

	for i := range event.Exception {
		event.Exception[i].Value = scrubText(event.Exception[i].Value)
	}
	for _, b := range event.Breadcrumbs {
		if b == nil {
			continue
		}
		b.Message = scrubText(b.Message)
		b.Data = scrubAnyMap(b.Data)
	}

	return event
}

func scrubHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return headers
	}
	out := make(map[string]string, len(headers))
	for k, v := range headers {
		if sensitiveHeader(k) {
			continue
		}
		out[k] = scrubText(v)
	}
	return out
}

func sensitiveHeader(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "authorization", "proxy-authorization", "cookie", "set-cookie",
		"x-api-key", "x-auth-token", "x-csrf-token", "x-access-token",
		"x-session-token", "x-forwarded-for", "forwarded", "x-real-ip",
		"www-authenticate":
		return true
	}
	return strings.Contains(n, "token") ||
		strings.Contains(n, "auth") ||
		strings.Contains(n, "secret") ||
		strings.Contains(n, "cookie") ||
		strings.Contains(n, "session") ||
		strings.Contains(n, "api-key")
}

func scrubQuery(raw string) string {
	if raw == "" {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return scrubText(raw)
	}
	out := make(url.Values, len(values))
	for k, vs := range values {
		if sensitiveKey(k) {
			continue
		}
		for _, v := range vs {
			out.Add(k, scrubText(v))
		}
	}
	return out.Encode()
}

func scrubStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return in
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if sensitiveKey(k) {
			continue
		}
		out[k] = scrubText(v)
	}
	return out
}

func scrubAnyMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return in
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if sensitiveKey(k) {
			continue
		}
		if s, ok := v.(string); ok {
			out[k] = scrubText(s)
			continue
		}
		out[k] = v
	}
	return out
}

func sensitiveKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch {
	case k == "email", k == "e-mail", k == "ip", k == "ip_address", k == "ipaddress":
		return true
	case k == "authorization", k == "cookie", k == "cookies", k == "token":
		return true
	case k == "access_token", k == "refresh_token", k == "api_key", k == "apikey":
		return true
	case k == "password", k == "secret", k == "jwt":
		return true
	case strings.Contains(k, "email"), strings.Contains(k, "token"), strings.Contains(k, "secret"):
		return true
	case strings.Contains(k, "password"), strings.Contains(k, "cookie"), strings.Contains(k, "auth"):
		return true
	default:
		return false
	}
}

func looksSensitive(s string) bool {
	return emailRe.MatchString(s) || ipv4Re.MatchString(s)
}

func scrubText(s string) string {
	s = emailRe.ReplaceAllString(s, "[email]")
	s = ipv4Re.ReplaceAllString(s, "[ip]")
	return s
}
