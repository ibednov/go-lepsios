package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/ibednov/go-lepsios/auth/claims"
	"github.com/ibednov/go-lepsios/auth/validator"
	httpmw "github.com/ibednov/go-lepsios/httpx/middleware"
)

// Optional attaches a principal when a valid Bearer JWT is present.
// No Authorization header → anonymous. Header present but invalid/empty → 401.
func Optional(v validator.TokenValidator, opts ...Option) gin.HandlerFunc {
	o := applyOptions(opts)
	return func(c *gin.Context) {
		if shouldSkip(c.Request.URL.Path, o.skipPaths) {
			c.Next()
			return
		}

		authz := strings.TrimSpace(c.GetHeader("Authorization"))
		if authz == "" {
			c.Next()
			return
		}

		raw, ok := extractBearer(authz)
		if !ok {
			// Header present but not a usable Bearer token (incl. "Bearer ").
			unauthorized(c, o, "INVALID_TOKEN", "Invalid or expired token")
			return
		}

		principal, err := v.ValidateToken(c.Request.Context(), raw)
		if err != nil {
			unauthorized(c, o, "INVALID_TOKEN", "Invalid or expired token")
			return
		}

		ctx := claims.SetPrincipal(c.Request.Context(), principal)
		c.Request = c.Request.WithContext(ctx)
		c.Set(httpmw.CtxKeyUserID, principal.UserID)
		c.Next()
	}
}
