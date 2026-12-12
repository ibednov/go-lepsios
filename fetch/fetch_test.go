package fetch

import (
	"errors"
	"testing"
)

func TestResultOK(t *testing.T) {
	t.Parallel()
	if !(Result{Status: 200}).OK() || (Result{Status: 498}).OK() || (Result{}).OK() {
		t.Fatal("OK")
	}
}

func TestResultStatusError(t *testing.T) {
	t.Parallel()
	if err := (Result{Status: 200}).StatusError(); err != nil {
		t.Fatalf("2xx: %v", err)
	}
	if err := (Result{Status: 0}).StatusError(); err != nil {
		t.Fatalf("unknown: %v", err)
	}

	err := (Result{Status: 498, FinalURL: "https://shop.example/x", Mode: "stealth"}).StatusError()
	var statusErr *StatusError
	if !errors.As(err, &statusErr) || statusErr.Status != 498 || statusErr.Mode != "stealth" {
		t.Fatalf("%v", err)
	}
	if got := err.Error(); got != "fetch: upstream status 498 for https://shop.example/x" {
		t.Fatalf("error %q", got)
	}
}
