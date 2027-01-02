package image

import (
	"context"
	stderrors "errors"
	"fmt"
	"server/internal/access"
	"server/internal/api/transaction"
	embeddingspkg "server/internal/embedding"
	"server/internal/errors"
	"server/internal/image/thumbnail"
	"server/internal/log"
	"server/internal/processing"
	"server/internal/tag"
	userpkg "server/internal/user"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ImageService interface {
	Upload(ctx context.Context, userID uint, req UploadRequest, format Format, data []byte) (*ImageMetadata, error)

	Get(ctx context.Context, id uint) (*ImageMetadata, error)
	GetByName(ctx context.Context, name string) (*ImageMetadata, error)
	GetByHash(ctx context.Context, hash string) (*ImageMetadata, error)

	Update(ctx context.Context, userID uint, imageID uint, image *ImagePatchRequest) (*ImageMetadata, error)
	// Replace swaps the file of an image and keeps everything else.
	Replace(ctx context.Context, userID, imageID uint, format Format, data []byte) (*ImageMetadata, error)

	Delete(ctx context.Context, userID uint, id uint) error
	DeleteByName(ctx context.Context, userID uint, name string) error
	DeleteByQuery(ctx context.Context, userID uint, query *Query) []error

	Search(ctx context.Context, query *Query) ([]ImageMetadata, error)
	// Files is a short Search for queries without ranking, see ImageRepository.
	Files(ctx context.Context, query *Query) ([]ImageMetadata, error)
	Count(ctx context.Context, query *Query) (int64, error)
	// Vector returns what Query.Similar needs to find images like this one.
	Vector(ctx context.Context, data []byte) ([]float32, error)
	// StoredVector is Vector for an uploaded image.
	StoredVector(ctx context.Context, id uint) ([]float32, error)

	// FindDuplicates returns the images that data may be a copy of, best match first.
	FindDuplicates(ctx context.Context, data []byte) ([]Duplicate, error)

	// WasDeleted tells whether a user has deleted this image before.
	WasDeleted(ctx context.Context, userID uint, data []byte) (bool, error)
}

type imageService struct {
	images     ImageRepository
	users      userpkg.UserRepository
	logs       log.LogService
	objects    ObjectService
	embeddings embeddingspkg.EmbeddingsService
	jobs       processing.Queue
	ranker     Ranker
	duplicates DuplicateFinder

	transactions transaction.Runner
}

func NewImageService(
	images ImageRepository,
	users userpkg.UserRepository,
	logs log.LogService,
	objects ObjectService,
	embeddings embeddingspkg.EmbeddingsService,
	transactions transaction.Runner,
	jobs processing.Queue,
) ImageService {
	return &imageService{
		images,
		users,
		logs,
		objects,
		embeddings,
		jobs,
		NewRanker(images, embeddings),
		NewDuplicateFinder(images, objects, embeddings),
		transactions,
	}
}

func (s *imageService) Get(ctx context.Context, id uint) (*ImageMetadata, error) {
	return s.images.Get(ctx, id)
}

func (s *imageService) GetByName(ctx context.Context, name string) (*ImageMetadata, error) {
	return s.images.GetByName(ctx, name)
}

func (s *imageService) GetByHash(ctx context.Context, hash string) (*ImageMetadata, error) {
	return s.images.GetByHash(ctx, hash)
}

func (s *imageService) Update(ctx context.Context, userID uint, imageID uint, req *ImagePatchRequest) (*ImageMetadata, error) {
	img, err := s.images.Get(ctx, imageID)
	if err != nil {
		return nil, err
	}
	if err := s.checkUserPermission(ctx, img.UserID, userID); err != nil {
		return nil, err
	}

	if req.Filename != nil {
		filename := strings.TrimSpace(*req.Filename)
		if filename != "" && filename != img.Filename {
			exists, err := s.images.ExistsByName(ctx, img.UserID, filename)
			if err != nil {
				return nil, fmt.Errorf("check duplicate name: %w", err)
			}
			if exists {
				return nil, fmt.Errorf("%w: %s", errors.ErrDuplicateName, filename)
			}
		}
		img.Filename = filename
	}
	hidden := false
	if req.Visibility != nil {
		visibility, err := access.Parse(string(*req.Visibility))
		if err != nil {
			return nil, err
		}
		hidden = img.Visibility == access.Public && visibility != access.Public
		img.Visibility = visibility
	}

	var tags []tag.Tag
	if req.Tags != nil {
		tags = tag.TagsByNames(req.Tags)
	}

	if err := s.transactions.Within(ctx, func(tx *gorm.DB) error {
		images := s.images.WithTx(tx)

		// Associations are persisted separately from the image row. Keep them
		// out of the ordinary update so GORM does not insert zero-valued tags.
		img.Tags = nil
		if err := images.Update(ctx, img); err != nil {
			return err
		}
		if req.Tags != nil {
			if err := images.ReplaceTags(ctx, img.ID, tags); err != nil {
				return err
			}
		}
		if hidden {
			return s.logs.Hide(tx, "image", img.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	if req.Tags != nil {
		img.Tags = tags
	}

	return img, nil
}

func (s *imageService) Search(ctx context.Context, query *Query) ([]ImageMetadata, error) {
	return Search(ctx, s.images, s.ranker, query)
}

func (s *imageService) Files(ctx context.Context, query *Query) ([]ImageMetadata, error) {
	return s.images.Files(ctx, query)
}

func (s *imageService) Vector(ctx context.Context, data []byte) ([]float32, error) {
	return s.embeddings.EmbedImage(ctx, data)
}

func (s *imageService) StoredVector(ctx context.Context, id uint) ([]float32, error) {
	if _, err := s.images.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.embeddings.StoredVector(ctx, id)
}

func (s *imageService) FindDuplicates(ctx context.Context, data []byte) ([]Duplicate, error) {
	existing, err := s.images.GetByHash(ctx, HashBytes(data))
	// Whoever has the hash can open an unlisted image, but it must not turn up here.
	if err == nil && (existing.Visibility == access.Public || existing.UserID == access.From(ctx).UserID) {
		return []Duplicate{{Image: existing, Score: 1}}, nil
	}
	if err != nil && !stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return s.duplicates.Find(ctx, data)
}

// rejectDuplicates fails with a DuplicateError unless the image is new, or only
// resembles images that the user says are different.
func (s *imageService) rejectDuplicates(ctx context.Context, data []byte, notDuplicateOf []uint) error {
	found, err := s.FindDuplicates(ctx, data)
	if err != nil {
		return fmt.Errorf("check for duplicates: %w", err)
	}
	found = slices.DeleteFunc(found, func(duplicate Duplicate) bool {
		return !duplicate.Certain() && slices.Contains(notDuplicateOf, duplicate.Image.ID)
	})
	if len(found) > 0 {
		return &DuplicateError{Duplicates: found}
	}
	return nil
}

func (s *imageService) Count(ctx context.Context, query *Query) (int64, error) {
	return s.images.Count(ctx, query)
}

func (s *imageService) WasDeleted(ctx context.Context, userID uint, data []byte) (bool, error) {
	hash, err := PerceptualHash(data)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errors.ErrUnsupportedFormat, err)
	}
	return s.images.WasDeleted(ctx, userID, HashBytes(data), hash)
}

func (s *imageService) checkUserPermission(ctx context.Context, imageOwnerID, userID uint) error {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return err
	}

	if !userpkg.CanEdit(user.ID, user.Privilege, imageOwnerID) {
		return errors.ErrPermissionDenied
	}

	return nil
}

func (s *imageService) Delete(ctx context.Context, userID, id uint) error {
	img, err := s.images.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := s.checkUserPermission(ctx, img.UserID, userID); err != nil {
		return err
	}

	if err := s.transactions.Within(ctx, func(tx *gorm.DB) error {
		if err := s.jobs.Cancel(tx, []uint{id}); err != nil {
			return err
		}
		imagesRepoTx := s.images.WithTx(tx)
		if err := imagesRepoTx.Delete(ctx, id); err != nil {
			return err
		}
		if err := s.logs.Log(tx, "delete", "image", userID, img.ID, map[string]string{"name": img.Filename}); err != nil {
			return err
		}

		return nil
	}); err != nil {
		return err
	}

	format, err := ParseFormat(img.Format)
	if err != nil {
		return fmt.Errorf("failed to parse image format: %w", err)
	}

	if err := s.embeddings.Delete(ctx, img.ID); err != nil {
		return err
	}

	if err := s.objects.DeleteImageObjects(ctx, img.Hash, format.String()); err != nil {
		return fmt.Errorf("failed deleting image: %w", err)
	}

	return nil
}

func (s *imageService) checkUserPermissionForMany(ctx context.Context, images []ImageMetadata, userID uint) []error {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return []error{err}
	}

	var errs []error
	for _, image := range images {
		if !userpkg.CanEdit(user.ID, user.Privilege, image.UserID) {
			errs = append(errs, errors.WrapPermissionDenied(
				fmt.Errorf("user ID: %d lacks permission for image ID: %d", user.ID, image.ID),
			))
		}
	}

	return errs
}

func (s *imageService) DeleteByQuery(ctx context.Context, userID uint, query *Query) []error {
	if query != nil && (query.IsRanked() || len(query.Filters) > 0) {
		return []error{errors.WrapBadRequest(fmt.Errorf("images cannot be deleted by text or filter"))}
	}
	if query == nil || !query.HasFilter() {
		return []error{errors.WrapBadRequest(fmt.Errorf("at least one filter is required to delete images"))}
	}

	imgs, err := s.images.Search(ctx, query)
	var errs []error
	if err != nil {
		errs = append(errs, fmt.Errorf("failed querying for deletion %w", err))
		return errs
	}

	if errs := s.checkUserPermissionForMany(ctx, imgs, userID); len(errs) > 0 {
		return errs
	}

	ids := make([]uint, 0, len(imgs))
	for _, img := range imgs {
		ids = append(ids, img.ID)
	}

	if err = s.transactions.Within(ctx, func(tx *gorm.DB) error {
		if err := s.jobs.Cancel(tx, ids); err != nil {
			return err
		}
		imagesRepoTx := s.images.WithTx(tx)
		if err := imagesRepoTx.DeleteByIDs(ctx, ids); err != nil {
			return fmt.Errorf("failed deleting images by query %w", err)
		}

		for _, img := range imgs {
			if err := s.logs.Log(tx, "delete", "image", userID, img.ID, map[string]string{"name": img.Filename}); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		errs = append(errs, err)
		return errs
	}

	for _, img := range imgs {
		format, err := ParseFormat(img.Format)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to parse image format for %s: %w", img.Hash, err))
			continue
		}
		if err := s.objects.DeleteImageObjects(ctx, img.Hash, format.String()); err != nil {
			errs = append(errs, fmt.Errorf("failed deleting image: %w", err))
		}
		if err := s.embeddings.Delete(ctx, img.ID); err != nil {
			errs = append(errs, fmt.Errorf("failed deleting embedding for image %d: %w", img.ID, err))
		}
	}

	if len(errs) > 0 {
		return errs
	}

	return nil
}

func (s *imageService) DeleteByName(ctx context.Context, userID uint, name string) error {
	img, err := s.GetByName(ctx, name)
	if err != nil {
		return err
	}

	return s.Delete(ctx, userID, img.ID)
}

// validateNewImage fails if the user already has an image with this file or name.
func validateNewImage(ctx context.Context, images ImageRepository, img *ImageMetadata) error {
	exists, err := images.ExistsByHash(ctx, img.UserID, img.Hash)
	if err != nil {
		return fmt.Errorf("check duplicate hash: %w", err)
	}
	if exists {
		return fmt.Errorf("duplicate hash: %w", errors.ErrDuplicateHash)
	}

	if img.Filename == "" {
		return nil
	}
	exists, err = images.ExistsByName(ctx, img.UserID, img.Filename)
	if err != nil {
		return fmt.Errorf("check duplicate name: %w", err)
	}
	if exists {
		return fmt.Errorf("duplicate name: %w: %s", errors.ErrDuplicateName, img.Filename)
	}

	return nil
}

func (s *imageService) Upload(ctx context.Context, userID uint, req UploadRequest, format Format, data []byte) (*ImageMetadata, error) {
	imgWidth, imgHeight, err := GetDimensionsBytes(data)
	if err != nil {
		return nil, fmt.Errorf("error getting image dimensions: %w", err)
	}

	visibility, err := access.Parse(string(req.Visibility))
	if err != nil {
		return nil, err
	}

	// The checks look at what the owner of the image can find.
	ctx = access.As(ctx, userID)
	img := ConstructImageMetadata(strings.TrimSpace(req.Name), HashBytes(data), req.Tags, format, imgWidth, imgHeight, userID, visibility)
	img.Synced = req.Synced

	if err := validateNewImage(ctx, s.images, img); err != nil {
		return nil, err
	}

	// Big files take long to read, so this does not wait for the search.
	hashed := async(func() (int64, error) { return PerceptualHash(data) })
	thumbnailed := async(func() ([]byte, error) { return thumbnail.GenerateThumbnail(data, format.String()) })
	if err := s.rejectDuplicates(ctx, data, req.NotDuplicateOf); err != nil {
		return nil, err
	}
	perceptualHash, err := hashed()
	if err != nil {
		return nil, fmt.Errorf("error hashing image: %w", err)
	}
	img.PerceptualHash = &perceptualHash
	img.FileSize = int64(len(data))

	thumb, err := thumbnailed()
	if err != nil {
		return nil, fmt.Errorf("error generating thumbnail: %w", err)
	}

	if err := s.objects.UploadImage(ctx, img.Hash, format, data, thumb); err != nil {
		return nil, fmt.Errorf("error uploading image: %w", err)
	}

	if err := s.transactions.Within(ctx, func(tx *gorm.DB) error {
		if tx != nil {
			uploader, err := lockUploader(tx, userID)
			if err != nil {
				return err
			}
			if !img.Synced {
				if err := enforceUploadRate(tx, uploader); err != nil {
					return err
				}
			}
		}
		imgRepoTx := s.images.WithTx(tx)

		// The search for duplicates takes long, so the same image may have been
		// saved by another request since the first check.
		if err := validateNewImage(ctx, imgRepoTx, img); err != nil {
			return err
		}

		// Save tags from upload metadata before clearing
		tagsToAttach := img.Tags
		img.Tags = nil

		if err := imgRepoTx.Create(ctx, img); err != nil {
			return fmt.Errorf("error saving the image to database: %w", err)
		}

		if err := imgRepoTx.AttachTags(ctx, img.ID, tagsToAttach); err != nil {
			return err
		}
		img.Tags = tagsToAttach

		if err := s.logs.Log(tx, "create", "image", userID, img.ID, map[string]string{"name": img.Filename}); err != nil {
			return err
		}

		if err := s.jobs.Enqueue(tx, img.ID); err != nil {
			return err
		}

		return nil
	}); err != nil {
		// _ = s.embeddings.Delete(ctx, img.ID)
		_ = s.objects.DeleteImageObjects(ctx, img.Hash, format.String())
		return nil, err
	}

	return img, nil
}

// lockUploader makes the uploads of a user save one after another.
func lockUploader(tx *gorm.DB, userID uint) (*userpkg.User, error) {
	var uploader userpkg.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&uploader, userID).Error; err != nil {
		return nil, err
	}
	return &uploader, nil
}

func enforceUploadRate(tx *gorm.DB, uploader *userpkg.User) error {
	if uploader.IsModerator() {
		return nil
	}
	var count int64
	if err := tx.Unscoped().Model(&ImageMetadata{}).
		Where("user_id = ? AND NOT synced AND created_at >= ?", uploader.ID, time.Now().Add(-time.Hour)).
		Count(&count).Error; err != nil {
		return err
	}
	if count >= 50 {
		return errors.ErrUploadRateLimited
	}
	return nil
}
