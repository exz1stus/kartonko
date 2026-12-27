package telegram

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"server/internal/discover"
	"server/internal/errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	GroupKind     = "telegram_group"
	groupPageSize = 30
	// accessAge is how long somebody who left a group may still see it.
	accessAge = 5 * time.Minute
)

// GroupImage is an image that the bot saw in a group. Bots cannot read old
// messages, so they are remembered here. The file stays at Telegram.
type GroupImage struct {
	ID        uint      `gorm:"primaryKey"` // Rises with time, unlike MessageID.
	ChatID    int64     `gorm:"not null;uniqueIndex:idx_telegram_group_image"`
	MessageID int64     `gorm:"not null;uniqueIndex:idx_telegram_group_image"`
	FileID    string    `gorm:"not null"`
	URL       string    `gorm:"not null"`
	Caption   string    `gorm:"not null"`
	Width     int       `gorm:"not null"`
	Height    int       `gorm:"not null"`
	PostedAt  time.Time `gorm:"not null"`
}

func (GroupImage) TableName() string { return "telegram_group_images" }

// GroupMember is the Telegram account with which a user connected a group.
type GroupMember struct {
	ChatID     int64 `gorm:"primaryKey;autoIncrement:false"`
	UserID     uint  `gorm:"primaryKey;autoIncrement:false"`
	TelegramID int64 `gorm:"not null"` // 0 for an admin who posts anonymously.
}

func (GroupMember) TableName() string { return "telegram_group_members" }

type access struct {
	allowed bool
	at      time.Time
}

// Groups has the images from groups that the bot was added to. Bot feeds it.
type Groups struct {
	db  *gorm.DB
	api *botAPI

	mu     sync.Mutex
	access map[GroupMember]access
	info   *botInfo
}

func NewGroups(db *gorm.DB, token string) *Groups {
	return newGroups(db, token, "https://api.telegram.org")
}

func newGroups(db *gorm.DB, token, apiURL string) *Groups {
	return &Groups{db: db, api: newBotAPI(apiURL, token), access: map[GroupMember]access{}}
}

// chatID returns the ID in a ref. Only the bot makes refs, so they are valid.
func chatID(ref string) int64 {
	id, _ := strconv.ParseInt(ref, 10, 64)
	return id
}

func (*Groups) Kind() string { return GroupKind }

// ParseRef refuses everything: groups are private, so knowing the ID of one
// must not be enough to see it. See Bot.Link.
func (*Groups) ParseRef(string) (string, error) {
	return "", errors.WrapBadRequest(fmt.Errorf("groups are connected by adding the bot to them"))
}

// Key only needs the ID.
func (*Groups) Key(_ context.Context, ref string) (string, error) {
	return botChatKey(chatID(ref)), nil
}

func (g *Groups) Describe(ctx context.Context, ref string) (*discover.Info, error) {
	var chat struct {
		Title string `json:"title"`
		Photo *struct {
			FileID string `json:"small_file_id"`
		} `json:"photo"`
	}
	if err := g.api.call(ctx, "getChat", map[string]string{"chat_id": ref}, &chat); err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrNotFound, err)
	}
	info := &discover.Info{Title: chat.Title}
	if chat.Photo != nil {
		info.Icon = &discover.Item{MediaURL: chat.Photo.FileID}
	}
	return info, nil
}

func (g *Groups) Fetch(ctx context.Context, ref, before string) (*discover.Page, error) {
	images := func() *gorm.DB { return g.db.WithContext(ctx).Where("chat_id = ?", chatID(ref)).Order("id DESC") }
	query := images()
	if before != "" {
		id, err := strconv.ParseUint(before, 10, 63)
		if err != nil {
			return nil, errors.WrapBadRequest(err)
		}
		query = query.Where("id < ?", id)
	}
	var found []GroupImage
	if err := query.Limit(groupPageSize).Find(&found).Error; err != nil {
		return nil, err
	}
	page := &discover.Page{}
	if len(found) == 0 {
		return page, nil
	}
	if len(found) == groupPageSize {
		// Do not split an album: a page has to have everything since its start.
		last := found[len(found)-1]
		var rest []GroupImage
		if err := images().Where("id < ? AND posted_at = ?", last.ID, last.PostedAt).Find(&rest).Error; err != nil {
			return nil, err
		}
		found = append(found, rest...)
		page.Before = fmt.Sprint(found[len(found)-1].ID)
	}
	page.Until, page.Since = found[0].PostedAt.UTC(), found[len(found)-1].PostedAt.UTC()
	for _, image := range found {
		page.Items = append(page.Items, image.item())
	}
	// Newest first, but an album in its own order.
	slices.SortStableFunc(page.Items, func(a, b discover.Item) int {
		if order := b.PostedAt.Compare(a.PostedAt); order != 0 {
			return order
		}
		return cmp.Or(cmp.Compare(len(a.ID), len(b.ID)), cmp.Compare(a.ID, b.ID))
	})
	return page, nil
}

func (i *GroupImage) item() discover.Item {
	return discover.Item{ID: fmt.Sprint(i.ID), URL: i.URL, Caption: i.Caption, PostedAt: i.PostedAt.UTC(), Width: i.Width, Height: i.Height, MediaURL: i.FileID}
}

func (g *Groups) Find(ctx context.Context, ref, itemID string) (*discover.Item, error) {
	id, err := strconv.ParseUint(itemID, 10, 63)
	if err != nil {
		return nil, errors.ErrNotFound
	}
	var image GroupImage
	if err := g.db.WithContext(ctx).Where("chat_id = ?", chatID(ref)).First(&image, id).Error; err != nil {
		return nil, err
	}
	item := image.item()
	return &item, nil
}

func (g *Groups) Download(ctx context.Context, item *discover.Item) ([]byte, error) {
	return g.api.file(ctx, item.MediaURL)
}

// Allowed tells whether the user is still in the group.
func (g *Groups) Allowed(ctx context.Context, ref string, userID uint) (bool, error) {
	var member GroupMember
	err := g.db.WithContext(ctx).Where("chat_id = ? AND user_id = ?", chatID(ref), userID).Limit(1).Find(&member).Error
	if err != nil || member.UserID == 0 {
		return false, err
	}
	if member.TelegramID == 0 {
		return true, nil
	}
	g.mu.Lock()
	known, ok := g.access[member]
	g.mu.Unlock()
	if ok && time.Since(known.at) < accessAge {
		return known.allowed, nil
	}

	var status struct {
		Status   string `json:"status"`
		IsMember bool   `json:"is_member"`
	}
	allowed := true
	// Telegram may not tell if the bot is no admin. The user was a member then.
	if err := g.api.call(ctx, "getChatMember", map[string]int64{"chat_id": member.ChatID, "user_id": member.TelegramID}, &status); err == nil {
		allowed = status.Status != "left" && status.Status != "kicked" && (status.Status != "restricted" || status.IsMember)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.access[member] = access{allowed, time.Now()}
	return allowed, nil
}

// Forget deletes what is stored of a group.
func (g *Groups) Forget(ctx context.Context, ref string) error {
	return g.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("chat_id = ?", chatID(ref)).Delete(&GroupImage{}).Error; err != nil {
			return err
		}
		return tx.Where("chat_id = ?", chatID(ref)).Delete(&GroupMember{}).Error
	})
}

func (g *Groups) addMember(ctx context.Context, member GroupMember) error {
	g.mu.Lock()
	delete(g.access, member) // The user may have come back.
	g.mu.Unlock()
	return g.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&member).Error
}

func (g *Groups) addImage(ctx context.Context, image GroupImage) error {
	return g.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "chat_id"}, {Name: "message_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"file_id", "caption", "width", "height"}),
	}).Create(&image).Error
}

// editImage does nothing if the image is not known.
func (g *Groups) editImage(ctx context.Context, image GroupImage) error {
	return g.db.WithContext(ctx).Model(&GroupImage{}).
		Where("chat_id = ? AND message_id = ?", image.ChatID, image.MessageID).
		Select("FileID", "Caption", "Width", "Height").Updates(image).Error
}

// move follows a group that became a supergroup, which counts its messages from
// 1 again. Old messages get negative IDs, so that new ones do not replace them.
func (g *Groups) move(ctx context.Context, from, to int64) error {
	return g.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&GroupImage{}).Where("chat_id = ?", from).
			Updates(map[string]any{"chat_id": to, "message_id": gorm.Expr("-message_id")}).Error; err != nil {
			return err
		}
		return tx.Model(&GroupMember{}).Where("chat_id = ?", from).Update("chat_id", to).Error
	})
}

func (g *Groups) bot(ctx context.Context) (*botInfo, error) {
	g.mu.Lock()
	info := g.info
	g.mu.Unlock()
	if info != nil {
		return info, nil
	}
	info = &botInfo{}
	if err := g.api.call(ctx, "getMe", struct{}{}, info); err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	g.mu.Lock()
	g.info = info
	g.mu.Unlock()
	return info, nil
}
