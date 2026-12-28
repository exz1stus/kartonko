package image

import (
	"server/internal/access"
	"server/internal/tag"
	"server/internal/user"

	"gorm.io/gorm"
)

type ImageMetadata struct {
	gorm.Model
	Hash            string    `json:"hash" gorm:"not null"`
	Filename        string    `json:"filename" gorm:"not null"` // Unique among the images of a user, or empty.
	Tags            []tag.Tag `json:"tags"  gorm:"many2many:image_tags;constraint:OnDelete:CASCADE;"`
	Format          string    `json:"format" gorm:"not null"`
	Width           uint      `json:"width" gorm:"not null"`
	Height          uint      `json:"height" gorm:"not null"`
	EmbeddingStatus string    `json:"embedding_status" gorm:"not null;default:ready"`
	PerceptualHash  *int64    `json:"-"` // Missing until the worker has hashed an older image.
	UserID          uint      `json:"user_id" gorm:"not null"`
	User            user.User `json:"user" gorm:"foreignKey:UserID"`
	// Images from before there was a choice stay public.
	Visibility access.Visibility `json:"visibility" gorm:"not null;default:public;index"`
	// Synced images were added without the user, so they do not count as uploads.
	Synced bool `json:"-" gorm:"not null;default:false"`
	// FileSize is in bytes, and 0 until the worker has looked up that of an older image.
	FileSize int64 `json:"-" gorm:"not null;default:0"`
}

// image model from DB must guarantee parsable format
func (img *ImageMetadata) ParseFormat() Format {
	format, _ := ParseFormat(img.Format)
	return format
}

func ConstructImageMetadata(name string, hash string, tagsNames []string, format Format, width uint, height uint, userID uint, visibility access.Visibility) *ImageMetadata {
	tags := tag.TagsByNames(tagsNames)
	image := &ImageMetadata{
		Filename:        name,
		Hash:            hash,
		Tags:            tags,
		Format:          format.String(),
		Width:           width,
		Height:          height,
		EmbeddingStatus: "pending",
		UserID:          userID,
		Visibility:      visibility,
	}

	return image
}
