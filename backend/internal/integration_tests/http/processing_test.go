package http_integration_tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	imgapi "server/internal/api/image"
	"server/internal/database"
	"server/internal/integration_tests"
	"server/internal/processing"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func TestGetImageProcessing(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	db, err := database.InitGorm(postgres.Open(integration_tests.SharedDSN), &gorm.Config{})
	require.NoError(t, err)

	img := ctx.SeedImage(imgapi.ImagePostRequest{Name: "test.png"}, testutil.MakeUniqueTestPNG(t, 10, 10, 1), 2)
	job := func() *gorm.DB { return db.Model(&processing.Job{}).Where("image_id = ?", img.ID) }
	get := func(id uint, userID uint64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/image/%d/processing", id), nil)
		if userID != 0 {
			req = WithTestUser(req, userID)
		}
		rec := httptest.NewRecorder()
		ctx.Router.ServeHTTP(rec, req)
		return rec
	}
	status := func() imgapi.ProcessingResponse {
		rec := get(uint(img.ID), 1)
		ctx.AssertStatus(rec, http.StatusOK)
		var body imgapi.ProcessingResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}

	ctx.AssertStatus(get(uint(img.ID), 0), http.StatusUnauthorized)
	ctx.AssertStatus(get(uint(img.ID), 2), http.StatusForbidden) // the uploader
	ctx.AssertStatus(get(99999, 1), http.StatusNotFound)

	pending := status()
	require.Equal(t, processing.Pending, pending.Status)
	require.NotEmpty(t, pending.NextAttemptAt)

	// The worker holds the row lock while it processes the image.
	tx := db.Begin()
	var locked processing.Job
	require.NoError(t, tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("image_id = ?", img.ID).Take(&locked).Error)
	running := status()
	require.NoError(t, tx.Rollback().Error)
	require.Equal(t, processing.Running, running.Status)
	require.Empty(t, running.NextAttemptAt)

	require.NoError(t, job().Updates(map[string]any{"status": processing.Failed, "attempts": 5, "last_error": "service down"}).Error)
	failed := status()
	require.Equal(t, processing.Failed, failed.Status)
	require.EqualValues(t, 5, failed.Attempts)
	require.Equal(t, "service down", failed.LastError)

	require.NoError(t, db.Where("image_id = ?", img.ID).Delete(&processing.Job{}).Error)
	require.Equal(t, "pending", status().Status) // falls back to the image's own status
}
