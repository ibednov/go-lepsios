package analytics

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewDisabledOnEmptyConfig(t *testing.T) {
	t.Parallel()
	c := New(Config{})
	if c.Enabled() {
		t.Fatal("empty config should be disabled")
	}
	c.Track(context.Background(), "click", map[string]any{"n": 1})
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewDisabledOnInvalidURL(t *testing.T) {
	t.Parallel()
	c := New(Config{URL: "not-a-url", WebsiteID: "site"})
	if c.Enabled() {
		t.Fatal("invalid URL should disable the client")
	}
}

func TestTrackPostsUmamiEvent(t *testing.T) {
	t.Parallel()

	var got sendBody
	var ua string
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/send" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		ua = r.Header.Get("User-Agent")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Error(err)
			return
		}
		w.WriteHeader(http.StatusOK)
		close(done)
	}))
	defer srv.Close()

	c := New(Config{
		URL:       srv.URL,
		WebsiteID: "site-id",
		Hostname:  "app.example.com",
		Timeout:   time.Second,
	})
	if !c.Enabled() {
		t.Fatal("expected enabled client")
	}
	ctx := WithPage(context.Background(), "/pricing", "")
	c.Track(ctx, "cta_click", map[string]any{"plan": "pro", "email": "user@example.com"})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("event was not sent")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	if got.Type != "event" {
		t.Fatalf("type = %q", got.Type)
	}
	if got.Payload.Website != "site-id" || got.Payload.Name != "cta_click" {
		t.Fatalf("payload = %+v", got.Payload)
	}
	if got.Payload.URL != "/pricing" || got.Payload.Hostname != "app.example.com" {
		t.Fatalf("url/hostname = %+v", got.Payload)
	}
	if got.Payload.Data["plan"] != "pro" {
		t.Fatalf("data = %+v", got.Payload.Data)
	}
	if _, ok := got.Payload.Data["email"]; ok {
		t.Fatal("email must be stripped from event data")
	}
	if ua != defaultUserAgent {
		t.Fatalf("user-agent = %q", ua)
	}
}

func TestTrackDoesNotBlockOnSlowServer(t *testing.T) {
	t.Parallel()

	unblock := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-unblock
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New(Config{
		URL:       srv.URL,
		WebsiteID: "site-id",
		Timeout:   50 * time.Millisecond,
		QueueSize: 8,
	})
	start := time.Now()
	c.Track(context.Background(), "ping", nil)
	if time.Since(start) > 20*time.Millisecond {
		t.Fatalf("Track blocked for %s", time.Since(start))
	}
	close(unblock)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTrackDropsOnOverflow(t *testing.T) {
	t.Parallel()

	var received atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New(Config{
		URL:       srv.URL,
		WebsiteID: "site-id",
		Timeout:   time.Second,
		QueueSize: 1,
	})
	c.Track(context.Background(), "one", nil)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("sender did not start")
	}
	c.Track(context.Background(), "two", nil)
	c.Track(context.Background(), "three", nil)
	close(release)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if got := received.Load(); got != 2 {
		t.Fatalf("received %d events, want 2 (one in-flight, one queued, one dropped)", got)
	}
}

func TestCloseFlushesQueuedEvents(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var names []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body sendBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		names = append(names, body.Payload.Name)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New(Config{URL: srv.URL, WebsiteID: "site-id", Timeout: time.Second})
	c.Track(context.Background(), "a", nil)
	c.Track(context.Background(), "b", nil)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(names) != 2 {
		t.Fatalf("flushed %v", names)
	}
}

func TestTrackAfterCloseIsNoop(t *testing.T) {
	t.Parallel()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New(Config{URL: srv.URL, WebsiteID: "site-id", Timeout: time.Second})
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	c.Track(context.Background(), "after-close", nil)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if n.Load() != 0 {
		t.Fatalf("sent %d events after close", n.Load())
	}
}

func TestNewFromEnv(t *testing.T) {
	t.Setenv("UMAMI_URL", "")
	t.Setenv("UMAMI_WEBSITE_ID", "")
	if NewFromEnv().Enabled() {
		t.Fatal("empty env should be no-op")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("UMAMI_URL", srv.URL)
	t.Setenv("UMAMI_WEBSITE_ID", "from-env")
	c := NewFromEnv()
	if !c.Enabled() {
		t.Fatal("expected enabled client from env")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestScrubText(t *testing.T) {
	t.Parallel()
	got := scrubText("mail user@example.com from 10.1.2.3")
	if got != "mail [email] from [ip]" {
		t.Fatalf("scrubText = %q", got)
	}
}
