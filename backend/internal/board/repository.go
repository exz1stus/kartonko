package board

import (
	"context"
	stderrors "errors"
	"fmt"
	"server/internal/access"
	apperrors "server/internal/errors"
	"server/internal/image"
	"strings"

	"gorm.io/gorm"
)

// BoardRepository only returns boards and images that the viewer in the context
// may see, see package access. Unlisted images do appear on the boards they were
// put on, because whoever did that wants them to be seen there.
type BoardRepository interface {
	WithTx(tx *gorm.DB) BoardRepository

	Create(ctx context.Context, board *Board) error
	// Get also returns an unlisted board if key is its slug.
	Get(ctx context.Context, id uint, key string) (*Board, error)
	// GetBySlug also returns unlisted boards. Their slugs cannot be guessed.
	GetBySlug(ctx context.Context, slug string) (*Board, error)
	SlugExists(ctx context.Context, slug string, exceptID uint) (bool, error)
	Update(ctx context.Context, board *Board) error
	Delete(ctx context.Context, id uint) error

	List(ctx context.Context, name string, userID uint, cursor, limit int) ([]Board, error)

	ListItems(ctx context.Context, boardID uint, query *image.Query) ([]BoardItem, error)
	// FilterImageIDs returns those of ids that are on the board and match the
	// filters of query, in no particular order. Cursor and limit are ignored.
	FilterImageIDs(ctx context.Context, boardID uint, query *image.Query, ids []uint) ([]uint, error)
	ImageIDs(ctx context.Context, boardID uint) ([]uint, error)
	BoardIDsForImage(ctx context.Context, imageID uint) ([]uint, error)

	AddItem(ctx context.Context, boardID uint, item *BoardItem) error
	GetItem(ctx context.Context, boardID uint, imageID uint) (*BoardItem, error)
	DeleteItem(ctx context.Context, boardID uint, imageID uint) error
}

type boardRepository struct {
	db *gorm.DB
}

func (r *boardRepository) List(ctx context.Context, name string, userID uint, cursor, limit int) ([]Board, error) {
	var boards []Board

	db := r.db.WithContext(ctx)
	images, imageArgs := access.Linked(ctx, "image_metadata")
	listed, listedArgs := access.Listed(ctx, "boards")
	query := db.Model(&Board{}).
		Joins(`LEFT JOIN (
			SELECT board_items.board_id, COUNT(DISTINCT board_items.image_id) AS image_count
			FROM board_items
			JOIN image_metadata ON image_metadata.id = board_items.image_id
				AND image_metadata.deleted_at IS NULL AND `+images+`
			GROUP BY board_items.board_id
		) AS image_counts ON image_counts.board_id = boards.id`, imageArgs...).
		Where(listed, listedArgs...).
		Select("boards.*, COALESCE(image_counts.image_count, 0) AS image_count")
	if name != "" {
		query = query.Where("LOWER(boards.name) LIKE ?", "%"+strings.ToLower(name)+"%")
	}
	if userID != 0 {
		query = query.Where("boards.user_id = ?", userID)
	}
	err := image.ApplyCursorLimit(query, cursor, limit).
		Order("image_count DESC, boards.name ASC, boards.id ASC").
		Find(&boards).Error
	return boards, err
}

func NewBoardRepository(db *gorm.DB) BoardRepository {
	return &boardRepository{db: db}
}

func (r *boardRepository) WithTx(tx *gorm.DB) BoardRepository {
	return NewBoardRepository(tx)
}

func (r *boardRepository) Create(ctx context.Context, board *Board) error {
	return r.db.WithContext(ctx).Create(board).Error
}

func (r *boardRepository) Update(ctx context.Context, board *Board) error {
	// Selected, because Updates skips empty fields otherwise.
	result := r.db.WithContext(ctx).Select("name", "slug", "description", "visibility", "search").Updates(board)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *boardRepository) Delete(ctx context.Context, id uint) error {
	return r.db.
		WithContext(ctx).
		Where("id = ?", id).
		Delete(&Board{}).
		Error
}

func (r *boardRepository) Get(ctx context.Context, id uint, key string) (*Board, error) {
	condition, args := access.Listed(ctx, "boards")
	if key != "" {
		condition, args = "("+condition+" OR boards.visibility = ? AND boards.slug = ?)", append(args, access.Unlisted, key)
	}
	return r.get(ctx, r.db.Where(condition, args...).Where("boards.id = ?", id))
}

func (r *boardRepository) GetBySlug(ctx context.Context, slug string) (*Board, error) {
	condition, args := access.Linked(ctx, "boards")
	return r.get(ctx, r.db.Where(condition, args...).Where("boards.slug = ?", slug))
}

func (r *boardRepository) get(ctx context.Context, where *gorm.DB) (*Board, error) {
	var board Board
	db := r.db.WithContext(ctx)
	if err := db.Where(where).First(&board).Error; err != nil {
		return nil, err
	}
	err := r.visibleItems(ctx, board.ID).Count(&board.ImageCount).Error
	return &board, err
}

// visibleItems selects the items of a board whose image the viewer may see.
func (r *boardRepository) visibleItems(ctx context.Context, boardID uint) *gorm.DB {
	visible, args := access.Linked(ctx, "image_metadata")
	return r.db.WithContext(ctx).Model(&BoardItem{}).
		Joins("JOIN image_metadata ON image_metadata.id = board_items.image_id AND image_metadata.deleted_at IS NULL AND "+visible, args...).
		Where("board_items.board_id = ?", boardID)
}

func (r *boardRepository) SlugExists(ctx context.Context, slug string, exceptID uint) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Unscoped().Model(&Board{}).
		Where("slug = ? AND id <> ?", slug, exceptID).Count(&count).Error
	return count > 0, err
}

func (r *boardRepository) AddItem(ctx context.Context, boardID uint, item *BoardItem) error {
	item.BoardID = boardID

	if err := r.db.WithContext(ctx).Create(item).Error; err != nil {
		if stderrors.Is(err, gorm.ErrDuplicatedKey) {
			return apperrors.ErrAlreadyExists
		}
		return fmt.Errorf("failed to create board item: %w", err)
	}

	return nil
}

func (r *boardRepository) DeleteItem(ctx context.Context, boardID uint, imageID uint) error {
	return r.db.
		WithContext(ctx).
		Where("board_id = ? AND image_id = ?", boardID, imageID).
		Delete(&BoardItem{}).Error

}

func (r *boardRepository) GetItem(ctx context.Context, boardID uint, imageID uint) (*BoardItem, error) {
	var item BoardItem
	err := r.visibleItems(ctx, boardID).
		Where("board_items.image_id = ?", imageID).
		Preload("Image").
		Preload("Image.Tags").
		First(&item).Error
	return &item, err
}

func (r *boardRepository) filterItems(ctx context.Context, boardID uint, query *image.Query) *gorm.DB {
	db := r.visibleItems(ctx, boardID)
	if query.Prefix != "" {
		db = image.WherePrefix(db, "image_metadata.filename", query.Prefix)
	}
	if query.User != nil {
		db = db.Where("image_metadata.user_id = ?", query.User.ID)
	}
	if query.IDs != nil {
		db = db.Where("board_items.image_id IN ?", query.IDs)
	}
	if len(query.Tags) > 0 {
		matchingImages := r.db.Table("image_tags").
			Select("image_tags.image_metadata_id").
			Joins("JOIN tags ON tags.id = image_tags.tag_id AND tags.deleted_at IS NULL").
			Where("tags.name IN ?", query.Tags).
			Group("image_tags.image_metadata_id").
			Having("COUNT(DISTINCT tags.name) = ?", len(query.Tags))
		db = db.Where("board_items.image_id IN (?)", matchingImages)
	}
	return image.WhereFilters(db, query)
}

func (r *boardRepository) ListItems(ctx context.Context, boardID uint, query *image.Query) ([]BoardItem, error) {
	var items []BoardItem
	err := image.ApplyCursorLimit(r.filterItems(ctx, boardID, query), query.Cursor, query.Limit).
		Preload("Image").
		Preload("Image.Tags").
		Order("board_items.id DESC").
		Find(&items).Error

	return items, err
}

func (r *boardRepository) FilterImageIDs(ctx context.Context, boardID uint, query *image.Query, ids []uint) ([]uint, error) {
	filters := *query
	filters.IDs = ids
	matching := make([]uint, 0, len(ids))
	err := r.filterItems(ctx, boardID, &filters).Pluck("board_items.image_id", &matching).Error
	return matching, err
}

func (r *boardRepository) ImageIDs(ctx context.Context, boardID uint) ([]uint, error) {
	ids := make([]uint, 0)
	err := r.visibleItems(ctx, boardID).
		Order("board_items.image_id").
		Pluck("board_items.image_id", &ids).Error
	return ids, err
}

func (r *boardRepository) BoardIDsForImage(ctx context.Context, imageID uint) ([]uint, error) {
	ids := make([]uint, 0)
	boards, boardArgs := access.Listed(ctx, "boards")
	images, imageArgs := access.Listed(ctx, "image_metadata")
	err := r.db.WithContext(ctx).Model(&BoardItem{}).
		Joins("JOIN boards ON boards.id = board_items.board_id AND boards.deleted_at IS NULL AND "+boards, boardArgs...).
		Joins("JOIN image_metadata ON image_metadata.id = board_items.image_id AND image_metadata.deleted_at IS NULL AND "+images, imageArgs...).
		Where("board_items.image_id = ?", imageID).
		Order("board_items.board_id").
		Pluck("board_items.board_id", &ids).Error
	return ids, err
}
