package mailer

import (
	"context"
	"log/slog"
	"testing"
)

func TestLogDeliver(t *testing.T) {
	r, err := NewLog(slog.Default()).Deliver(context.Background(), Message{To: "a@b.c", Subject: "s", Body: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Provider != "log" {
		t.Fatalf("provider=%q", r.Provider)
	}
}
