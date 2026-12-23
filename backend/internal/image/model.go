package image

import (
	"server/internal/tag"
	"server/internal/user"

	"gorm.io/gorm"
)

type ImageMetadata struct {
	gorm.Model
	Hash            string    `json:"hash" gorm:"not null"`
	Filename        string    `json:"filename" gorm:"not null"` // Unique, or empty for an image without a name.
	Tags            []tag.Tag `json:"tags"  gorm:"many2many:image_tags;constraint:OnDelete:CASCADE;"`
	Format          string    `json:"format" gorm:"not null"`
	Width           uint      `json:"width" gorm:"not null"`
	Height          uint      `json:"height" gorm:"not null"`
	EmbeddingStatus string    `json:"embedding_status" gorm:"not null;default:ready"`
	PerceptualHash  *int64    `json:"-"` // Missing until the worker has hashed an older image.
	UserID          uint      `json:"user_id" gorm:"not null"`
	User            user.User `json:"user" gorm:"foreignKey:UserID"`
}

// image model from DB must guarantee parsable format
func (img *ImageMetadata) ParseFormat() Format {
	format, _ := ParseFormat(img.Format)
	return format
}

func ConstructImageMetadata(name string, hash string, tagsNames []string, format Format, width uint, height uint, userID uint) *ImageMetadata {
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
	}

	return image
}
