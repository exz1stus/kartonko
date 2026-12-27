package image

import (
	"fmt"
	"server/internal/access"
	"server/internal/api/helpers"
	"time"

	"github.com/gin-gonic/gin"
)

// StreamImageChanges godoc
// @Summary Tell when images change
// @Description Server-sent events. "change" has no data and is sent after images were added, changed or deleted. Ask for the images again to see what is different.
// @Tags image
// @Produce text/event-stream
// @Success 200 {string} string "Events"
// @Router /image/events [get]
// @ID StreamImageChanges
func (h *Handler) StreamImageChanges(c *gin.Context) {
	changed, stop := h.changes.Watch(access.From(c).UserID)
	defer stop()
	helpers.StartEvents(c)
	ticker := time.NewTicker(helpers.EventsHeartbeat)
	defer ticker.Stop()
	for {
		message := ": keep-alive\n\n"
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
		case <-changed:
			message = "event: change\ndata:\n\n"
		}
		if _, err := fmt.Fprint(c.Writer, message); err != nil {
			return
		}
		c.Writer.Flush()
	}
}
