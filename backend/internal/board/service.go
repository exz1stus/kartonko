package board

import (
	"context"
	stderrors "errors"
	"fmt"
	"server/internal/api/transaction"
	embeddings "server/internal/embedding"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/log"
	userpkg "server/internal/user"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gorm.io/gorm"
)

type BoardService interface {
	Create(ctx context.Context, userID uint, req *BoardCreateRequest) (*Board, error)
	Get(ctx context.Context, boardID uint) (*Board, error)
	GetBySlug(ctx context.Context, slug string) (*Board, error)
	Update(ctx context.Context, userID, boardID uint, req *BoardPatchRequest) (*Board, error)
	Delete(ctx context.Context, userID, boardID uint) error

	List(ctx context.Context, name string, userID uint, cursor, limit int) ([]Board, error)

	AddImage(ctx context.Context, boardID, imageID, userID uint) (*BoardItem, error)
	GetImage(ctx context.Context, boardID, imageID uint) (*BoardItem, error)
	RemoveImage(ctx context.Context, boardID, imageID, userID uint) error

	// ListImages lists the board items matching query. A non-empty username
	// limits them to images uploaded by that user.
	ListImages(ctx context.Context, boardID uint, query *image.Query, username string) ([]BoardItem, error)
	ImageIDs(ctx context.Context, boardID uint) ([]uint, error)
	BoardIDsForImage(ctx context.Context, imageID uint) ([]uint, error)
}

type boardService struct {
	boards       BoardRepository
	users        userpkg.UserRepository
	logs         log.LogService
	transactions transaction.Runner
	embeddings   embeddings.EmbeddingsService
}

func NewBoardService(boards BoardRepository, users userpkg.UserRepository, logs log.LogService, transactions transaction.Runner, embeddings embeddings.EmbeddingsService) BoardService {
	return &boardService{boards: boards, users: users, logs: logs, transactions: transactions, embeddings: embeddings}
}

func (s *boardService) List(ctx context.Context, name string, userID uint, cursor, limit int) ([]Board, error) {
	return s.boards.List(ctx, name, userID, cursor, limit)
}

func (s *boardService) Create(ctx context.Context, userID uint, req *BoardCreateRequest) (*Board, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return nil, errors.ErrBadRequest
	}
	board := &Board{
		Name:        req.Name,
		Description: req.Description,
		UserID:      userID,
	}
	slug, err := s.uniqueSlug(ctx, board.Name, 0)
	if err != nil {
		return nil, err
	}
	board.Slug = slug

	if err := s.boards.Create(ctx, board); err != nil {
		return nil, err
	}

	return board, nil
}

func (s *boardService) Delete(ctx context.Context, userID uint, boardID uint) error {
	if err := s.checkUserPermission(ctx, boardID, userID); err != nil {
		return err
	}

	return s.boards.Delete(ctx, boardID)
}

func (s *boardService) Get(ctx context.Context, boardID uint) (*Board, error) {
	return s.boards.Get(ctx, boardID)
}

func (s *boardService) GetBySlug(ctx context.Context, slug string) (*Board, error) {
	return s.boards.GetBySlug(ctx, slug)
}

func (s *boardService) Update(ctx context.Context, userID uint, boardID uint, req *BoardPatchRequest) (*Board, error) {
	if err := s.checkUserPermission(ctx, boardID, userID); err != nil {
		return nil, err
	}

	board, err := s.Get(ctx, boardID)
	if err != nil {
		return nil, err
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, errors.ErrBadRequest
		}
		if name != board.Name {
			slug, err := s.uniqueSlug(ctx, name, board.ID)
			if err != nil {
				return nil, err
			}
			board.Slug = slug
		}
		board.Name = name
	}

	if req.Description != nil {
		board.Description = *req.Description
	}

	if err := s.boards.Update(ctx, board); err != nil {
		return nil, err
	}

	return board, nil
}

func slugForName(name string) string {
	var result strings.Builder
	separator := false
	for _, char := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(char) || unicode.IsNumber(char) {
			if separator && result.Len() > 0 {
				result.WriteByte('-')
			}
			result.WriteRune(char)
			separator = false
		} else {
			separator = true
		}
	}
	if result.Len() == 0 {
		return "board"
	}
	return result.String()
}

func (s *boardService) uniqueSlug(ctx context.Context, name string, exceptID uint) (string, error) {
	base := slugForName(name)
	for suffix := 1; ; suffix++ {
		slug := base
		if suffix > 1 {
			slug += "-" + strconv.Itoa(suffix)
		}
		exists, err := s.boards.SlugExists(ctx, slug, exceptID)
		if err != nil {
			return "", err
		}
		if !exists {
			return slug, nil
		}
	}
}

func (s *boardService) checkUserPermission(ctx context.Context, boardID uint, userID uint) error {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return err
	}

	board, err := s.boards.Get(ctx, boardID)
	if err != nil {
		return err
	}

	if !userpkg.CanEdit(user.ID, user.Privilege, board.UserID) {
		return errors.ErrPermissionDenied
	}

	return nil
}

func (s *boardService) GetImage(ctx context.Context, boardID, imageID uint) (*BoardItem, error) {
	return s.boards.GetItem(ctx, boardID, imageID)
}

func (s *boardService) ListImages(ctx context.Context, boardID uint, query *image.Query, username string) ([]BoardItem, error) {
	if username != "" {
		uploader, err := s.users.GetByUsername(ctx, username)
		if err != nil {
			return nil, err
		}
		query.User = uploader
	}
	if query.Text == "" {
		return s.boards.ListItems(ctx, boardID, query)
	}

	ranked, err := s.embeddings.SearchIDs(ctx, query.Text)
	if err != nil {
		return nil, fmt.Errorf("failed to search embeddings: %w", err)
	}
	if len(ranked) == 0 {
		return nil, nil
	}
	matching, err := s.boards.FilterImageIDs(ctx, boardID, query, ranked)
	if err != nil {
		return nil, fmt.Errorf("failed to filter search results: %w", err)
	}
	page := image.PageRanked(ranked, matching, query.Cursor, query.Limit)
	if len(page) == 0 {
		return nil, nil
	}

	items, err := s.boards.ListItems(ctx, boardID, &image.Query{IDs: page})
	if err != nil {
		return nil, err
	}
	rank := make(map[uint]int, len(page))
	for i, id := range page {
		rank[id] = i
	}
	slices.SortFunc(items, func(a, b BoardItem) int { return rank[a.ImageID] - rank[b.ImageID] })
	return items, nil
}

func (s *boardService) ImageIDs(ctx context.Context, boardID uint) ([]uint, error) {
	if _, err := s.boards.Get(ctx, boardID); err != nil {
		return nil, err
	}
	return s.boards.ImageIDs(ctx, boardID)
}

func (s *boardService) BoardIDsForImage(ctx context.Context, imageID uint) ([]uint, error) {
	return s.boards.BoardIDsForImage(ctx, imageID)
}

func (s *boardService) AddImage(ctx context.Context, boardID uint, imageID uint, userID uint) (*BoardItem, error) {
	if err := s.checkUserPermission(ctx, boardID, userID); err != nil {
		return nil, err
	}
	if _, err := s.boards.GetItem(ctx, boardID, imageID); err == nil {
		return nil, errors.ErrAlreadyExists
	} else if !stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	item := &BoardItem{
		BoardID: boardID,
		ImageID: imageID,
	}

	err := s.transactions.Within(ctx, func(tx *gorm.DB) error {
		repo := s.boards.WithTx(tx)
		if err := repo.AddItem(ctx, boardID, item); err != nil {
			return err
		}
		board, err := repo.Get(ctx, boardID)
		if err != nil {
			return err
		}
		added, err := repo.GetItem(ctx, boardID, imageID)
		if err != nil {
			return err
		}
		return s.logs.Log(tx, "add_image", "board", userID, boardID, map[string]any{"board_name": board.Name, "board_slug": board.Slug, "image_id": imageID, "image_name": added.Image.Filename})
	})
	if err != nil {
		return nil, err
	}

	return s.boards.GetItem(ctx, boardID, imageID)
}

func (s *boardService) RemoveImage(ctx context.Context, boardID uint, imageID uint, userID uint) error {
	if err := s.checkUserPermission(ctx, boardID, userID); err != nil {
		return err
	}

	return s.transactions.Within(ctx, func(tx *gorm.DB) error {
		repo := s.boards.WithTx(tx)
		item, err := repo.GetItem(ctx, boardID, imageID)
		if err != nil {
			return err
		}
		board, err := repo.Get(ctx, boardID)
		if err != nil {
			return err
		}
		if err := repo.DeleteItem(ctx, boardID, imageID); err != nil {
			return err
		}
		return s.logs.Log(tx, "remove_image", "board", userID, boardID, map[string]any{"board_name": board.Name, "board_slug": board.Slug, "image_id": imageID, "image_name": item.Image.Filename})
	})
}
