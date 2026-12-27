package discover

import (
	"time"

	"server/internal/image"
	"server/internal/user"
)

// Source is a channel or similar that a user follows.
type Source struct {
	ID       uint   `gorm:"primaryKey"`
	UserID   uint   `gorm:"not null;uniqueIndex:idx_discover_source"`
	Provider string `gorm:"not null;uniqueIndex:idx_discover_source"`
	Ref      string `gorm:"not null;uniqueIndex:idx_discover_source"`
	Title    string `gorm:"not null"`
	// Key is Provider.Key. Empty if it was not known yet.
	Key       string `gorm:"not null;default:''"`
	CreatedAt time.Time

	// DuplicateOf is the source of the same user that shows the same images.
	DuplicateOf uint `gorm:"-"`

	User user.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;"`
}

func (Source) TableName() string { return "discover_sources" }

// Save remembers which uploaded image an item became.
type Save struct {
	ID        uint   `gorm:"primaryKey"`
	Provider  string `gorm:"not null;uniqueIndex:idx_discover_save"`
	Ref       string `gorm:"not null;uniqueIndex:idx_discover_save"`
	ItemID    string `gorm:"not null;uniqueIndex:idx_discover_save"`
	ImageID   uint   `gorm:"not null;index"`
	CreatedAt time.Time

	Image image.ImageMetadata `gorm:"foreignKey:ImageID;constraint:OnDelete:CASCADE;"`
}

func (Save) TableName() string { return "discover_saves" }

// Feed has what a user chose for their feed besides the sources.
type Feed struct {
	UserID uint      `gorm:"primaryKey;autoIncrement:false"`
	User   user.User `gorm:"constraint:OnDelete:CASCADE"`
	Name   string    `gorm:"not null"`
}

func (Feed) TableName() string { return "discover_feeds" }
