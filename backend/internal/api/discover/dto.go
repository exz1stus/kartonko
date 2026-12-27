package discover

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"server/internal/access"
	imageapi "server/internal/api/image"
	"server/internal/discover"
	"server/internal/discover/telegram/profile"
)

type FeedRequest struct {
	// Empty for the default name.
	Name string `json:"name"`
} // @name DiscoverFeedRequest

type FeedResponse struct {
	// Empty if the user did not choose one.
	Name string `json:"name"`
	// Kinds of sources that the user can add.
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
	// The source that shows the same images and is used instead, if any.
	DuplicateOf uint `json:"duplicate_of,omitempty" validate:"optional"`
	// Not for everybody, such as a private chat. Its images are private by default.
	Private bool `json:"private"`
	// Missing if the source was never synced.
	Sync *SyncResponse `json:"sync,omitempty" validate:"optional"`
} // @name DiscoverSource

func (h *Handler) newSourceResponse(source *discover.Source) SourceResponse {
	return SourceResponse{Private: h.service.Secret(source), ID: source.ID, Provider: source.Provider, Ref: source.Ref, Title: source.Title, DuplicateOf: source.DuplicateOf}
}

type TelegramLinkResponse struct {
	// Adds the bot to a group and connects the group to the user.
	URL string `json:"url"`
	// The bot has to be an admin of the group to see its messages.
	NeedsAdmin bool `json:"needs_admin"`
} // @name DiscoverTelegramLink

type TelegramProfileResponse struct {
	// Accounts can be connected on this server.
	Available bool `json:"available"`
	Connected bool `json:"connected"`
	// Empty if no account is connected.
	Name string `json:"name"`
	// Empty if the account has none.
	Username string `json:"username"`
	// The sign-in that is going on, if any.
	Login *TelegramLoginResponse `json:"login,omitempty" validate:"optional"`
} // @name DiscoverTelegramProfile

type TelegramLoginResponse struct {
	Status profile.LoginStatus `json:"status" enums:"waiting,qr,password,failed"`
	// Image of the QR code as a data URL. It changes about every 30 seconds.
	QRCode string `json:"qr_code"`
	// The last password was wrong.
	WrongPassword bool   `json:"wrong_password"`
	Error         string `json:"error"`
} // @name DiscoverTelegramLogin

type TelegramPasswordRequest struct {
	Password string `json:"password"`
} // @name DiscoverTelegramPassword

type TelegramChatResponse struct {
	// For adding it as a source.
	Ref   string `json:"ref"`
	Title string `json:"title"`
	// The source that already shows this chat, also if it was added in another way.
	SourceID uint `json:"source_id,omitempty" validate:"optional"`
} // @name DiscoverTelegramChat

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

type UploadedItemResponse struct {
	ItemID string `json:"item_id"`
	// The uploaded image that looks the same.
	ImageID uint `json:"image_id"`
} // @name DiscoverUploadedItem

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
	// If empty, private for a private source, and otherwise the default of the user.
	Visibility access.Visibility `json:"visibility,omitempty" validate:"optional" enums:"private,unlisted,public"`
} // @name DiscoverSaveRequest

type SaveResponse struct {
	Image imageapi.ImageResponse `json:"image"`
	// The same image was already uploaded, so nothing was added.
	Existing bool `json:"existing"`
} // @name DiscoverSaveResponse
