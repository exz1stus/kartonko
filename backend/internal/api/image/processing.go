package image

import (
	goerrors "errors"
	"net/http"
	"server/internal/api/helpers"
	"server/internal/errors"
	"server/internal/processing"
	"server/internal/user"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ProcessingResponse struct {
	Status        string `json:"status" enums:"pending,running,ready,failed,cancelled"`
	Attempts      uint   `json:"attempts"`
	LastError     string `json:"last_error"`
	NextAttemptAt string `json:"next_attempt_at,omitempty" validate:"optional"`
	UpdatedAt     string `json:"updated_at,omitempty" validate:"optional"`
} // @name ImageProcessing

// GetImageProcessing godoc
// @Summary Gets the processing status of an image
// @Description Returns the state of the image's background job. Moderators only.
// @Tags images
// @Produce json
// @Param id path uint64 true "Image ID"
// @Success 200 {object} ProcessingResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/{id}/processing [get]
// @ID GetImageProcessing
func (h *Handler) GetImageProcessing(c *gin.Context) {
	helpers.WithUser(c, func(actor *user.User) error {
		if !actor.IsModerator() {
			return errors.ErrPermissionDenied
		}
		id, err := helpers.ParseID(c)
		if err != nil {
			return err
		}
		img, err := h.imageService.Get(c, id)
		if err != nil {
			return err
		}

		job, err := h.processing.Get(c, id)
		if goerrors.Is(err, gorm.ErrRecordNotFound) {
			// Images uploaded before the job queue existed have no job.
			c.JSON(http.StatusOK, ProcessingResponse{Status: img.EmbeddingStatus})
			return nil
		}
		if err != nil {
			return err
		}

		response := ProcessingResponse{
			Status:    job.Status,
			Attempts:  job.Attempts,
			LastError: job.LastError,
			UpdatedAt: job.UpdatedAt.Format(TimeFormat),
		}
		if job.Status == processing.Pending || job.Status == processing.Failed {
			response.NextAttemptAt = job.AvailableAt.Format(TimeFormat)
		}
		c.JSON(http.StatusOK, response)
		return nil
	})
}
