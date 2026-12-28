package user

import (
	"server/internal/access"

	"gorm.io/gorm"
)

type Privilege int

const (
	Unprivileged Privilege = iota
	Moderator
)

func (p Privilege) String() string {
	return [...]string{"Unprivileged", "Moderator"}[p]
}

type User struct {
	gorm.Model
	Username       string    `json:"username" gorm:"unique;not null"`
	Email          *string   `json:"email" gorm:"unique"`
	HashedPassword string    `json:"hashed_password"`
	Privilege      Privilege `json:"privilege" gorm:"not null"`
	Provider       string    `gorm:"uniqueIndex:idx_provider_provider_id"`
	ProviderID     *string   `gorm:"uniqueIndex:idx_provider_provider_id"`
	PictureURL     string    `json:"picture_url"`
	// DefaultVisibility is that of new images and boards.
	DefaultVisibility access.Visibility `json:"default_visibility" gorm:"not null;default:public"`
	// FolderPasswordHash belongs to the password for opening the images as a
	// folder. Missing if the user has none.
	FolderPasswordHash *string `json:"-" gorm:"uniqueIndex"`
}

func (user *User) IsOauth() bool {
	return user.Provider != "" && user.ProviderID != nil
}

func (user *User) IsModerator() bool {
	return user.Privilege == Moderator
}

// Uploader is a user together with the number of images they uploaded.
type Uploader struct {
	User
	ImageCount int64
}
