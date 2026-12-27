package discover

import (
	"cmp"
	goerrors "errors"
	"net/http"
	"time"

	"server/internal/access"
	"server/internal/api/helpers"
	imageapi "server/internal/api/image"
	"server/internal/discover"
	"server/internal/discover/web"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/user"

	"github.com/gin-gonic/gin"
)

// These handlers bring images into the library of a user: by sync, from the
// inbox and by address.

type SyncRequest struct {
	Enabled bool `json:"enabled"`
	// Board for the images, 0 for none.
	BoardID uint     `json:"board_id"`
	Tags    []string `json:"tags"`
	// The default of the user if empty.
	Visibility access.Visibility `json:"visibility" validate:"optional" enums:"private,unlisted,public"`
	// Shortest allowed shorter side in pixels.
	MinSide int `json:"min_side"`
	// Formats such as jpg. Empty for all.
	Formats []string `json:"formats"`
	// Words separated by commas. The caption has to have one of these.
	Include string `json:"include"`
	// The caption must not have any of these.
	Exclude string `json:"exclude"`
	// Adds this many of the newest images that are already there. Leave it out to
	// go on from where the sync is.
	Backfill *int `json:"backfill,omitempty" validate:"optional"`
} // @name DiscoverSyncRequest

type SyncResponse struct {
	Enabled    bool              `json:"enabled"`
	BoardID    uint              `json:"board_id"`
	Tags       []string          `json:"tags"`
	Visibility access.Visibility `json:"visibility"`
	MinSide    int               `json:"min_side"`
	Formats    []string          `json:"formats"`
	Include    string            `json:"include"`
	Exclude    string            `json:"exclude"`
	// Older images that are left to add.
	Backfill int        `json:"backfill"`
	LastAt   *time.Time `json:"last_at,omitempty" validate:"optional"`
	NextAt   time.Time  `json:"next_at"`
	// Why the last run failed. Empty if it did not.
	LastError string `json:"last_error"`
} // @name DiscoverSync

func newSyncResponse(sync *discover.Sync) *SyncResponse {
	if sync == nil {
		return nil
	}
	list := func(values []string) []string { return append([]string{}, values...) }
	return &SyncResponse{
		Enabled: sync.Enabled, BoardID: sync.Target.BoardID, Tags: list(sync.Target.Tags), Visibility: sync.Target.Visibility,
		MinSide: sync.MinSide, Formats: list(sync.Formats), Include: sync.Include, Exclude: sync.Exclude,
		Backfill: sync.Backfill, LastAt: sync.LastAt, NextAt: sync.NextAt, LastError: sync.LastError,
	}
}

type LinkItemRequest struct {
	ImageID uint `json:"image_id"`
} // @name DiscoverLinkRequest

type OriginResponse struct {
	// Kind of the source, or url for an image that was added by its address.
	Provider string `json:"provider"`
	// Name of the source.
	Title string `json:"title"`
	// Address of the post. Empty if it has none.
	URL      string     `json:"url"`
	Caption  string     `json:"caption"`
	PostedAt *time.Time `json:"posted_at,omitempty" validate:"optional"`
	AddedAt  time.Time  `json:"added_at"`
	// Everybody who sees the image also sees this origin.
	Public bool `json:"public"`
} // @name ImageOrigin

func newOriginResponse(record *discover.Record) OriginResponse {
	return OriginResponse{
		Provider: record.Provider, Title: record.Title, URL: record.URL, Caption: record.Caption,
		PostedAt: record.PostedAt, AddedAt: record.CreatedAt, Public: record.Public,
	}
}

type SyncEntryResponse struct {
	ID     uint            `json:"id"`
	Origin OriginResponse  `json:"origin"`
	Status discover.Status `json:"status" enums:"saved,review,dismissed,filtered,failed"`
	// For dismissed: deleted, skipped. For filtered: include, exclude, format,
	// size. For failed, an error message.
	Reason  string    `json:"reason"`
	ImageID uint      `json:"image_id,omitempty" validate:"optional"`
	At      time.Time `json:"at"`
} // @name DiscoverSyncEntry

type SyncLogResponse struct {
	// How many images were handled so far, by status.
	Counts  map[discover.Status]int `json:"counts"`
	Entries []SyncEntryResponse     `json:"entries"`
} // @name DiscoverSyncLog

type ReviewResponse struct {
	ID     uint           `json:"id"`
	Origin OriginResponse `json:"origin"`
	Format string         `json:"format"`
	Width  uint           `json:"width"`
	Height uint           `json:"height"`
	// The images it looks like, best match first. Empty if they were deleted.
	Similar []imageapi.DuplicateResponse `json:"similar"`
} // @name DiscoverReview

type ReviewCountResponse struct {
	Count int64 `json:"count"`
} // @name DiscoverReviewCount

type DecisionRequest struct {
	Decision discover.Decision `json:"decision" enums:"keep,replace,skip"`
} // @name DiscoverDecision

type LinkRequest struct {
	URL string `json:"url"`
} // @name ImportLink

type LinkedImageResponse struct {
	URL string `json:"url"`
	// 0 if the page does not tell.
	Width  int `json:"width"`
	Height int `json:"height"`
} // @name ImportImage

type LinkedPageResponse struct {
	URL    string                `json:"url"`
	Title  string                `json:"title"`
	Images []LinkedImageResponse `json:"images"`
	// Address of the RSS or Atom feed of the page. Empty if it has none.
	Feed string `json:"feed"`
} // @name ImportPage

type ImportOriginRequest struct {
	ImageID uint   `json:"image_id"`
	URL     string `json:"url"`
	// The page that the image was found on, if any.
	PageURL   string `json:"page_url,omitempty" validate:"optional"`
	PageTitle string `json:"page_title,omitempty" validate:"optional"`
} // @name ImportOrigin

func (h *Handler) registerLibraryRoutes(public *gin.RouterGroup, protected *gin.RouterGroup) {
	public.GET("/images/:id/origins", h.ListOrigins)
	protected.PUT("/sources/:id/items/:item/image", h.LinkItem)
	protected.PUT("/sources/:id/sync", h.PutSync)
	protected.POST("/sources/:id/sync/run", h.RunSync)
	protected.GET("/sources/:id/sync/log", h.GetSyncLog)
	protected.GET("/review", h.ListReviews)
	protected.GET("/review/count", h.CountReviews)
	protected.GET("/review/:id/raw", h.GetRawReview)
	protected.POST("/review/:id", h.DecideReview)
	protected.POST("/import/page", h.ReadImportPage)
	protected.POST("/import/file", h.ReadImportFile)
	protected.PUT("/import/origin", h.PutImportOrigin)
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
	helpers.WithUser(c, func(user *user.User) error {
		id, err := helpers.ParseID(c)
		if err != nil {
			return err
		}
		var request SaveRequest
		if err := helpers.GetJSON(c, &request); err != nil {
			return err
		}
		img, existing, err := h.service.Save(c, user.ID, id, c.Param("item"), image.UploadRequest{
			Tags:           request.Tags,
			NotDuplicateOf: request.NotDuplicateOf,
			Visibility:     cmp.Or(request.Visibility, user.DefaultVisibility),
		})
		return respondSaved(c, img, existing, err)
	})
}

// LinkItem godoc
// @Summary Remember that an uploaded image is an item of a source
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Param id path uint64 true "Source ID"
// @Param item path string true "Item ID"
// @Param image body LinkItemRequest true "Image of the user"
// @Success 204
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/items/{item}/image [put]
// @ID LinkDiscoverItem
func (h *Handler) LinkItem(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		var request LinkItemRequest
		if err := helpers.GetJSON(c, &request, "ImageID"); err != nil {
			return err
		}
		if err := h.service.Link(c, userID, sourceID, c.Param("item"), request.ImageID); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// ListOrigins godoc
// @Summary Tells where an image came from
// @Description Others than the owner do not see origins that are not public, such as chats
// @Tags discover
// @Produce json
// @Param id path uint64 true "Image ID"
// @Success 200 {array} OriginResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/images/{id}/origins [get]
// @ID ListImageOrigins
func (h *Handler) ListOrigins(c *gin.Context) {
	id, err := helpers.ParseID(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	records, err := h.service.Origins(c, id)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	response := make([]OriginResponse, len(records))
	for i := range records {
		response[i] = newOriginResponse(&records[i])
	}
	helpers.RespondJSON(c, http.StatusOK, response)
}

// PutSync godoc
// @Summary Start, change or pause the sync of a source
// @Description A sync adds new images of the source to the library of the user by itself. Images that the user deleted are not added again.
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path uint64 true "Source ID"
// @Param sync body SyncRequest true "Settings"
// @Success 200 {object} SyncResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/sync [put]
// @ID PutDiscoverSync
func (h *Handler) PutSync(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		id, err := helpers.ParseID(c)
		if err != nil {
			return err
		}
		var request SyncRequest
		if err := helpers.GetJSON(c, &request); err != nil {
			return err
		}
		sync, err := h.service.SetSync(c, user.ID, id, discover.SyncRequest{
			Enabled: request.Enabled,
			Settings: discover.Settings{
				Target: discover.Target{
					BoardID: request.BoardID, Tags: request.Tags, Visibility: request.Visibility,
				},
				MinSide: request.MinSide, Formats: request.Formats, Include: request.Include, Exclude: request.Exclude,
			},
			Backfill: request.Backfill,
			Usual:    user.DefaultVisibility,
		})
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusOK, newSyncResponse(sync))
		return nil
	})
}

// RunSync godoc
// @Summary Sync a source soon instead of at its next time
// @Tags discover
// @Security BearerAuth
// @Param id path uint64 true "Source ID"
// @Success 204
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/sync/run [post]
// @ID RunDiscoverSync
func (h *Handler) RunSync(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		if err := h.service.SyncSoon(c, userID, sourceID); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// GetSyncLog godoc
// @Summary List what a sync did
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Param id path uint64 true "Source ID"
// @Param cursor query int false "Pagination cursor"
// @Param limit query int false "Limit results" default(20)
// @Success 200 {object} SyncLogResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/sources/{id}/sync/log [get]
// @ID GetDiscoverSyncLog
func (h *Handler) GetSyncLog(c *gin.Context) {
	withSource(c, func(userID, sourceID uint) error {
		cursor, limit, err := helpers.GetCursorLimit(c)
		if err != nil {
			return err
		}
		counts, err := h.service.SyncCounts(c, userID, sourceID)
		if err != nil {
			return err
		}
		delete(counts, discover.Older) // Nothing was done with them.
		records, err := h.service.SyncLog(c, userID, sourceID, cursor, limit)
		if err != nil {
			return err
		}
		entries := make([]SyncEntryResponse, len(records))
		for i := range records {
			record := &records[i]
			entries[i] = SyncEntryResponse{ID: record.ID, Origin: newOriginResponse(record), Status: record.Status, Reason: record.Reason, At: record.UpdatedAt}
			if record.ImageID != nil {
				entries[i].ImageID = *record.ImageID
			}
		}
		helpers.RespondJSON(c, http.StatusOK, SyncLogResponse{Counts: counts, Entries: entries})
		return nil
	})
}

// ListReviews godoc
// @Summary List synced images that look like others and wait for a decision
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Param cursor query int false "Pagination cursor"
// @Param limit query int false "Limit results" default(20)
// @Success 200 {array} ReviewResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /discover/review [get]
// @ID ListDiscoverReviews
func (h *Handler) ListReviews(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		cursor, limit, err := helpers.GetCursorLimit(c)
		if err != nil {
			return err
		}
		items, err := h.service.Reviews(c, user.ID, cursor, limit)
		if err != nil {
			return err
		}
		response := make([]ReviewResponse, len(items))
		for i := range items {
			item := &items[i]
			response[i] = ReviewResponse{
				ID: item.ID, Origin: newOriginResponse(&item.Record), Format: item.Pending.Format,
				Width: item.Pending.Width, Height: item.Pending.Height, Similar: imageapi.NewDuplicateResponses(item.Similar),
			}
		}
		helpers.RespondJSON(c, http.StatusOK, response)
		return nil
	})
}

// CountReviews godoc
// @Summary Count the synced images that wait for a decision
// @Tags discover
// @Security BearerAuth
// @Produce json
// @Success 200 {object} ReviewCountResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /discover/review/count [get]
// @ID CountDiscoverReviews
func (h *Handler) CountReviews(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		count, err := h.service.ReviewCount(c, user.ID)
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusOK, ReviewCountResponse{Count: count})
		return nil
	})
}

// GetRawReview godoc
// @Summary Get the file of an image that waits for a decision
// @Tags discover
// @Security BearerAuth
// @Produce application/octet-stream
// @Param id path uint64 true "Review ID"
// @Success 200 {file} binary "Image file"
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/review/{id}/raw [get]
// @ID GetRawDiscoverReview
func (h *Handler) GetRawReview(c *gin.Context) {
	withSource(c, func(userID, id uint) error {
		data, err := h.service.ReviewFile(c, userID, id)
		if err != nil {
			return err
		}
		return respondImage(c, data, time.Hour)
	})
}

// DecideReview godoc
// @Summary Decide about a synced image that looks like others
// @Description keep adds it next to the others, replace gives the most similar image this file, and skip leaves it out for good. Returns the image, or nothing if it was skipped.
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path uint64 true "Review ID"
// @Param decision body DecisionRequest true "Decision"
// @Success 200 {object} imageapi.ImageResponse
// @Success 204
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/review/{id} [post]
// @ID DecideDiscoverReview
func (h *Handler) DecideReview(c *gin.Context) {
	withSource(c, func(userID, id uint) error {
		var request DecisionRequest
		if err := helpers.GetJSON(c, &request); err != nil {
			return err
		}
		img, err := h.service.Decide(c, userID, id, request.Decision)
		if err != nil {
			return err
		}
		if img == nil {
			c.Status(http.StatusNoContent)
			return nil
		}
		helpers.RespondJSON(c, http.StatusOK, imageapi.NewImageResponse(img))
		return nil
	})
}

// ReadImportPage godoc
// @Summary List the images at a web address
// @Description The address can be that of an image or of a page
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param link body LinkRequest true "Address"
// @Success 200 {object} LinkedPageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/import/page [post]
// @ID ReadImportPage
func (h *Handler) ReadImportPage(c *gin.Context) {
	helpers.WithUser(c, func(*user.User) error {
		var request LinkRequest
		if err := helpers.GetJSON(c, &request, "URL"); err != nil {
			return err
		}
		page, err := web.ReadPage(c, h.web, request.URL)
		if err != nil {
			return err
		}
		response := LinkedPageResponse{URL: page.URL, Title: page.Title, Feed: page.Feed, Images: make([]LinkedImageResponse, len(page.Images))}
		for i, image := range page.Images {
			response.Images[i] = LinkedImageResponse{URL: image.URL, Width: image.Width, Height: image.Height}
		}
		helpers.RespondJSON(c, http.StatusOK, response)
		return nil
	})
}

// ReadImportFile godoc
// @Summary Download the image at a web address
// @Description Browsers cannot read files of other sites. Formats that are not stored are converted.
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Produce image/jpeg,image/png,image/gif
// @Param link body LinkRequest true "Address"
// @Success 200 {file} binary
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 503 {object} errors.ErrorResponse
// @Router /discover/import/file [post]
// @ID ReadImportFile
func (h *Handler) ReadImportFile(c *gin.Context) {
	helpers.WithUser(c, func(*user.User) error {
		var request LinkRequest
		if err := helpers.GetJSON(c, &request, "URL"); err != nil {
			return err
		}
		format, data, err := h.service.ReadLink(c, request.URL)
		if err != nil {
			return err
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.Data(http.StatusOK, format.MIMEType(), data)
		return nil
	})
}

// PutImportOrigin godoc
// @Summary Remember that an uploaded image is from a web address
// @Tags discover
// @Security BearerAuth
// @Accept json
// @Param origin body ImportOriginRequest true "Image of the user and its address"
// @Success 204
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /discover/import/origin [put]
// @ID PutImportOrigin
func (h *Handler) PutImportOrigin(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		var request ImportOriginRequest
		if err := helpers.GetJSON(c, &request, "ImageID", "URL"); err != nil {
			return err
		}
		link := discover.Link{URL: request.URL, PageURL: request.PageURL, PageTitle: request.PageTitle}
		if err := h.service.LinkImport(c, user.ID, request.ImageID, link); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// respondSaved answers with the saved image, or with the images it looks like.
func respondSaved(c *gin.Context, img *image.ImageMetadata, existing bool, err error) error {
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
}
