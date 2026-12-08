package mailer

import (
	"context"
	"log/slog"
)

// Log is a Strategy that records acceptance without sending mail (local/dev).
// It never logs recipient, subject, or body — only that a message was accepted.
type Log struct {
	log *slog.Logger
}

// NewLog returns a log-only strategy. log may be nil (uses slog.Default).
func NewLog(log *slog.Logger) *Log {
	if log == nil {
		log = slog.Default()
	}
	return &Log{log: log}
}

// Deliver implements Strategy.
func (l *Log) Deliver(_ context.Context, _ Message) (Receipt, error) {
	l.log.Info("mailer: log strategy accepted message (not delivered)")
	return Receipt{Provider: "log"}, nil
}
