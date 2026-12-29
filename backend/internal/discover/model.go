package discover

import (
	"time"

	"server/internal/access"
	"server/internal/image"
	"server/internal/user"

	"gorm.io/gorm"
)

// Source is a channel or similar that a user follows.
type Source struct {
	ID       uint   `gorm:"primaryKey"`
	UserID   uint   `gorm:"not null;uniqueIndex:idx_discover_source"`
	Provider string `gorm:"not null;uniqueIndex:idx_discover_source"`
	Ref      string `gorm:"not null;uniqueIndex:idx_discover_source"`
	Title    string `gorm:"not null"`
	// Key is Provider.Key. Empty if it was not known yet.
	Key       string `gorm:"not null;default:''"`
	CreatedAt time.Time

	// DuplicateOf is the source of the same user that shows the same images.
	DuplicateOf uint `gorm:"-"`

	User user.User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;"`
}

func (Source) TableName() string { return "discover_sources" }

// Status is what became of an item in the library of a user.
type Status string

const (
	// Saved items have an image. If the user deleted it, the record stays, so that
	// a sync does not add the image again.
	Saved Status = "saved"
	// Review waits for the user, because the image looks like another one.
	Review Status = "review"
	// Dismissed was refused by the user, now or by deleting the same image.
	Dismissed Status = "dismissed"
	// Filtered does not match the settings of the sync.
	Filtered Status = "filtered"
	// Older was posted before the part of the source that the user wanted.
	Older Status = "older"
	// Failed could not be read. It is tried again a few times.
	Failed Status = "failed"
)

// Origin tells where an image came from. It is a copy, because posts and sources
// change and disappear.
type Origin struct {
	Provider string `gorm:"not null;uniqueIndex:idx_discover_item,priority:2"`
	Ref      string `gorm:"not null;uniqueIndex:idx_discover_item,priority:3"`
	ItemID   string `gorm:"not null;uniqueIndex:idx_discover_item,priority:4"`
	Title    string `gorm:"not null;default:''"` // Name of the source.
	URL      string `gorm:"not null;default:''"` // Address of the post for people.
	Caption  string `gorm:"not null;default:''"`
	PostedAt *time.Time
	// Public origins are shown to everybody who sees the image. Others are from
	// chats and feeds that only the user knows.
	Public bool `gorm:"not null;default:false"`
}

// Record remembers what became of an item. There is one for each user and item,
// whether a sync or the user handled it.
type Record struct {
	ID     uint `gorm:"primaryKey"`
	UserID uint `gorm:"not null;uniqueIndex:idx_discover_item,priority:1;index:idx_discover_item_status,priority:1"`
	Origin `gorm:"embedded"`

	Status Status `gorm:"not null;index:idx_discover_item_status,priority:2"`
	// Reason says more about Filtered, Dismissed and Failed.
	Reason   string `gorm:"not null;default:''"`
	Attempts int    `gorm:"not null;default:0"`
	// Automatic records come from a sync.
	Automatic bool  `gorm:"not null;default:false"`
	ImageID   *uint `gorm:"index"`
	// Pending is only set for Review.
	Pending *Pending `gorm:"serializer:json"`

	CreatedAt time.Time
	UpdatedAt time.Time

	User  user.User            `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE;"`
	Image *image.ImageMetadata `gorm:"foreignKey:ImageID;constraint:OnDelete:CASCADE;"`
}

func (Record) TableName() string { return "discover_items" }

// Pending is an image that waits for a decision. Its file is stored, because the
// post may be gone by then.
type Pending struct {
	Format  string
	Width   uint
	Height  uint
	Similar []Similar // Best match first.
	Name    string    // Empty for synced images.
	Target  Target
}

type Similar struct {
	ImageID uint
	Score   float64
}

// Target is where and how a sync adds images.
type Target struct {
	BoardID    uint // 0 for none.
	Tags       []string
	Visibility access.Visibility
}

// Sync keeps the library up to date with a source.
type Sync struct {
	SourceID uint `gorm:"primaryKey;autoIncrement:false"`
	Enabled  bool `gorm:"not null"`
	Settings `gorm:"embedded"`

	// Started is set after the newest page was read for the first time.
	Started bool `gorm:"not null;default:false"`
	// Backfill is how many older images are left to add, and Cursor where the
	// next page of them is.
	Backfill int    `gorm:"not null;default:0"`
	Cursor   string `gorm:"not null;default:''"`

	// NextAt makes the row a job, like those of the processing package.
	NextAt    time.Time `gorm:"not null;index"`
	LastAt    *time.Time
	LastError string `gorm:"not null;default:''"`
	Failures  int    `gorm:"not null;default:0"`

	Source Source `gorm:"foreignKey:SourceID;constraint:OnDelete:CASCADE;"`
}

func (Sync) TableName() string { return "discover_syncs" }

// Settings are what the user chose for a sync.
type Settings struct {
	Target Target `gorm:"serializer:json;not null"`
	// MinSide is the shortest allowed shorter side in pixels.
	MinSide int `gorm:"not null;default:0"`
	// Formats is empty for all of them.
	Formats []string `gorm:"serializer:json"`
	// Include and Exclude are words in the caption, separated by commas.
	Include string `gorm:"not null;default:''"`
	Exclude string `gorm:"not null;default:''"`
}

// MigrateSaves copies what was saved before there were records. created tells
// that the table of the records is new.
func MigrateSaves(db *gorm.DB, created bool) error {
	if !created || !db.Migrator().HasTable("discover_saves") {
		return nil
	}
	// The user is not known, but usually is the one who has the image.
	return db.Exec(`INSERT INTO discover_items (user_id, provider, ref, item_id, status, image_id, created_at, updated_at)
		SELECT image_metadata.user_id, provider, ref, item_id, 'saved', image_id, discover_saves.created_at, discover_saves.created_at
		FROM discover_saves JOIN image_metadata ON image_metadata.id = discover_saves.image_id
		ON CONFLICT DO NOTHING`).Error
}

// Feed has what a user chose for their feed besides the sources.
type Feed struct {
	UserID uint      `gorm:"primaryKey;autoIncrement:false"`
	User   user.User `gorm:"constraint:OnDelete:CASCADE"`
	Name   string    `gorm:"not null"`
}

func (Feed) TableName() string { return "discover_feeds" }
