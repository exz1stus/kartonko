package user

import (
	"server/internal/access"
	"time"
)

type UserPatchRequest struct {
	Username   *string `json:"username,omitempty"`
	PictureURL *string `json:"picture_url,omitempty"`
	// DefaultVisibility of new images and boards: private, unlisted or public.
	DefaultVisibility *access.Visibility `json:"default_visibility,omitempty"`
}

func NewUserData(u *User) UserResponce {
	res := UserResponce{
		ID:        u.ID,
		Username:  u.Username,
		Privilege: u.Privilege.String(),
		JoinedAt:  u.CreatedAt.Format(time.DateOnly),
	}

	res.PictureURL = u.PictureURL

	return res
}

type UserResponce struct {
	ID         uint
	Username   string
	Privilege  string
	PictureURL string
	JoinedAt   string
}
