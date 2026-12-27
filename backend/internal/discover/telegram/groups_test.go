package telegram_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"server/internal/database"
	"server/internal/discover"
	"server/internal/discover/telegram"
	"server/internal/errors"
	"server/internal/user"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const token = "123:SECRET"

type fixture struct {
	t       *testing.T
	db      *gorm.DB
	groups  *telegram.Groups
	bot     *telegram.Bot
	service *discover.Service
	status  string // Of every member of the group.
	server  *httptest.Server
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, db: database.SetupTestSqliteDB(t), status: "member"}
	sqlDB, err := f.db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1) // Every connection has its own memory database.
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/bot"+token) {
		case "/getMe":
			fmt.Fprint(w, `{"ok":true,"result":{"username":"kartonkobot","can_read_all_group_messages":false}}`)
		case "/getChat":
			fmt.Fprint(w, `{"ok":true,"result":{"title":"Cats","photo":{"small_file_id":"icon"}}}`)
		case "/getChatMember":
			fmt.Fprintf(w, `{"ok":true,"result":{"status":%q}}`, f.status)
		case "/getFile":
			var request struct {
				ID string `json:"file_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			if request.ID == "gone" {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"ok":false,"description":"Bad Request: invalid file_id"}`)
				return
			}
			fmt.Fprintf(w, `{"ok":true,"result":{"file_path":"photos/%s"}}`, request.ID)
		default:
			fmt.Fprint(w, strings.TrimPrefix(r.URL.Path, "/file/bot"+token+"/"))
		}
	}))
	t.Cleanup(f.server.Close)
	f.groups = telegram.NewTestGroups(f.db, token, f.server.URL)
	f.service = discover.NewService(f.db, nil, nil, nil, nil, f.groups)
	f.bot = telegram.NewBot(f.groups, f.service)
	for _, name := range []string{"alice", "bob"} {
		require.NoError(t, f.db.Create(&user.User{Username: name}).Error)
	}
	return f
}

func (f *fixture) send(update string) string {
	f.t.Helper()
	var parsed telegram.Update
	require.NoError(f.t, json.Unmarshal([]byte(update), &parsed))
	reply, err := f.bot.Handle(f.t.Context(), parsed)
	require.NoError(f.t, err)
	return reply
}

const chat = `"chat":{"id":-1001234,"type":"supergroup","title":"Cats"},"from":{"id":77}`

func photo(id, date int, file, caption string) string {
	return fmt.Sprintf(`{"message_id":%d,"date":%d,%s,"caption":%q,"photo":[{"file_id":"small","width":90,"height":60},{"file_id":%q,"width":1280,"height":853},{"file_id":"middle","width":320,"height":213}]}`, id, date, chat, caption, file)
}

func (f *fixture) connect(userID uint) string {
	return f.send(fmt.Sprintf(`{"message":{"message_id":1,%s,"text":"/start@kartonkobot %s"}}`, chat, f.bot.TestCode(userID, time.Now().Add(time.Minute))))
}

func (f *fixture) sources(userID uint) []discover.Source {
	f.t.Helper()
	sources, err := f.service.Sources(f.t.Context(), userID)
	require.NoError(f.t, err)
	return sources
}

func (f *fixture) captions(userID uint) string {
	f.t.Helper()
	page, err := f.groups.Fetch(f.t.Context(), f.sources(userID)[0].Ref, "")
	require.NoError(f.t, err)
	var captions []string
	for _, item := range page.Items {
		captions = append(captions, item.Caption)
	}
	return strings.Join(captions, " ")
}

func (f *fixture) stored() (count int64) {
	require.NoError(f.t, f.db.Model(&telegram.GroupImage{}).Count(&count).Error)
	return count
}

func TestConnectGroup(t *testing.T) {
	f := setup(t)
	link, err := f.bot.Link(t.Context(), 1)
	require.NoError(t, err)
	require.True(t, link.NeedsAdmin)
	code, ok := strings.CutPrefix(link.URL, "https://t.me/kartonkobot?startgroup=")
	require.True(t, ok)
	require.LessOrEqual(t, len(code), 64, "limit of Telegram")

	f.send(`{"message":` + photo(2, 100, "early", "early") + `}`)
	require.Zero(t, f.stored(), "nothing is stored before the group is connected")

	expired := f.bot.TestCode(1, time.Now().Add(-time.Minute))
	forged := code[:len(code)-2] + "xx"
	for _, bad := range []string{expired, forged, "abc"} {
		require.Contains(t, f.send(fmt.Sprintf(`{"message":{"message_id":1,%s,"text":"/start %s"}}`, chat, bad)), "expired")
	}
	require.Empty(t, f.sources(1))

	require.Contains(t, f.send(fmt.Sprintf(`{"message":{"message_id":1,%s,"text":"/start@kartonkobot %s"}}`, chat, code)), "Connected")
	sources := f.sources(1)
	require.Len(t, sources, 1)
	require.Equal(t, "Cats", sources[0].Title)
	require.Empty(t, f.sources(2))
	_, err = f.service.Follow(t.Context(), 2, telegram.GroupKind, "-1001234")
	require.ErrorIs(t, err, errors.ErrBadRequest, "the ID of a group must not be enough")

	icon, err := f.service.Icon(t.Context(), 1, sources[0].ID)
	require.NoError(t, err)
	require.Equal(t, "photos/icon", string(icon))
}

func TestGroupImages(t *testing.T) {
	f := setup(t)
	f.connect(1)
	f.send(`{"message":` + photo(2, 100, "a", "first") + `}`)
	f.send(`{"message":` + photo(2, 100, "a", "first") + `}`) // Sent again after an error.
	f.send(`{"message":` + photo(3, 200, "b", "album1") + `}`)
	f.send(`{"message":` + photo(4, 200, "c", "album2") + `}`)
	f.send(fmt.Sprintf(`{"message":{"message_id":5,"date":300,%s,"caption":"file","document":{"file_id":"d","mime_type":"image/png","file_size":1000,"thumbnail":{"file_id":"t","width":320,"height":160}}}}`, chat))
	f.send(fmt.Sprintf(`{"message":{"message_id":6,"date":300,%s,"document":{"file_id":"e","mime_type":"application/pdf"}}}`, chat))
	f.send(fmt.Sprintf(`{"message":{"message_id":7,"date":300,%s,"text":"hello"}}`, chat))
	require.Equal(t, "file album1 album2 first", f.captions(1))

	f.send(`{"edited_message":` + photo(2, 100, "a2", "edited") + `}`)
	f.send(`{"edited_message":` + photo(99, 100, "x", "unknown") + `}`)
	require.Equal(t, "file album1 album2 edited", f.captions(1))

	source := f.sources(1)[0]
	page, err := f.service.Page(t.Context(), 1, source.ID, "")
	require.NoError(t, err)
	require.Equal(t, 320, page.Items[0].Width)
	require.Equal(t, 1280, page.Items[3].Width)
	require.Equal(t, "https://t.me/c/1234/2", page.Items[3].URL)
	require.Empty(t, page.Before)
	var data strings.Builder
	err = f.service.WriteFile(t.Context(), 1, source.ID, page.Items[3].ID, true, &data)
	require.NoError(t, err)
	require.Equal(t, "photos/a2", data.String())

	f.send(fmt.Sprintf(`{"message":{"message_id":8,%s,"new_chat_title":"Dogs"}}`, chat))
	require.Equal(t, "Dogs", f.sources(1)[0].Title)

	// Message IDs start again in the supergroup.
	f.send(fmt.Sprintf(`{"message":{"message_id":9,%s,"migrate_to_chat_id":-1009}}`, chat))
	f.send(strings.ReplaceAll(`{"message":`+photo(2, 400, "n", "moved")+`}`, "-1001234", "-1009"))
	require.Equal(t, "-1009", f.sources(1)[0].Ref)
	require.Equal(t, "moved file album1 album2 edited", f.captions(1))
}

func TestGroupPages(t *testing.T) {
	f := setup(t)
	f.connect(1)
	for id := 1; id <= 45; id++ {
		date := id
		if id >= 10 && id <= 18 {
			date = 10 // An album at the border of the page.
		}
		f.send(`{"message":` + photo(id, date, "a", "") + `}`)
	}
	ref := f.sources(1)[0].Ref
	first, err := f.groups.Fetch(t.Context(), ref, "")
	require.NoError(t, err)
	require.Len(t, first.Items, 36, "the album is not split")
	require.Equal(t, int64(10), first.Since.Unix())
	require.Equal(t, int64(45), first.Until.Unix())
	second, err := f.groups.Fetch(t.Context(), ref, first.Before)
	require.NoError(t, err)
	require.Len(t, second.Items, 9)
	require.Empty(t, second.Before)
}

func TestGroupAccess(t *testing.T) {
	f := setup(t)
	f.connect(1)
	f.connect(2)
	f.send(`{"message":` + photo(2, 100, "a", "") + `}`)
	first, second := f.sources(1)[0], f.sources(2)[0]

	require.NoError(t, f.service.Unfollow(t.Context(), 2, second.ID))
	require.EqualValues(t, 1, f.stored(), "somebody else still follows the group")

	f.status = "left"
	_, err := f.service.Page(t.Context(), 1, first.ID, "")
	require.NoError(t, err, "checked a moment ago")
	f.groups.ForgetAccess()
	_, err = f.service.Page(t.Context(), 1, first.ID, "")
	require.ErrorIs(t, err, errors.ErrPermissionDenied)
	err = f.service.WriteFile(t.Context(), 1, first.ID, "1", false, io.Discard)
	require.ErrorIs(t, err, errors.ErrPermissionDenied)
	require.Empty(t, f.sources(1))
	require.Zero(t, f.stored(), "nobody follows the group anymore")

	f.status = "member"
	f.connect(1)
	f.send(`{"message":` + photo(3, 100, "a", "") + `}`)
	require.EqualValues(t, 1, f.stored())
	f.send(`{"my_chat_member":{"chat":{"id":-1001234,"type":"supergroup"},"new_chat_member":{"status":"kicked"}}}`)
	require.Empty(t, f.sources(1), "the bot was removed")
	require.Zero(t, f.stored())
}

func TestTokenIsNotInErrors(t *testing.T) {
	f := setup(t)
	_, err := f.groups.Download(t.Context(), &discover.Item{MediaURL: "gone"})
	require.ErrorIs(t, err, errors.ErrNotFound)
	f.server.Close()
	_, err = f.groups.Download(t.Context(), &discover.Item{MediaURL: "a"})
	require.ErrorIs(t, err, errors.ErrUnavailable)
	require.NotContains(t, err.Error(), "SECRET")
	_, err = f.bot.Link(t.Context(), 1)
	require.ErrorIs(t, err, errors.ErrUnavailable)
	require.NotContains(t, err.Error(), "SECRET")
}

func TestWatchedGroup(t *testing.T) {
	f := setup(t)
	f.connect(1)
	id := f.sources(1)[0].ID
	watch, err := f.service.Watch(t.Context(), 1, []uint{id, 999})
	require.NoError(t, err, "a source that is gone does not stop the others")
	update := <-watch.Updates
	page, err := watch.WithSaved(t.Context(), update)
	require.NoError(t, err)
	require.NotNil(t, page)

	f.status = "left"
	f.groups.ForgetAccess()
	page, err = watch.WithSaved(t.Context(), update)
	require.NoError(t, err)
	require.Nil(t, page, "somebody who left gets no new images")
	_, err = f.service.Watch(t.Context(), 1, []uint{id})
	require.ErrorIs(t, err, errors.ErrPermissionDenied)

	f.status = "member"
	f.groups.ForgetAccess()
	f.send(fmt.Sprintf(`{"message":{"message_id":9,%s,"migrate_to_chat_id":-1009}}`, chat))
	_, err = watch.WithSaved(t.Context(), update)
	require.Error(t, err, "has to watch the new group instead")
}

// accountChats stands for the chats of a Telegram account.
type accountChats struct{ discover.Provider }

func (accountChats) Kind() string                                { return "account" }
func (accountChats) ParseRef(input string) (string, error)       { return input, nil }
func (accountChats) Key(context.Context, string) (string, error) { return telegram.ChannelKey(5), nil }
func (accountChats) Describe(context.Context, string) (*discover.Info, error) {
	return &discover.Info{Title: "Cats"}, nil
}

func TestGroupThatIsAlreadyInTheFeed(t *testing.T) {
	f := setup(t)
	f.service = discover.NewService(f.db, nil, nil, nil, nil, f.groups, accountChats{})
	f.bot = telegram.NewBot(f.groups, f.service)
	source, err := f.service.Follow(t.Context(), 1, "account", "cats")
	require.NoError(t, err)

	connect := fmt.Sprintf(`{"message":{"message_id":1,%s,"text":"/start %s"}}`, chat, f.bot.TestCode(1, time.Now().Add(time.Minute)))
	require.Contains(t, f.send(strings.ReplaceAll(connect, "-1001234", "-1000000000005")), "already in the feed")
	sources := f.sources(1)
	require.Len(t, sources, 1)
	require.Equal(t, source.ID, sources[0].ID)
	var members int64
	require.NoError(t, f.db.Model(&telegram.GroupMember{}).Count(&members).Error)
	require.Zero(t, members)
}
