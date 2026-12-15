package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "ua" {
			t.Fatalf("ua=%s", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>ok</html>"))
	}))
	defer srv.Close()

	out, err := (HTTP{Client: srv.Client(), UserAgent: "ua"}).Fetch(context.Background(), srv.URL+"/p")
	if err != nil {
		t.Fatal(err)
	}
	if !out.OK() || !strings.Contains(out.HTML, "ok") || out.Mode != ModeHTTP {
		t.Fatalf("%+v", out)
	}
}
