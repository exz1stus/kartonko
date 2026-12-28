package image

import (
	"context"
	stderrors "errors"
	"fmt"
	"server/internal/access"
	"server/internal/errors"
	"server/internal/ranking"
	"server/internal/tag"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ImageRepository only returns images that the viewer in the context may see, see
// package access. Images are listed if they are public or belong to the viewer.
type ImageRepository interface {
	WithTx(tx *gorm.DB) ImageRepository

	Create(ctx context.Context, image *ImageMetadata) error

	Get(ctx context.Context, id uint) (*ImageMetadata, error)
	// GetByName and GetByHash prefer the image of the viewer, because several
	// users can have the same one. A hash cannot be guessed, so GetByHash is the
	// link to an unlisted image.
	GetByName(ctx context.Context, name string) (*ImageMetadata, error)
	GetByHash(ctx context.Context, hash string) (*ImageMetadata, error)

	Update(ctx context.Context, image *ImageMetadata) error
	// UpdateFile saves the fields that describe the stored file.
	UpdateFile(ctx context.Context, image *ImageMetadata) error

	Delete(ctx context.Context, id uint) error
	DeleteByIDs(ctx context.Context, ids []uint) error

	Search(ctx context.Context, query *Query) ([]ImageMetadata, error)
	// FilterIDs returns those of ids that match the filters of query, in no
	// particular order. Nil stands for all images. Cursor and limit are ignored.
	FilterIDs(ctx context.Context, query *Query, ids []uint) ([]uint, error)
	// MatchCandidates returns images whose name or tags resemble any of the
	// words. It is a coarse filter for ranking.Rank.
	MatchCandidates(ctx context.Context, words []string) ([]ranking.Candidate, error)
	Count(ctx context.Context, query *Query) (int64, error)

	// ExistsByHash and ExistsByName look among the images of one user.
	ExistsByHash(ctx context.Context, userID uint, hash string) (bool, error)
	ExistsByName(ctx context.Context, userID uint, name string) (bool, error)
	// FileInUse tells whether an image of anybody has this file.
	FileInUse(ctx context.Context, hash string) (bool, error)
	// WasDeleted tells whether a user has deleted this image or one that looks
	// the same, and has no copy of it.
	WasDeleted(ctx context.Context, userID uint, hash string, perceptualHash int64) (bool, error)

	// Fingerprints returns the images of the viewer, newest first, with only the
	// ID, the perceptual hash and the embedding status.
	Fingerprints(ctx context.Context) ([]ImageMetadata, error)
	SetPerceptualHash(ctx context.Context, id uint, hash int64) error

	// Files is Search with only the ID, the owner, the date of the last change and
	// what describes the stored file.
	Files(ctx context.Context, query *Query) ([]ImageMetadata, error)
	SetFileSize(ctx context.Context, id uint, size int64) error

	AttachTags(ctx context.Context, imageID uint, tags []tag.Tag) error
	ReplaceTags(ctx context.Context, imageID uint, tags []tag.Tag) error
}

type imageRepository struct {
	db *gorm.DB
}

func NewImageRepository(db *gorm.DB) ImageRepository {
	return &imageRepository{db: db}
}

func (r *imageRepository) WithTx(tx *gorm.DB) ImageRepository {
	return NewImageRepository(tx)
}

func (r *imageRepository) listed(ctx context.Context) *gorm.DB {
	condition, args := access.Listed(ctx, "image_metadata")
	return r.db.WithContext(ctx).Where(condition, args...)
}

// ownFirst needs Take, because First would replace the order.
func ownFirst(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.Order(clause.OrderBy{Expression: clause.Expr{
		SQL: "CASE WHEN image_metadata.user_id = ? THEN 0 ELSE 1 END, image_metadata.id", Vars: []any{access.From(ctx).UserID},
	}})
}

func (r *imageRepository) Create(ctx context.Context, image *ImageMetadata) error {
	return r.db.WithContext(ctx).Create(image).Error
}

func (r *imageRepository) Update(ctx context.Context, image *ImageMetadata) error {
	// These are all that can change. They are selected, because Updates skips
	// empty fields otherwise, and a name can be removed.
	err := r.db.WithContext(ctx).Select("filename", "visibility").Updates(image).Error
	if stderrors.Is(err, gorm.ErrDuplicatedKey) {
		return errors.ErrDuplicateName
	}
	return err
}

func (r *imageRepository) UpdateFile(ctx context.Context, image *ImageMetadata) error {
	return r.db.WithContext(ctx).
		Select("hash", "format", "width", "height", "perceptual_hash", "embedding_status", "file_size").
		Updates(image).Error
}

func (r *imageRepository) Get(ctx context.Context, id uint) (*ImageMetadata, error) {
	var image ImageMetadata
	err := r.listed(ctx).Preload("Tags").Where("id = ?", id).First(&image).Error
	return &image, err
}

func (r *imageRepository) GetByName(ctx context.Context, name string) (*ImageMetadata, error) {
	if name == "" {
		return nil, gorm.ErrRecordNotFound // Many images can have no name.
	}
	var image ImageMetadata
	err := ownFirst(ctx, r.listed(ctx).Preload("Tags").Where("filename = ?", name)).Take(&image).Error
	return &image, err
}

func (r *imageRepository) GetByHash(ctx context.Context, hash string) (*ImageMetadata, error) {
	var image ImageMetadata
	condition, args := access.Linked(ctx, "image_metadata")
	err := ownFirst(ctx, r.db.WithContext(ctx).Preload("Tags").Where(condition, args...).Where("hash = ?", hash)).Take(&image).Error
	return &image, err
}

func (r *imageRepository) Search(ctx context.Context, query *Query) ([]ImageMetadata, error) {
	var images []ImageMetadata
	db := r.listed(ctx).Model(&ImageMetadata{}).Preload("Tags").Order("image_metadata.id desc")

	db = applyFilters(db, query)

	if err := db.Find(&images).Error; err != nil {
		return nil, err
	}

	return images, nil
}

func (r *imageRepository) FilterIDs(ctx context.Context, query *Query, ids []uint) ([]uint, error) {
	filters := *query
	filters.IDs = ids
	filters.Cursor = 0
	filters.Limit = 0

	matching := make([]uint, 0, len(ids))
	err := applyFilters(r.listed(ctx).Model(&ImageMetadata{}), &filters).
		Pluck("image_metadata.id", &matching).Error
	return matching, err
}

const (
	maxMatchCandidates = 10000
	// Low enough for a typo in most words; ranking.Rank does the real scoring.
	matchThreshold = 0.3
)

func (r *imageRepository) MatchCandidates(ctx context.Context, words []string) ([]ranking.Candidate, error) {
	if len(words) == 0 {
		return nil, nil
	}
	text := strings.Join(words, " ")
	words = ranking.LookupWords(words)
	var conditions []string
	var args []any
	for _, word := range words {
		// Each comparison can use a trigram index.
		conditions = append(conditions, "SELECT id FROM image_metadata WHERE ? <% filename",
			"SELECT image_tags.image_metadata_id FROM image_tags JOIN tags ON tags.id = image_tags.tag_id WHERE tags.deleted_at IS NULL AND ? <% tags.name")
		args = append(args, word, word)
	}

	listed, listedArgs := access.Listed(ctx, "image_metadata")
	args = append(listedArgs, args...)

	var rows []struct {
		ID       uint
		Filename string
		Tags     string
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(fmt.Sprintf("SET LOCAL pg_trgm.word_similarity_threshold = %g", matchThreshold)).Error; err != nil {
			return err
		}
		return tx.Raw(`
			SELECT * FROM (SELECT image_metadata.id, image_metadata.filename, COALESCE((
				SELECT STRING_AGG(tags.name, ' ')
				FROM image_tags JOIN tags ON tags.id = image_tags.tag_id
				WHERE image_tags.image_metadata_id = image_metadata.id AND tags.deleted_at IS NULL
			), '') AS tags
			FROM image_metadata
			WHERE image_metadata.deleted_at IS NULL AND `+listed+` AND image_metadata.id IN (`+strings.Join(conditions, " UNION ")+`)
			) AS candidates
			ORDER BY word_similarity(?, filename || ' ' || tags) DESC, id DESC
			LIMIT ?`, append(args, text, maxMatchCandidates)...).Scan(&rows).Error
	})
	if err != nil {
		return nil, err
	}

	candidates := make([]ranking.Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, ranking.Candidate{ID: row.ID, Filename: row.Filename, Tags: strings.Fields(row.Tags)})
	}
	return candidates, nil
}

func (r *imageRepository) Delete(ctx context.Context, id uint) error {
	return r.db.
		WithContext(ctx).
		Where("id = ?", id).
		Delete(&ImageMetadata{}).
		Error
}

func (r *imageRepository) DeleteByIDs(ctx context.Context, ids []uint) error {
	return r.db.
		WithContext(ctx).
		Where("id IN ?", ids).
		Delete(&ImageMetadata{}).
		Error
}

func (r *imageRepository) Count(ctx context.Context, query *Query) (int64, error) {
	db := r.listed(ctx).Model(&ImageMetadata{})
	if query != nil {
		db = applyFilters(db, query)
	}

	var count int64
	err := db.Count(&count).Error
	return count, err
}

func (r *imageRepository) ExistsByHash(ctx context.Context, userID uint, hash string) (bool, error) {
	return r.exists(ctx, "user_id = ? AND hash = ?", userID, hash)
}

func (r *imageRepository) ExistsByName(ctx context.Context, userID uint, name string) (bool, error) {
	return r.exists(ctx, "user_id = ? AND filename = ?", userID, name)
}

func (r *imageRepository) FileInUse(ctx context.Context, hash string) (bool, error) {
	return r.exists(ctx, "hash = ?", hash)
}

func (r *imageRepository) exists(ctx context.Context, condition string, args ...any) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&ImageMetadata{}).Where(condition, args...).Count(&count).Error
	return count > 0, err
}

func (r *imageRepository) WasDeleted(ctx context.Context, userID uint, hash string, perceptualHash int64) (bool, error) {
	if exists, err := r.ExistsByHash(ctx, userID, hash); err != nil || exists {
		return false, err
	}
	var deleted []ImageMetadata
	err := r.db.WithContext(ctx).Unscoped().Select("hash", "perceptual_hash").
		Where("user_id = ? AND deleted_at IS NOT NULL", userID).Find(&deleted).Error
	return slices.ContainsFunc(deleted, func(image ImageMetadata) bool {
		return image.Hash == hash || image.PerceptualHash != nil && hashDistance(perceptualHash, *image.PerceptualHash) <= sameHashDistance
	}), err
}

func (r *imageRepository) Fingerprints(ctx context.Context) ([]ImageMetadata, error) {
	var images []ImageMetadata
	err := r.listed(ctx).Select("id", "perceptual_hash", "embedding_status").Order("id desc").Find(&images).Error
	return images, err
}

func (r *imageRepository) SetPerceptualHash(ctx context.Context, id uint, hash int64) error {
	return r.db.WithContext(ctx).Model(&ImageMetadata{}).Where("id = ?", id).
		UpdateColumn("perceptual_hash", hash).Error
}

func (r *imageRepository) Files(ctx context.Context, query *Query) ([]ImageMetadata, error) {
	var images []ImageMetadata
	err := applyFilters(r.listed(ctx).Model(&ImageMetadata{}), query).
		Select("image_metadata.id", "image_metadata.updated_at", "image_metadata.user_id", "image_metadata.filename", "image_metadata.hash", "image_metadata.format", "image_metadata.file_size").
		Order("image_metadata.id desc").Find(&images).Error
	return images, err
}

func (r *imageRepository) SetFileSize(ctx context.Context, id uint, size int64) error {
	return r.db.WithContext(ctx).Model(&ImageMetadata{}).Where("id = ?", id).
		UpdateColumn("file_size", size).Error
}

func (r *imageRepository) AttachTags(ctx context.Context, imageID uint, tags []tag.Tag) error {
	tagNames := tag.TagsToStrings(tags)
	if len(tags) == 0 {
		return nil
	}

	db := r.db.WithContext(ctx)

	var dbTags []tag.Tag
	if err := db.Where("name IN ?", tagNames).Find(&dbTags).Error; err != nil {
		return fmt.Errorf("failed to retrieve tags: %w", err)
	}

	if len(dbTags) != len(tags) {
		return fmt.Errorf(
			"%w: not all tags found: expected %d, got %d for tags %v",
			errors.ErrBadRequest,
			len(tags),
			len(dbTags),
			tagNames,
		)
	}

	image := &ImageMetadata{
		Model: gorm.Model{
			ID: imageID,
		},
	}
	if err := db.Model(image).Association("Tags").Append(&dbTags); err != nil {
		return fmt.Errorf("failed to associate tags with image: %w", err)
	}

	return nil
}

func (r *imageRepository) ReplaceTags(ctx context.Context, imageID uint, tags []tag.Tag) error {
	db := r.db.WithContext(ctx)
	tagNames := tag.TagsToStrings(tags)
	var dbTags []tag.Tag
	if len(tagNames) > 0 {
		if err := db.Where("name IN ?", tagNames).Find(&dbTags).Error; err != nil {
			return fmt.Errorf("failed to retrieve tags: %w", err)
		}
		if len(dbTags) != len(tags) {
			return fmt.Errorf(
				"%w: not all tags found: expected %d, got %d for tags %v",
				errors.ErrBadRequest,
				len(tags),
				len(dbTags),
				tagNames,
			)
		}
	}

	image := &ImageMetadata{Model: gorm.Model{ID: imageID}}
	if err := db.Model(image).Association("Tags").Replace(&dbTags); err != nil {
		return fmt.Errorf("failed to replace tags with image: %w", err)
	}
	return nil
}

func applyFilters(db *gorm.DB, query *Query) *gorm.DB {
	if query.Prefix != "" {
		db = WherePrefix(db, "image_metadata.filename", query.Prefix)
	}

	if query.IDs != nil {
		db = db.Where("image_metadata.id IN ?", query.IDs)
	}

	if len(query.Tags) > 0 {
		db = db.Distinct().
			Joins("JOIN image_tags ON image_tags.image_metadata_id = image_metadata.id").
			Joins("JOIN tags ON tags.id = image_tags.tag_id").
			Where("tags.name IN ?", query.Tags).
			Group("image_metadata.id").
			Having("COUNT(DISTINCT tags.name) = ?", len(query.Tags))
	}

	if query.User != nil {
		db = db.Where("image_metadata.user_id = ?", query.User.ID)
	}

	if query.FoundBy != 0 {
		db = db.Where("(image_metadata.visibility = ? OR image_metadata.user_id = ?)", access.Public, query.FoundBy)
	}

	db = WhereFilters(db, query)
	db = ApplyCursorLimit(db, query.Cursor, query.Limit)

	return db
}
