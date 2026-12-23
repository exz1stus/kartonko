package telegram

import (
	"time"

	"gorm.io/gorm"
)

// The tests are in another package, because the database imports this one.

func NewTestGroups(db *gorm.DB, token, apiURL string) *Groups { return newGroups(db, token, apiURL) }

func (b *Bot) TestCode(userID uint, expires time.Time) string { return b.code(userID, expires) }

func (g *Groups) ForgetAccess() { clear(g.access) }
