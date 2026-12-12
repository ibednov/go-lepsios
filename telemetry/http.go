package telemetry

import (
	"context"
	"fmt"
	"net/http"

	"github.com/getsentry/sentry-go"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusRecorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Middleware captures panics, 5xx responses, and HTTP transactions.
// Disabled clients return next unchanged.
func (c *Client) Middleware(next http.Handler) http.Handler {
	if c == nil || !c.enabled || next == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub := sentry.CurrentHub().Clone()
		ctx := sentry.SetHubOnContext(r.Context(), hub)
		hub.Scope().SetRequest(r)

		transaction := sentry.StartTransaction(ctx, r.Method+" "+r.URL.Path,
			sentry.WithOpName("http.server"),
			sentry.ContinueTrace(hub, r.Header.Get(sentry.SentryTraceHeader), r.Header.Get(sentry.SentryBaggageHeader)),
		)
		defer transaction.Finish()

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if err := recover(); err != nil {
				hub.RecoverWithContext(context.WithValue(transaction.Context(), sentry.RequestContextKey, r), err)
				panic(err)
			}
		}()

		next.ServeHTTP(rec, r.WithContext(transaction.Context()))
		if rec.status >= http.StatusInternalServerError {
			hub.CaptureMessage(fmt.Sprintf("%s %s returned %d", r.Method, r.URL.Path, rec.status))
		}
		transaction.Status = sentry.HTTPtoSpanStatus(rec.status)
	})
}
