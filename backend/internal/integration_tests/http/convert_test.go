package http_integration_tests

import (
	"bytes"
	"encoding/json"
	stdimage "image"
	"net/http"
	"testing"

	imgapi "server/internal/api/image"
	"server/internal/image/convert"

	"github.com/gen2brain/webp"
	"github.com/stretchr/testify/require"
)

func TestUploadConvertsOtherFormats(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()

	img := stdimage.NewYCbCr(stdimage.Rect(0, 0, 20, 10), stdimage.YCbCrSubsampleRatio420)
	var file bytes.Buffer
	require.NoError(t, webp.Encode(&file, img))

	// The declared type is wrong, as for images saved from many websites.
	rec := ctx.UploadImage(imgapi.ImagePostRequest{Name: "mislabelled"}, "image/jpeg", file.Bytes(), 1)
	ctx.AssertStatus(rec, http.StatusCreated)

	var response imgapi.ImageResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "jpg", response.Format)
	require.Equal(t, "jpg", convert.Detect(ctx.GetRawImage("mislabelled", 0).Body.Bytes()))

	// The same file again gives the same stored file, so it is a duplicate.
	rec = ctx.UploadImage(imgapi.ImagePostRequest{Name: "again"}, "image/webp", file.Bytes(), 1)
	ctx.AssertStatus(rec, http.StatusBadRequest)
}
