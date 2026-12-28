package http_integration_tests

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"server/internal/access"
	userapi "server/internal/api/user"
	"server/internal/board"
	"server/internal/image"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

func (c *TestContext) dav(method, path, password string, headers ...string) *httptest.ResponseRecorder {
	c.T.Helper()
	req := httptest.NewRequest(method, (&url.URL{Path: path}).String(), nil)
	if password != "" {
		req.SetBasicAuth("anything", password)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	c.Router.ServeHTTP(rec, req)
	return rec
}

// folder lists what is in a folder, with sizes.
func (c *TestContext) folder(path, password string) map[string]int64 {
	c.T.Helper()
	rec := c.dav("PROPFIND", path, password, "Depth", "1")
	c.AssertStatus(rec, http.StatusMultiStatus)
	var result struct {
		Responses []struct {
			Href string `xml:"href"`
			Size int64  `xml:"propstat>prop>getcontentlength"`
		} `xml:"response"`
	}
	require.NoError(c.T, xml.Unmarshal(rec.Body.Bytes(), &result), rec.Body.String())
	files := map[string]int64{}
	for _, response := range result.Responses[1:] { // The first one is the folder.
		name, err := url.PathUnescape(response.Href)
		require.NoError(c.T, err)
		files[name] = response.Size
	}
	return files
}

func (c *TestContext) folderPassword(userID uint64) string {
	c.T.Helper()
	return into[userapi.FolderPasswordResponse](c, c.request(http.MethodPost, "/user/me/folder-password", "", userID), http.StatusOK).Password
}

func TestFolder(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	ctx.SeedTags("cat", "a/b", "secret", "unused")
	const alice, bob = 4, 5

	shared := ctx.add("shared cat", 20, access.Public, alice, "cat")
	private := ctx.add("private", 40, access.Private, alice, "cat", "secret", "a/b")
	unlisted := ctx.add("", 60, access.Unlisted, alice)

	as := access.As(t.Context(), alice)
	newBoard := func(req board.BoardCreateRequest, images ...*image.ImageMetadata) *board.Board {
		created, err := ctx.App.BoardService.Create(as, alice, &req)
		require.NoError(t, err)
		for _, img := range images {
			_, err := ctx.App.BoardService.AddImage(as, created.ID, img.ID, alice)
			require.NoError(t, err)
		}
		return created
	}
	pets := newBoard(board.BoardCreateRequest{Name: "Folder Pets"}, shared, private, unlisted)
	smart := newBoard(board.BoardCreateRequest{Name: "Folder Smart", Search: &board.Search{Tags: []string{"cat"}}})
	hidden := newBoard(board.BoardCreateRequest{Name: "Folder Hidden", Visibility: access.Private}, shared)
	t.Cleanup(func() {
		for _, b := range []*board.Board{pets, smart, hidden} {
			_ = ctx.App.BoardService.Delete(as, alice, b.ID)
		}
	})

	sharedName := "shared cat.png"
	privateName := "private.png"
	unlistedName := fmt.Sprintf("%d.png", unlisted.ID)
	content := testutil.MakeTestPNG(t, 20, 20)
	alices, bobs := ctx.folderPassword(alice), ctx.folderPassword(bob)

	t.Run("needs the password", func(t *testing.T) {
		ctx.AssertStatus(ctx.request(http.MethodPost, "/user/me/folder-password", "", 0), http.StatusUnauthorized)
		for _, password := range []string{"", "wrong"} {
			rec := ctx.dav("PROPFIND", "/dav/", password, "Depth", "0")
			ctx.AssertStatus(rec, http.StatusUnauthorized)
			require.Contains(t, rec.Header().Get("WWW-Authenticate"), "Basic")
		}
	})

	t.Run("lists what the user may see", func(t *testing.T) {
		require.Equal(t, map[string]int64{"/dav/All images/": 0, "/dav/My images/": 0, "/dav/Boards/": 0, "/dav/Tags/": 0}, ctx.folder("/dav/", bobs))
		require.Equal(t, map[string]int64{"/dav/All images/" + sharedName: int64(len(content))}, ctx.folder("/dav/All images/", bobs))
		require.Len(t, ctx.folder("/dav/All images/", alices), 3)

		require.NotContains(t, ctx.folder("/dav/Boards/", bobs), "/dav/Boards/"+hidden.Slug+"/")
		require.Contains(t, ctx.folder("/dav/Boards/", alices), "/dav/Boards/"+hidden.Slug+"/")
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/Boards/"+hidden.Slug, bobs, "Depth", "1"), http.StatusNotFound)

		inPets := ctx.folder("/dav/Boards/"+pets.Slug, bobs)
		require.Len(t, inPets, 2)
		require.Contains(t, inPets, "/dav/Boards/"+pets.Slug+"/"+unlistedName)
		require.Contains(t, ctx.folder("/dav/Boards/"+smart.Slug, bobs), "/dav/Boards/"+smart.Slug+"/"+sharedName)
	})

	t.Run("has own images and tags", func(t *testing.T) {
		require.Len(t, ctx.folder("/dav/My images/", alices), 3)
		require.Empty(t, ctx.folder("/dav/My images/", bobs))

		// Only tags with images that the user can find.
		require.Equal(t, map[string]int64{"/dav/Tags/cat/": 0}, ctx.folder("/dav/Tags/", bobs))
		require.Equal(t, map[string]int64{"/dav/Tags/cat/": 0, "/dav/Tags/secret/": 0, "/dav/Tags/a_b/": 0}, ctx.folder("/dav/Tags/", alices))
		require.Equal(t, map[string]int64{"/dav/Tags/cat/" + sharedName: int64(len(content))}, ctx.folder("/dav/Tags/cat", bobs))
		require.Len(t, ctx.folder("/dav/Tags/cat", alices), 2)
		require.Contains(t, ctx.folder("/dav/Tags/a_b", alices), "/dav/Tags/a_b/"+privateName)
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/Tags/secret", bobs, "Depth", "1"), http.StatusNotFound)
	})

	t.Run("serves files", func(t *testing.T) {
		for _, folder := range []string{"All images", "Tags/cat", "Boards/" + pets.Slug, "Boards/" + smart.Slug} {
			rec := ctx.dav(http.MethodGet, "/dav/"+folder+"/"+sharedName, bobs)
			ctx.AssertStatus(rec, http.StatusOK)
			require.Equal(t, content, rec.Body.Bytes())
			require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
			require.Contains(t, rec.Header().Get("Cache-Control"), "private")
		}
		// An unlisted image is only seen on the board.
		ctx.AssertStatus(ctx.dav(http.MethodGet, "/dav/Boards/"+pets.Slug+"/"+unlistedName, bobs), http.StatusOK)
		for _, path := range []string{"All images/" + unlistedName, "All images/" + privateName, "Boards/" + pets.Slug + "/" + privateName,
			"All images/other.png", "All images/" + sharedName + "/x", "All images/desktop.ini", "Other", "Boards/" + pets.Slug + "/a/b"} {
			ctx.AssertStatus(ctx.dav(http.MethodGet, "/dav/"+path, bobs), http.StatusNotFound)
		}
	})

	t.Run("serves parts and HEAD", func(t *testing.T) {
		rec := ctx.dav(http.MethodGet, "/dav/All images/"+sharedName, bobs, "Range", "bytes=10-19")
		ctx.AssertStatus(rec, http.StatusPartialContent)
		require.Equal(t, content[10:20], rec.Body.Bytes())

		rec = ctx.dav(http.MethodHead, "/dav/All images/"+sharedName, bobs)
		ctx.AssertStatus(rec, http.StatusOK)
		require.Zero(t, rec.Body.Len())
		require.Equal(t, fmt.Sprint(len(content)), rec.Header().Get("Content-Length"))
	})

	t.Run("cannot be changed or listed at once", func(t *testing.T) {
		for _, method := range []string{http.MethodPut, http.MethodDelete, "MOVE", "MKCOL", "LOCK"} {
			ctx.AssertStatus(ctx.dav(method, "/dav/All images/"+sharedName, alices), http.StatusMethodNotAllowed)
		}
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/", alices), http.StatusForbidden)
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/", alices, "Depth", "infinity"), http.StatusForbidden)
		require.Equal(t, "1", ctx.dav(http.MethodOptions, "/dav/", "").Header().Get("DAV"))
	})

	t.Run("tells images with the same name apart", func(t *testing.T) {
		// Private, so that it only changes what its owner sees.
		same := ctx.add("Shared Cat", 80, access.Private, bob)
		require.Equal(t, 2, len(ctx.folder("/dav/All images/", bobs)))
		ctx.AssertStatus(ctx.dav(http.MethodGet, "/dav/All images/"+sharedName, bobs), http.StatusNotFound)
		for _, name := range []string{fmt.Sprintf("shared cat-%d.png", shared.ID), fmt.Sprintf("Shared Cat-%d.png", same.ID)} {
			ctx.AssertStatus(ctx.dav(http.MethodGet, "/dav/All images/"+name, bobs), http.StatusOK)
		}
		ctx.AssertStatus(ctx.dav(http.MethodGet, "/dav/All images/"+sharedName, alices), http.StatusOK)
		require.NoError(t, ctx.ImageService.Delete(access.As(t.Context(), bob), bob, same.ID))
	})

	t.Run("knows the size of older images", func(t *testing.T) {
		require.NoError(t, ctx.DB.Exec("UPDATE image_metadata SET file_size = 0").Error)
		require.Equal(t, int64(len(content)), ctx.folder("/dav/All images/", bobs)["/dav/All images/"+sharedName])

		images := image.NewImageRepository(ctx.DB)
		system := access.System(context.Background())
		require.NoError(t, image.BackfillFileSizes(system, images, ctx.Storage))
		files, err := images.Files(system, &image.Query{})
		require.NoError(t, err)
		require.Len(t, files, 3)
		for _, file := range files {
			require.NotZero(t, file.FileSize)
		}
	})

	t.Run("a password can be replaced and removed", func(t *testing.T) {
		replaced := ctx.folderPassword(bob)
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/", bobs, "Depth", "0"), http.StatusUnauthorized)
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/", replaced, "Depth", "0"), http.StatusMultiStatus)
		ctx.AssertStatus(ctx.request(http.MethodDelete, "/user/me/folder-password", "", bob), http.StatusNoContent)
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/", replaced, "Depth", "0"), http.StatusUnauthorized)
		ctx.AssertStatus(ctx.dav("PROPFIND", "/dav/", alices, "Depth", "0"), http.StatusMultiStatus)
	})
}
