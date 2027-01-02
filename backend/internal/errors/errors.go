package errors

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	ErrInternalServer   = errors.New("internal server error")
	ErrPermissionDenied = errors.New("permission denied")
	ErrNotFound         = errors.New("not found")
	ErrBadRequest       = errors.New("bad request")
	ErrUnauthorized     = errors.New("unauthorized")

	ErrUnsupportedFormat = errors.New("unsupported format")
	ErrDuplicateName     = errors.New("name already exists")
	ErrDuplicateHash     = errors.New("hash already exists")
	ErrDuplicateImage    = errors.New("image already exists")
	ErrSimilarImage      = errors.New("image looks like an existing one")
	ErrAlreadyExists     = errors.New("image is already on this board")
	ErrConflict          = errors.New("change can no longer be reverted")
	ErrUploadRateLimited = errors.New("upload limit reached: 50 images per hour")
	ErrUnavailable       = errors.New("the source is not available")
	ErrDatabaseDown      = errors.New("the server cannot reach its database, try again later")
	// The frontend looks for this text, see lib/api/error.ts.
	ErrEmbeddingsOffline = errors.New("search by image content is offline")
	ErrInvalidVisibility = fmt.Errorf("%w: visibility has to be private, unlisted or public", ErrBadRequest)
)

type ErrorResponse struct {
	Error string `json:"error"`
} // @name ErrorResponse

func RespondError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	msg := err.Error()

	switch {
	case errors.Is(err, ErrInternalServer):
		status = http.StatusInternalServerError

	case errors.Is(err, ErrNotFound),
		errors.Is(err, gorm.ErrRecordNotFound):
		status = http.StatusNotFound

	case errors.Is(err, ErrPermissionDenied):
		status = http.StatusForbidden

	case errors.Is(err, ErrUnsupportedFormat),
		errors.Is(err, ErrDuplicateHash),
		errors.Is(err, ErrDuplicateName),
		errors.Is(err, ErrBadRequest):
		status = http.StatusBadRequest

	case errors.Is(err, ErrUnauthorized):
		status = http.StatusUnauthorized

	case errors.Is(err, ErrAlreadyExists), errors.Is(err, ErrDuplicateImage), errors.Is(err, ErrSimilarImage), errors.Is(err, ErrConflict):
		status = http.StatusConflict

	case errors.Is(err, ErrUploadRateLimited):
		status = http.StatusTooManyRequests

	case errors.Is(err, ErrEmbeddingsOffline):
		status = http.StatusServiceUnavailable
		msg = ErrEmbeddingsOffline.Error()

	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrDatabaseDown):
		status = http.StatusServiceUnavailable
	}

	c.JSON(status, ErrorResponse{Error: msg})
}
