package http_integration_tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	imgapi "server/internal/api/image"
	"server/internal/database"
	"server/internal/image"
	"server/internal/integration_tests"
	"server/internal/log"
	"server/internal/processing"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func (c *TestContext) replaceFile(id uint, content []byte, userID uint64) *httptest.ResponseRecorder {
	c.T.Helper()
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	require.NoError(c.T, WriteFilePart(w, "file", "edited.png", "image/png", content))
	require.NoError(c.T, w.Close())
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/image/%d/file", id), body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if userID != 0 {
		req = WithTestUser(req, userID)
	}
	rec := httptest.NewRecorder()
	c.Router.ServeHTTP(rec, req)
	return rec
}

func TestReplaceImageFile(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	db, err := database.InitGorm(postgres.Open(integration_tests.SharedDSN), &gorm.Config{})
	require.NoError(t, err)

	original := testutil.MakeUniqueTestPNG(t, 10, 10, 1)
	edited := testutil.MakeUniqueTestPNG(t, 20, 30, 2)
	img := ctx.SeedImage(imgapi.ImagePostRequest{Name: "original"}, original, 2)
	id := uint(img.ID)
	require.NoError(t, db.Model(&processing.Job{}).Where("image_id = ?", id).
		Updates(map[string]any{"status": processing.Ready, "attempts": 1}).Error)
	ctx.AssertStorageCount(2)

	// Only the uploader and moderators may replace, and only with an image.
	ctx.AssertStatus(ctx.replaceFile(id, edited, 0), http.StatusUnauthorized)
	ctx.AssertStatus(ctx.replaceFile(id, edited, 3), http.StatusForbidden)
	ctx.AssertStatus(ctx.replaceFile(99999, edited, 2), http.StatusNotFound)
	ctx.AssertStatus(ctx.replaceFile(id, []byte("not an image"), 2), http.StatusBadRequest)
	require.Equal(t, original, ctx.GetRawImage("original", 0).Body.Bytes())
	ctx.AssertStorageCount(2)

	rec := ctx.replaceFile(id, edited, 2)
	ctx.AssertStatus(rec, http.StatusOK)
	var replaced imgapi.ImageResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &replaced))
	_, stored := ctx.GetImageByName("original", 0)
	require.Equal(t, replaced, stored)
	require.Equal(t, img.ID, stored.ID)
	require.NotEqual(t, img.Hash, stored.Hash)
	width, height, err := image.GetDimensionsBytes(edited)
	require.NoError(t, err)
	require.NotEqual(t, img.Width, width)
	require.Equal(t, []uint{width, height}, []uint{stored.Width, stored.Height})
	require.Equal(t, "pending", stored.EmbeddingStatus)
	require.Equal(t, edited, ctx.GetRawImage("original", 0).Body.Bytes())
	ctx.AssertStorageCount(2) // The old file and thumbnail are gone.

	var jobs []processing.Job
	require.NoError(t, db.Where("image_id = ?", id).Find(&jobs).Error)
	require.Len(t, jobs, 1)
	require.Equal(t, processing.Pending, jobs[0].Status)
	require.Zero(t, jobs[0].Attempts)
	var logged int64
	require.NoError(t, db.Model(&log.AuditEntry{}).Where("action = 'replace' AND affected_obj_id = ?", id).Count(&logged).Error)
	require.EqualValues(t, 1, logged)

	// The same file again changes nothing, and moderators can replace too.
	ctx.AssertStatus(ctx.replaceFile(id, edited, 2), http.StatusOK)
	ctx.AssertStorageCount(2)
	ctx.AssertStatus(ctx.replaceFile(id, original, 1), http.StatusOK)
	require.Equal(t, original, ctx.GetRawImage("original", 0).Body.Bytes())

	// A file that belongs to another image is refused and stays there.
	other := ctx.SeedImage(imgapi.ImagePostRequest{Name: "other"}, edited, 2)
	ctx.AssertStatus(ctx.replaceFile(id, edited, 2), http.StatusBadRequest)
	require.Equal(t, edited, ctx.GetRawImage(other.Filename, 0).Body.Bytes())
	ctx.AssertStorageCount(4)
}
