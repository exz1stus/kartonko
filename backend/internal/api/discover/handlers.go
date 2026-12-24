package discover

import (
	"encoding/json"
	goerrors "errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"server/internal/api/helpers"
	imageapi "server/internal/api/image"
	"server/internal/discover"
	"server/internal/discover/telegram"
	"server/internal/discover/telegram/profile"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/user"

	"github.com/gin-gonic/gin"
)

// heartbeat keeps proxies from closing a quiet event stream.
const heartbeat = 15 * time.Second

// maxComparedItems is how many items one request can ask about.
const maxComparedItems = 50

type Handler struct {
	service  *discover.Service
	bot      *telegram.Bot     // Nil if there is none.
	profiles *profile.Profiles // Nil if they are not set up.
}

func NewDiscoverHandler(service *discover.Service, bot *telegram.Bot, profiles *profile.Profiles) *Handler {
	return &Handler{service: service, bot: bot, profiles: profiles}
}

func (h *Handler) RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup) {
	public.POST("/telegram/updates", h.PostTelegramUpdate)
	protected.POST("/telegram/link", h.PostTelegramLink)
	protected.GET("/telegram/profile", h.GetTelegramProfile)
	protected.DELETE("/telegram/profile", h.DeleteTelegramProfile)
	protected.POST("/telegram/profile/login", h.PostTelegramLogin)
	protected.DELETE("/telegram/profile/login", h.DeleteTelegramLogin)
	protected.POST("/telegram/profile/password", h.PostTelegramPassword)
	protected.GET("/telegram/chats", h.ListTelegramChats)
	protected.GET("/events", h.StreamItems)
	protected.GET("/feed", h.GetFeed)
	protected.PUT("/feed", h.PutFeed)
	protected.GET("/sources", h.ListSources)
	protected.POST("/sources", h.PostSource)
	protected.DELETE("/sources/:id", h.DeleteSource)
	protected.GET("/sources/:id/items", h.ListItems)
	protected.GET("/sources/:id/uploaded", h.ListUploadedItems)
	protected.GET("/sources/:id/icon", h.GetSourceIcon)
	protected.GET("/sources/:id/items/:item/raw", h.GetRawItem)
	protected.GET("/sources/:id/items/:item/thumb", h.GetItemThumbnail)
	protected.POST("/sources/:id/items/:item/save", h.SaveItem)
}

// withSource calls fn with the user and the ID of the source in the path.
func withSource(c *gin.Context, fn func(userID, sourceID uint) error) {
	helpers.WithUser(c, func(user *user.User) error {
		id, err := helpers.ParseID(c)
		if err != nil {
			return err
		}
		return fn(user.ID, id)
	})
}

// PostTelegramUpdate receives what the bot got from Telegram. It is only for the
// tgbot service, so it is not in the API docs. The answer may have a reply.
func (h *Handler) PostTelegramUpdate(c *gin.Context) {
	if h.bot == nil {
		errors.RespondError(c, errors.ErrNotFound)
		return
	}
	if !h.bot.Authentic(c.GetHeader("X-Bot-Secret")) {
		errors.RespondError(c, errors.ErrUnauthorized)
		return
	}
	var update telegram.Update
	if err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)).Decode(&update); err != nil {
		errors.RespondError(c, errors.WrapBadRequest(err))
		return
	}
	reply, err := h.bot.Handle(c, update)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	helpers.RespondJSON(c, http.StatusOK, gin.H{"reply": reply})
}

// PostTelegramLink godoc
// @Summary Create a link that connects a Telegram group
// @Description The link works for 15 minutes. Whoever opens it chooses a group, where the bot is added.
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Success 200 {object} TelegramLinkResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/telegram/link [post]
// @ID PostDiscoverTelegramLink
func (h *Handler) PostTelegramLink(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		if h.bot == nil {
			return fmt.Errorf("%w: the Telegram bot is not set up", errors.ErrUnavailable)
		}
		link, err := h.bot.Link(c, user.ID)
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusOK, TelegramLinkResponse{URL: link.URL, NeedsAdmin: link.NeedsAdmin})
		return nil
	})
}

func (h *Handler) respondFeed(c *gin.Context, userID uint, name string) error {
	providers, err := h.service.Providers(c, userID)
	if err != nil {
		return err
	}
	helpers.RespondJSON(c, http.StatusOK, FeedResponse{Name: name, Providers: providers})
	return nil
}

// GetFeed godoc
// @Summary Get the name of the user's feed and what can be added to it
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Success 200 {object} FeedResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /discover/feed [get]
// @ID GetDiscoverFeed
func (h *Handler) GetFeed(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		name, err := h.service.FeedName(c, user.ID)
		if err != nil {
			return err
		}
		return h.respondFeed(c, user.ID, name)
	})
}

// PutFeed godoc
// @Summary Rename the user's feed
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param feed body FeedRequest true "Feed"
// @Success 200 {object} FeedResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /discover/feed [put]
// @ID PutDiscoverFeed
func (h *Handler) PutFeed(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		var request FeedRequest
		if err := helpers.GetJSON(c, &request); err != nil {
			return err
		}
		name, err := h.service.RenameFeed(c, user.ID, request.Name)
		if err != nil {
			return err
		}
		return h.respondFeed(c, user.ID, name)
	})
}

// ListSources godoc
// @Summary List the sources that the user follows
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Success 200 {array} SourceResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /discover/sources [get]
// @ID ListDiscoverSources
func (h *Handler) ListSources(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		sources, err := h.service.Sources(c, user.ID)
		if err != nil {
			return err
		}
		response := make([]SourceResponse, len(sources))
		for i := range sources {
			response[i] = newSourceResponse(&sources[i])
		}
		helpers.RespondJSON(c, http.StatusOK, response)
		return nil
	})
}

// PostSource godoc
// @Summary Follow a source
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param source body SourceRequest true "Source"
// @Success 201 {object} SourceResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources [post]
// @ID PostDiscoverSource
func (h *Handler) PostSource(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		var request SourceRequest
		if err := helpers.GetJSON(c, &request, "Provider", "Ref"); err != nil {
			return err
		}
		source, err := h.service.Follow(c, user.ID, request.Provider, request.Ref)
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusCreated, newSourceResponse(source))
		return nil
	})
}

// DeleteSource godoc
// @Summary Stop following a source
// @Tags discover
// @Security BearerAuth
// @Param id path uint64 true "Source ID"
// @Success 204
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/sources/{id} [delete]
// @ID DeleteDiscoverSource
func (h *Handler) DeleteSource(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		if err := h.service.Unfollow(c, userID, sourceID); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// ListItems godoc
// @Summary List images of a source as they are now
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Param id path uint64 true "Source ID"
// @Param before query string false "Cursor from an earlier page"
// @Success 200 {object} PageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/items [get]
// @ID ListDiscoverItems
func (h *Handler) ListItems(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		page, err := h.service.Page(c, userID, sourceID, c.Query("before"))
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusOK, newPageResponse(page))
		return nil
	})
}

// ListUploadedItems godoc
// @Summary Find items that look the same as an uploaded image
// @Description A quick comparison that can be wrong. Items without a match are left out.
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Param id path uint64 true "Source ID"
// @Param item query []string true "Item IDs, up to 50" collectionFormat(multi)
// @Success 200 {array} UploadedItemResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/uploaded [get]
// @ID ListUploadedDiscoverItems
func (h *Handler) ListUploadedItems(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		items := c.QueryArray("item")
		if len(items) == 0 || len(items) > maxComparedItems {
			return errors.WrapBadRequest(fmt.Errorf("ask about 1 to %d items", maxComparedItems))
		}
		// This context ends when the browser no longer wants to know.
		uploaded, err := h.service.Uploaded(c.Request.Context(), userID, sourceID, items)
		if err != nil {
			return err
		}
		response := make([]UploadedItemResponse, 0, len(uploaded))
		for _, id := range items {
			if imageID, ok := uploaded[id]; ok {
				response = append(response, UploadedItemResponse{ItemID: id, ImageID: imageID})
			}
		}
		helpers.RespondJSON(c, http.StatusOK, response)
		return nil
	})
}

// StreamItems godoc
// @Summary Stream the newest images of one or more sources
// @Description Server-sent events. "page" has a DiscoverPageEvent and is sent at the start and after every change. "status" has {"source_id": integer, "delayed": boolean} and tells whether the source cannot be read at the moment.
// @Tags discover
// @Security BearerAuth
// @Produce text/event-stream
// @Param source query []uint true "Source IDs" collectionFormat(multi)
// @Success 200 {object} PageEvent
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/events [get]
// @ID StreamDiscoverItems
func (h *Handler) StreamItems(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		var query struct {
			Sources []uint `form:"source" binding:"required"`
		}
		if err := c.ShouldBindQuery(&query); err != nil {
			return errors.WrapBadRequest(err)
		}
		ctx := c.Request.Context()
		watch, err := h.service.Watch(ctx, user.ID, query.Sources)
		if err != nil {
			return err
		}

		c.Header("Content-Type", "text/event-stream")
		// Next.js would compress and thereby hold back the events otherwise.
		c.Header("Cache-Control", "no-cache, no-transform")
		c.Header("X-Accel-Buffering", "no") // The same for nginx.
		c.Status(http.StatusOK)
		c.Writer.Flush()

		send := func(event string, data any) error {
			encoded, err := json.Marshal(data)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, encoded)
			return err
		}
		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()
		sent := make(map[uint]*discover.Page)
		// The response has started, so errors can only end it. The browser
		// connects again.
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				if _, err := fmt.Fprint(c.Writer, ": keep-alive\n\n"); err != nil {
					return nil
				}
			case update := <-watch.Updates:
				if update.Page != nil && update.Page != sent[update.SourceID] {
					page, err := watch.WithSaved(ctx, update)
					if err == nil && page == nil {
						continue // The user lost access.
					}
					if err != nil || send("page", PageEvent{SourceID: update.SourceID, Page: newPageResponse(page)}) != nil {
						return nil
					}
					sent[update.SourceID] = update.Page
				}
				if send("status", StatusEvent{SourceID: update.SourceID, Delayed: update.Delayed}) != nil {
					return nil
				}
			}
			c.Writer.Flush()
		}
	})
}

// respondImage sends a file from a source to the browser of the user.
func respondImage(c *gin.Context, data []byte, maxAge time.Duration) error {
	contentType, err := imageHeaders(c, data, maxAge)
	if err != nil {
		return err
	}
	c.Data(http.StatusOK, contentType, data)
	return nil
}

var errNoImage = fmt.Errorf("%w: the source did not send an image", errors.ErrUnavailable)

// imageHeaders needs the start of the file.
func imageHeaders(c *gin.Context, data []byte, maxAge time.Duration) (contentType string, err error) {
	// Files from elsewhere must never be shown as a page of this site.
	contentType = http.DetectContentType(data)
	if !strings.HasPrefix(contentType, "image/") {
		return "", errNoImage
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", fmt.Sprintf("private, max-age=%d", int(maxAge.Seconds())))
	return contentType, nil
}

// GetSourceIcon godoc
// @Summary Get the picture of a source
// @Tags discover
// @Security BearerAuth
// @Produce application/octet-stream
// @Param id path uint64 true "Source ID"
// @Success 200 {file} binary "Image file"
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/icon [get]
// @ID GetDiscoverSourceIcon
func (h *Handler) GetSourceIcon(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		data, err := h.service.Icon(c, userID, sourceID)
		if err != nil {
			return err
		}
		return respondImage(c, data, 24*time.Hour)
	})
}

// GetRawItem godoc
// @Summary Get the file of an image that is not saved
// @Tags discover
// @Security BearerAuth
// @Produce application/octet-stream
// @Param id path uint64 true "Source ID"
// @Param item path string true "Item ID"
// @Success 200 {file} binary "Image file"
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/items/{item}/raw [get]
// @ID GetRawDiscoverItem
func (h *Handler) GetRawItem(c *gin.Context) { h.streamItem(c, false) }

// GetItemThumbnail godoc
// @Summary Get a small version of an image that is not saved
// @Description It is the file itself if the source has no small version.
// @Tags discover
// @Security BearerAuth
// @Produce application/octet-stream
// @Param id path uint64 true "Source ID"
// @Param item path string true "Item ID"
// @Success 200 {file} binary "Image file"
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/items/{item}/thumb [get]
// @ID GetDiscoverItemThumbnail
func (h *Handler) GetItemThumbnail(c *gin.Context) { h.streamItem(c, true) }

func (h *Handler) streamItem(c *gin.Context, preview bool) {
	withSource(c, func(userID, sourceID uint) error {
		w := &imageWriter{c: c}
		// This context ends when the browser no longer wants the image.
		err := h.service.WriteFile(c.Request.Context(), userID, sourceID, c.Param("item"), preview, w)
		if !w.started {
			if err == nil {
				err = errNoImage
			}
			return err
		}
		if err != nil {
			// The status is already sent. Without a proper end, the browser
			// notices that the image is not complete.
			if connection, _, hijackErr := http.NewResponseController(c.Writer).Hijack(); hijackErr == nil {
				_ = connection.Close()
			}
		}
		return nil
	})
}

// imageWriter starts the response with the first part of the file.
type imageWriter struct {
	c       *gin.Context
	started bool
}

func (w *imageWriter) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if !w.started {
		contentType, err := imageHeaders(w.c, data, time.Hour)
		if err != nil {
			return 0, err
		}
		w.c.Header("Content-Type", contentType)
		w.c.Status(http.StatusOK)
		w.started = true
	}
	n, err := w.c.Writer.Write(data)
	w.c.Writer.Flush()
	return n, err
}

// SaveItem godoc
// @Summary Upload an image of a source
// @Description Works like an upload, including the duplicate check and the upload limit.
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path uint64 true "Source ID"
// @Param item path string true "Item ID"
// @Param metadata body SaveRequest true "Metadata"
// @Success 200 {object} SaveResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 409 {object} imageapi.DuplicateErrorResponse
// @Failure 429 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/items/{item}/save [post]
// @ID SaveDiscoverItem
func (h *Handler) SaveItem(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		var request SaveRequest
		if err := helpers.GetJSON(c, &request); err != nil {
			return err
		}
		img, existing, err := h.service.Save(c, userID, sourceID, c.Param("item"), image.UploadRequest{
			Tags:           request.Tags,
			NotDuplicateOf: request.NotDuplicateOf,
		})
		var duplicate *image.DuplicateError
		if goerrors.As(err, &duplicate) {
			c.JSON(http.StatusConflict, imageapi.DuplicateErrorResponse{Error: err.Error(), Duplicates: imageapi.NewDuplicateResponses(duplicate.Duplicates)})
			return nil
		}
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusOK, SaveResponse{Image: imageapi.NewImageResponse(img), Existing: existing})
		return nil
	})
}
