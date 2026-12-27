package api

import (
	"context"
	"fmt"
	"os"
	"server/internal/api/transaction"
	"server/internal/board"
	"server/internal/discover"
	"server/internal/discover/telegram"
	"server/internal/discover/telegram/profile"
	"server/internal/discover/web"
	embeddings "server/internal/embedding"
	"server/internal/fetch"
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
	ImageChanges      *image.Changes
	UserService       user.UserService
	TagService        tag.TagService
	LogService        log.LogService
	ObjectService     image.ObjectService
	EmbeddingsService embeddings.EmbeddingsService
	BoardService      board.BoardService
	DiscoverService   *discover.Service
	TelegramBot       *telegram.Bot     // Nil without BOT_TOKEN.
	TelegramProfiles  *profile.Profiles // Nil without TELEGRAM_API_ID.
	Storage           storage.Storage
	Processing        processing.StatusReader
	Web               *fetch.Client
}

func NewApp(
	db *gorm.DB,
	storage storage.Storage,
	embClient embeddings.EmbeddingsClient,
	providers ...discover.Provider, // The real ones if empty.
) *App {
	client := fetch.New()
	var groups *telegram.Groups
	var profiles *profile.Profiles
	if len(providers) == 0 {
		providers = []discover.Provider{telegram.NewChannels(), web.NewFeeds(client)}
		if token := os.Getenv("BOT_TOKEN"); token != "" {
			groups = telegram.NewGroups(db, token)
			providers = append(providers, groups)
		}
		var err error
		if profiles, err = profile.FromEnv(db); err != nil {
			panic(fmt.Errorf("failed to set up Telegram profiles: %w", err))
		}
		if profiles != nil {
			providers = append(providers, profiles.Providers()...)
		}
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
	imageChanges := image.NewChanges()
	imageService := image.Announce(image.NewImageService(
		imageRepo,
		userRepo,
		logService,
		objectService,
		embeddingsService,
		runner,
		processing.GormQueue{},
	), imageChanges)

	boardService := board.NewBoardService(boardRepo, userRepo, logService, runner, imageRepo, image.NewRanker(imageRepo, embeddingsService))

	userService := user.NewUserService(userRepo)

	tagService := tag.NewTagService(
		tagRepo,
		logService,
		userRepo,
		runner,
	)

	discoverService := discover.NewService(db, imageService, boardService, storage, client, providers...)
	var telegramBot *telegram.Bot
	if groups != nil {
		telegramBot = telegram.NewBot(groups, discoverService)
	}

	return &App{
		ImageService:      imageService,
		ImageChanges:      imageChanges,
		UserService:       userService,
		TagService:        tagService,
		LogService:        logService,
		ObjectService:     objectService,
		EmbeddingsService: embeddingsService,
		BoardService:      boardService,
		DiscoverService:   discoverService,
		TelegramBot:       telegramBot,
		TelegramProfiles:  profiles,
		Storage:           storage,
		Web:               client,
		Processing:        processing.GormStatusReader{DB: db},
	}
}
