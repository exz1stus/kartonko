package image

import (
	"context"
	"fmt"
	"log"

	"server/internal/errors"
	"server/internal/image/thumbnail"

	"gorm.io/gorm"
)

// Replace swaps the file of an image and keeps its ID, name, tags and boards.
// The old file is deleted. Unlike Upload it allows images that look alike,
// because an edited image looks like its original.
func (s *imageService) Replace(ctx context.Context, userID, imageID uint, format Format, data []byte) (*ImageMetadata, error) {
	img, err := s.images.Get(ctx, imageID)
	if err != nil {
		return nil, err
	}
	if err := s.checkUserPermission(ctx, img.UserID, userID); err != nil {
		return nil, err
	}

	hash := HashBytes(data)
	if hash == img.Hash {
		return img, nil
	}
	exists, err := s.images.ExistsByHash(ctx, img.UserID, hash)
	if err != nil {
		return nil, fmt.Errorf("check duplicate hash: %w", err)
	}
	if exists {
		return nil, errors.ErrDuplicateHash
	}

	width, height, err := GetDimensionsBytes(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnsupportedFormat, err)
	}
	thumbnailed := async(func() ([]byte, error) { return thumbnail.GenerateThumbnail(data, format.String()) })
	perceptualHash, err := PerceptualHash(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnsupportedFormat, err)
	}
	thumb, err := thumbnailed()
	if err != nil {
		return nil, fmt.Errorf("error generating thumbnail: %w", err)
	}
	if err := s.objects.UploadImage(ctx, hash, format, data, thumb); err != nil {
		return nil, fmt.Errorf("error uploading image: %w", err)
	}

	var oldHash, oldFormat string
	if err := s.transactions.Within(ctx, func(tx *gorm.DB) error {
		// Requeue first: it locks the job, so the worker cannot embed the old
		// file after this and concurrent replacements run one by one.
		if err := s.jobs.Requeue(tx, imageID); err != nil {
			return err
		}
		images := s.images.WithTx(tx)
		if img, err = images.Get(ctx, imageID); err != nil {
			return err
		}
		oldHash, oldFormat = img.Hash, img.Format

		img.Hash = hash
		img.Format = format.String()
		img.Width = width
		img.Height = height
		img.PerceptualHash = &perceptualHash
		img.FileSize = int64(len(data))
		img.EmbeddingStatus = "pending"
		if err := images.UpdateFile(ctx, img); err != nil {
			return err
		}
		return s.logs.Log(tx, "replace", "image", userID, img.ID, map[string]string{"name": img.Filename})
	}); err != nil {
		_ = s.objects.DeleteImageObjects(ctx, hash, format.String())
		return nil, err
	}

	// The image is replaced already, so a leftover file is not worth failing for.
	if oldHash != hash {
		if err := s.objects.DeleteImageObjects(ctx, oldHash, oldFormat); err != nil {
			log.Printf("delete replaced file of image %d: %v", imageID, err)
		}
	}
	return img, nil
}
