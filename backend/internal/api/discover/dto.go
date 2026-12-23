package discover

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	imageapi "server/internal/api/image"
	"server/internal/discover"
)

type FeedRequest struct {
	// Empty for the default name.
	Name string `json:"name"`
} // @name DiscoverFeedRequest

type FeedResponse struct {
	// Empty if the user did not choose one.
	Name string `json:"name"`
	// Kinds of sources that can be added on this server.
	Providers []string `json:"providers"`
} // @name DiscoverFeed

type SourceRequest struct {
	Provider string `json:"provider" example:"telegram_channel"`
	// A name or link, as the user typed it.
	Ref string `json:"ref" example:"https://t.me/wallpapers"`
} // @name DiscoverSourceRequest

type SourceResponse struct {
	ID       uint   `json:"id"`
	Provider string `json:"provider"`
	Ref      string `json:"ref"`
	Title    string `json:"title"`
} // @name DiscoverSource

func newSourceResponse(source *discover.Source) SourceResponse {
	return SourceResponse{ID: source.ID, Provider: source.Provider, Ref: source.Ref, Title: source.Title}
}

type TelegramLinkResponse struct {
	// Adds the bot to a group and connects the group to the user.
	URL string `json:"url"`
	// The bot has to be an admin of the group to see its messages.
	NeedsAdmin bool `json:"needs_admin"`
} // @name DiscoverTelegramLink

type ItemResponse struct {
	ID string `json:"id"`
	// Address of the original post. Empty if it has none.
	URL      string    `json:"url"`
	Caption  string    `json:"caption"`
	PostedAt time.Time `json:"posted_at"`
	// Only the proportions are exact.
	Width  int `json:"width"`
	Height int `json:"height"`
	// Changes when the image is replaced.
	Version string `json:"version"`
	// The uploaded image, if the item was saved.
	ImageID uint `json:"image_id,omitempty" validate:"optional"`
} // @name DiscoverItem

type PageResponse struct {
	// Newest first. May be empty even if there are older ones.
	Items []ItemResponse `json:"items"`
	// Cursor for older posts, empty at the end.
	Before string `json:"before"`
	// The posts in this range are complete, so other items in it were deleted.
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
} // @name DiscoverPage

func newPageResponse(page *discover.SavedPage) PageResponse {
	items := make([]ItemResponse, len(page.Items))
	for i, item := range page.Items {
		version := sha256.Sum256([]byte(item.MediaURL))
		items[i] = ItemResponse{
			ID:       item.ID,
			URL:      item.URL,
			Caption:  item.Caption,
			PostedAt: item.PostedAt,
			Width:    item.Width,
			Height:   item.Height,
			Version:  hex.EncodeToString(version[:6]),
			ImageID:  page.Saved[item.ID],
		}
	}
	return PageResponse{Items: items, Before: page.Before, Since: page.Since, Until: page.Until}
}

type PageEvent struct {
	SourceID uint         `json:"source_id"`
	Page     PageResponse `json:"page"`
} // @name DiscoverPageEvent

type StatusEvent struct {
	SourceID uint `json:"source_id"`
	// The source cannot be read at the moment.
	Delayed bool `json:"delayed"`
}

type SaveRequest struct {
	Tags []string `json:"tags"`
	// Similar images that the user says are different.
	NotDuplicateOf []uint `json:"not_duplicate_of,omitempty" validate:"optional"`
} // @name DiscoverSaveRequest

type SaveResponse struct {
	Image imageapi.ImageResponse `json:"image"`
	// The same image was already uploaded, so nothing was added.
	Existing bool `json:"existing"`
} // @name DiscoverSaveResponse
