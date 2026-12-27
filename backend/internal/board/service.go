package board

import (
	"context"
	"crypto/rand"
	stderrors "errors"
	"fmt"
	stdlog "log"
	"server/internal/access"
	"server/internal/api/transaction"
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
	// In all methods, an unlisted board of somebody else needs its slug as key.
	Get(ctx context.Context, boardID uint, key string) (*Board, error)
	GetBySlug(ctx context.Context, slug string) (*Board, error)
	Update(ctx context.Context, userID, boardID uint, req *BoardPatchRequest) (*Board, error)
	Delete(ctx context.Context, userID, boardID uint) error

	List(ctx context.Context, name string, userID uint, cursor, limit int) ([]Board, error)

	AddImage(ctx context.Context, boardID, imageID, userID uint) (*BoardItem, error)
	GetImage(ctx context.Context, boardID, imageID uint, key string) (*BoardItem, error)
	RemoveImage(ctx context.Context, boardID, imageID, userID uint) error

	// ListImages lists the board items matching query. A non-empty username
	// limits them to images uploaded by that user.
	ListImages(ctx context.Context, boardID uint, key string, query *image.Query, username string) ([]BoardItem, error)
	ImageIDs(ctx context.Context, boardID uint, key string) ([]uint, error)
	BoardIDsForImage(ctx context.Context, imageID uint) ([]uint, error)
}

type boardService struct {
	boards       BoardRepository
	users        userpkg.UserRepository
	logs         log.LogService
	transactions transaction.Runner
	images       image.ImageRepository
	ranker       image.Ranker
}

func NewBoardService(boards BoardRepository, users userpkg.UserRepository, logs log.LogService, transactions transaction.Runner, images image.ImageRepository, ranker image.Ranker) BoardService {
	return &boardService{boards: boards, users: users, logs: logs, transactions: transactions, images: images, ranker: ranker}
}

func (s *boardService) List(ctx context.Context, name string, userID uint, cursor, limit int) ([]Board, error) {
	boards, err := s.boards.List(ctx, name, userID, cursor, limit)
	for i := range boards {
		if boards[i].Smart() {
			s.countImages(ctx, &boards[i])
		}
	}
	return boards, err
}

// smartQuery returns a query for the images of a smart board that also match
// another query.
func smartQuery(board *Board, query *image.Query) (*image.Query, error) {
	filters, err := board.Search.filters()
	if err != nil {
		return nil, err
	}
	combined := *query
	combined.Filters = slices.Concat(filters, query.Filters)
	combined.FoundBy = board.UserID
	return &combined, nil
}

func (s *boardService) countImages(ctx context.Context, board *Board) {
	query, err := smartQuery(board, &image.Query{})
	if err == nil {
		query, err = s.ranker.Resolve(ctx, query)
	}
	if err == nil {
		board.ImageCount, err = s.images.Count(ctx, query)
	}
	if err != nil {
		stdlog.Printf("count the images of smart board %d: %v", board.ID, err)
	}
}

// slugFor returns an address for a board. That of an unlisted one is secret.
func (s *boardService) slugFor(ctx context.Context, board *Board) (string, error) {
	name := board.Name
	if board.Visibility == access.Unlisted {
		name += " " + strings.ToLower(rand.Text())
	}
	return s.uniqueSlug(ctx, name, board.ID)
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
		Search:      req.Search,
	}
	var err error
	if board.Visibility, err = access.Parse(string(req.Visibility)); err != nil {
		return nil, err
	}
	if board.Smart() {
		if _, err := board.Search.filters(); err != nil {
			return nil, err
		}
	}
	if board.Slug, err = s.slugFor(ctx, board); err != nil {
		return nil, err
	}

	if err := s.boards.Create(ctx, board); err != nil {
		return nil, err
	}
	if board.Smart() {
		s.countImages(ctx, board)
	}

	return board, nil
}

func (s *boardService) Delete(ctx context.Context, userID uint, boardID uint) error {
	if err := s.checkUserPermission(ctx, boardID, userID); err != nil {
		return err
	}

	return s.boards.Delete(ctx, boardID)
}

func (s *boardService) Get(ctx context.Context, boardID uint, key string) (*Board, error) {
	return s.counted(ctx)(s.boards.Get(ctx, boardID, key))
}

func (s *boardService) GetBySlug(ctx context.Context, slug string) (*Board, error) {
	return s.counted(ctx)(s.boards.GetBySlug(ctx, slug))
}

func (s *boardService) counted(ctx context.Context) func(*Board, error) (*Board, error) {
	return func(board *Board, err error) (*Board, error) {
		if err == nil && board.Smart() {
			s.countImages(ctx, board)
		}
		return board, err
	}
}

func (s *boardService) Update(ctx context.Context, userID uint, boardID uint, req *BoardPatchRequest) (*Board, error) {
	board, err := s.editable(ctx, boardID, userID)
	if err != nil {
		return nil, err
	}

	before := *board
	if req.Name != nil {
		board.Name = strings.TrimSpace(*req.Name)
		if board.Name == "" {
			return nil, errors.ErrBadRequest
		}
	}
	if req.Visibility != nil {
		if board.Visibility, err = access.Parse(string(*req.Visibility)); err != nil {
			return nil, err
		}
	}
	// Leaving or entering unlisted changes the address, because one of the two
	// is secret and the other is not.
	secret := (board.Visibility == access.Unlisted) != (before.Visibility == access.Unlisted)
	if board.Name != before.Name || secret {
		if board.Slug, err = s.slugFor(ctx, board); err != nil {
			return nil, err
		}
	}

	if req.Description != nil {
		board.Description = *req.Description
	}

	if req.Search != nil {
		if !board.Smart() {
			return nil, errors.WrapBadRequest(fmt.Errorf("this board is not a smart board"))
		}
		if _, err := req.Search.filters(); err != nil {
			return nil, err
		}
		board.Search = req.Search
	}

	if err := s.transactions.Within(ctx, func(tx *gorm.DB) error {
		if err := s.boards.WithTx(tx).Update(ctx, board); err != nil {
			return err
		}
		if before.Visibility == access.Public && board.Visibility != access.Public {
			return s.logs.Hide(tx, "board", board.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if board.Smart() {
		s.countImages(ctx, board)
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
	_, err := s.editable(ctx, boardID, userID)
	return err
}

// editable returns a board if the user may change it.
func (s *boardService) editable(ctx context.Context, boardID uint, userID uint) (*Board, error) {
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}

	board, err := s.boards.Get(ctx, boardID, "")
	if err != nil {
		return nil, err
	}

	if !userpkg.CanEdit(user.ID, user.Privilege, board.UserID) {
		return nil, errors.ErrPermissionDenied
	}

	return board, nil
}

func (s *boardService) GetImage(ctx context.Context, boardID, imageID uint, key string) (*BoardItem, error) {
	if _, err := s.boards.Get(ctx, boardID, key); err != nil {
		return nil, err
	}
	return s.boards.GetItem(ctx, boardID, imageID)
}

func (s *boardService) ListImages(ctx context.Context, boardID uint, key string, query *image.Query, username string) ([]BoardItem, error) {
	board, err := s.boards.Get(ctx, boardID, key)
	if err != nil {
		return nil, err
	}
	if username != "" {
		uploader, err := s.users.GetByUsername(ctx, username)
		if err != nil {
			return nil, err
		}
		query.User = uploader
	}
	if board.Smart() {
		return s.listSmart(ctx, board, query)
	}
	query, err = s.ranker.Resolve(ctx, query)
	if err != nil {
		return nil, err
	}
	if !query.IsRanked() {
		return s.boards.ListItems(ctx, boardID, query)
	}

	ranked, err := s.ranker.Rank(ctx, query)
	if err != nil {
		return nil, err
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

// listSmart returns items that are not stored. They have the ID and the date of
// their image.
func (s *boardService) listSmart(ctx context.Context, board *Board, query *image.Query) ([]BoardItem, error) {
	query, err := smartQuery(board, query)
	if err != nil {
		return nil, err
	}
	images, err := image.Search(ctx, s.images, s.ranker, query)
	if err != nil {
		return nil, err
	}
	items := make([]BoardItem, len(images))
	for i, image := range images {
		items[i] = BoardItem{ID: image.ID, BoardID: board.ID, ImageID: image.ID, Image: image, CreatedAt: image.CreatedAt}
	}
	return items, nil
}

func (s *boardService) ImageIDs(ctx context.Context, boardID uint, key string) ([]uint, error) {
	board, err := s.boards.Get(ctx, boardID, key)
	if err != nil {
		return nil, err
	}
	if !board.Smart() {
		return s.boards.ImageIDs(ctx, boardID)
	}
	query, err := smartQuery(board, &image.Query{})
	if err != nil {
		return nil, err
	}
	if query, err = s.ranker.Resolve(ctx, query); err != nil {
		return nil, err
	}
	ids, err := s.images.FilterIDs(ctx, query, nil)
	slices.Sort(ids)
	return ids, err
}

func (s *boardService) BoardIDsForImage(ctx context.Context, imageID uint) ([]uint, error) {
	return s.boards.BoardIDsForImage(ctx, imageID)
}

func (s *boardService) AddImage(ctx context.Context, boardID uint, imageID uint, userID uint) (*BoardItem, error) {
	target, err := s.editable(ctx, boardID, userID)
	if err != nil {
		return nil, err
	}
	if target.Smart() {
		return nil, errors.WrapBadRequest(fmt.Errorf("a smart board collects its images by itself"))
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

	err = s.transactions.Within(ctx, func(tx *gorm.DB) error {
		repo := s.boards.WithTx(tx)
		if err := repo.AddItem(ctx, boardID, item); err != nil {
			return err
		}
		board, err := repo.Get(ctx, boardID, "")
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
		board, err := repo.Get(ctx, boardID, "")
		if err != nil {
			return err
		}
		if err := repo.DeleteItem(ctx, boardID, imageID); err != nil {
			return err
		}
		return s.logs.Log(tx, "remove_image", "board", userID, boardID, map[string]any{"board_name": board.Name, "board_slug": board.Slug, "image_id": imageID, "image_name": item.Image.Filename})
	})
}
