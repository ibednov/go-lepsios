package telemetry

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
)

const testDSN = "http://publickey@127.0.0.1/1"

func initClient(t *testing.T, transport sentry.Transport, rate float64) *Client {
	t.Helper()
	c, err := New(Config{
		DSN:              testDSN,
		Environment:      "test",
		Release:          "telemetry@test",
		TracesSampleRate: rate,
		FlushTimeout:     time.Second,
		Transport:        transport,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Flush() })
	return c
}

func TestNewDisabledOnEmptyDSN(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if c.Enabled() {
		t.Fatal("empty DSN should be disabled")
	}
	c.CaptureException(errors.New("should not send"))
	if !c.Flush() {
		t.Fatal("no-op flush should succeed")
	}

	called := false
	h := c.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	if h == nil {
		t.Fatal("disabled middleware should return the next handler")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if !called || rec.Code != http.StatusNoContent {
		t.Fatalf("pass-through failed: called=%v status=%d", called, rec.Code)
	}
}

func TestNewFromEnvEmpty(t *testing.T) {
	t.Setenv("GLITCHTIP_DSN", "")
	t.Setenv("APP_ENV", "prod")
	t.Setenv("RELEASE", "1")
	c, err := NewFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.Enabled() {
		t.Fatal("empty GLITCHTIP_DSN should be no-op")
	}
}

func TestCaptureExceptionUsesMockTransport(t *testing.T) {
	transport := &sentry.MockTransport{}
	c := initClient(t, transport, -1)
	c.CaptureException(errors.New("boom"))
	if !c.Flush() {
		t.Fatal("flush failed")
	}
	events := transport.Events()
	if len(events) == 0 {
		t.Fatal("expected captured event")
	}
	found := false
	for _, ev := range events {
		if ev == nil {
			continue
		}
		if strings.Contains(ev.Message, "boom") {
			found = true
		}
		for _, ex := range ev.Exception {
			if strings.Contains(ex.Value, "boom") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("captured events did not include boom: %+v", events[0])
	}
}

func TestBeforeSendScrubsPII(t *testing.T) {
	transport := &sentry.MockTransport{}
	c := initClient(t, transport, -1)

	req := httptest.NewRequest(http.MethodGet, "http://example.com/login?email=a@b.c&token=secret&q=ok", nil)
	req.Header.Set("Authorization", "Bearer super-secret")
	req.Header.Set("Cookie", "sid=abc")
	req.Header.Set("X-Api-Key", "k")
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.10:1234"

	sentry.ConfigureScope(func(scope *sentry.Scope) {
		scope.SetUser(sentry.User{
			Email:     "user@example.com",
			IPAddress: "203.0.113.8",
			Username:  "alice",
			Name:      "Alice",
			ID:        "user@example.com",
		})
		scope.SetRequest(req)
		scope.SetTag("email", "user@example.com")
		scope.SetTag("plan", "pro")
	})
	c.CaptureException(errors.New("failed for user@example.com at 10.0.0.1"))
	if !c.Flush() {
		t.Fatal("flush failed")
	}

	var event *sentry.Event
	for _, ev := range transport.Events() {
		if ev != nil && ev.Type != "transaction" && ev.Type != "session" {
			event = ev
			break
		}
	}
	if event == nil {
		t.Fatal("no error event")
	}
	if event.User.Email != "" || event.User.IPAddress != "" || event.User.Username != "" || event.User.Name != "" || event.User.ID != "" {
		t.Fatalf("user PII not scrubbed: %+v", event.User)
	}
	if event.Request == nil {
		t.Fatal("expected request on event")
	}
	if event.Request.Cookies != "" {
		t.Fatalf("cookies = %q", event.Request.Cookies)
	}
	for _, name := range []string{"Authorization", "Cookie", "X-Api-Key", "X-Forwarded-For"} {
		if _, ok := event.Request.Headers[name]; ok {
			t.Fatalf("header %s was not stripped: %v", name, event.Request.Headers)
		}
	}
	if _, ok := event.Request.Headers["Content-Type"]; !ok {
		t.Fatalf("safe header dropped: %v", event.Request.Headers)
	}
	if strings.Contains(event.Request.QueryString, "token") || strings.Contains(event.Request.QueryString, "a@b.c") {
		t.Fatalf("query still has secrets: %q", event.Request.QueryString)
	}
	if _, ok := event.Tags["email"]; ok {
		t.Fatalf("email tag kept: %v", event.Tags)
	}
	if event.Tags["plan"] != "pro" {
		t.Fatalf("plan tag = %q", event.Tags["plan"])
	}
	blob := event.Message
	for _, ex := range event.Exception {
		blob += ex.Value
	}
	if strings.Contains(blob, "user@example.com") || strings.Contains(blob, "10.0.0.1") {
		t.Fatalf("exception still has PII: %q", blob)
	}
}

func TestHTTPMiddlewareCapturesPanic(t *testing.T) {
	transport := &sentry.MockTransport{}
	c := initClient(t, transport, 1)

	h := c.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("kapow")
	}))
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/boom", nil))
	}()
	if !c.Flush() {
		t.Fatal("flush failed")
	}
	if !hasEventMatching(transport, "kapow") {
		t.Fatalf("panic was not captured: %+v", eventSummary(transport))
	}
}

func TestHTTPMiddlewareCapturesServerError(t *testing.T) {
	transport := &sentry.MockTransport{}
	c := initClient(t, transport, 1)

	h := c.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/fail", nil))
	if !c.Flush() {
		t.Fatal("flush failed")
	}
	if !hasEventMatching(transport, "returned 500") {
		t.Fatalf("5xx was not captured: %+v", eventSummary(transport))
	}
	if !hasTransaction(transport) {
		t.Fatalf("transaction was not captured: %+v", eventSummary(transport))
	}
}

func TestGinMiddlewareCapturesPanicAndError(t *testing.T) {
	transport := &sentry.MockTransport{}
	c := initClient(t, transport, 1)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(c.Gin())
	r.GET("/boom", func(gc *gin.Context) {
		panic("gin-boom")
	})
	r.GET("/err", func(gc *gin.Context) {
		_ = gc.Error(errors.New("handler failed"))
		gc.Status(http.StatusBadGateway)
	})

	func() {
		defer func() { _ = recover() }()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom", nil))
	}()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/err", nil))
	if !c.Flush() {
		t.Fatal("flush failed")
	}
	if !hasEventMatching(transport, "gin-boom") {
		t.Fatalf("gin panic not captured: %+v", eventSummary(transport))
	}
	if !hasEventMatching(transport, "handler failed") {
		t.Fatalf("gin error not captured: %+v", eventSummary(transport))
	}
}

func TestDisabledGinIsPassThrough(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(c.Gin())
	r.GET("/ok", func(gc *gin.Context) {
		gc.Status(http.StatusTeapot)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if w.Code != http.StatusTeapot {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestScrubEventDirect(t *testing.T) {
	ev := &sentry.Event{
		Message: "contact admin@example.com from 8.8.8.8",
		User: sentry.User{
			Email:     "a@b.c",
			IPAddress: "1.2.3.4",
		},
		Request: &sentry.Request{
			Cookies:     "sid=1",
			QueryString: "access_token=abc&ok=1",
			Headers: map[string]string{
				"Authorization": "Bearer x",
				"Cookie":        "a=b",
				"Accept":        "text/plain",
			},
			Env: map[string]string{"REMOTE_ADDR": "9.9.9.9", "REMOTE_PORT": "1"},
		},
		Tags: map[string]string{"token": "t", "k": "v"},
	}
	got := scrubEvent(ev, nil)
	if got.User.Email != "" || got.Request.Cookies != "" {
		t.Fatalf("not scrubbed: %+v", got)
	}
	if _, ok := got.Request.Headers["Authorization"]; ok {
		t.Fatal("auth header kept")
	}
	if got.Request.Headers["Accept"] != "text/plain" {
		t.Fatal("safe header lost")
	}
	if _, ok := got.Request.Env["REMOTE_ADDR"]; ok {
		t.Fatal("REMOTE_ADDR kept")
	}
	if strings.Contains(got.Message, "admin@example.com") {
		t.Fatalf("message = %q", got.Message)
	}
	if _, ok := got.Tags["token"]; ok {
		t.Fatal("token tag kept")
	}
}

func hasTransaction(transport *sentry.MockTransport) bool {
	for _, ev := range transport.Events() {
		if ev != nil && ev.Type == "transaction" {
			return true
		}
	}
	return false
}

func hasEventMatching(transport *sentry.MockTransport, needle string) bool {
	for _, ev := range transport.Events() {
		if ev == nil {
			continue
		}
		if strings.Contains(ev.Message, needle) {
			return true
		}
		for _, ex := range ev.Exception {
			if strings.Contains(ex.Value, needle) {
				return true
			}
		}
	}
	return false
}

func eventSummary(transport *sentry.MockTransport) []string {
	var out []string
	for _, ev := range transport.Events() {
		if ev == nil {
			continue
		}
		line := ev.Type + ":" + ev.Message
		for _, ex := range ev.Exception {
			line += "|" + ex.Value
		}
		out = append(out, line)
	}
	return out
}
