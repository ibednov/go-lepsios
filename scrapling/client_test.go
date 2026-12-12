package scrapling

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ibednov/go-lepsios/fetch"
)

func TestFetchPostsJSONAndAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != remotePathFetch {
			t.Fatalf("path %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method %s", r.Method)
		}
		if got := r.Header.Get("X-API-Key"); got != "secret" {
			t.Fatalf("auth %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Fatalf("unexpected bearer %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		var req fetchRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		if req.URL != "https://shop.example/p/1" || req.Mode != "http" {
			t.Fatalf("%+v", req)
		}
		if req.Timeout == nil || *req.Timeout <= 0 {
			t.Fatal("timeout must be sent")
		}
		html := "<html>ok</html>"
		_ = json.NewEncoder(w).Encode(fetchResponse{
			Status:   200,
			FinalURL: "https://shop.example/p/1/",
			HTML:     &html,
			Headers:  map[string]string{"content-type": "text/html"},
			Mode:     "http",
		})
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL + "/", APIKey: "secret", Timeout: time.Second})
	out, err := c.Fetch(context.Background(), "https://shop.example/p/1")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != 200 || out.FinalURL != "https://shop.example/p/1/" || out.HTML != "<html>ok</html>" {
		t.Fatalf("%+v", out)
	}
	if out.Headers["content-type"] != "text/html" || out.Mode != "http" {
		t.Fatalf("%+v", out)
	}
}

func TestFetchRequestForwardsOptionalFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req fetchRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		if req.Mode != "stealth" || req.Selector != ".product" || req.Wait == nil || *req.Wait != 1500 {
			t.Fatalf("%+v", req)
		}
		if req.Timeout == nil || *req.Timeout != 45000 {
			t.Fatalf("timeout %+v", req.Timeout)
		}
		if req.Headers["Accept-Language"] != "ru" || req.Cookies["sid"] != "1" || req.Proxy != "http://proxy:8080" {
			t.Fatalf("%+v", req)
		}
		if !req.RenderJSON {
			t.Fatal("render_json")
		}
		text := "visible text"
		_ = json.NewEncoder(w).Encode(fetchResponse{
			Status:   200,
			FinalURL: req.URL,
			Text:     &text,
			Mode:     "stealth",
		})
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL, DefaultMode: ModeHTTP})
	out, err := c.FetchRequest(context.Background(), Request{
		URL:        "https://shop.example/p/1",
		Mode:       ModeStealth,
		Wait:       1500,
		Selector:   ".product",
		Timeout:    45000,
		Headers:    map[string]string{"Accept-Language": "ru"},
		Cookies:    map[string]string{"sid": "1"},
		Proxy:      "http://proxy:8080",
		RenderJSON: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.HTML != "visible text" || out.Text != "visible text" || out.Mode != "stealth" {
		t.Fatalf("%+v", out)
	}
}

func TestFetchShopStatusIsNotTransportError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		html := "<html>challenge</html>"
		_ = json.NewEncoder(w).Encode(fetchResponse{
			Status:   498,
			FinalURL: "https://ozon.by/product/x",
			HTML:     &html,
			Mode:     "stealth",
		})
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL})
	out, err := c.Fetch(context.Background(), "https://ozon.by/product/x")
	if err != nil {
		t.Fatalf("transport: %v", err)
	}
	if out.Status != 498 || out.OK() {
		t.Fatalf("%+v", out)
	}
	var statusErr *fetch.StatusError
	if !errors.As(out.StatusError(), &statusErr) || statusErr.Status != 498 {
		t.Fatalf("typed: %v", out.StatusError())
	}
}

func TestFetchRejectsEmptyAndNil(t *testing.T) {
	c := New(Options{BaseURL: "http://127.0.0.1:1"})
	if _, err := c.Fetch(context.Background(), ""); !errors.Is(err, ErrEmptyURL) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := c.FetchRequest(context.Background(), Request{URL: "https://x", Mode: "warp"}); !errors.Is(err, ErrInvalidMode) {
		t.Fatalf("mode: %v", err)
	}

	empty := New(Options{})
	if _, err := empty.Fetch(context.Background(), "https://x"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no url: %v", err)
	}

	var nilClient *Client
	if _, err := nilClient.Fetch(context.Background(), "https://x"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil: %v", err)
	}
}

func TestFetchUnauthorizedAndUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/fetch", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": "fetch failed: proxy"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	denied := New(Options{BaseURL: srv.URL, APIKey: "bad"})
	if _, err := denied.Fetch(context.Background(), "https://shop.example/x"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unauthorized: %v", err)
	}

	fail := New(Options{BaseURL: srv.URL, APIKey: "ok"})
	if _, err := fail.Fetch(context.Background(), "https://shop.example/x"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unavailable: %v", err)
	}
}

func TestFetchUnprocessable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"detail":"mode must be http|stealth|dynamic"}`))
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL})
	_, err := c.Fetch(context.Background(), "https://shop.example/x")
	if !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("%v", err)
	}
}

func TestOptionsDefaultsAreGenerous(t *testing.T) {
	o := Options{}.withDefaults()
	if o.Timeout != defaultTimeout || o.Timeout < 60*time.Second {
		t.Fatalf("timeout %+v", o)
	}
	if o.DefaultMode != ModeHTTP || o.MaxConcurrent != 0 {
		t.Fatalf("%+v", o)
	}
}

func TestMaxConcurrentLimitsInFlight(t *testing.T) {
	var inflight atomic.Int32
	var max atomic.Int32
	release := make(chan struct{})
	started := make(chan struct{}, 2)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inflight.Add(1)
		for {
			cur := max.Load()
			if n <= cur || max.CompareAndSwap(cur, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		inflight.Add(-1)
		html := "ok"
		_ = json.NewEncoder(w).Encode(fetchResponse{Status: 200, HTML: &html, Mode: "http"})
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL, MaxConcurrent: 1, Timeout: 2 * time.Second})
	var wg sync.WaitGroup
	wg.Add(2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			_, err := c.Fetch(context.Background(), "https://shop.example/x")
			errs <- err
		}()
	}

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first request did not start")
	}
	time.Sleep(50 * time.Millisecond)
	if max.Load() != 1 {
		t.Fatalf("inflight max %d", max.Load())
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestDefaultModeUsedWhenRequestModeEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req fetchRequest
		_ = json.Unmarshal(body, &req)
		if req.Mode != "dynamic" {
			t.Fatalf("mode %q", req.Mode)
		}
		_ = json.NewEncoder(w).Encode(fetchResponse{Status: 200, Mode: "dynamic"})
	}))
	defer srv.Close()

	c := New(Options{BaseURL: srv.URL, DefaultMode: ModeDynamic})
	out, err := c.Fetch(context.Background(), "https://shop.example/x")
	if err != nil {
		t.Fatal(err)
	}
	if out.Mode != "dynamic" {
		t.Fatalf("%+v", out)
	}
}
