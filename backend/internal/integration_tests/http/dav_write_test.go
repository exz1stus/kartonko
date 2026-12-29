package http_integration_tests

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"server/internal/access"
	discoverapi "server/internal/api/discover"
	imgapi "server/internal/api/image"
	"server/internal/board"
	"server/internal/image"
	"server/internal/tag"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

const (
	davModerator = 1
	davAlice     = 4
	davBob       = 5
)

// davClient is the folder of one user.
type davClient struct {
	*TestContext
	userID   uint64
	password string
}

func (c *TestContext) davClient(userID uint64) davClient {
	return davClient{c, userID, c.folderPassword(userID)}
}

func davURL(path string) string { return (&url.URL{Path: "/dav/" + path}).String() }

func (c davClient) send(method, path string, body []byte, want int, headers ...string) *httptest.ResponseRecorder {
	c.T.Helper()
	req := httptest.NewRequest(method, davURL(path), bytes.NewReader(body))
	req.SetBasicAuth("anything", c.password)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	c.Router.ServeHTTP(rec, req)
	c.AssertStatus(rec, want)
	return rec
}

func (c davClient) put(path string, data []byte, want int) {
	c.T.Helper()
	c.send(http.MethodPut, path, data, want)
}

func (c davClient) transfer(method, from, to string, want int, headers ...string) {
	c.T.Helper()
	// With a port, as nginx passes on the host without it.
	c.send(method, from, nil, want, append(headers, "Destination", "http://example.com:3000"+davURL(to))...)
}

// names lists a folder.
func (c davClient) names(path string) []string {
	c.T.Helper()
	names := []string{}
	for name := range c.folder("/dav/"+path, c.password) {
		names = append(names, strings.TrimPrefix(strings.TrimSuffix(name, "/"), "/dav/"+path+"/"))
	}
	slices.Sort(names)
	return names
}

func (c davClient) image(id uint) *image.ImageMetadata {
	c.T.Helper()
	img, err := c.ImageService.Get(access.As(c.T.Context(), uint(c.userID)), id)
	require.NoError(c.T, err)
	return img
}

func (c davClient) board(name string, search *board.Search) *board.Board {
	c.T.Helper()
	as := access.As(c.T.Context(), uint(c.userID))
	created, err := c.App.BoardService.Create(as, uint(c.userID), &board.BoardCreateRequest{Name: name, Search: search})
	require.NoError(c.T, err)
	return created
}

func setupDav(t *testing.T) (ctx *TestContext, alice, bob davClient) {
	ctx, cleanup := setupContext(t)
	t.Cleanup(func() {
		require.NoError(t, ctx.DB.Exec("TRUNCATE boards, board_items CASCADE").Error)
		cleanup()
	})
	return ctx, ctx.davClient(davAlice), ctx.davClient(davBob)
}

func TestFolderUploads(t *testing.T) {
	ctx, alice, bob := setupDav(t)
	ctx.SeedTags("cat")
	alice.board("Pets", nil)
	smart := alice.board("Smart", &board.Search{Tags: []string{"cat"}})
	png := func(size int) []byte { return testutil.MakeTestPNG(t, size, size) }

	alice.put("My images/My Cat.png", png(20), http.StatusCreated)
	require.Equal(t, []string{"my_cat.png"}, alice.names("My images"))
	// The client finds it under the name it used.
	require.Equal(t, png(20), alice.send(http.MethodGet, "My images/My Cat.png", nil, http.StatusOK).Body.Bytes())
	img := alice.image(1)
	require.EqualValues(t, davAlice, img.UserID)

	t.Run("to a board and a tag", func(t *testing.T) {
		alice.put("Boards/pets/on board.png", png(40), http.StatusCreated)
		require.Equal(t, []string{"on_board.png"}, alice.names("Boards/pets"))
		alice.put("Tags/cat/tagged.png", png(60), http.StatusCreated)
		require.Equal(t, []string{"tagged.png"}, alice.names("Tags/cat"))
		require.Equal(t, []string{"my_cat.png", "on_board.png", "tagged.png"}, alice.names("My images"))
	})

	t.Run("an image that is there already is used", func(t *testing.T) {
		alice.put("Boards/pets/again.png", png(20), http.StatusCreated)
		require.Equal(t, []string{"my_cat.png", "on_board.png"}, alice.names("Boards/pets"))
		alice.put("My images/again.png", png(20), http.StatusCreated)
		require.Len(t, alice.names("My images"), 3)
		// That of somebody else is no image of Bob.
		bob.put("My images/mine.png", png(20), http.StatusConflict)
		bob.put("Tags/cat/mine.png", png(20), http.StatusForbidden)
	})

	t.Run("a name that is taken gets a number", func(t *testing.T) {
		alice.put("Boards/pets/my-cat.png", png(80), http.StatusCreated)
		alice.put("Boards/pets/my_cat.jpg", png(100), http.StatusCreated)
		require.Contains(t, alice.names("My images"), "mycat.png")
		require.Contains(t, alice.names("My images"), "my_cat_2.png")
	})

	t.Run("not everywhere and not everything", func(t *testing.T) {
		before := len(alice.names("All images"))
		bob.put("Boards/pets/x.png", png(120), http.StatusForbidden)
		alice.put("Boards/"+smart.Slug+"/x.png", png(120), http.StatusForbidden)
		alice.put("All images/x.png", png(120), http.StatusForbidden)
		alice.put("x.png", png(120), http.StatusForbidden)
		alice.put("Boards/x.png", png(120), http.StatusForbidden)
		alice.put("Boards/none/x.png", png(120), http.StatusConflict)
		alice.put("My images/notes.txt", []byte("notes"), http.StatusUnsupportedMediaType)
		alice.put("My images/fake.png", []byte("notes"), http.StatusUnsupportedMediaType)
		alice.send(http.MethodPut, "My images/x.png", png(120), http.StatusBadRequest, "Content-Range", "bytes 0-1/2")
		ctx.AssertStatus(ctx.dav(http.MethodPut, "/dav/My images/x.png", "wrong"), http.StatusUnauthorized)
		require.Len(t, alice.names("All images"), before)
	})

	t.Run("a converted file has the size that was sent", func(t *testing.T) {
		data, err := os.ReadFile("../../image/convert/testdata/animated.webp")
		require.NoError(t, err)
		alice.put("Boards/pets/moving.webp", data, http.StatusCreated)
		require.Contains(t, alice.names("Boards/pets"), "moving.gif")
		check := func(depth string) string {
			return alice.send("PROPFIND", "Boards/pets/moving.webp", nil, http.StatusMultiStatus, "Depth", depth).Body.String()
		}
		size := fmt.Sprintf("<D:getcontentlength>%d<", len(data))
		require.Contains(t, check("0"), size)
		require.NotContains(t, check("1"), size)
		got := alice.send(http.MethodGet, "Boards/pets/moving.webp", nil, http.StatusOK)
		require.Equal(t, "image/gif", got.Header().Get("Content-Type"))
	})
}

func TestFolderReplacesFiles(t *testing.T) {
	ctx, alice, bob := setupDav(t)
	png := func(size int) []byte { return testutil.MakeTestPNG(t, size, size) }
	img := ctx.add("cat", 20, access.Public, davAlice)
	width := func() uint { return alice.image(img.ID).Width }

	alice.put("My images/cat.png", png(40), http.StatusNoContent)
	require.EqualValues(t, 40, width())

	bob.put("All images/cat.png", png(60), http.StatusForbidden)
	require.EqualValues(t, 40, width())
	ctx.davClient(davModerator).put("All images/cat.png", png(60), http.StatusNoContent)
	require.EqualValues(t, 60, width())

	t.Run("not with nothing or something else", func(t *testing.T) {
		alice.put("My images/cat.png", nil, http.StatusNoContent)
		alice.put("My images/cat.png", []byte("text"), http.StatusUnsupportedMediaType)
		alice.send(http.MethodPut, "My images/cat.png", png(80), http.StatusPreconditionFailed, "If-None-Match", "*")
		alice.send(http.MethodPut, "My images/cat.png", png(80), http.StatusPreconditionFailed, "If-Match", `"old"`)
		require.EqualValues(t, 60, width())
	})

	t.Run("through a temporary file", func(t *testing.T) {
		alice.put("My images/cat.png.Xy12", png(100), http.StatusCreated)
		require.Equal(t, []string{"cat.png", "cat.png.Xy12"}, alice.names("My images"))
		require.Equal(t, []string{"cat.png"}, bob.names("All images"))
		alice.send("PROPFIND", "My images/cat.png.Xy12", nil, http.StatusMultiStatus, "Depth", "0")
		bob.send("PROPFIND", "All images/cat.png.Xy12", nil, http.StatusNotFound, "Depth", "0")
		alice.transfer("MOVE", "My images/cat.png.Xy12", "My images/cat.png", http.StatusNoContent)
		require.EqualValues(t, 100, width())
		alice.send(http.MethodGet, "My images/cat.png.Xy12", nil, http.StatusNotFound)
	})

	t.Run("like Windows and macOS", func(t *testing.T) {
		lock := `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`
		rec := alice.send("LOCK", "My images/new.png", []byte(lock), http.StatusOK, "Timeout", "Second-60")
		token := rec.Header().Get("Lock-Token")
		require.NotEmpty(t, token)
		alice.put("My images/new.png", nil, http.StatusNoContent)
		require.Empty(t, alice.send(http.MethodGet, "My images/new.png", nil, http.StatusOK).Body.Bytes())
		alice.send(http.MethodPut, "My images/new.png", png(120), http.StatusCreated, "If", "("+token+")")
		alice.send("PROPPATCH", "My images/new.png", []byte(`<?xml version="1.0"?><D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><Z:Win32LastModifiedTime xmlns:Z="urn:schemas-microsoft-com:">x</Z:Win32LastModifiedTime></D:prop></D:set></D:propertyupdate>`), http.StatusMultiStatus)
		alice.send("UNLOCK", "My images/new.png", nil, http.StatusNoContent, "Lock-Token", token)
		require.Equal(t, []string{"cat.png", "new.png"}, alice.names("My images"))
		bob.send("LOCK", "Boards/x.png", []byte(lock), http.StatusForbidden)
	})
}

func TestFolderMovesImages(t *testing.T) {
	ctx, alice, bob := setupDav(t)
	ctx.SeedTags("cat", "dog")
	img := ctx.add("cat", 20, access.Public, davAlice, "dog")
	other := ctx.add("other", 40, access.Public, davAlice)
	alice.board("Pets", nil)
	alice.board("Zoo", nil)
	bob.board("Bobs", nil)
	smart := alice.board("Smart", &board.Search{Tags: []string{"dog"}})
	tags := func() []string {
		names := tag.TagsToStrings(alice.image(img.ID).Tags)
		slices.Sort(names)
		return names
	}

	t.Run("copy", func(t *testing.T) {
		alice.transfer("COPY", "All images/cat.png", "Boards/pets/cat.png", http.StatusCreated)
		alice.transfer("COPY", "All images/cat.png", "Boards/pets/cat.png", http.StatusNoContent)
		alice.transfer("COPY", "All images/cat.png", "Boards/pets/cat.png", http.StatusPreconditionFailed, "Overwrite", "F")
		alice.transfer("COPY", "Boards/pets/cat.png", "Tags/cat/cat.png", http.StatusCreated)
		require.Equal(t, []string{"cat", "dog"}, tags())

		// Bob can put the image on a board, but not change it.
		bob.transfer("COPY", "All images/cat.png", "Boards/bobs/cat.png", http.StatusCreated)
		bob.transfer("COPY", "All images/cat.png", "Boards/pets/x.png", http.StatusForbidden)
		bob.transfer("COPY", "All images/other.png", "Tags/cat/other.png", http.StatusForbidden)
		bob.transfer("COPY", "All images/cat.png", "My images/cat.png", http.StatusConflict)
		// Another image is never overwritten.
		alice.transfer("COPY", "All images/other.png", "Boards/pets/cat.png", http.StatusConflict)
		alice.transfer("COPY", "All images/cat.png", "All images/copy.png", http.StatusConflict)
		alice.send("COPY", "All images/cat.png", nil, http.StatusBadGateway, "Destination", "http://evil.example/dav/Boards/pets/x.png")
	})

	t.Run("move", func(t *testing.T) {
		alice.transfer("MOVE", "Boards/pets/cat.png", "Boards/zoo/cat.png", http.StatusCreated)
		require.Empty(t, alice.names("Boards/pets"))
		require.Equal(t, []string{"cat.png"}, alice.names("Boards/zoo"))
		alice.transfer("MOVE", "Tags/cat/cat.png", "Boards/pets/cat.png", http.StatusCreated)
		require.Equal(t, []string{"dog"}, tags())
		// Nothing can leave these, so it stays there too.
		alice.transfer("MOVE", "All images/other.png", "Boards/pets/other.png", http.StatusCreated)
		alice.transfer("MOVE", "Boards/"+smart.Slug+"/cat.png", "Tags/cat/cat.png", http.StatusCreated)
		require.Contains(t, alice.names("All images"), "other.png")
		require.Equal(t, []string{"cat", "dog"}, tags())
		// Bob cannot take it off the board of Alice, and then gets no half of it.
		bob.transfer("MOVE", "Boards/pets/other.png", "Boards/bobs/other.png", http.StatusForbidden)
		require.Equal(t, []string{"cat.png"}, bob.names("Boards/bobs"))
	})

	t.Run("rename", func(t *testing.T) {
		alice.transfer("MOVE", "Boards/pets/cat.png", "Boards/pets/Big Cat.png", http.StatusCreated)
		require.Equal(t, "big_cat", alice.image(img.ID).Filename)
		alice.send(http.MethodGet, "Boards/pets/Big Cat.png", nil, http.StatusOK)
		bob.transfer("MOVE", "All images/big_cat.png", "All images/bobs.png", http.StatusForbidden)
		alice.transfer("MOVE", "All images/big_cat.png", "All images/big_cat.jpg", http.StatusBadRequest)
		alice.transfer("MOVE", "All images/big_cat.png", "All images/big_cat.png~", http.StatusUnsupportedMediaType)
		alice.transfer("MOVE", "All images/big_cat.png", "All images/other.png", http.StatusConflict)
		require.Equal(t, "big_cat", alice.image(img.ID).Filename)
	})

	t.Run("delete", func(t *testing.T) {
		bob.send(http.MethodDelete, "Boards/pets/other.png", nil, http.StatusForbidden)
		bob.send(http.MethodDelete, "Tags/cat/big_cat.png", nil, http.StatusForbidden)
		alice.send(http.MethodDelete, "Boards/pets/other.png", nil, http.StatusNoContent)
		require.Equal(t, []string{"big_cat.png"}, alice.names("Boards/pets"))
		alice.send(http.MethodDelete, "Tags/cat/big_cat.png", nil, http.StatusNoContent)
		alice.send(http.MethodDelete, "Tags/dog/big_cat.png", nil, http.StatusNoContent)
		require.Empty(t, tags())

		// Nothing is deleted from the server, and no folder.
		for _, path := range []string{"All images/other.png", "My images/other.png", "Boards/pets", "Tags/cat", "Boards", ""} {
			alice.send(http.MethodDelete, path, nil, http.StatusForbidden)
		}
		alice.send(http.MethodDelete, "All images/none.png", nil, http.StatusNotFound)
		require.Equal(t, "other", alice.image(other.ID).Filename)
	})
}

func TestFolderMakesFolders(t *testing.T) {
	ctx, alice, bob := setupDav(t)
	png := testutil.MakeTestPNG(t, 20, 20)

	alice.send("MKCOL", "Boards/My Cats", nil, http.StatusCreated)
	require.Equal(t, []string{"my-cats"}, alice.names("Boards"))
	alice.send("MKCOL", "Boards/My Cats", nil, http.StatusPreconditionFailed)
	// The client goes on with the name it used.
	alice.put("Boards/My Cats/cat.png", png, http.StatusCreated)
	require.Equal(t, []string{"cat.png"}, alice.names("Boards/my-cats"))

	alice.send("MKCOL", "Tags/Big Cat", nil, http.StatusCreated)
	require.Equal(t, []string{"big_cat"}, alice.names("Tags"))
	alice.transfer("COPY", "All images/cat.png", "Tags/Big Cat/cat.png", http.StatusCreated)
	require.Equal(t, []string{"cat.png"}, alice.names("Tags/big_cat"))

	for _, path := range []string{"New", "My images/New", "Boards/my-cats/New"} {
		alice.send("MKCOL", path, nil, http.StatusForbidden)
	}

	// Windows makes "New folder" and renames it.
	alice.send("MKCOL", "Boards/New folder", nil, http.StatusCreated)
	bob.transfer("MOVE", "Boards/new-folder", "Boards/Bobs", http.StatusForbidden)
	bob.transfer("MOVE", "Tags/big_cat", "Tags/bobs", http.StatusForbidden)
	alice.transfer("MOVE", "Boards/New folder", "Boards/Dogs", http.StatusCreated)
	require.Equal(t, []string{"dogs", "my-cats"}, alice.names("Boards"))
	alice.transfer("MOVE", "Tags/big_cat", "Tags/lion", http.StatusCreated)
	require.Equal(t, []string{"lion"}, alice.names("Tags"))
	require.Equal(t, []string{"cat.png"}, alice.names("Tags/lion"))
	alice.transfer("MOVE", "Boards/dogs", "Boards/my-cats", http.StatusPreconditionFailed)
	alice.transfer("MOVE", "Boards/dogs", "Tags/dogs", http.StatusForbidden)

	var b board.Board
	require.NoError(t, ctx.DB.Where("slug = ?", "my-cats").First(&b).Error)
	require.Equal(t, "My Cats", b.Name)
	require.EqualValues(t, davAlice, b.UserID)
}

func TestFolderDeletesBeforeSaving(t *testing.T) {
	for _, score := range []float64{0.6, 1} {
		t.Run(fmt.Sprint(score), func(t *testing.T) {
			ctx, alice, bob := setupDav(t)
			alice.board("Pets", nil)
			bob.board("Bobs", nil)
			img := ctx.add("cat", 20, access.Public, davAlice)
			alice.transfer("COPY", "All images/cat.png", "Boards/pets/cat.png", http.StatusCreated)
			bob.transfer("COPY", "All images/cat.png", "Boards/bobs/cat.png", http.StatusCreated)
			ctx.Embeddings.SetCompareScore(score)
			edited := testutil.MakeUniqueTestPNG(t, 10, 10, 5)

			// Bob does not own the image, so his version cannot replace it.
			bob.send(http.MethodDelete, "Boards/bobs/cat.png", nil, http.StatusNoContent)
			// It waits in the inbox, or the image that is there is used.
			bob.put("Boards/bobs/cat.png", edited, http.StatusCreated)
			require.EqualValues(t, 20, alice.image(img.ID).Width)

			// Under another name it is no edit either.
			alice.send(http.MethodDelete, "Boards/pets/cat.png", nil, http.StatusNoContent)
			alice.put("Boards/pets/new.png", edited, http.StatusCreated)
			require.EqualValues(t, 20, alice.image(img.ID).Width)
			if score < 1 {
				alice.send(http.MethodDelete, "Boards/pets/new.png", nil, http.StatusNoContent)
			}

			alice.put("Boards/pets/cat.png.Xy12", edited, http.StatusCreated)
			alice.transfer("MOVE", "Boards/pets/cat.png.Xy12", "Boards/pets/cat.png", map[bool]int{true: http.StatusNoContent, false: http.StatusCreated}[score == 1])
			require.Equal(t, []string{"cat.png"}, alice.names("Boards/pets"))
			require.Equal(t, edited, alice.send(http.MethodGet, "Boards/pets/cat.png", nil, http.StatusOK).Body.Bytes())
			ctx.AssertImageCount(1)
		})
	}
}

func TestFolderAsksInInbox(t *testing.T) {
	ctx, alice, bob := setupDav(t)
	ctx.SeedTags("cat")
	pets := alice.board("Pets", nil)
	img := ctx.add("cat", 20, access.Public, davAlice)
	ctx.Embeddings.SetCompareScore(0.6)
	similar := func(unique int) []byte { return testutil.MakeUniqueTestPNG(t, 10, 10, unique) }
	reviews := func(c davClient) []discoverapi.ReviewResponse {
		return into[[]discoverapi.ReviewResponse](ctx, ctx.request(http.MethodGet, "/discover/review", "", c.userID), http.StatusOK)
	}
	decide := func(review discoverapi.ReviewResponse, decision string) *httptest.ResponseRecorder {
		return ctx.request(http.MethodPost, fmt.Sprintf("/discover/review/%d", review.ID), `{"decision":"`+decision+`"}`, davAlice)
	}
	records := func() (count int64) {
		require.NoError(t, ctx.DB.Table("discover_items").Count(&count).Error)
		return count
	}

	alice.put("Boards/pets/Cat.png", similar(5), http.StatusCreated)
	alice.put("Boards/pets/Cat.png", similar(5), http.StatusCreated) // Only waits once.
	ctx.AssertImageCount(1)
	// The client finds its file for now, and others do not.
	require.Equal(t, similar(5), alice.send(http.MethodGet, "Boards/pets/Cat.png", nil, http.StatusOK).Body.Bytes())
	require.Empty(t, bob.names("Boards/pets"))
	waiting := reviews(alice)
	require.Len(t, waiting, 1)
	require.Empty(t, reviews(bob))
	require.Equal(t, "Cat.png", waiting[0].Origin.Title)
	require.Equal(t, img.ID, waiting[0].Similar[0].Image.ID)
	raw := ctx.request(http.MethodGet, fmt.Sprintf("/discover/review/%d/raw", waiting[0].ID), "", davAlice)
	require.Equal(t, similar(5), raw.Body.Bytes())

	// It gets the board and a free name, and counts as an upload.
	kept := into[imgapi.ImageResponse](ctx, decide(waiting[0], "keep"), http.StatusOK)
	require.Equal(t, "cat_2", kept.Filename)
	_, err := ctx.App.BoardService.GetImage(access.As(t.Context(), davAlice), pets.ID, kept.ID, "")
	require.NoError(t, err)
	var synced bool
	require.NoError(t, ctx.DB.Table("image_metadata").Where("id = ?", kept.ID).Pluck("synced", &synced).Error)
	require.False(t, synced)
	require.Zero(t, records())

	alice.put("Tags/cat/tagged.png", similar(6), http.StatusCreated)
	tagged := into[imgapi.ImageResponse](ctx, decide(reviews(alice)[0], "keep"), http.StatusOK)
	require.Equal(t, []string{"cat"}, tagged.Tags)

	// A skipped file can be tried again, because somebody dropped it there.
	for range 2 {
		alice.put("My images/other.png", similar(7), http.StatusCreated)
		require.Len(t, reviews(alice), 1)
		ctx.AssertStatus(decide(reviews(alice)[0], "skip"), http.StatusNoContent)
		require.Zero(t, records())
	}
	ctx.AssertImageCount(3)

	alice.put("My images/better.png", similar(8), http.StatusCreated)
	replaced := into[imgapi.ImageResponse](ctx, decide(reviews(alice)[0], "replace"), http.StatusOK)
	require.Contains(t, []uint{img.ID, kept.ID, tagged.ID}, replaced.ID)
	ctx.AssertImageCount(3)
	require.Zero(t, records())

	// Not without end.
	require.NoError(t, ctx.DB.Exec(`INSERT INTO discover_items (user_id, provider, ref, item_id, status, created_at, updated_at)
		SELECT ?, 'folder', 'folder', n::text, 'review', now(), now() FROM generate_series(1, 200) n`, davAlice).Error)
	alice.put("My images/more.png", similar(9), http.StatusConflict)
}
