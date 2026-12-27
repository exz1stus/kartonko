package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// extensionOrigin is the browser extension. Its ID comes from the key in
// extension/wxt.config.ts.
const extensionOrigin = "chrome-extension://oheffchkikalaaekjikokfmkkmppdcik"

func HeadBypassMiddleware(c *gin.Context) {
	if c.Request.Method == http.MethodHead {
		c.Request.Method = http.MethodGet
	}
	c.Next()
}
