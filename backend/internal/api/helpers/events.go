package helpers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// EventsHeartbeat is how often to write to a quiet event stream, so that
// proxies do not close it.
const EventsHeartbeat = 15 * time.Second

// StartEvents starts a response of server-sent events.
func StartEvents(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	// Next.js would compress and thereby hold back the events otherwise.
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no") // The same for nginx.
	c.Status(http.StatusOK)
	// Next.js holds back the headers until there is something after them.
	_, _ = c.Writer.WriteString(": connected\n\n")
	c.Writer.Flush()
}
