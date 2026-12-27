package profile

import (
	"context"
	stderrors "errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"server/internal/discover"
	"server/internal/discover/telegram"
	"server/internal/errors"

	"github.com/gotd/td/telegram/query/dialogs"
	"github.com/gotd/td/tg"
)

const (
	DirectKind  = "telegram_dm"
	GroupKind   = "telegram_my_group"
	ChannelKind = "telegram_my_channel"

	maxChats = 1000
)

// chatType tells how Telegram addresses a chat.
type chatType string

const (
	person     chatType = "u"
	basicGroup chatType = "g"
	supergroup chatType = "s"
	broadcast  chatType = "c"
)

var kinds = map[chatType]string{person: DirectKind, basicGroup: GroupKind, supergroup: GroupKind, broadcast: ChannelKind}

// chatRef names a chat as one account sees it. It has the user and the account,
// because sources with the same ref are shared, and these must not be.
type chatRef struct {
	userID     uint
	telegramID int64
	chatType   chatType
	id         int64
	accessHash int64 // Only works for this account.
}

func (r chatRef) String() string {
	return fmt.Sprintf("%d.%d.%s.%d.%d", r.userID, r.telegramID, r.chatType, r.id, r.accessHash)
}

func parseRef(ref string) (chatRef, error) {
	invalid := errors.WrapBadRequest(stderrors.New("choose a chat of your Telegram account"))
	parts := strings.Split(ref, ".")
	if len(parts) != 5 || kinds[chatType(parts[2])] == "" {
		return chatRef{}, invalid
	}
	userID, err := strconv.ParseUint(parts[0], 10, strconv.IntSize)
	parsed := chatRef{userID: uint(userID), chatType: chatType(parts[2])}
	for i, target := range map[int]*int64{1: &parsed.telegramID, 3: &parsed.id, 4: &parsed.accessHash} {
		value, parseErr := strconv.ParseInt(parts[i], 10, 64)
		if parseErr != nil {
			err = parseErr
		}
		*target = value
	}
	// The same chat must not have two spellings.
	if err != nil || parsed.String() != ref {
		return chatRef{}, invalid
	}
	return parsed, nil
}

func (r chatRef) isChannel() bool { return r.chatType == supergroup || r.chatType == broadcast }

// key is the same for every account, unlike the ref.
func (r chatRef) key() string {
	switch r.chatType {
	case person:
		return telegram.UserKey(r.id)
	case basicGroup:
		return telegram.GroupKey(r.id)
	default:
		return telegram.ChannelKey(r.id)
	}
}

func (r chatRef) peer() tg.InputPeerClass {
	switch r.chatType {
	case person:
		return &tg.InputPeerUser{UserID: r.id, AccessHash: r.accessHash}
	case basicGroup:
		return &tg.InputPeerChat{ChatID: r.id}
	default:
		return &tg.InputPeerChannel{ChannelID: r.id, AccessHash: r.accessHash}
	}
}

func (r chatRef) channel() *tg.InputChannel {
	return &tg.InputChannel{ChannelID: r.id, AccessHash: r.accessHash}
}

// has tells whether a message is from this chat. IDs of messages outside of
// channels are unique in the account, so they could be from another chat.
func (r chatRef) has(message *tg.Message) bool {
	switch peer := message.PeerID.(type) {
	case *tg.PeerUser:
		return r.chatType == person && peer.UserID == r.id
	case *tg.PeerChat:
		return r.chatType == basicGroup && peer.ChatID == r.id
	case *tg.PeerChannel:
		return r.isChannel() && peer.ChannelID == r.id
	}
	return false
}

// Chat is something that can be added to a feed.
type Chat struct {
	Kind  string
	Ref   string
	Key   string // As in discover.Source.
	Title string
}

// Chats lists the chats of a kind, those with new messages first.
func (p *Profiles) Chats(ctx context.Context, userID uint, kind string) ([]Chat, error) {
	account, err := p.account(ctx, userID)
	if err != nil {
		return nil, err
	}
	account.mu.Lock()
	all, fresh := account.chats, time.Since(account.chatsAt) < chatsAge
	account.mu.Unlock()
	if !fresh {
		ctx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		if all, err = account.loadChats(ctx); err != nil {
			return nil, translate(err)
		}
		account.mu.Lock()
		account.chats, account.chatsAt = all, time.Now()
		account.mu.Unlock()
	}
	chats := []Chat{}
	for _, chat := range all {
		if chat.Kind == kind {
			chats = append(chats, chat)
		}
	}
	return chats, nil
}

func (a *account) loadChats(ctx context.Context) ([]Chat, error) {
	var chats []Chat
	seen := map[string]bool{}
	for _, folder := range []int{0, 1} { // The normal list and the archive.
		list := dialogs.NewQueryBuilder(a.api).GetDialogs().FolderID(folder).BatchSize(100).Iter()
		for len(chats) < maxChats && list.Next(ctx) {
			chat, ok := a.chat(list.Value())
			if ok && !seen[chat.Ref] {
				seen[chat.Ref] = true
				chats = append(chats, chat)
			}
		}
		if err := list.Err(); err != nil {
			return nil, err
		}
	}
	return chats, nil
}

func (a *account) chat(dialog dialogs.Elem) (Chat, bool) {
	ref := chatRef{userID: a.profile.UserID, telegramID: a.profile.TelegramID}
	var title string
	switch peer := dialog.Peer.(type) {
	case *tg.InputPeerSelf:
		return a.savedMessages(dialog.Entities.Users()[a.profile.TelegramID])
	case *tg.InputPeerUser:
		user := dialog.Entities.Users()[peer.UserID]
		if user == nil || user.Deleted {
			return Chat{}, false
		}
		if user.Self {
			return a.savedMessages(user)
		}
		ref.chatType, ref.id, ref.accessHash, title = person, peer.UserID, peer.AccessHash, userTitle(user)
	case *tg.InputPeerChat:
		chat := dialog.Entities.Chats()[peer.ChatID]
		if chat == nil || chat.Deactivated { // It became a supergroup.
			return Chat{}, false
		}
		ref.chatType, ref.id, title = basicGroup, peer.ChatID, chat.Title
	case *tg.InputPeerChannel:
		channel := dialog.Entities.Channels()[peer.ChannelID]
		if channel == nil {
			return Chat{}, false
		}
		ref.chatType, ref.id, ref.accessHash, title = supergroup, peer.ChannelID, peer.AccessHash, channel.Title
		if channel.Broadcast {
			ref.chatType = broadcast
		}
	default:
		return Chat{}, false
	}
	return Chat{Kind: kinds[ref.chatType], Ref: ref.String(), Key: ref.key(), Title: title}, true
}

const savedMessagesTitle = "Saved Messages"

func (a *account) savedMessages(self *tg.User) (Chat, bool) {
	if self == nil {
		return Chat{}, false
	}
	ref := chatRef{a.profile.UserID, a.profile.TelegramID, person, self.ID, self.AccessHash}
	return Chat{Kind: DirectKind, Ref: ref.String(), Key: ref.key(), Title: savedMessagesTitle}, true
}

// Provider shows one kind of chats of the accounts.
type Provider struct {
	profiles *Profiles
	kind     string
}

var (
	_ discover.Private  = (*Provider)(nil)
	_ discover.Personal = (*Provider)(nil)
	_ discover.Streamer = (*Provider)(nil)
)

func (p *Profiles) Providers() []discover.Provider {
	return []discover.Provider{&Provider{p, DirectKind}, &Provider{p, GroupKind}, &Provider{p, ChannelKind}}
}

func (p *Provider) Kind() string { return p.kind }

func (p *Provider) ParseRef(input string) (string, error) {
	ref, err := parseRef(input)
	if err != nil {
		return "", err
	}
	if kinds[ref.chatType] != p.kind {
		return "", errors.WrapBadRequest(stderrors.New("this chat is of another kind"))
	}
	return input, nil
}

// Key only needs the ref.
func (*Provider) Key(_ context.Context, ref string) (string, error) {
	chat, err := parseRef(ref)
	if err != nil {
		return "", err
	}
	return chat.key(), nil
}

// Offered tells whether the user connected an account.
func (p *Provider) Offered(ctx context.Context, userID uint) (bool, error) {
	profile, err := p.profiles.Get(ctx, userID)
	return profile != nil, err
}

// Allowed lets only the owner of the account see its chats, and only while that
// same account is connected.
func (p *Provider) Allowed(ctx context.Context, ref string, userID uint) (bool, error) {
	chat, err := parseRef(ref)
	if err != nil || chat.userID != userID {
		return false, nil
	}
	profile, err := p.profiles.Get(ctx, userID)
	return profile != nil && profile.TelegramID == chat.telegramID, err
}

// Forget has nothing to do: chats are read live.
func (*Provider) Forget(context.Context, string) error { return nil }

func (p *Provider) open(ctx context.Context, ref string) (*account, chatRef, error) {
	chat, err := parseRef(ref)
	if err != nil {
		return nil, chat, err
	}
	account, err := p.profiles.account(ctx, chat.userID)
	if err != nil {
		return nil, chat, err
	}
	if account.profile.TelegramID != chat.telegramID {
		return nil, chat, fmt.Errorf("%w: another Telegram account is connected", errors.ErrPermissionDenied)
	}
	return account, chat, nil
}

func (p *Provider) Describe(ctx context.Context, ref string) (*discover.Info, error) {
	account, chat, err := p.open(ctx, ref)
	if err != nil {
		return nil, err
	}
	title, photoID, err := account.describe(ctx, chat)
	if err != nil {
		return nil, translate(err)
	}
	info := &discover.Info{Title: title}
	if photoID != 0 {
		info.Icon = &discover.Item{MediaURL: fmt.Sprintf("%s/icon/%d", ref, photoID)}
		account.setFile(info.Icon.MediaURL, file{full: &tg.InputPeerPhotoFileLocation{Peer: chat.peer(), PhotoID: photoID}})
	}
	return info, nil
}

func (a *account) describe(ctx context.Context, chat chatRef) (title string, photoID int64, err error) {
	if chat.chatType == person {
		users, err := a.api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUser{UserID: chat.id, AccessHash: chat.accessHash}})
		if err != nil {
			return "", 0, err
		}
		for _, found := range users {
			if user, ok := found.(*tg.User); ok && user.ID == chat.id {
				if photo, ok := user.Photo.(*tg.UserProfilePhoto); ok {
					photoID = photo.PhotoID
				}
				if user.Self {
					return savedMessagesTitle, photoID, nil
				}
				return userTitle(user), photoID, nil
			}
		}
		return "", 0, errors.ErrNotFound
	}

	var result tg.MessagesChatsClass
	if chat.isChannel() {
		result, err = a.api.ChannelsGetChannels(ctx, []tg.InputChannelClass{chat.channel()})
	} else {
		result, err = a.api.MessagesGetChats(ctx, []int64{chat.id})
	}
	if err != nil {
		return "", 0, err
	}
	for _, found := range result.GetChats() {
		var photo tg.ChatPhotoClass
		switch found := found.(type) {
		case *tg.Chat:
			title, photo = found.Title, found.Photo
		case *tg.Channel:
			title, photo = found.Title, found.Photo
		default: // The account was removed from it.
			continue
		}
		if found.GetID() == chat.id {
			if photo, ok := photo.(*tg.ChatPhoto); ok {
				photoID = photo.PhotoID
			}
			return title, photoID, nil
		}
	}
	return "", 0, errors.ErrNotFound
}

// sortItems puts messages of the same second, such as an album, in the order
// they were sent, and all others newest first.
func sortItems(items []discover.Item) {
	slices.SortStableFunc(items, func(a, b discover.Item) int {
		if order := b.PostedAt.Compare(a.PostedAt); order != 0 {
			return order
		}
		return messageID(a.ID) - messageID(b.ID)
	})
}
