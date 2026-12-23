package http_integration_tests

import (
	"net/http"
	"testing"

	imgapi "server/internal/api/image"
	"server/internal/image"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestImagesWithoutName(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()

	upload := func(name string, seed int) imgapi.ImageResponse {
		rec, img := ctx.UploadImageWithResponse(imgapi.ImagePostRequest{Name: name}, "image/png", testutil.MakeUniqueTestPNG(t, 10, 10, seed), 1)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		return img
	}
	first, second, named := upload("", 1), upload("  ", 2), upload("cat", 3)
	require.Empty(t, first.Filename)
	require.Empty(t, second.Filename)

	_, err := ctx.ImageService.GetByName(t.Context(), "")
	require.Error(t, err, "an empty name must not find some image without a name")
	require.Error(t, ctx.ImageService.DeleteByName(t.Context(), 1, ""))

	rename := func(id uint, name string) error {
		_, err := ctx.ImageService.Update(t.Context(), 1, id, &image.ImagePatchRequest{Filename: &name})
		return err
	}
	require.NoError(t, rename(named.ID, ""))
	stored, err := ctx.ImageService.Get(t.Context(), named.ID)
	require.NoError(t, err)
	require.Empty(t, stored.Filename, "the name is removed in the database")
	require.Equal(t, "pending", stored.EmbeddingStatus)

	require.NoError(t, rename(first.ID, "cat"))
	require.Error(t, rename(second.ID, "cat"), "names stay unique")
	ctx.AssertImageCount(3)
}
