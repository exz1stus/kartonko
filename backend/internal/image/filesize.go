package image

import (
	"context"
	"log"

	"server/internal/storage"
)

// BackfillFileSizes looks up the size of images that were uploaded before it was
// stored.
func BackfillFileSizes(ctx context.Context, images ImageRepository, files storage.Storage) error {
	all, err := images.Files(ctx, &Query{})
	if err != nil {
		return err
	}
	added := 0
	for _, image := range all {
		if image.FileSize != 0 {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		info, err := files.Stat(ctx, storage.ImageKey(image.Hash, image.ParseFormat().String()))
		if err == nil {
			err = images.SetFileSize(ctx, image.ID, info.Size)
		}
		if err != nil {
			log.Printf("file size of image %d: %v", image.ID, err)
			continue
		}
		added++
	}
	if added > 0 {
		log.Printf("added file sizes to %d images", added)
	}
	return nil
}
