package log

import (
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"server/internal/user"
	"time"
)

type AuditEntry struct {
	gorm.Model
	GroupID uint `json:"group_id" gorm:"index"`

	UserID        uint           `json:"user_id" gorm:"not null"`
	Action        string         `json:"action" gorm:"not null"`
	ObjectType    string         `json:"object_type" gorm:"not null"`
	AffectedObjID uint           `json:"affected_obj_id" gorm:"not null"`
	Data          datatypes.JSON `json:"data"`
	RevertedAt    *time.Time     `json:"reverted_at"`
	RevertedByID  *uint          `json:"reverted_by_id"`

	// Hidden entries are about something that is not public. Only the user who
	// caused them sees them.
	Hidden bool `json:"-" gorm:"not null;default:false"`

	User user.User `json:"user" gorm:"foreignKey:UserID"`
}

type AuditGroup struct {
	ID              uint           `gorm:"primaryKey"`
	UserID          uint           `gorm:"not null"`
	LastAt          time.Time      `gorm:"not null"`
	LastEntryID     uint           `gorm:"not null;index"`
	EntryCount      uint           `gorm:"not null"`
	RevertableCount uint           `gorm:"not null"`
	Summaries       datatypes.JSON `gorm:"not null"`
	Hidden          bool           `gorm:"not null;default:false"`
	User            user.User      `gorm:"foreignKey:UserID"`
}
