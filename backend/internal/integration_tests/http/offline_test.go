package http_integration_tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	imgapi "server/internal/api/image"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/processing"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestEmbeddingsOffline(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	ctx.Embeddings.SetError(errors.ErrEmbeddingsOffline)

	content := testutil.MakeUniqueTestPNG(t, 10, 10, 5)
	rec, uploaded := ctx.UploadImageWithResponse(imgapi.ImagePostRequest{Name: "skeleton"}, image.FormatPNG.MIMEType(), content, 1)
	ctx.AssertStatus(rec, http.StatusCreated)

	rec, found := ctx.QueryImagesWithResponse("text=skeleton", 1)
	ctx.AssertStatus(rec, http.StatusOK)
	require.Len(t, found, 1, "names stay searchable")

	for _, query := range []string{"semantic=skeleton", "filter=semantic:bones", "filter=!semantic:bones"} {
		rec := ctx.QueryImages(query, 1)
		ctx.AssertStatus(rec, http.StatusServiceUnavailable)
		require.JSONEq(t, `{"error":"search by image content is offline"}`, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	ctx.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/image/%d/similar", uploaded.ID), nil))
	ctx.AssertStatus(rec, http.StatusServiceUnavailable)

	rec = httptest.NewRecorder()
	ctx.Router.ServeHTTP(rec, WithTestUser(httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/image/%d", uploaded.ID), nil), 1))
	ctx.AssertStatus(rec, http.StatusNoContent)
	ctx.AssertStorageCount(0)

	var jobs []processing.Job
	require.NoError(t, ctx.DB.Order("kind").Find(&jobs, "image_id = ?", uploaded.ID).Error)
	require.Len(t, jobs, 2)
	require.Equal(t, processing.Cancelled, jobs[0].Status)
	require.Equal(t, processing.RemovalJob, jobs[1].Kind)
	require.Equal(t, processing.Pending, jobs[1].Status)
}
