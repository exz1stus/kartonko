package profile_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"server/internal/database"
	"server/internal/discover"
	"server/internal/discover/telegram"
	"server/internal/discover/telegram/profile"
	"server/internal/errors"
	"server/internal/user"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var key = strings.Repeat("ab", 32)

const (
	telegramID = 555
	alice      = 1
	bob        = 2
)

// server answers like Telegram for one account.
type server struct {
	mu       sync.Mutex
	photos   []tg.MessageClass // Newest first.
	files    []tg.MessageClass
	searches int
	err      error    // Of the next searches.
	expired  bool     // The file references until the message is read again.
	refused  bool     // The session.
	sizes    []string // Of the files that were downloaded.
	content  []byte
}

func (s *server) Invoke(_ context.Context, input bin.Encoder, output bin.Decoder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refused {
		return tgerr.New(401, "AUTH_KEY_UNREGISTERED")
	}
	channels := []tg.ChatClass{
		&tg.Channel{ID: 10, Title: "Private channel", Broadcast: true, AccessHash: -7, Photo: &tg.ChatPhoto{PhotoID: 3}},
		&tg.Channel{ID: 11, Title: "Supergroup", Megagroup: true, AccessHash: 8, Photo: &tg.ChatPhotoEmpty{}},
	}
	switch input := input.(type) {
	case *tg.MessagesSearchRequest:
		s.searches++
		if s.err != nil {
			return s.err
		}
		all := s.photos
		if _, ok := input.Filter.(*tg.InputMessagesFilterDocument); ok {
			all = s.files
		}
		start := 0
		for input.OffsetID != 0 && start < len(all) && all[start].GetID() >= input.OffsetID {
			start++
		}
		end := min(start+input.Limit, len(all))
		output.(*tg.MessagesMessagesBox).Messages = &tg.MessagesChannelMessages{Messages: all[start:end], Count: len(all), OffsetIDOffset: start}
	case *tg.ChannelsGetMessagesRequest:
		id := input.ID[0].(*tg.InputMessageID).ID
		result := &tg.MessagesChannelMessages{}
		for _, message := range append(append([]tg.MessageClass{}, s.photos...), s.files...) {
			if message.GetID() == id {
				result.Messages = append(result.Messages, message)
				s.expired = false
			}
		}
		output.(*tg.MessagesMessagesBox).Messages = result
	case *tg.ChannelsGetChannelsRequest:
		output.(*tg.MessagesChatsBox).Chats = &tg.MessagesChats{Chats: channels}
	case *tg.UploadGetFileRequest:
		if s.expired {
			return tgerr.New(400, "FILE_REFERENCE_EXPIRED")
		}
		if input.Offset == 0 {
			switch location := input.Location.(type) {
			case *tg.InputPhotoFileLocation:
				s.sizes = append(s.sizes, location.ThumbSize)
			case *tg.InputDocumentFileLocation:
				s.sizes = append(s.sizes, location.ThumbSize)
			}
		} else if s.err != nil {
			return s.err
		}
		start := min(int(input.Offset), len(s.content))
		end := min(start+input.Limit, len(s.content))
		output.(*tg.UploadFileBox).File = &tg.UploadFile{Type: &tg.StorageFileJpeg{}, Bytes: s.content[start:end]}
	case *tg.MessagesGetDialogsRequest:
		result := &tg.MessagesDialogs{}
		if input.FolderID == 0 {
			result.Chats = append(channels, &tg.Chat{ID: 12, Title: "Old group", Photo: &tg.ChatPhotoEmpty{}})
			result.Users = []tg.UserClass{
				&tg.User{ID: 13, FirstName: "Carol", AccessHash: 9},
				&tg.User{ID: telegramID, Self: true, FirstName: "Alice", AccessHash: 4},
				&tg.User{ID: 14, Deleted: true, AccessHash: 5},
			}
			for i, peer := range []tg.PeerClass{&tg.PeerChannel{ChannelID: 10}, &tg.PeerChannel{ChannelID: 11}, &tg.PeerChat{ChatID: 12},
				&tg.PeerUser{UserID: 13}, &tg.PeerUser{UserID: telegramID}, &tg.PeerUser{UserID: 14}} {
				result.Dialogs = append(result.Dialogs, &tg.Dialog{Peer: peer, TopMessage: i + 1})
				result.Messages = append(result.Messages, &tg.Message{ID: i + 1, PeerID: peer, Date: 100 - i})
			}
		}
		output.(*tg.MessagesDialogsBox).Dialogs = result
	case *tg.AuthLogOutRequest:
		*output.(*tg.AuthLoggedOut) = tg.AuthLoggedOut{}
	default:
		return fmt.Errorf("unexpected request %T", input)
	}
	return nil
}

func photo(id, date int) *tg.Message {
	message := &tg.Message{ID: id, Date: date, PeerID: &tg.PeerChannel{ChannelID: 10}, Message: fmt.Sprint("caption ", id)}
	message.SetMedia(&tg.MessageMediaPhoto{Photo: &tg.Photo{ID: int64(id) * 100, FileReference: []byte{1}, Sizes: []tg.PhotoSizeClass{
		&tg.PhotoStrippedSize{Type: "i"}, &tg.PhotoSize{Type: "m", W: 320, H: 240}, &tg.PhotoSizeProgressive{Type: "y", W: 1280, H: 960},
	}}})
	return message
}

func file(id, date int, mimeType string, attributes ...tg.DocumentAttributeClass) *tg.Message {
	message := &tg.Message{ID: id, Date: date, PeerID: &tg.PeerChannel{ChannelID: 10}}
	message.SetMedia(&tg.MessageMediaDocument{Document: &tg.Document{ID: int64(id) * 100, MimeType: mimeType, Size: 5, Attributes: attributes}})
	return message
}

type fixture struct {
	*testing.T
	db       *gorm.DB
	server   *server
	telegram *profile.FakeTelegram
	profiles *profile.Profiles
	service  *discover.Service
}

func setup(t *testing.T) *fixture {
	f := &fixture{T: t, db: database.SetupTestSqliteDB(t), server: &server{content: []byte("image")}}
	sqlDB, err := f.db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1) // Every connection has its own memory database.
	f.telegram = &profile.FakeTelegram{Invoker: f.server}
	f.telegram.Login = func(context.Context, func(string), func(context.Context, bool) (string, error)) (*tg.User, error) {
		return &tg.User{ID: telegramID, FirstName: "Alice", LastName: "A", Username: "alice"}, nil
	}
	f.profiles, err = profile.NewTestProfiles(f.db, f.telegram, key)
	require.NoError(t, err)
	f.service = discover.NewService(f.db, nil, nil, nil, nil, f.profiles.Providers()...)
	for _, name := range []string{"alice", "bob"} {
		require.NoError(t, f.db.Create(&user.User{Username: name}).Error)
	}
	return f
}

func (f *fixture) connected(userID uint) bool {
	found, err := f.profiles.Get(f.Context(), userID)
	require.NoError(f, err)
	return found != nil
}

func (f *fixture) connect() {
	f.Helper()
	require.NoError(f, f.profiles.StartLogin(f.Context(), alice))
	require.Eventually(f, func() bool { return f.connected(alice) }, time.Second, time.Millisecond)
}

func (f *fixture) waitFor(status profile.LoginStatus) *profile.Login {
	f.Helper()
	var login *profile.Login
	require.Eventually(f, func() bool {
		login = f.profiles.Login(alice)
		return login != nil && login.Status == status
	}, time.Second, time.Millisecond)
	return login
}

func (f *fixture) channel() string {
	f.Helper()
	chats, err := f.profiles.Chats(f.Context(), alice, profile.ChannelKind)
	require.NoError(f, err)
	require.Len(f, chats, 1)
	return chats[0].Ref
}

func (f *fixture) follow() *discover.Source {
	f.Helper()
	source, err := f.service.Follow(f.Context(), alice, profile.ChannelKind, f.channel())
	require.NoError(f, err)
	return source
}

func ids(page *discover.Page) (ids []string) {
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	return ids
}

func TestLoginWithPassword(t *testing.T) {
	f := setup(t)
	scanned := make(chan struct{})
	f.telegram.Login = func(ctx context.Context, show func(string), password func(context.Context, bool) (string, error)) (*tg.User, error) {
		show("tg://login?token=a")
		<-scanned
		for wrong := false; ; wrong = true {
			entered, err := password(ctx, wrong)
			if err != nil {
				return nil, err
			}
			if entered == "right" {
				return &tg.User{ID: telegramID, FirstName: "Alice"}, nil
			}
		}
	}
	require.Nil(t, f.profiles.Login(alice)) // Nothing starts by itself.
	require.NoError(t, f.profiles.StartLogin(t.Context(), alice))
	require.Equal(t, "tg://login?token=a", f.waitFor(profile.LoginQR).URL)
	require.Nil(t, f.profiles.Login(bob))
	require.ErrorIs(t, f.profiles.EnterPassword(t.Context(), alice, "right"), errors.ErrBadRequest)

	close(scanned)
	require.Empty(t, f.waitFor(profile.LoginPassword).URL)
	require.NoError(t, f.profiles.EnterPassword(t.Context(), alice, "wrong"))
	require.Eventually(t, func() bool { return f.waitFor(profile.LoginPassword).WrongPassword }, time.Second, time.Millisecond)
	require.NoError(t, f.profiles.EnterPassword(t.Context(), alice, "right"))
	require.Eventually(t, func() bool { return f.connected(alice) }, time.Second, time.Millisecond)
	require.Nil(t, f.profiles.Login(alice))
	require.ErrorIs(t, f.profiles.StartLogin(t.Context(), alice), errors.ErrBadRequest)
}

func TestLoginCanBeCanceledAndFail(t *testing.T) {
	f := setup(t)
	stopped := make(chan struct{})
	f.telegram.Login = func(ctx context.Context, show func(string), _ func(context.Context, bool) (string, error)) (*tg.User, error) {
		show("code")
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}
	require.NoError(t, f.profiles.StartLogin(t.Context(), alice))
	f.waitFor(profile.LoginQR)
	f.profiles.CancelLogin(alice)
	<-stopped
	require.Nil(t, f.profiles.Login(alice))

	f.telegram.Login = func(context.Context, func(string), func(context.Context, bool) (string, error)) (*tg.User, error) {
		return nil, tgerr.New(420, "FLOOD_WAIT_60")
	}
	require.NoError(t, f.profiles.StartLogin(t.Context(), alice))
	require.Contains(t, f.waitFor(profile.LoginFailed).Error, "1m0s")
	require.False(t, f.connected(alice))
}

func TestSessionIsEncrypted(t *testing.T) {
	f := setup(t)
	f.connect()
	stored, err := f.profiles.Get(t.Context(), alice)
	require.NoError(t, err)
	require.NotContains(t, string(stored.Session), "secret")
	f.channel()
	require.Equal(t, []string{"secret session"}, f.telegram.Sessions)

	// The session of one user is useless in the row of another.
	require.NoError(t, f.db.Omit("User").Create(&profile.Profile{UserID: bob, TelegramID: telegramID, Session: stored.Session, CreatedAt: time.Now()}).Error)
	_, err = f.profiles.Chats(t.Context(), bob, profile.ChannelKind)
	require.ErrorIs(t, err, errors.ErrUnavailable)

	for _, bad := range []string{"", "abc", strings.Repeat("zz", 32)} {
		_, err := profile.NewTestProfiles(f.db, f.telegram, bad)
		require.Error(t, err)
	}
}

func TestProvidersAppearWithTheProfile(t *testing.T) {
	f := setup(t)
	providers := func(userID uint) []string {
		kinds, err := f.service.Providers(t.Context(), userID)
		require.NoError(t, err)
		return kinds
	}
	require.Empty(t, providers(alice))
	f.connect()
	require.Equal(t, []string{profile.DirectKind, profile.ChannelKind, profile.GroupKind}, providers(alice))
	require.Empty(t, providers(bob))

	titles := map[string][]string{}
	for _, kind := range providers(alice) {
		chats, err := f.profiles.Chats(t.Context(), alice, kind)
		require.NoError(t, err)
		for _, chat := range chats {
			titles[kind] = append(titles[kind], chat.Title)
		}
	}
	require.Equal(t, map[string][]string{
		profile.DirectKind:  {"Carol", "Saved Messages"},
		profile.GroupKind:   {"Supergroup", "Old group"},
		profile.ChannelKind: {"Private channel"},
	}, titles)
}

func TestChatsBelongToOneUser(t *testing.T) {
	f := setup(t)
	f.connect()
	source := f.follow()
	require.Equal(t, "Private channel", source.Title)
	ref := source.Ref

	_, err := f.service.Follow(t.Context(), bob, profile.ChannelKind, ref)
	require.ErrorIs(t, err, errors.ErrPermissionDenied)
	for kind, input := range map[string]string{profile.DirectKind: ref, profile.ChannelKind: "@channel", profile.GroupKind: "1.555.s.011.8"} {
		_, err := f.service.Follow(t.Context(), alice, kind, input)
		require.ErrorIs(t, err, errors.ErrBadRequest, input)
	}

	require.NoError(t, f.profiles.Disconnect(t.Context(), alice))
	require.False(t, f.connected(alice))
	_, err = f.service.Page(t.Context(), alice, source.ID, "")
	require.ErrorIs(t, err, errors.ErrPermissionDenied)
	sources, err := f.service.Sources(t.Context(), alice)
	require.NoError(t, err)
	require.Empty(t, sources)
}

func TestAnotherAccountDoesNotGetTheChats(t *testing.T) {
	f := setup(t)
	f.connect()
	source := f.follow()
	require.NoError(t, f.profiles.Disconnect(t.Context(), alice))
	f.telegram.Login = func(context.Context, func(string), func(context.Context, bool) (string, error)) (*tg.User, error) {
		return &tg.User{ID: 556, FirstName: "Other"}, nil
	}
	f.connect()
	_, err := f.service.Page(t.Context(), alice, source.ID, "")
	require.ErrorIs(t, err, errors.ErrPermissionDenied)
}

func TestEndedSessionIsForgotten(t *testing.T) {
	f := setup(t)
	f.connect()
	ref := f.channel()
	f.server.mu.Lock()
	f.server.refused = true
	f.server.mu.Unlock()
	_, err := f.profiles.Providers()[2].Fetch(t.Context(), ref, "")
	require.ErrorIs(t, err, errors.ErrUnavailable)
	require.Eventually(t, func() bool { return !f.connected(alice) }, time.Second, time.Millisecond)
}

func TestImages(t *testing.T) {
	f := setup(t)
	disappearing := photo(6, 600)
	disappearing.Media.(*tg.MessageMediaPhoto).SetTTLSeconds(10)
	f.server.photos = []tg.MessageClass{disappearing, photo(5, 500), photo(3, 300), photo(2, 300)}
	f.server.files = []tg.MessageClass{
		file(9, 900, "application/pdf"),
		file(8, 800, "image/webp", &tg.DocumentAttributeSticker{Stickerset: &tg.InputStickerSetEmpty{}}),
		file(4, 400, "image/png", &tg.DocumentAttributeImageSize{W: 50, H: 60}),
	}
	f.connect()
	provider := f.profiles.Providers()[2]
	ref := f.channel()
	page, err := provider.Fetch(t.Context(), ref, "")
	require.NoError(t, err)
	require.Equal(t, []string{"5", "4", "2", "3"}, ids(page)) // The album in its order.
	require.Empty(t, page.Before)
	require.True(t, page.Since.IsZero())
	require.Equal(t, int64(900), page.Until.Unix())
	require.Equal(t, 1280, page.Items[0].Width)
	require.Equal(t, 60, page.Items[1].Height)
	require.Equal(t, "https://t.me/c/10/5", page.Items[0].URL)
	require.Equal(t, "caption 5", page.Items[0].Caption)

	data, err := provider.Download(t.Context(), &page.Items[0])
	require.NoError(t, err)
	require.Equal(t, "image", string(data))
	f.server.expired = true
	_, err = provider.Download(t.Context(), &page.Items[0])
	require.NoError(t, err)

	item, err := provider.Find(t.Context(), ref, "5")
	require.NoError(t, err)
	require.Equal(t, page.Items[0], *item)
	for _, id := range []string{"1", "6", "9", "x", "-5"} {
		_, err = provider.Find(t.Context(), ref, id)
		require.ErrorIs(t, err, errors.ErrNotFound, id)
	}
	info, err := provider.Describe(t.Context(), ref)
	require.NoError(t, err)
	_, err = provider.Download(t.Context(), info.Icon)
	require.NoError(t, err)
}

func TestFullHistoryInPages(t *testing.T) {
	f := setup(t)
	// Albums of 3 photos, and a file after every fourth album.
	id := 0
	want := map[string]bool{}
	for album := 1; album <= 60; album++ {
		for range 3 {
			id++
			f.server.photos = append([]tg.MessageClass{photo(id, album*10)}, f.server.photos...)
			want[fmt.Sprint(id)] = true
		}
		if album%4 == 0 {
			id++
			f.server.files = append([]tg.MessageClass{file(id, album*10+5, "image/jpeg")}, f.server.files...)
			want[fmt.Sprint(id)] = true
		}
	}
	f.connect()
	provider, ref := f.profiles.Providers()[2], f.channel()
	got := map[string]bool{}
	before, last := "", time.Unix(1<<40, 0)
	for pages := 0; ; pages++ {
		require.Less(t, pages, 20)
		page, err := provider.Fetch(t.Context(), ref, before)
		require.NoError(t, err)
		for _, item := range page.Items {
			require.False(t, got[item.ID], "twice: %s", item.ID)
			got[item.ID] = true
		}
		// No second is on two pages.
		require.True(t, page.Until.Before(last))
		last = page.Since
		if before = page.Before; before == "" {
			require.Greater(t, pages, 2)
			break
		}
	}
	require.Equal(t, want, got)
	_, err := provider.Fetch(t.Context(), ref, "x")
	require.ErrorIs(t, err, errors.ErrBadRequest)
}

func TestPagesAreKeptUntilSomethingChanges(t *testing.T) {
	f := setup(t)
	f.server.photos = []tg.MessageClass{photo(1, 100)}
	f.connect()
	provider, ref := f.profiles.Providers()[2], f.channel()
	fetch := func() []string {
		page, err := provider.Fetch(t.Context(), ref, "")
		require.NoError(t, err)
		return ids(page)
	}
	fetch()
	searches := f.server.searches
	f.server.photos = append([]tg.MessageClass{photo(2, 200)}, f.server.photos...)
	f.telegram.Update(&tg.UpdateShort{Update: &tg.UpdateNewMessage{Message: photo(2, 200)}}) // Not of this channel.
	f.telegram.Update(&tg.UpdateShort{Update: &tg.UpdateNewChannelMessage{Message: &tg.Message{PeerID: &tg.PeerChannel{ChannelID: 11}}}})
	require.Equal(t, []string{"1"}, fetch())
	require.Equal(t, searches, f.server.searches)

	f.telegram.Update(&tg.UpdateShort{Update: &tg.UpdateNewChannelMessage{Message: photo(2, 200)}})
	require.Equal(t, []string{"2", "1"}, fetch())
	f.server.photos = f.server.photos[1:]
	f.telegram.Update(&tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateDeleteChannelMessages{ChannelID: 10, Messages: []int{2}}}})
	require.Equal(t, []string{"1"}, fetch())
}

func TestWaitsWhenTelegramAsks(t *testing.T) {
	f := setup(t)
	f.connect()
	provider, ref := f.profiles.Providers()[2], f.channel()
	f.server.err = tgerr.New(420, "FLOOD_WAIT_30")
	_, err := provider.Fetch(t.Context(), ref, "")
	require.ErrorIs(t, err, errors.ErrUnavailable)
	searches := f.server.searches
	f.server.err = nil
	_, err = provider.Fetch(t.Context(), ref, "")
	require.ErrorIs(t, err, errors.ErrUnavailable)
	require.Equal(t, searches, f.server.searches)
}

func TestPreviewsAreSmall(t *testing.T) {
	f := setup(t)
	big := photo(3, 300)
	media := big.Media.(*tg.MessageMediaPhoto).Photo.(*tg.Photo)
	media.Sizes = append(media.Sizes, &tg.PhotoSize{Type: "x", W: 800, H: 600})
	document := file(2, 200, "image/png")
	document.Media.(*tg.MessageMediaDocument).Document.(*tg.Document).SetThumbs([]tg.PhotoSizeClass{&tg.PhotoSize{Type: "m", W: 320, H: 240}})
	f.server.photos = []tg.MessageClass{big}
	f.server.files = []tg.MessageClass{document, file(1, 100, "image/png")}
	f.connect()
	provider, ref := f.profiles.Providers()[2].(discover.Streamer), f.channel()
	page, err := provider.Fetch(t.Context(), ref, "")
	require.NoError(t, err)
	for _, preview := range []bool{true, false} {
		for i := range page.Items {
			require.NoError(t, provider.Stream(t.Context(), &page.Items[i], preview, io.Discard))
		}
	}
	require.Equal(t, []string{"x", "m", "", "y", "", ""}, f.server.sizes)
}

func TestFilesAreSentInParts(t *testing.T) {
	f := setup(t)
	f.server.photos = []tg.MessageClass{photo(1, 100)}
	f.server.content = bytes.Repeat([]byte("0123456789"), 60_000)
	f.connect()
	provider, ref := f.profiles.Providers()[2].(discover.Streamer), f.channel()
	page, err := provider.Fetch(t.Context(), ref, "")
	require.NoError(t, err)
	var parts recorder
	require.NoError(t, provider.Stream(t.Context(), &page.Items[0], false, &parts))
	require.Greater(t, parts.writes, 1)
	require.Equal(t, f.server.content, parts.Bytes())

	// After a part was sent, starting again would damage the file.
	f.server.err = tgerr.New(400, "FILE_REFERENCE_EXPIRED")
	parts = recorder{}
	require.Error(t, provider.Stream(t.Context(), &page.Items[0], false, &parts))
	require.Less(t, parts.Len(), len(f.server.content))
	require.Len(t, f.server.sizes, 2)
}

type recorder struct {
	bytes.Buffer
	writes int
}

func (r *recorder) Write(data []byte) (int, error) {
	r.writes++
	return r.Buffer.Write(data)
}

// publicChannels stands for the web preview, where refs are names.
type publicChannels struct {
	discover.Provider
	lookups int
	err     error
}

func (*publicChannels) Kind() string                          { return "telegram_channel" }
func (*publicChannels) ParseRef(input string) (string, error) { return input, nil }
func (p *publicChannels) Key(context.Context, string) (string, error) {
	p.lookups++
	return telegram.ChannelKey(10), p.err
}
func (*publicChannels) Describe(context.Context, string) (*discover.Info, error) {
	return &discover.Info{Title: "Public name"}, nil
}

func TestSameChannelFromTwoProviders(t *testing.T) {
	f := setup(t)
	public := &publicChannels{}
	f.service = discover.NewService(f.db, nil, nil, nil, nil, append(f.profiles.Providers(), public)...)
	f.connect()
	first, err := f.service.Follow(t.Context(), alice, "telegram_channel", "wallpapers")
	require.NoError(t, err)

	chats, err := f.profiles.Chats(t.Context(), alice, profile.ChannelKind)
	require.NoError(t, err)
	added, err := f.service.SourcesByKey(t.Context(), alice)
	require.NoError(t, err)
	require.Equal(t, first.ID, added[chats[0].Key], "the account shows the channel as added")
	require.Equal(t, first.ID, f.follow().ID, "and does not add it again")

	require.NoError(t, f.service.Unfollow(t.Context(), alice, first.ID))
	second := f.follow()
	require.Equal(t, profile.ChannelKind, second.Provider)
	again, err := f.service.Follow(t.Context(), alice, "telegram_channel", "wallpapers")
	require.NoError(t, err)
	require.Equal(t, second.ID, again.ID)
}

func TestDuplicatesFromBeforeThereWereKeys(t *testing.T) {
	f := setup(t)
	public := &publicChannels{err: errors.ErrUnavailable}
	service := func() *discover.Service {
		return discover.NewService(f.db, nil, nil, nil, nil, append(f.profiles.Providers(), public)...)
	}
	f.connect()
	old := []*discover.Source{
		{UserID: alice, Provider: "telegram_channel", Ref: "wallpapers", Title: "Public name"},
		{UserID: alice, Provider: profile.ChannelKind, Ref: f.channel(), Title: "Private channel"},
	}
	for _, source := range old {
		require.NoError(t, f.db.Omit("User").Create(source).Error)
	}

	f.service = service()
	for range 2 {
		sources, err := f.service.Sources(t.Context(), alice)
		require.NoError(t, err, "sources without a key still work")
		require.Zero(t, sources[0].DuplicateOf)
	}
	require.Equal(t, 1, public.lookups, "not looked up on every request")

	public.err = nil
	f.service = service()
	for range 2 {
		sources, err := f.service.Sources(t.Context(), alice)
		require.NoError(t, err)
		require.Equal(t, old[1].ID, sources[0].DuplicateOf, "the account has the original files")
		require.Zero(t, sources[1].DuplicateOf)
	}
	require.Equal(t, 2, public.lookups, "the key is stored")

	require.NoError(t, f.profiles.Disconnect(t.Context(), alice))
	sources, err := f.service.Sources(t.Context(), alice)
	require.NoError(t, err)
	require.Len(t, sources, 1)
	require.Zero(t, sources[0].DuplicateOf, "the public one is shown again")
}
