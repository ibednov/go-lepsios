package telemetry

import (
	"context"
	"fmt"
	"net/http"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"
)

// Gin is middleware for the Gin engine used by httpx.
// Register it after httpx.ProvideEngine so panics reach this handler
// before httpx recovery writes the 500 response (repanic is on).
func (c *Client) Gin() gin.HandlerFunc {
	if c == nil || !c.enabled {
		return func(gc *gin.Context) { gc.Next() }
	}
	return func(gc *gin.Context) {
		hub := sentry.CurrentHub().Clone()
		ctx := sentry.SetHubOnContext(gc.Request.Context(), hub)
		hub.Scope().SetRequest(gc.Request)

		name := gc.Request.URL.Path
		if fp := gc.FullPath(); fp != "" {
			name = fp
		}
		transaction := sentry.StartTransaction(ctx,
			fmt.Sprintf("%s %s", gc.Request.Method, name),
			sentry.WithOpName("http.server"),
			sentry.ContinueTrace(hub, gc.GetHeader(sentry.SentryTraceHeader), gc.GetHeader(sentry.SentryBaggageHeader)),
		)
		defer func() {
			transaction.Status = sentry.HTTPtoSpanStatus(gc.Writer.Status())
			transaction.Finish()
		}()

		gc.Request = gc.Request.WithContext(transaction.Context())
		defer func() {
			if err := recover(); err != nil {
				hub.RecoverWithContext(
					context.WithValue(gc.Request.Context(), sentry.RequestContextKey, gc.Request),
					err,
				)
				panic(err)
			}
		}()

		gc.Next()

		if len(gc.Errors) > 0 {
			hub.CaptureException(gc.Errors.Last())
			return
		}
		if gc.Writer.Status() >= http.StatusInternalServerError {
			hub.CaptureMessage(fmt.Sprintf("%s %s returned %d", gc.Request.Method, name, gc.Writer.Status()))
		}
	}
}
