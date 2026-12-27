package telegram

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"server/internal/discover"
	"server/internal/errors"
)

// linkAge is how long a link to connect a group works. Others in the group can
// see its code, but could only add more groups to the sources of the user.
const linkAge = 15 * time.Minute

// imageTypes are the files that browsers can show.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// Bot fills Groups with what the Telegram bot receives. The tgbot service
// passes that on, because only one program can ask Telegram for it.
type Bot struct {
	groups  *Groups
	sources *discover.Service
}

func NewBot(groups *Groups, sources *discover.Service) *Bot {
	return &Bot{groups, sources}
}

func (b *Bot) sign(purpose string, data []byte) []byte {
	mac := hmac.New(sha256.New, []byte(b.groups.api.token))
	mac.Write([]byte(purpose))
	mac.Write(data)
	return mac.Sum(nil)
}

// Authentic checks the secret of the tgbot service, which computes the same.
func (b *Bot) Authentic(secret string) bool {
	expected := hex.EncodeToString(b.sign("kartonko-updates", nil))
	return subtle.ConstantTimeCompare([]byte(secret), []byte(expected)) == 1
}

type Link struct {
	URL string
	// NeedsAdmin tells that the bot only sees messages as an admin.
	NeedsAdmin bool
}

// Link returns an address that adds the bot to a group and connects the group
// to the user.
func (b *Bot) Link(ctx context.Context, userID uint) (*Link, error) {
	info, err := b.groups.bot(ctx)
	if err != nil {
		return nil, err
	}
	code := b.code(userID, time.Now().Add(linkAge))
	return &Link{URL: fmt.Sprintf("https://t.me/%s?startgroup=%s", info.Username, code), NeedsAdmin: !info.ReadsAll}, nil
}

func (b *Bot) code(userID uint, expires time.Time) string {
	data := binary.BigEndian.AppendUint64(nil, uint64(userID))
	data = binary.BigEndian.AppendUint64(data, uint64(expires.Unix()))
	return base64.RawURLEncoding.EncodeToString(append(data, b.sign("kartonko-group", data)[:16]...))
}

func (b *Bot) userOf(code string) (uint, bool) {
	data, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil || len(data) != 32 || !hmac.Equal(data[16:], b.sign("kartonko-group", data[:16])[:16]) {
		return 0, false
	}
	expires := time.Unix(int64(binary.BigEndian.Uint64(data[8:])), 0)
	return uint(binary.BigEndian.Uint64(data)), time.Now().Before(expires)
}

// Update has the parts of https://core.telegram.org/bots/api#update that are
// used here.
type Update struct {
	Message       *Message `json:"message"`
	EditedMessage *Message `json:"edited_message"`
	MyChatMember  *struct {
		Chat Chat `json:"chat"`
		New  struct {
			Status string `json:"status"`
		} `json:"new_chat_member"`
	} `json:"my_chat_member"`
}

type Chat struct {
	ID       int64  `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Username string `json:"username"`
}

func (c Chat) isGroup() bool { return c.Type == "group" || c.Type == "supergroup" }
func (c Chat) ref() string   { return fmt.Sprint(c.ID) }

type photo struct {
	FileID string `json:"file_id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Message struct {
	ID   int64 `json:"message_id"`
	Date int64 `json:"date"`
	Chat Chat  `json:"chat"`
	From *struct {
		ID int64 `json:"id"`
	} `json:"from"`
	SenderChat *Chat   `json:"sender_chat"`
	Text       string  `json:"text"`
	Caption    string  `json:"caption"`
	Photo      []photo `json:"photo"`
	Document   *struct {
		FileID    string `json:"file_id"`
		MIMEType  string `json:"mime_type"`
		Size      int64  `json:"file_size"`
		Thumbnail *photo `json:"thumbnail"`
	} `json:"document"`
	NewTitle   string `json:"new_chat_title"`
	MigratedTo int64  `json:"migrate_to_chat_id"`
}

// Handle processes one update. The same one may come again after an error. The
// reply, if any, is meant for the group.
func (b *Bot) Handle(ctx context.Context, update Update) (reply string, err error) {
	switch {
	case update.MyChatMember != nil:
		member := update.MyChatMember
		if member.Chat.isGroup() && (member.New.Status == "left" || member.New.Status == "kicked") {
			return "", b.sources.Disconnect(ctx, GroupKind, member.Chat.ref())
		}
	case update.EditedMessage != nil:
		if image, ok := update.EditedMessage.image(); ok {
			return "", b.groups.editImage(ctx, image)
		}
	case update.Message != nil && update.Message.Chat.isGroup():
		return b.message(ctx, update.Message)
	}
	return "", nil
}

func (b *Bot) message(ctx context.Context, message *Message) (reply string, err error) {
	ref := message.Chat.ref()
	if command, code, ok := strings.Cut(message.Text, " "); ok && (command == "/start" || strings.HasPrefix(command, "/start@")) {
		return b.connect(ctx, message, strings.TrimSpace(code))
	}
	if message.MigratedTo != 0 {
		if err := b.groups.move(ctx, message.Chat.ID, message.MigratedTo); err != nil {
			return "", err
		}
		return "", b.sources.Move(ctx, GroupKind, ref, fmt.Sprint(message.MigratedTo))
	}
	if message.NewTitle != "" {
		return "", b.sources.Rename(ctx, GroupKind, ref, message.NewTitle)
	}
	image, ok := message.image()
	if !ok {
		return "", nil
	}
	// Nothing is stored of groups that nobody connected.
	followed, err := b.sources.Followed(ctx, GroupKind, ref)
	if err != nil || !followed {
		return "", err
	}
	return "", b.groups.addImage(ctx, image)
}

func (b *Bot) connect(ctx context.Context, message *Message, code string) (reply string, err error) {
	userID, ok := b.userOf(code)
	if !ok {
		return "This link has expired. Create a new one on the Discover page.", nil
	}
	member := GroupMember{ChatID: message.Chat.ID, UserID: userID}
	// Anonymous admins send messages in the name of the group.
	if message.From != nil && message.SenderChat == nil {
		member.TelegramID = message.From.ID
	}
	if err := b.groups.addMember(ctx, member); err != nil {
		return "", err
	}
	source, err := b.sources.Connect(ctx, userID, GroupKind, message.Chat.ref(), message.Chat.Title)
	if stderrors.Is(err, errors.ErrBadRequest) {
		return "Could not connect this group: " + err.Error(), nil
	}
	if err != nil {
		return "", err
	}
	if source.Provider != GroupKind {
		// The bot has nothing to do, unless somebody else connected the group.
		if followed, err := b.sources.Followed(ctx, GroupKind, message.Chat.ref()); err != nil {
			return "", err
		} else if !followed {
			if err := b.groups.Forget(ctx, message.Chat.ref()); err != nil {
				return "", err
			}
		}
		return "This group is already in the feed of the person who sent the link, through their Telegram account.", nil
	}
	return "Connected. New images in this group now show up on the Discover page of the person who sent the link. Remove the bot to stop this.", nil
}

func (m *Message) image() (GroupImage, bool) {
	image := GroupImage{
		ChatID:    m.Chat.ID,
		MessageID: m.ID,
		Caption:   m.Caption,
		PostedAt:  time.Unix(m.Date, 0).UTC(),
		Width:     photoSize,
		Height:    photoSize,
	}
	switch id := strings.TrimPrefix(m.Chat.ref(), "-100"); {
	case m.Chat.Username != "":
		image.URL = fmt.Sprintf("https://t.me/%s/%d", m.Chat.Username, m.ID)
	case m.Chat.Type == "supergroup": // Messages of other groups have no address.
		image.URL = fmt.Sprintf("https://t.me/c/%s/%d", id, m.ID)
	}

	var shown *photo
	switch {
	case len(m.Photo) > 0:
		shown = &m.Photo[0]
		for i := range m.Photo {
			if m.Photo[i].Width*m.Photo[i].Height > shown.Width*shown.Height {
				shown = &m.Photo[i]
			}
		}
		image.FileID = shown.FileID
	case m.Document != nil && imageTypes[m.Document.MIMEType] && m.Document.Size <= maxImageSize:
		// Telegram only has the size of the thumbnail, in the same proportions.
		image.FileID, shown = m.Document.FileID, m.Document.Thumbnail
	default:
		return image, false
	}
	if shown != nil && shown.Width > 0 && shown.Height > 0 {
		image.Width, image.Height = shown.Width, shown.Height
	}
	return image, true
}
