package board

import (
	"fmt"
	"server/internal/access"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/user"
	"time"

	"gorm.io/gorm"
)

type Board struct {
	gorm.Model

	Name        string `json:"name" gorm:"not null"`
	Slug        string `json:"slug" gorm:"uniqueIndex;not null"`
	Description string `json:"description"`

	UserID uint      `json:"user_id" gorm:"not null"`
	User   user.User `json:"user" gorm:"foreignKey:UserID"`

	Items      []BoardItem `json:"items"  gorm:"foreignKey:BoardID;constraint:OnDelete:CASCADE;"`
	ImageCount int64       `gorm:"->;-:migration"`

	// Boards from before there was a choice stay public.
	Visibility access.Visibility `gorm:"not null;default:public"`
	// Search is only set for smart boards. They have no items of their own.
	Search *Search `gorm:"serializer:json"`
}

func (b *Board) Smart() bool { return b.Search != nil }

// Search has the parameters of an image search.
type Search struct {
	Prefix   string   `json:"prefix,omitempty"`
	Text     string   `json:"text,omitempty"`
	Semantic string   `json:"semantic,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Username string   `json:"username,omitempty"`
	Filter   string   `json:"filter,omitempty"`
} // @name BoardSearch

// filters fails with errors.ErrBadRequest if the search is empty or not valid.
func (s *Search) filters() ([]image.Filter, error) {
	filters, err := image.ParseFilters(s.Filter)
	if err != nil {
		return nil, errors.WrapBadRequest(err)
	}
	filters = append(filters, image.ExactFilters(s.Prefix, s.Text, s.Semantic, s.Username, s.Tags)...)
	if len(filters) == 0 {
		return nil, errors.WrapBadRequest(fmt.Errorf("a smart board needs something to search for"))
	}
	return image.Deciding(filters), nil
}

type BoardItem struct {
	ID uint `gorm:"primaryKey"`

	BoardID uint `gorm:"not null;uniqueIndex:idx_board_image"`
	ImageID uint `gorm:"not null;uniqueIndex:idx_board_image"`

	Board Board               `gorm:"foreignKey:BoardID;constraint:OnDelete:CASCADE;"`
	Image image.ImageMetadata `gorm:"foreignKey:ImageID;constraint:OnDelete:CASCADE;"`

	CreatedAt time.Time
}
