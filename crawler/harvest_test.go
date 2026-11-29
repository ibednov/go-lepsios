package crawler

import (
	"errors"
	"testing"
	"time"
)

func TestBlockedError(t *testing.T) {
	err := &BlockedError{Reason: "HTTP 468", BlockedUntil: time.Now().Add(6 * time.Hour), HTTPStatus: 468}
	if !IsBlocked(err) {
		t.Fatal("expected IsBlocked")
	}
	if !errors.Is(err, ErrBlocked) {
		t.Fatal("expected errors.Is ErrBlocked")
	}
	if got := err.Error(); got == "" || got == ErrBlocked.Error() {
		t.Fatalf("error=%q", got)
	}
}
