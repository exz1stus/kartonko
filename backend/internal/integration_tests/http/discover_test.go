package http_integration_tests

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	discoverapi "server/internal/api/discover"
	imgapi "server/internal/api/image"
	"server/internal/discover"
	"server/internal/errors"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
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

func (fakeChannels) Title(_ context.Context, ref string) (string, error) {
	if ref == "missing" {
		return "", errors.ErrNotFound
	}
	return "Channel " + ref, nil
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
	for _, request := range [][2]string{{"GET", "/items"}, {"GET", "/events"}, {"GET", "/items/1/raw"}, {"POST", "/items/1/save"}, {"DELETE", ""}} {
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

	raw := ctx.discover(http.MethodGet, items+"/1/raw", "", 2)
	ctx.AssertStatus(raw, http.StatusOK)
	require.Equal(t, first, raw.Body.Bytes())
	require.Equal(t, "image/png", raw.Header().Get("Content-Type"))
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

func TestDiscoverEvents(t *testing.T) {
	ctx, cleanup := setupContext(t, fakeChannels{files: map[string][]byte{"1": nil}})
	defer cleanup()
	source := ctx.follow("channel", 2)
	server := httptest.NewServer(ctx.Router)
	defer server.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("%s/discover/sources/%d/events", server.URL, source.ID), nil)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(WithTestUser(req, 2))
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))

	var lines []string
	scanner := bufio.NewScanner(res.Body)
	for len(lines) < 5 && scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	require.Len(t, lines, 5)
	require.Equal(t, "event: page", lines[0])
	var page discoverapi.PageResponse
	require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(lines[1], "data: ")), &page))
	require.Len(t, page.Items, 1)
	require.Equal(t, []string{"", "event: status", `data: {"delayed":false}`}, lines[2:])
}
