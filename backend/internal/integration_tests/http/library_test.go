package http_integration_tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"server/internal/access"
	boardapi "server/internal/api/board"
	discoverapi "server/internal/api/discover"
	imgapi "server/internal/api/image"
	"server/internal/discover"
	"server/internal/errors"
	"server/internal/fetch"
	"server/internal/image"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

// request sends JSON as a user, or as nobody for 0.
func (c *TestContext) request(method, path, body string, userID uint64) *httptest.ResponseRecorder {
	c.T.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if userID != 0 {
		req = WithTestUser(req, userID)
	}
	rec := httptest.NewRecorder()
	c.Router.ServeHTTP(rec, req)
	return rec
}

func into[T any](c *TestContext, rec *httptest.ResponseRecorder, status int) T {
	c.T.Helper()
	c.AssertStatus(rec, status)
	var result T
	require.NoError(c.T, json.Unmarshal(rec.Body.Bytes(), &result), rec.Body.String())
	return result
}

// add uploads an image that nobody else has.
func (c *TestContext) add(name string, size int, visibility access.Visibility, userID uint, tags ...string) *image.ImageMetadata {
	c.T.Helper()
	img, err := c.ImageService.Upload(access.As(c.T.Context(), userID), userID,
		image.UploadRequest{Name: name, Tags: tags, Visibility: visibility}, image.FormatPNG, testutil.MakeTestPNG(c.T, size, size))
	require.NoError(c.T, err)
	return img
}

func ids(images []imgapi.ImageResponse) []uint {
	result := []uint{}
	for _, img := range images {
		result = append(result, img.ID)
	}
	return result
}

func TestVisibilityOfImages(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	ctx.SeedTags("cat")
	public := ctx.add("public", 20, access.Public, 2, "cat")
	unlisted := ctx.add("unlisted", 30, access.Unlisted, 2, "cat")
	private := ctx.add("private", 40, access.Private, 2, "cat")
	const owner, other, moderator, nobody = 2, 3, 1, 0

	status := func(path string, userID uint64) int { return ctx.request(http.MethodGet, path, "", userID).Code }
	for _, viewer := range []uint64{owner, other, moderator, nobody} {
		for _, img := range []*image.ImageMetadata{public, unlisted, private} {
			own, listed := viewer == owner, img.Visibility == access.Public
			want := func(visible bool) int {
				if visible {
					return http.StatusOK
				}
				return http.StatusNotFound
			}
			for _, path := range []string{fmt.Sprintf("/image/%d", img.ID), "/image/name/" + img.Filename} {
				for _, part := range []string{"", "/raw", "/thumb"} {
					require.Equal(t, want(own || listed), status(path+part, viewer), "%s%s of %s for %d", path, part, img.Filename, viewer)
				}
			}
			require.Equal(t, want(own || img.Visibility != access.Private), status("/image/hash/"+img.Hash, viewer), "hash of %s for %d", img.Filename, viewer)
			require.Equal(t, want(own || listed), status(fmt.Sprintf("/discover/images/%d/origins", img.ID), viewer))
		}
		wanted := []uint{public.ID}
		if viewer == owner {
			wanted = []uint{private.ID, unlisted.ID, public.ID}
		}
		for _, query := range []string{"", "tags=cat", "prefix=p", "username=user1", "filter=user:user1", "filter=!tag:dog", "filter=visibility:public|visibility:private|visibility:unlisted"} {
			_, found := ctx.QueryImagesWithResponse(query, viewer)
			got := ids(found)
			if query == "prefix=p" {
				got = append(got, unlisted.ID) // Has another name.
				slices.Sort(got)
				got = slices.DeleteFunc(got, func(id uint) bool { return id == unlisted.ID })
				require.Subset(t, wanted, got)
				require.Contains(t, got, public.ID)
				continue
			}
			require.Equal(t, wanted, got, "%q for %d", query, viewer)
		}
	}

	// A list of IDs does not tell more than a search.
	require.NotContains(t, ctx.request(http.MethodGet, "/log", "", other).Body.String(), "private")
	require.NotContains(t, ctx.request(http.MethodGet, "/log", "", moderator).Body.String(), `"private"`)

	// Nobody else can change what they cannot see.
	for _, method := range []string{http.MethodPatch, http.MethodDelete} {
		code := ctx.request(method, fmt.Sprintf("/image/%d", private.ID), `{"filename":"x"}`, moderator).Code
		require.Contains(t, []int{http.StatusNotFound, http.StatusForbidden}, code)
	}
	path := fmt.Sprintf("/image/%d", private.ID)
	require.Equal(t, access.Public, into[imgapi.ImageResponse](ctx, ctx.request(http.MethodPatch, path, `{"visibility":"public"}`, owner), http.StatusOK).Visibility)
	require.Equal(t, http.StatusOK, status(path, nobody))
	ctx.AssertStatus(ctx.request(http.MethodPatch, path, `{"visibility":"secret"}`, owner), http.StatusBadRequest)
	ctx.AssertStatus(ctx.request(http.MethodPatch, path, `{"visibility":"private"}`, owner), http.StatusOK)
	require.Equal(t, http.StatusNotFound, status(path, nobody))
}

func TestLibrary(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	mine := ctx.add("same", 20, access.Private, 2)
	theirs := ctx.add("same", 20, access.Public, 3)
	require.NotEqual(t, mine.ID, theirs.ID, "a private image of somebody else is not given away")
	require.Equal(t, mine.Hash, theirs.Hash)
	_, err := ctx.ImageService.Upload(t.Context(), 1, image.UploadRequest{}, image.FormatPNG, testutil.MakeTestPNG(t, 20, 20))
	var duplicate *image.DuplicateError
	require.ErrorAs(t, err, &duplicate, "public images are shared")
	require.True(t, duplicate.Duplicates[0].Certain())
	require.Equal(t, theirs.ID, duplicate.Duplicates[0].Image.ID)
	other := ctx.add("other", 30, access.Public, 3)

	_, library := ctx.QueryImagesWithResponse("library=true", 2)
	require.Equal(t, []uint{mine.ID}, ids(library))
	_, everyone := ctx.QueryImagesWithResponse("", 2)
	require.Equal(t, []uint{other.ID, theirs.ID, mine.ID}, ids(everyone))
	ctx.AssertStatus(ctx.QueryImages("library=true", 0), http.StatusUnauthorized)

	// Everybody opens their own one by name.
	byName := func(userID uint64) uint {
		return into[imgapi.ImageResponse](ctx, ctx.request(http.MethodGet, "/image/name/same", "", userID), http.StatusOK).ID
	}
	require.Equal(t, mine.ID, byName(2))
	require.Equal(t, theirs.ID, byName(3))
	require.Equal(t, theirs.ID, byName(0))

	// The file stays for as long as somebody has it.
	require.NoError(t, ctx.ImageService.Delete(access.As(t.Context(), 3), 3, theirs.ID))
	ctx.AssertStatus(ctx.request(http.MethodGet, fmt.Sprintf("/image/%d/raw", mine.ID), "", 2), http.StatusOK)
	before, err := ctx.Storage.List(t.Context(), "")
	require.NoError(t, err)
	require.NoError(t, ctx.ImageService.Delete(access.As(t.Context(), 2), 2, mine.ID))
	after, err := ctx.Storage.List(t.Context(), "")
	require.NoError(t, err)
	require.Less(t, len(after), len(before))
}

func TestDefaultVisibility(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	_, shared := ctx.UploadImageWithResponse(imgapi.ImagePostRequest{Name: "shared"}, "image/png", testutil.MakeTestPNG(t, 30, 30), 2)
	require.Equal(t, access.Public, shared.Visibility)
	require.NoError(t, ctx.DB.Exec("UPDATE users SET default_visibility = 'private' WHERE id = 2").Error)
	_, img := ctx.UploadImageWithResponse(imgapi.ImagePostRequest{Name: "a"}, "image/png", testutil.MakeTestPNG(t, 20, 20), 2)
	require.Equal(t, access.Private, img.Visibility)
	board := into[boardapi.BoardResponse](ctx, ctx.request(http.MethodPost, "/board", `{"name":"mine"}`, 2), http.StatusCreated)
	require.Equal(t, access.Private, board.Visibility)
}

func TestVisibilityOfBoards(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	create := func(body string) boardapi.BoardResponse {
		return into[boardapi.BoardResponse](ctx, ctx.request(http.MethodPost, "/board", body, 2), http.StatusCreated)
	}
	public := create(`{"name":"Public","visibility":"public"}`)
	unlisted := create(`{"name":"Unlisted","visibility":"unlisted"}`)
	private := create(`{"name":"Private","visibility":"private"}`)
	require.NotEqual(t, "unlisted", unlisted.Slug, "the address cannot be guessed")

	hidden := ctx.add("hidden", 20, access.Private, 2)
	linked := ctx.add("linked", 30, access.Unlisted, 2)
	shown := ctx.add("shown", 40, access.Public, 2)
	for _, board := range []boardapi.BoardResponse{public, unlisted, private} {
		for _, img := range []*image.ImageMetadata{hidden, linked, shown} {
			ctx.AssertStatus(ctx.request(http.MethodPost, fmt.Sprintf("/board/%d/image", board.ID), fmt.Sprintf(`{"image_id":%d}`, img.ID), 2), http.StatusCreated)
		}
	}

	list := func(userID uint64) (names []string) {
		for _, board := range into[[]boardapi.BoardResponse](ctx, ctx.request(http.MethodGet, "/board", "", userID), http.StatusOK) {
			names = append(names, board.Name)
		}
		slices.Sort(names)
		return names
	}
	require.Equal(t, []string{"Private", "Public", "Unlisted"}, list(2))
	images := func(board boardapi.BoardResponse, key string) string {
		return fmt.Sprintf("/board/%d/image?key=%s", board.ID, key)
	}
	for _, viewer := range []uint64{0, 1, 3} {
		require.Equal(t, []string{"Public"}, list(viewer))
		ctx.AssertStatus(ctx.request(http.MethodGet, "/board/slug/"+private.Slug, "", viewer), http.StatusNotFound)
		ctx.AssertStatus(ctx.request(http.MethodGet, "/board/slug/"+unlisted.Slug, "", viewer), http.StatusOK)
		ctx.AssertStatus(ctx.request(http.MethodGet, images(private, private.Slug), "", viewer), http.StatusNotFound)
		ctx.AssertStatus(ctx.request(http.MethodGet, images(unlisted, ""), "", viewer), http.StatusNotFound)
		for _, board := range []boardapi.BoardResponse{public, unlisted} {
			body := ctx.request(http.MethodGet, images(board, board.Slug), "", viewer)
			ctx.AssertStatus(body, http.StatusOK)
			require.NotContains(t, body.Body.String(), "hidden")
			require.Contains(t, body.Body.String(), "linked")
			require.Contains(t, body.Body.String(), "shown")
		}
		_, found := ctx.QueryImagesWithResponse("filter=board:"+private.Slug, viewer)
		require.Empty(t, found, "the filter does not tell what is on the board")
	}
}

func TestSmartBoards(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	ctx.SeedTags("cat", "dog")
	first := ctx.add("first", 20, access.Public, 2, "cat")
	ctx.add("dog", 30, access.Public, 2, "dog")
	ctx.add("foreign", 40, access.Public, 3, "cat")

	ctx.AssertStatus(ctx.request(http.MethodPost, "/board", `{"name":"x","search":{}}`, 2), http.StatusBadRequest)
	ctx.AssertStatus(ctx.request(http.MethodPost, "/board", `{"name":"x","search":{"filter":"nonsense:a"}}`, 2), http.StatusBadRequest)
	board := into[boardapi.BoardResponse](ctx, ctx.request(http.MethodPost, "/board", `{"name":"Cats","visibility":"public","search":{"tags":["cat"]}}`, 2), http.StatusCreated)
	require.NotNil(t, board.Search)

	path, page := fmt.Sprintf("/board/%d", board.ID), "/board/slug/"+board.Slug
	content := func(userID uint64) (names []string, count int64) {
		rec := ctx.request(http.MethodGet, path+"/image", "", userID)
		ctx.AssertStatus(rec, http.StatusOK)
		for _, name := range []string{"first", "dog", "foreign", "later", "secret"} {
			if strings.Contains(rec.Body.String(), `"`+name+`"`) {
				names = append(names, name)
			}
		}
		return names, into[boardapi.BoardResponse](ctx, ctx.request(http.MethodGet, page, "", userID), http.StatusOK).ImageCount
	}
	names, count := content(3)
	require.Equal(t, []string{"first", "foreign"}, names)
	require.EqualValues(t, 2, count)

	ctx.add("later", 50, access.Public, 2, "cat")
	ctx.add("secret", 60, access.Private, 2, "cat")
	names, count = content(2)
	require.Equal(t, []string{"first", "foreign", "later", "secret"}, names)
	require.EqualValues(t, 4, count)
	ctx.add("elsewhere", 70, access.Private, 3, "cat")
	names, count = content(3)
	require.Equal(t, []string{"first", "foreign", "later"}, names)
	require.EqualValues(t, 3, count, "everybody sees the same board, without their own private images")

	ctx.AssertStatus(ctx.request(http.MethodPost, path+"/image", fmt.Sprintf(`{"image_id":%d}`, first.ID), 2), http.StatusBadRequest)
	ctx.AssertStatus(ctx.request(http.MethodPatch, path, `{"search":{"tags":["dog"]}}`, 2), http.StatusOK)
	names, _ = content(2)
	require.Equal(t, []string{"dog"}, names)
}

// timeline is a source whose items are numbers. Higher ones are newer.
type timeline struct {
	newest  int
	oldest  int
	broken  map[int]bool
	caption map[int]string
	same    map[int]int // Items with the file of another one.
}

const timelinePage = 3

func (*timeline) Kind() string                                      { return "fake" }
func (*timeline) ParseRef(input string) (string, error)             { return input, nil }
func (*timeline) Key(_ context.Context, ref string) (string, error) { return "fake:" + ref, nil }
func (*timeline) Describe(context.Context, string) (*discover.Info, error) {
	return &discover.Info{Title: "Timeline"}, nil
}

func (f *timeline) item(id int) discover.Item {
	return discover.Item{
		ID: strconv.Itoa(id), URL: fmt.Sprintf("https://example.com/%d", id), Caption: f.caption[id],
		PostedAt: time.Date(2026, 12, 1, 0, id, 0, 0, time.UTC), Width: 10, Height: 10,
	}
}

func (f *timeline) Fetch(_ context.Context, _, before string) (*discover.Page, error) {
	next := f.newest
	if before != "" {
		next, _ = strconv.Atoi(before)
		next--
	}
	page := &discover.Page{}
	for ; next >= f.oldest && len(page.Items) < timelinePage; next-- {
		page.Items = append(page.Items, f.item(next))
	}
	if len(page.Items) > 0 {
		page.Until, page.Since = page.Items[0].PostedAt, page.Items[len(page.Items)-1].PostedAt
		if next >= f.oldest {
			page.Before = page.Items[len(page.Items)-1].ID
		}
	}
	return page, nil
}

func (f *timeline) Find(_ context.Context, _, id string) (*discover.Item, error) {
	number, _ := strconv.Atoi(id)
	if number < f.oldest || number > f.newest {
		return nil, errors.ErrNotFound
	}
	item := f.item(number)
	return &item, nil
}

func (f *timeline) Download(_ context.Context, item *discover.Item) ([]byte, error) {
	number, _ := strconv.Atoi(item.ID)
	if f.broken[number] {
		return nil, errors.ErrUnavailable
	}
	if other, ok := f.same[number]; ok {
		number = other
	}
	return testutil.MakeTestPNG(noTest, 20+number, 20), nil
}

// noTest is enough for MakeTestPNG, which only uses it for errors.
var noTest = &testing.T{}

type syncTest struct {
	*TestContext
	feed   *timeline
	source uint
}

func newSyncTest(t *testing.T, feed *timeline) (*syncTest, func()) {
	ctx, cleanup := setupContext(t, feed)
	return &syncTest{ctx, feed, ctx.follow("timeline", 2).ID}, cleanup
}

func (s *syncTest) set(body string) discoverapi.SyncResponse {
	s.T.Helper()
	return into[discoverapi.SyncResponse](s.TestContext, s.discover(http.MethodPut, fmt.Sprintf("/sources/%d/sync", s.source), body, 2), http.StatusOK)
}

func (s *syncTest) run() {
	s.T.Helper()
	require.NoError(s.T, s.App.DiscoverService.RunSync(s.T.Context(), s.source))
}

func (s *syncTest) sync() discoverapi.SyncResponse {
	s.T.Helper()
	sources := into[[]discoverapi.SourceResponse](s.TestContext, s.discover(http.MethodGet, "/sources", "", 2), http.StatusOK)
	require.NotNil(s.T, sources[0].Sync)
	return *sources[0].Sync
}

func (s *syncTest) log() discoverapi.SyncLogResponse {
	s.T.Helper()
	return into[discoverapi.SyncLogResponse](s.TestContext, s.discover(http.MethodGet, fmt.Sprintf("/sources/%d/sync/log", s.source), "", 2), http.StatusOK)
}

// library returns the items that were added, oldest first, by the width of
// their images.
func (s *syncTest) library() []int {
	s.T.Helper()
	_, images := s.QueryImagesWithResponse("library=true&limit=100", 2)
	items := []int{}
	for _, img := range slices.Backward(images) {
		items = append(items, int(img.Width)-20)
	}
	return items
}

// secretTimeline is a timeline that is not for everybody.
type secretTimeline struct{ *timeline }

func (secretTimeline) Secret(string) bool { return true }

func TestSecretSources(t *testing.T) {
	ctx, cleanup := setupContext(t, secretTimeline{&timeline{oldest: 1, newest: 4}})
	defer cleanup()
	source := ctx.follow("chat", 2) // The default of the user is public.
	require.True(t, source.Private)
	save := func(item int, body string) access.Visibility {
		path := fmt.Sprintf("/sources/%d/items/%d/save", source.ID, item)
		return into[discoverapi.SaveResponse](ctx, ctx.discover(http.MethodPost, path, body, 2), http.StatusOK).Image.Visibility
	}
	require.Equal(t, access.Public, save(1, `{"tags":[]}`), "what a user saves is shared")
	require.Equal(t, access.Private, save(2, `{"tags":[],"visibility":"private"}`))

	set := func(body string) access.Visibility {
		return into[discoverapi.SyncResponse](ctx, ctx.discover(http.MethodPut, fmt.Sprintf("/sources/%d/sync", source.ID), body, 2), http.StatusOK).Visibility
	}
	require.Equal(t, access.Public, set(`{"enabled":true,"tags":[],"visibility":"public"}`))
	require.Equal(t, access.Private, set(`{"enabled":true,"tags":[],"backfill":2}`))
	require.NoError(t, ctx.App.DiscoverService.RunSync(t.Context(), source.ID))
	_, own := ctx.QueryImagesWithResponse("library=true&limit=100", 2)
	require.Len(t, own, 4)
	ctx.AssertImageCount(1) // Others only see the one that was shared.
}

func TestSyncToPrivateBoard(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 1})
	defer cleanup()
	for _, visibility := range []access.Visibility{access.Private, access.Public} {
		board := into[boardapi.BoardResponse](s.TestContext, s.request(http.MethodPost, "/board", fmt.Sprintf(`{"name":"%s","visibility":"%s"}`, visibility, visibility), 2), http.StatusCreated)
		require.Equal(t, visibility, s.set(fmt.Sprintf(`{"enabled":true,"tags":[],"board_id":%d}`, board.ID)).Visibility)
		require.Equal(t, access.Public, s.set(fmt.Sprintf(`{"enabled":true,"tags":[],"board_id":%d,"visibility":"public"}`, board.ID)).Visibility, "if the user says so")
	}
	require.Equal(t, access.Public, s.set(`{"enabled":true,"tags":[]}`).Visibility)
}

func TestSync(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 8})
	defer cleanup()
	s.SeedTags("auto")
	board := into[boardapi.BoardResponse](s.TestContext, s.request(http.MethodPost, "/board", `{"name":"Synced"}`, 2), http.StatusCreated)

	state := s.set(fmt.Sprintf(`{"enabled":true,"board_id":%d,"tags":["auto"],"visibility":"private","backfill":5}`, board.ID))
	require.True(t, state.Enabled)
	require.Equal(t, 5, state.Backfill)
	s.run()
	require.Equal(t, []int{6, 7, 8}, s.library())
	require.Equal(t, 2, s.sync().Backfill)
	s.feed.newest = 9
	s.run()
	require.Equal(t, []int{6, 7, 8, 9, 4, 5}, s.library(), "new images and older ones, but not more than wanted")
	require.Zero(t, s.sync().Backfill)
	s.run()
	require.Len(t, s.library(), 6)

	s.feed.newest = 17 // More than a page was missed.
	s.run()
	require.Equal(t, []int{6, 7, 8, 9, 4, 5, 10, 11, 12, 13, 14, 15, 16, 17}, s.library())

	_, images := s.QueryImagesWithResponse("library=true&limit=1", 2)
	require.Equal(t, []string{"auto"}, images[0].Tags)
	require.Equal(t, access.Private, images[0].Visibility)
	s.AssertImageCount(0) // Nobody else sees them.
	onBoard := into[boardapi.BoardResponse](s.TestContext, s.request(http.MethodGet, "/board/slug/"+board.Slug, "", 2), http.StatusOK)
	require.EqualValues(t, 14, onBoard.ImageCount)

	origins := into[[]discoverapi.OriginResponse](s.TestContext, s.discover(http.MethodGet, fmt.Sprintf("/images/%d/origins", images[0].ID), "", 2), http.StatusOK)
	require.Len(t, origins, 1)
	require.Equal(t, "https://example.com/17", origins[0].URL)
	require.Equal(t, "Timeline", origins[0].Title)
	require.True(t, origins[0].Public)
	_, found := s.QueryImagesWithResponse("library=true&limit=100&filter=source:timeline", 2)
	require.Len(t, found, 14)

	// Paused, and only from now on afterwards.
	s.set(`{"enabled":false,"tags":[]}`)
	s.feed.newest = 18
	s.run()
	require.Len(t, s.library(), 14)
	s.set(`{"enabled":true,"tags":[]}`)
	s.run()
	require.Len(t, s.library(), 15, "a paused sync goes on where it was")

	other := s.discover(http.MethodPut, fmt.Sprintf("/sources/%d/sync", s.source), `{"enabled":true}`, 3)
	s.AssertStatus(other, http.StatusNotFound)
	s.AssertStatus(s.discover(http.MethodPut, fmt.Sprintf("/sources/%d/sync", s.source), `{"enabled":true,"board_id":999}`, 2), http.StatusNotFound)
	s.AssertStatus(s.discover(http.MethodDelete, fmt.Sprintf("/sources/%d", s.source), "", 2), http.StatusNoContent)
	require.Len(t, s.library(), 15, "the images stay")
}

func TestSyncWithoutOlderImages(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 5})
	defer cleanup()
	s.set(`{"enabled":true,"tags":[]}`)
	s.run()
	require.Empty(t, s.library())
	s.feed.newest = 6
	s.run()
	require.Equal(t, []int{6}, s.library())
	require.Equal(t, map[discover.Status]int{discover.Saved: 1}, s.log().Counts)
}

func TestSyncDoesNotAddDeletedImages(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 2, same: map[int]int{3: 2}})
	defer cleanup()
	s.set(`{"enabled":true,"tags":[],"backfill":10}`)
	s.run()
	_, images := s.QueryImagesWithResponse("library=true", 2)
	require.Len(t, images, 2)
	require.NoError(t, s.ImageService.Delete(access.As(t.Context(), 2), 2, images[0].ID))
	s.run()
	require.Equal(t, []int{1}, s.library(), "the same post")
	s.feed.newest = 3
	s.run()
	require.Equal(t, []int{1}, s.library(), "the same file in another post")
	entry := s.log().Entries[0]
	require.Equal(t, discover.Dismissed, entry.Status)
	require.Equal(t, discover.ReasonDeleted, entry.Reason)
	// A new backfill does not bring it back either.
	s.set(`{"enabled":true,"tags":[],"backfill":10}`)
	s.run()
	require.Equal(t, []int{1}, s.library())

	// The user can change their mind.
	s.AssertStatus(s.discover(http.MethodPost, fmt.Sprintf("/sources/%d/items/2/save", s.source), `{"tags":[]}`, 2), http.StatusOK)
	require.Equal(t, []int{1, 2}, s.library())
}

func TestSyncFilters(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 3, caption: map[int]string{1: "a cat", 2: "a dog", 3: "cat #ad"}})
	defer cleanup()
	s.set(`{"enabled":true,"tags":[],"include":"cat","exclude":"ad","backfill":10}`)
	s.run()
	require.Equal(t, []int{1}, s.library())
	require.Equal(t, map[discover.Status]int{discover.Saved: 1, discover.Filtered: 2}, s.log().Counts)
	s.set(`{"enabled":true,"tags":[],"min_side":21}`)
	s.feed.newest = 4
	s.run()
	require.Equal(t, discover.ReasonSize, s.log().Entries[0].Reason)
}

func TestSyncRetries(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 3, broken: map[int]bool{2: true}})
	defer cleanup()
	s.set(`{"enabled":true,"tags":[],"backfill":10}`)
	s.run()
	require.Equal(t, []int{1, 3}, s.library(), "one broken file does not hold up the others")
	require.Empty(t, s.sync().LastError)
	s.feed.broken = nil
	s.run()
	require.Equal(t, []int{1, 3, 2}, s.library())

	s.feed.newest, s.feed.broken = 9, map[int]bool{4: true, 5: true, 6: true, 7: true}
	s.run()
	require.NotEmpty(t, s.sync().LastError)
	require.True(t, s.sync().NextAt.After(time.Now()))
	s.feed.broken = nil
	s.run()
	require.Len(t, s.library(), 9)
	require.Empty(t, s.sync().LastError)
}

func TestReviews(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 1})
	defer cleanup()
	s.set(`{"enabled":true,"tags":[],"backfill":10}`)
	s.run()
	s.Embeddings.SetCompareScore(0.6)
	s.feed.newest = 4
	s.run()
	require.Equal(t, []int{1}, s.library())
	require.EqualValues(t, 3, into[discoverapi.ReviewCountResponse](s.TestContext, s.discover(http.MethodGet, "/review/count", "", 2), http.StatusOK).Count)
	reviews := into[[]discoverapi.ReviewResponse](s.TestContext, s.discover(http.MethodGet, "/review", "", 2), http.StatusOK)
	require.Len(t, reviews, 3)
	require.Len(t, reviews[0].Similar, 1)
	require.InDelta(t, 0.6, reviews[0].Similar[0].Score, 0.001)
	require.Equal(t, "[]", s.discover(http.MethodGet, "/review", "", 3).Body.String())

	path := func(review discoverapi.ReviewResponse) string { return fmt.Sprintf("/review/%d", review.ID) }
	raw := s.discover(http.MethodGet, path(reviews[0])+"/raw", "", 2)
	s.AssertStatus(raw, http.StatusOK)
	require.Equal(t, "image/png", raw.Header().Get("Content-Type"))
	s.AssertStatus(s.discover(http.MethodGet, path(reviews[0])+"/raw", "", 3), http.StatusNotFound)
	s.AssertStatus(s.discover(http.MethodPost, path(reviews[0]), `{"decision":"keep"}`, 3), http.StatusNotFound)
	s.AssertStatus(s.discover(http.MethodPost, path(reviews[0]), `{"decision":"maybe"}`, 2), http.StatusBadRequest)

	widths := func(review discoverapi.ReviewResponse) int { return int(review.Width) - 20 }
	s.AssertStatus(s.discover(http.MethodPost, path(reviews[0]), `{"decision":"skip"}`, 2), http.StatusNoContent)
	kept := into[imgapi.ImageResponse](s.TestContext, s.discover(http.MethodPost, path(reviews[1]), `{"decision":"keep"}`, 2), http.StatusOK)
	require.EqualValues(t, reviews[1].Width, kept.Width)
	require.Equal(t, []int{1, widths(reviews[1])}, s.library())
	original := reviews[2].Similar[0].Image.ID
	replaced := into[imgapi.ImageResponse](s.TestContext, s.discover(http.MethodPost, path(reviews[2]), `{"decision":"replace"}`, 2), http.StatusOK)
	require.Equal(t, original, replaced.ID)
	require.Equal(t, []int{widths(reviews[2]), widths(reviews[1])}, s.library())
	s.AssertStatus(s.discover(http.MethodPost, path(reviews[1]), `{"decision":"keep"}`, 2), http.StatusNotFound)
	s.run()
	require.Len(t, s.library(), 2, "decisions are final")
	files, err := s.Storage.List(t.Context(), "review/")
	require.NoError(t, err)
	require.Empty(t, files)
}

func TestImport(t *testing.T) {
	picture := testutil.MakeTestPNG(t, 25, 25)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a.png":
			w.Write(picture)
		case "/page":
			io.WriteString(w, `<title>Page</title><img src="a.png">`)
		}
	}))
	defer server.Close()

	ctx, cleanup := setupContext(t)
	defer cleanup()
	link := func(path string) string { return fmt.Sprintf(`{"url":"%s%s"}`, server.URL, path) }
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/import/file", link("/a.png"), 2), http.StatusBadRequest) // A private address.
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/import/page", link("/page"), 2), http.StatusBadRequest)

	*ctx.App.Web = *fetch.NewUnrestricted()
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/import/file", link("/a.png"), 0), http.StatusUnauthorized)
	page := into[discoverapi.LinkedPageResponse](ctx, ctx.discover(http.MethodPost, "/import/page", link("/page"), 2), http.StatusOK)
	require.Equal(t, server.URL+"/a.png", page.Images[0].URL)
	file := ctx.discover(http.MethodPost, "/import/file", link("/a.png"), 2)
	ctx.AssertStatus(file, http.StatusOK)
	require.Equal(t, "image/png", file.Header().Get("Content-Type"))
	require.Equal(t, picture, file.Body.Bytes())
	ctx.AssertStatus(ctx.discover(http.MethodPost, "/import/file", link("/page"), 2), http.StatusBadRequest)

	mine := ctx.add("mine", 25, access.Public, 2)
	origin := fmt.Sprintf(`{"image_id":%d,"url":"%[2]s/a.png","page_url":"%[2]s/page","page_title":"Page"}`, mine.ID, server.URL)
	ctx.AssertStatus(ctx.discover(http.MethodPut, "/import/origin", origin, 3), http.StatusForbidden)
	ctx.AssertStatus(ctx.discover(http.MethodPut, "/import/origin", strings.Replace(origin, "http://", "javascript://", 1), 2), http.StatusBadRequest)
	ctx.AssertStatus(ctx.discover(http.MethodPut, "/import/origin", origin, 2), http.StatusNoContent)
	origins := into[[]discoverapi.OriginResponse](ctx, ctx.discover(http.MethodGet, fmt.Sprintf("/images/%d/origins", mine.ID), "", 0), http.StatusOK)
	require.Len(t, origins, 1)
	require.Equal(t, server.URL+"/page", origins[0].URL)
	require.Equal(t, "Page", origins[0].Title)
}

func TestLinkItem(t *testing.T) {
	s, cleanup := newSyncTest(t, &timeline{oldest: 1, newest: 2})
	defer cleanup()
	mine := s.add("mine", 50, access.Private, 2)
	theirs := s.add("theirs", 60, access.Public, 3)
	link := func(item string, imageID uint) int {
		return s.discover(http.MethodPut, fmt.Sprintf("/sources/%d/items/%s/image", s.source, item), fmt.Sprintf(`{"image_id":%d}`, imageID), 2).Code
	}
	require.Equal(t, http.StatusNoContent, link("1", mine.ID))
	require.Equal(t, http.StatusForbidden, link("2", theirs.ID))
	require.Equal(t, http.StatusNotFound, link("9", mine.ID))
	origins := into[[]discoverapi.OriginResponse](s.TestContext, s.discover(http.MethodGet, fmt.Sprintf("/images/%d/origins", mine.ID), "", 2), http.StatusOK)
	require.Len(t, origins, 1)
	require.Equal(t, "https://example.com/1", origins[0].URL)
}

func TestMigrateSaves(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	img := ctx.add("old", 20, access.Public, 2)
	require.NoError(t, ctx.DB.Exec("CREATE TABLE IF NOT EXISTS discover_saves (provider text, ref text, item_id text, image_id bigint, created_at timestamptz)").Error)
	defer ctx.DB.Exec("DROP TABLE discover_saves")
	require.NoError(t, ctx.DB.Exec("INSERT INTO discover_saves VALUES ('telegram', 'cats', '5', ?, now())", img.ID).Error)
	require.NoError(t, discover.MigrateSaves(ctx.DB, false))
	require.Empty(t, into[[]discoverapi.OriginResponse](ctx, ctx.discover(http.MethodGet, fmt.Sprintf("/images/%d/origins", img.ID), "", 2), http.StatusOK))
	require.NoError(t, discover.MigrateSaves(ctx.DB, true))
	require.Len(t, into[[]discoverapi.OriginResponse](ctx, ctx.discover(http.MethodGet, fmt.Sprintf("/images/%d/origins", img.ID), "", 2), http.StatusOK), 1)
}
