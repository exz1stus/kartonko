package database

import (
	"fmt"
	"os"

	"server/internal/board"
	"server/internal/discover"
	"server/internal/discover/telegram"
	"server/internal/discover/telegram/profile"
	"server/internal/image"
	"server/internal/log"
	"server/internal/processing"
	"server/internal/tag"
	"server/internal/user"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func InitGorm(dialector gorm.Dialector, config *gorm.Config) (*gorm.DB, error) {
	if config == nil {
		config = &gorm.Config{}
	}
	config.TranslateError = true
	db, err := gorm.Open(dialector, config)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	newRecords := !db.Migrator().HasTable(&discover.Record{})
	err = db.AutoMigrate(
		&image.ImageMetadata{},
		&processing.Job{},
		&tag.Tag{},
		&user.User{},
		&log.AuditEntry{},
		&log.AuditGroup{},
		&board.Board{},
		&board.BoardItem{},
		&discover.Source{},
		&discover.Record{},
		&discover.Sync{},
		&discover.Feed{},
		&discover.ItemHash{},
		&telegram.GroupImage{},
		&telegram.GroupMember{},
		&profile.Profile{},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to auto migrate database: %w", err)
	}
	if err := discover.MigrateSaves(db, newRecords); err != nil {
		return nil, fmt.Errorf("failed to copy saved items: %w", err)
	}
	if db.Name() == "postgres" {
		if err := createSearchIndexes(db); err != nil {
			return nil, fmt.Errorf("failed to create search indexes: %w", err)
		}
	}
	if err := log.BackfillGroups(db); err != nil {
		return nil, fmt.Errorf("failed to group existing audit entries: %w", err)
	}
	return db, nil
}

// createSearchIndexes sets up typo-tolerant lookup of names and tags.
func createSearchIndexes(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			// The backend and worker start together and would race otherwise.
			"SELECT pg_advisory_xact_lock(hashtext('search_indexes'))",
			"CREATE EXTENSION IF NOT EXISTS pg_trgm",
			"CREATE INDEX IF NOT EXISTS idx_image_metadata_filename_trgm ON image_metadata USING gin (filename gin_trgm_ops)",
			"CREATE INDEX IF NOT EXISTS idx_tags_name_trgm ON tags USING gin (name gin_trgm_ops)",
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func MustInitPostgreDB() *gorm.DB {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=UTC",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_PORT"),
	)
	db, err := InitGorm(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		panic(fmt.Errorf("Failed to initialize database: %w", err))
	}
	return db
}
