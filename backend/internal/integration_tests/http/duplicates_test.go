package http_integration_tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	imgapi "server/internal/api/image"
	"server/internal/image"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestUploadDuplicates(t *testing.T) {
	tests := []struct {
		name      string
		score     float64
		confirmed bool
		status    int
	}{
		{"different image", 0.1, false, http.StatusCreated},
		{"similar image", 0.6, false, http.StatusConflict},
		{"similar image that is different", 0.6, true, http.StatusCreated},
		{"slightly changed image", 0.99, false, http.StatusConflict},
		{"slightly changed image that is different", 0.99, true, http.StatusCreated},
		{"same image", 1, false, http.StatusConflict},
		{"same image that is said to be different", 1, true, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cleanup := setupContext(t)
			defer cleanup()
			existing := ctx.SeedImageByName("existing")
			ctx.Embeddings.SetCompareScore(tt.score)

			request := imgapi.ImagePostRequest{Name: "copy"}
			if tt.confirmed {
				request.NotDuplicateOf = []uint{existing.ID}
			}
			content := testutil.MakeUniqueTestPNG(t, 10, 10, 5)
			rec := ctx.UploadImage(request, image.FormatPNG.MIMEType(), content, 1)
			ctx.AssertStatus(rec, tt.status)
			if tt.status == http.StatusConflict {
				var response imgapi.DuplicateErrorResponse
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
				require.Len(t, response.Duplicates, 1)
				require.Equal(t, existing.ID, response.Duplicates[0].Image.ID)
				require.Equal(t, tt.score >= image.DuplicateScore, response.Duplicates[0].Certain)
				ctx.AssertImageCount(1)
			}
		})
	}
}

// Both uploads pass the first check before either of them is saved.
func TestUploadSameImageTwiceAtOnce(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()

	var searching sync.WaitGroup
	searching.Add(2)
	ctx.Embeddings.SetOnEmbed(func() {
		searching.Done()
		searching.Wait()
	})

	content := testutil.MakeUniqueTestPNG(t, 10, 10, 5)
	codes := make([]int, 2)
	var uploads sync.WaitGroup
	for i := range codes {
		uploads.Go(func() {
			codes[i] = ctx.UploadImage(imgapi.ImagePostRequest{Name: "zesty"}, image.FormatPNG.MIMEType(), content, 1).Code
		})
	}
	uploads.Wait()

	require.ElementsMatch(t, []int{http.StatusCreated, http.StatusBadRequest}, codes)
	ctx.AssertImageCount(1)
	ctx.AssertStorageCount(2) // The rejected upload leaves the file and its thumbnail alone.
}

func TestUploadBatchReportsDuplicates(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	existing := ctx.SeedImageByName("existing")
	ctx.Embeddings.SetCompareScore(0.6)

	content := testutil.MakeUniqueTestPNG(t, 10, 10, 5)
	files := []TestFileData{{format: image.FormatPNG, content: content}}
	for _, confirmed := range []bool{false, true} {
		metadata := `{"data":[{"client_id":"a"}]}`
		if confirmed {
			metadata = fmt.Sprintf(`{"data":[{"client_id":"a","not_duplicate_of":[%d]}]}`, existing.ID)
		}
		rec := httptest.NewRecorder()
		ctx.Router.ServeHTTP(rec, WithTestUser(buildBatchUploadRequest(t, "/image/batch", metadata, files), 1))
		var response imgapi.ImagePostBatchResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
		require.Len(t, response.Results, 1)
		if confirmed {
			require.NotNil(t, response.Results[0].Image)
		} else {
			require.Nil(t, response.Results[0].Image)
			require.Equal(t, existing.ID, response.Results[0].Duplicates[0].Image.ID)
		}
	}
}

func TestPostImageDuplicates(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	existing := ctx.SeedImageByName("existing")
	ctx.Embeddings.SetCompareScore(0.6)

	check := func(content []byte, userID uint64) *httptest.ResponseRecorder {
		req := buildUploadRequest(t, "/image/duplicates", imgapi.ImagePostRequest{}, image.FormatPNG.MIMEType(), content)
		if userID != 0 {
			req = WithTestUser(req, userID)
		}
		rec := httptest.NewRecorder()
		ctx.Router.ServeHTTP(rec, req)
		return rec
	}
	for score, content := range map[float64][]byte{
		0.6: testutil.MakeUniqueTestPNG(t, 10, 10, 5),
		1:   testutil.MakeUniqueTestPNG(t, 10, 10, 0), // The same file.
	} {
		rec := check(content, 1)
		ctx.AssertStatus(rec, http.StatusOK)
		var found []imgapi.DuplicateResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &found))
		require.Len(t, found, 1)
		require.Equal(t, existing.ID, found[0].Image.ID)
		require.Equal(t, score, found[0].Score)
	}
	ctx.AssertStatus(check([]byte("not an image"), 1), http.StatusBadRequest)
	ctx.AssertStatus(check(testutil.MakeUniqueTestPNG(t, 10, 10, 5), 0), http.StatusUnauthorized)
	ctx.AssertImageCount(1)
}
