package api

import (
	"context"
	"fmt"
	"os"
	"server/internal/api/transaction"
	"server/internal/board"
	"server/internal/discover"
	"server/internal/discover/telegram"
	embeddings "server/internal/embedding"
	"server/internal/image"
	"server/internal/log"
	"server/internal/processing"
	"server/internal/storage"
	"server/internal/tag"
	"server/internal/user"
	"strconv"

	"gorm.io/gorm"
)

// promoteConfiguredModerator makes the user in MODERATOR_USER_ID a moderator.
// Unset or empty means nobody is promoted.
func promoteConfiguredModerator(ctx context.Context, users user.UserService) error {
	raw := os.Getenv("MODERATOR_USER_ID")
	if raw == "" {
		return nil
	}
	id, err := strconv.ParseUint(raw, 10, strconv.IntSize)
	if err != nil || id == 0 {
		return fmt.Errorf("invalid MODERATOR_USER_ID %q", raw)
	}
	return users.SetPrivilege(ctx, uint(id), user.Moderator)
}

type App struct {
	ImageService      image.ImageService
	UserService       user.UserService
	TagService        tag.TagService
	LogService        log.LogService
	ObjectService     image.ObjectService
	EmbeddingsService embeddings.EmbeddingsService
	BoardService      board.BoardService
	DiscoverService   *discover.Service
	Storage           storage.Storage
	Processing        processing.StatusReader
}

func NewApp(
	db *gorm.DB,
	storage storage.Storage,
	embClient embeddings.EmbeddingsClient,
	providers ...discover.Provider, // Telegram channels if empty.
) *App {
	if len(providers) == 0 {
		providers = []discover.Provider{telegram.NewChannels()}
	}

	imageRepo := image.NewImageRepository(db)
	userRepo := user.NewUserRepository(db)
	tagRepo := tag.NewTagRepository(db)
	logRepo := log.NewLogRepository(db)
	boardRepo := board.NewBoardRepository(db)

	runner := transaction.GormRunner{DB: db}

	objectService := image.NewObjectService(
		storage,
		imageRepo,
	)
	embeddingsService := embeddings.NewEmbeddingsService(
		objectService,
		embClient,
	)
	logService := log.NewLogService(logRepo, db, objectService, embeddingsService)
	imageService := image.NewImageService(
		imageRepo,
		userRepo,
		logService,
		objectService,
		embeddingsService,
		runner,
		processing.GormQueue{},
	)

	boardService := board.NewBoardService(boardRepo, userRepo, logService, runner, image.NewRanker(imageRepo, embeddingsService))

	userService := user.NewUserService(userRepo)

	tagService := tag.NewTagService(
		tagRepo,
		logService,
		userRepo,
		runner,
	)

	return &App{
		ImageService:      imageService,
		UserService:       userService,
		TagService:        tagService,
		LogService:        logService,
		ObjectService:     objectService,
		EmbeddingsService: embeddingsService,
		BoardService:      boardService,
		DiscoverService:   discover.NewService(db, imageService, providers...),
		Storage:           storage,
		Processing:        processing.GormStatusReader{DB: db},
	}
}
