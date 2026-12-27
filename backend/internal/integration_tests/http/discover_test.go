package http_integration_tests

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	stdimage "image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"server/internal/access"
	discoverapi "server/internal/api/discover"
	imgapi "server/internal/api/image"
	"server/internal/database"
	"server/internal/discover"
	"server/internal/errors"
	imgpkg "server/internal/image"
	"server/internal/integration_tests"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// fakeChannels has one channel, "channel", with the images in files.
type fakeChannels struct {
	files map[string][]byte
}

func (fakeChannels) Kind() string { return "fake" }

func (fakeChannels) ParseRef(input string) (string, error) {
	if input == "bad" {
		return "", errors.ErrBadRequest
	}
	return strings.TrimPrefix(input, "@"), nil
}

func (fakeChannels) Key(_ context.Context, ref string) (string, error) {
	return "fake:" + ref, nil
}

func (f fakeChannels) Describe(_ context.Context, ref string) (*discover.Info, error) {
	if ref == "missing" {
		return nil, errors.ErrNotFound
	}
	info := &discover.Info{Title: "Channel " + ref}
	if ref == "channel" {
		info.Icon = &discover.Item{ID: "1"}
	}
	return info, nil
}

func (f fakeChannels) Fetch(_ context.Context, _, before string) (*discover.Page, error) {
	if before != "" {
		return &discover.Page{}, nil
	}
	posted := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	page := &discover.Page{Before: "1", Since: posted, Until: posted}
	for _, id := range []string{"1", "2", "3"} {
		if _, ok := f.files[id]; ok {
			page.Items = append(page.Items, discover.Item{ID: id, PostedAt: posted, Width: 10, Height: 10, MediaURL: "secret-" + id})
		}
	}
	return page, nil
}

func (f fakeChannels) Find(_ context.Context, _, id string) (*discover.Item, error) {
	if _, ok := f.files[id]; !ok {
		return nil, errors.ErrNotFound
	}
	return &discover.Item{ID: id}, nil
}

func (f fakeChannels) Download(_ context.Context, item *discover.Item) ([]byte, error) {
	return f.files[item.ID], nil
}

func (c *TestContext) discover(method, path, body string, userID uint64) *httptest.ResponseRecorder {
	c.T.Helper()
	req := httptest.NewRequest(method, "/discover"+path, strings.NewReader(body))
	if userID != 0 {
		req = WithTestUser(req, userID)
	}
	rec := httptest.NewRecorder()
	c.Router.ServeHTTP(rec, req)
	return rec
}

func (c *TestContext) follow(ref string, userID uint64) discoverapi.SourceResponse {
	c.T.Helper()
	rec := c.discover(http.MethodPost, "/sources", fmt.Sprintf(`{"provider":"fake","ref":%q}`, ref), userID)
	c.AssertStatus(rec, http.StatusCreated)
	var source discoverapi.SourceResponse
	require.NoError(c.T, json.Unmarshal(rec.Body.Bytes(), &source))
	return source
}

func TestDiscoverSources(t *testing.T) {
	ctx, cleanup := setupContext(t, fakeChannels{})
	defer cleanup()

	source := ctx.follow("@channel", 2)
	require.Equal(t, "Channel channel", source.Title)
	require.Equal(t, source, ctx.follow("channel", 2), "following twice changes nothing")
	require.NotEqual(t, source.ID, ctx.follow("channel", 3).ID)

	for body, status := range map[string]int{
		`{"provider":"fake","ref":"bad"}`:     http.StatusBadRequest,
		`{"provider":"fake","ref":"missing"}`: http.StatusNotFound,
		`{"provider":"other","ref":"a"}`:      http.StatusBadRequest,
	} {
		ctx.AssertStatus(ctx.discover(http.MethodPost, "/sources", body, 2), status)
	}

	path := fmt.Sprintf("/sources/%d", source.ID)
	for _, request := range [][2]string{{"GET", "/items"}, {"GET", "/icon"}, {"GET", "/items/1/raw"}, {"GET", "/items/1/thumb"}, {"GET", "/uploaded?item=1"}, {"POST", "/items/1/save"}, {"DELETE", ""}} {
		ctx.AssertStatus(ctx.discover(request[0], path+request[1], "{}", 3), http.StatusNotFound)
		ctx.AssertStatus(ctx.discover(request[0], path+request[1], "{}", 0), http.StatusUnauthorized)
	}
	ctx.AssertStatus(ctx.discover(http.MethodDelete, path, "", 2), http.StatusNoContent)
	require.Equal(t, "[]", ctx.discover(http.MethodGet, "/sources", "", 2).Body.String())

	for i := range 20 {
		ctx.follow(fmt.Sprintf("channel%d", i), 2)
	}
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/sources", `{"provider":"fake","ref":"more"}`, 2), http.StatusBadRequest)
}

func TestDiscoverFeedName(t *testing.T) {
	ctx, cleanup := setupContext(t, fakeChannels{})
	defer cleanup()
	name := func(userID uint64) string {
		rec := ctx.discover(http.MethodGet, "/feed", "", userID)
		ctx.AssertStatus(rec, http.StatusOK)
		var feed discoverapi.FeedResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &feed))
		require.Equal(t, []string{"fake"}, feed.Providers)
		return feed.Name
	}
	require.Empty(t, name(2))
	for _, change := range [][2]string{{"  My   cats ", "My cats"}, {strings.Repeat("ж", 40), strings.Repeat("ж", 40)}, {"", ""}, {"Dogs", "Dogs"}} {
		ctx.AssertStatus(ctx.discover(http.MethodPut, "/feed", fmt.Sprintf(`{"name":%q}`, change[0]), 2), http.StatusOK)
		require.Equal(t, change[1], name(2))
	}
	ctx.AssertStatus(ctx.discover(http.MethodPut, "/feed", fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 41)), 2), http.StatusBadRequest)
	require.Equal(t, "Dogs", name(2))
	require.Empty(t, name(3), "every user has their own")
	ctx.AssertStatus(ctx.discover(http.MethodGet, "/feed", "", 0), http.StatusUnauthorized)
	ctx.AssertStatus(ctx.discover(http.MethodPut, "/feed", `{"name":"a"}`, 0), http.StatusUnauthorized)
}

func TestDiscoverSave(t *testing.T) {
	first := testutil.MakeUniqueTestPNG(t, 10, 10, 1)
	ctx, cleanup := setupContext(t, fakeChannels{files: map[string][]byte{
		"1": first,
		"2": testutil.MakeUniqueTestPNG(t, 10, 10, 2),
		"3": []byte("<script>alert(1)</script>"),
	}})
	defer cleanup()
	ctx.SeedTags("cat")
	items := fmt.Sprintf("/sources/%d/items", ctx.follow("channel", 2).ID)

	list := func() map[string]uint {
		rec := ctx.discover(http.MethodGet, items, "", 2)
		ctx.AssertStatus(rec, http.StatusOK)
		require.NotContains(t, rec.Body.String(), "secret")
		var page discoverapi.PageResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
		saved := map[string]uint{}
		for _, item := range page.Items {
			saved[item.ID] = item.ImageID
		}
		return saved
	}
	save := func(id, body string, status int) discoverapi.SaveResponse {
		rec := ctx.discover(http.MethodPost, items+"/"+id+"/save", body, 2)
		ctx.AssertStatus(rec, status)
		var response discoverapi.SaveResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		return response
	}
	require.Equal(t, map[string]uint{"1": 0, "2": 0, "3": 0}, list())

	icon := ctx.discover(http.MethodGet, strings.TrimSuffix(items, "items")+"icon", "", 2)
	ctx.AssertStatus(icon, http.StatusOK)
	require.Equal(t, first, icon.Body.Bytes())
	other := ctx.follow("plain", 2)
	ctx.AssertStatus(ctx.discover(http.MethodGet, fmt.Sprintf("/sources/%d/icon", other.ID), "", 2), http.StatusNotFound)

	for _, size := range []string{"raw", "thumb"} { // This provider has no small version.
		raw := ctx.discover(http.MethodGet, items+"/1/"+size, "", 2)
		ctx.AssertStatus(raw, http.StatusOK)
		require.Equal(t, first, raw.Body.Bytes())
		require.Equal(t, "image/png", raw.Header().Get("Content-Type"))
		require.Equal(t, "nosniff", raw.Header().Get("X-Content-Type-Options"))
	}
	ctx.AssertStatus(ctx.discover(http.MethodGet, items+"/3/raw", "", 2), http.StatusServiceUnavailable)

	saved := save("1", `{"tags":["cat"]}`, http.StatusOK)
	require.False(t, saved.Existing)
	require.Equal(t, []string{"cat"}, saved.Image.Tags)
	require.Equal(t, uint(2), saved.Image.UserID)
	require.Equal(t, saved.Image.ID, list()["1"])

	again := save("1", `{"tags":[]}`, http.StatusOK)
	require.True(t, again.Existing)
	require.Equal(t, saved.Image.ID, again.Image.ID)

	ctx.Embeddings.SetCompareScore(0.6)
	rec := ctx.discover(http.MethodPost, items+"/2/save", `{"tags":[]}`, 2)
	ctx.AssertStatus(rec, http.StatusConflict)
	var conflict imgapi.DuplicateErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &conflict))
	require.Equal(t, saved.Image.ID, conflict.Duplicates[0].Image.ID)
	ctx.AssertImageCount(1)

	ctx.Embeddings.SetCompareScore(0.95)
	require.True(t, save("2", `{"tags":[]}`, http.StatusOK).Existing)
	ctx.AssertImageCount(1)

	ctx.Embeddings.SetCompareScore(0.6)
	different := save("2", fmt.Sprintf(`{"tags":[],"not_duplicate_of":[%d]}`, saved.Image.ID), http.StatusOK)
	require.False(t, different.Existing)
	require.Equal(t, different.Image.ID, list()["2"])
	save("3", `{"tags":[]}`, http.StatusBadRequest)
	save("4", `{"tags":[]}`, http.StatusNotFound)
	ctx.AssertImageCount(2)

	require.NoError(t, ctx.ImageService.Delete(t.Context(), 2, saved.Image.ID))
	require.Zero(t, list()["1"], "deleted images are not marked as saved")
}

func TestDiscoverUploaded(t *testing.T) {
	picture := func(size, tilt int, encode func(io.Writer, stdimage.Image) error) []byte {
		img := stdimage.NewRGBA(stdimage.Rect(0, 0, size, size))
		for y := range size {
			for x := range size {
				u, v := float64(x)/float64(size), float64(y)/float64(size)
				value := uint8(127 + 60*math.Sin(9*u*float64(tilt)+4*v) + 60*math.Cos(7*v-3*u*u))
				img.Set(x, y, color.Gray{Y: value})
			}
		}
		var data bytes.Buffer
		require.NoError(t, encode(&data, img))
		return data.Bytes()
	}
	small := func(w io.Writer, img stdimage.Image) error { return jpeg.Encode(w, img, &jpeg.Options{Quality: 60}) }
	ctx, cleanup := setupContext(t, fakeChannels{files: map[string][]byte{
		"1": picture(160, 1, small),
		"2": picture(160, 2, small),
		"3": []byte("not an image"),
	}})
	defer cleanup()
	source := ctx.follow("channel", 2)
	path := fmt.Sprintf("/sources/%d/uploaded", source.ID)
	uploaded := func() []discoverapi.UploadedItemResponse {
		rec := ctx.discover(http.MethodGet, path+"?item=1&item=2&item=3&item=missing", "", 2)
		ctx.AssertStatus(rec, http.StatusOK)
		var items []discoverapi.UploadedItemResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &items))
		return items
	}
	require.Equal(t, []discoverapi.UploadedItemResponse{}, uploaded())

	// A private image of somebody else is not given away.
	_, err := ctx.ImageService.Upload(t.Context(), 3, imgpkg.UploadRequest{Visibility: access.Private}, imgpkg.FormatPNG, picture(640, 1, png.Encode))
	require.NoError(t, err)
	require.Empty(t, uploaded())

	// Uploaded by hand, by somebody else, larger and as another type.
	original, err := ctx.ImageService.Upload(t.Context(), 1, imgpkg.UploadRequest{}, imgpkg.FormatPNG, picture(640, 1, png.Encode))
	require.NoError(t, err)
	require.Equal(t, []discoverapi.UploadedItemResponse{{ItemID: "1", ImageID: original.ID}}, uploaded())

	// A restart does not read the files again.
	db, err := database.InitGorm(postgres.Open(integration_tests.SharedDSN), &gorm.Config{})
	require.NoError(t, err)
	var stored []discover.ItemHash
	require.NoError(t, db.Order("valid").Find(&stored).Error)
	require.Len(t, stored, 3)
	require.False(t, stored[0].Valid)
	restarted := discover.NewService(db, ctx.ImageService, nil, nil, nil, fakeChannels{})
	found, err := restarted.Uploaded(t.Context(), 2, source.ID, []string{"1", "2", "3"})
	require.NoError(t, err)
	require.Equal(t, map[string]uint{"1": original.ID}, found)

	require.NoError(t, ctx.ImageService.Delete(access.As(t.Context(), 1), 1, original.ID))
	require.Empty(t, uploaded())

	ctx.AssertStatus(ctx.discover(http.MethodGet, path, "", 2), http.StatusBadRequest)
	ctx.AssertStatus(ctx.discover(http.MethodGet, path+"?item=1"+strings.Repeat("&item=1", 50), "", 2), http.StatusBadRequest)
}

func TestDiscoverEvents(t *testing.T) {
	ctx, cleanup := setupContext(t, fakeChannels{files: map[string][]byte{"1": nil}})
	defer cleanup()
	first, second := ctx.follow("channel", 2), ctx.follow("other", 2)
	path := fmt.Sprintf("/events?source=%d&source=%d", first.ID, second.ID)
	ctx.AssertStatus(ctx.discover(http.MethodGet, path, "", 0), http.StatusUnauthorized)
	ctx.AssertStatus(ctx.discover(http.MethodGet, path, "", 3), http.StatusNotFound)
	ctx.AssertStatus(ctx.discover(http.MethodGet, "/events", "", 2), http.StatusBadRequest)
	server := httptest.NewServer(ctx.Router)
	defer server.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/discover"+path, nil)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(WithTestUser(req, 2))
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))

	pages, statuses := map[uint]int{}, map[uint]bool{}
	event := ""
	scanner := bufio.NewScanner(res.Body)
	for len(statuses) < 2 && scanner.Scan() {
		if name, ok := strings.CutPrefix(scanner.Text(), "event: "); ok {
			event = name
		}
		data, ok := strings.CutPrefix(scanner.Text(), "data: ")
		switch {
		case ok && event == "page":
			var page discoverapi.PageEvent
			require.NoError(t, json.Unmarshal([]byte(data), &page))
			pages[page.SourceID] = len(page.Page.Items)
		case ok && event == "status":
			var status discoverapi.StatusEvent
			require.NoError(t, json.Unmarshal([]byte(data), &status))
			statuses[status.SourceID] = status.Delayed
		}
	}
	require.Equal(t, map[uint]int{first.ID: 1, second.ID: 1}, pages)
	require.Equal(t, map[uint]bool{first.ID: false, second.ID: false}, statuses)
}

func TestDiscoverTelegramUpdates(t *testing.T) {
	send := func(ctx *TestContext, secret, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/discover/telegram/updates", strings.NewReader(body))
		req.Header.Set("X-Bot-Secret", secret)
		rec := httptest.NewRecorder()
		ctx.Router.ServeHTTP(rec, req)
		return rec
	}
	secretOf := func(token string) string {
		// The same as in tgbot/internal/groups.
		mac := hmac.New(sha256.New, []byte(token))
		mac.Write([]byte("kartonko-updates"))
		return hex.EncodeToString(mac.Sum(nil))
	}

	t.Setenv("BOT_TOKEN", "")
	ctx, cleanup := setupContext(t)
	ctx.AssertStatus(send(ctx, secretOf(""), "{}"), http.StatusNotFound)
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/telegram/link", "", 2), http.StatusServiceUnavailable)
	cleanup()

	t.Setenv("BOT_TOKEN", "test")
	ctx, cleanup = setupContext(t)
	defer cleanup()
	for _, secret := range []string{"", "test", secretOf("other")} {
		ctx.AssertStatus(send(ctx, secret, "{}"), http.StatusUnauthorized)
	}
	ctx.AssertStatus(send(ctx, secretOf("test"), "not json"), http.StatusBadRequest)
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/telegram/link", "", 0), http.StatusUnauthorized)

	// An anonymous admin, so that Telegram is not asked about the member.
	group := `"date":100,"chat":{"id":-1005,"type":"supergroup","title":"Cats"},"sender_chat":{"id":-1005}`
	data := binary.BigEndian.AppendUint64(nil, 2)
	data = binary.BigEndian.AppendUint64(data, uint64(time.Now().Add(time.Minute).Unix()))
	mac := hmac.New(sha256.New, []byte("test"))
	mac.Write([]byte("kartonko-group"))
	mac.Write(data)
	code := base64.RawURLEncoding.EncodeToString(append(data, mac.Sum(nil)[:16]...))
	rec := send(ctx, secretOf("test"), fmt.Sprintf(`{"message":{"message_id":1,%s,"text":"/start %s"}}`, group, code))
	ctx.AssertStatus(rec, http.StatusOK)
	require.Contains(t, rec.Body.String(), "Connected")
	for range 2 {
		ctx.AssertStatus(send(ctx, secretOf("test"), fmt.Sprintf(`{"message":{"message_id":2,%s,"photo":[{"file_id":"a","width":10,"height":20}]}}`, group)), http.StatusOK)
	}

	var sources []discoverapi.SourceResponse
	require.NoError(t, json.Unmarshal(ctx.discover(http.MethodGet, "/sources", "", 2).Body.Bytes(), &sources))
	require.Len(t, sources, 1)
	var page discoverapi.PageResponse
	require.NoError(t, json.Unmarshal(ctx.discover(http.MethodGet, fmt.Sprintf("/sources/%d/items", sources[0].ID), "", 2).Body.Bytes(), &page))
	require.Len(t, page.Items, 1)
	ctx.AssertStatus(send(ctx, secretOf("test"), fmt.Sprintf(`{"message":{"message_id":3,%s,"migrate_to_chat_id":-1006}}`, group)), http.StatusOK)
	ctx.AssertStatus(ctx.discover(http.MethodDelete, fmt.Sprintf("/sources/%d", sources[0].ID), "", 2), http.StatusNoContent)
}

func TestDiscoverTelegramProfileNotSetUp(t *testing.T) {
	ctx, cleanup := setupContext(t, fakeChannels{})
	defer cleanup()
	profile := ctx.discover(http.MethodGet, "/telegram/profile", "", 2)
	ctx.AssertStatus(profile, http.StatusOK)
	require.JSONEq(t, `{"available":false,"connected":false,"name":"","username":""}`, profile.Body.String())
	requests := map[string]string{
		"/telegram/profile":          http.MethodDelete,
		"/telegram/profile/login":    http.MethodPost,
		"/telegram/profile/password": http.MethodPost,
		"/telegram/chats":            http.MethodGet,
	}
	for path, method := range requests {
		ctx.AssertStatus(ctx.discover(method, path, `{"password":"a"}`, 2), http.StatusServiceUnavailable)
		ctx.AssertStatus(ctx.discover(method, path, `{"password":"a"}`, 0), http.StatusUnauthorized)
	}
}
