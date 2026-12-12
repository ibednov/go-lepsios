package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ibednov/go-lepsios/fetch"
)

func TestRemoteFetchImplementsFetcher(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != remotePathFetchInPage {
			t.Fatalf("path %s", r.URL.Path)
		}
		var req remoteFetchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.WarmupURL != req.RequestURL || req.WarmupURL != "https://ozon.by/product/x-1/" {
			t.Fatalf("%+v", req)
		}
		_ = json.NewEncoder(w).Encode(remoteFetchResponse{
			HTML:   []byte("<html>page</html>"),
			Status: 200,
		})
	}))
	defer srv.Close()

	var pages fetch.Fetcher = NewRemote(srv.URL, "", time.Second)
	out, err := pages.Fetch(context.Background(), "https://ozon.by/product/x-1/")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != 200 || out.HTML != "<html>page</html>" || out.FinalURL != "https://ozon.by/product/x-1/" {
		t.Fatalf("%+v", out)
	}
}

func TestRemoteFetchUsesBodyWhenHTMLEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(remoteFetchResponse{
			Body:   []byte(`{"widgetStates":{}}`),
			Status: 468,
		})
	}))
	defer srv.Close()

	out, err := NewRemote(srv.URL, "", time.Second).Fetch(context.Background(), "https://ozon.by/product/x-1/")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != 468 || out.HTML != `{"widgetStates":{}}` {
		t.Fatalf("%+v", out)
	}
	if shopErr := out.StatusError(); shopErr == nil {
		t.Fatal("expected shop status error")
	}
}

func TestRemoteFetchPropagatesErrors(t *testing.T) {
	var nilRemote *RemoteClient
	if _, err := nilRemote.Fetch(context.Background(), "https://ozon.by/x"); !errors.Is(err, ErrRemoteUnavailable) {
		t.Fatalf("nil: %v", err)
	}
	c := NewRemote("http://127.0.0.1", "", time.Second)
	if _, err := c.Fetch(context.Background(), ""); !errors.Is(err, ErrEmptyPageURL) {
		t.Fatalf("empty: %v", err)
	}
}
