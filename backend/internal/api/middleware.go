package api

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

func HeadBypassMiddleware(c *gin.Context) {
	if c.Request.Method == http.MethodHead {
		c.Request.Method = http.MethodGet
	}
	c.Next()
}

// isSameOrigin tells if a page called the address it was opened at. The proxy in
// front replaces Host, so that is in X-Forwarded-Host. Pages of other sites
// cannot set that header without being allowed first.
func isSameOrigin(c *gin.Context, origin string) bool {
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host != "" && parsed.Host == c.GetHeader("X-Forwarded-Host")
}
