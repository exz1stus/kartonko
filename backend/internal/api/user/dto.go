package user

import (
	"fmt"
	"time"

	"server/internal/access"
	"server/internal/user"
)

type UserDataResponse struct {
	ID         uint   `json:"id"`
	Username   string `json:"username"`
	Privilege  string `json:"privilege"`
	PictureURL string `json:"picture_url"`
	JoinedAt   string `json:"joined_at"`
	// Visibility of new images and boards.
	DefaultVisibility access.Visibility `json:"default_visibility"`
} // @name UserDataResponse

func NewUserDataResponse(u *user.User) UserDataResponse {
	res := UserDataResponse{
		ID:        u.ID,
		Username:  u.Username,
		Privilege: u.Privilege.String(),
		JoinedAt:  u.CreatedAt.Format(time.RFC3339),

		DefaultVisibility: u.DefaultVisibility,
	}

	res.PictureURL = u.PictureURL
	if u.PictureURL == profilePictureURL(u.ID) {
		res.PictureURL = fmt.Sprintf("%s?v=%d", u.PictureURL, u.UpdatedAt.UnixNano())
	}

	return res
}

type UploaderResponse struct {
	ID         uint   `json:"id"`
	Username   string `json:"username"`
	PictureURL string `json:"picture_url"`
	ImageCount int64  `json:"image_count"`
} // @name UploaderResponse

func NewUploaderResponse(u *user.Uploader) UploaderResponse {
	return UploaderResponse{
		ID:         u.ID,
		Username:   u.Username,
		PictureURL: NewUserDataResponse(&u.User).PictureURL,
		ImageCount: u.ImageCount,
	}
}

type FolderPasswordResponse struct {
	Username string `json:"username"`
	Password string `json:"password"`
} // @name FolderPasswordResponse
