package helpers

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"reflect"
	"server/internal/api/auth"
	"server/internal/errors"
	"server/internal/user"
	"strconv"

	"github.com/gin-gonic/gin"
)

type EntityService[T any] interface {
	Get(ctx context.Context, id uint) (T, error)
}

func ParseID(c *gin.Context) (uint, error) {
	idStr := c.Param("id")
	id64, err := strconv.ParseUint(idStr, 10, strconv.IntSize)
	if err != nil {
		return 0, errors.WrapBadRequest(err)
	}

	return uint(id64), nil
}

func WriteFilePart(w *multipart.Writer, fieldName string, filename string, contentType string, content []byte) error {
	if fieldName == "" || filename == "" || len(content) == 0 {
		return fmt.Errorf("bad file data provided")
	}

	part, err := w.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, filename)},
		"Content-Type":        {contentType},
	})
	if err != nil {
		return fmt.Errorf("failed to create form part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		return fmt.Errorf("failed to write part content: %v", err)
	}

	return nil
}

func RespondJSON(c *gin.Context, status int, data any) {
	if data == nil {
		data = gin.H{}
		status = http.StatusNoContent
	}
	c.JSON(status, data)
}

func WithUser(c *gin.Context, fn func(*user.User) error) {
	user, err := auth.GetUserFromContext(c)
	if err != nil {
		errors.RespondError(c, errors.WrapUnauthorized(err))
		return
	}
	if err := fn(user); err != nil {
		errors.RespondError(c, err)
	}
}

func WithQuery[Q any](c *gin.Context, parseFn func(*gin.Context) (Q, error), fn func(Q) error) {
	query, err := parseFn(c)
	if err != nil {
		errors.RespondError(c, errors.WrapBadRequest(err))
		return
	}
	if err := fn(query); err != nil {
		errors.RespondError(c, err)
	}
}

func WithUserAndQuery[Q any](c *gin.Context, parseFn func(*gin.Context) (Q, error), fn func(*user.User, Q) error) {
	user, err := auth.GetUserFromContext(c)
	if err != nil {
		errors.RespondError(c, errors.WrapUnauthorized(err))
		return
	}
	query, err := parseFn(c)
	if err != nil {
		errors.RespondError(c, errors.WrapBadRequest(err))
		return
	}
	if err := fn(user, query); err != nil {
		errors.RespondError(c, err)
	}
}

// MaxPageLimit caps how many items one list request can return.
const MaxPageLimit = 100

func GetCursorLimit(c *gin.Context) (cursor, limit int, err error) {
	cursorStr := c.Query("cursor")
	limitStr := c.Query("limit")

	cursor = 0
	limit = 50

	if cursorStr != "" {
		cursor, err = strconv.Atoi(cursorStr)
		if err != nil {
			return 0, 0, errors.WrapBadRequest(fmt.Errorf("invalid cursor parameter: %w", err))
		}
		if cursor < 0 {
			return 0, 0, errors.WrapBadRequest(fmt.Errorf("cursor must not be negative"))
		}
	}

	if limitStr != "" {
		limit, err = strconv.Atoi(limitStr)
		if err != nil {
			return 0, 0, errors.WrapBadRequest(fmt.Errorf("invalid limit parameter: %w", err))
		}
		// Zero and negative limits would disable paging in the queries.
		if limit < 1 {
			return 0, 0, errors.WrapBadRequest(fmt.Errorf("limit must be at least 1"))
		}
		limit = min(limit, MaxPageLimit)
	}
	return cursor, limit, nil
}

func GetJSON[T any](c *gin.Context, dst *T, requiredFields ...string) error {
	if err := c.ShouldBindJSON(dst); err != nil {
		return errors.WrapBadRequest(err)
	}
	v := reflect.ValueOf(dst).Elem()
	for _, field := range requiredFields {
		f := v.FieldByName(field)
		if f.IsValid() && f.Kind() == reflect.String && f.String() == "" {
			return errors.WrapBadRequest(fmt.Errorf("field %s is required", field))
		}
	}
	return nil
}

func HandleList[T any](c *gin.Context, fetch func(cursor, limit int) ([]T, error), toResponse func(*T) any) {
	cursor, limit, err := GetCursorLimit(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}

	items, err := fetch(cursor, limit)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	resp := make([]any, len(items))
	for i, item := range items {
		resp[i] = toResponse(&item)
	}
	RespondJSON(c, http.StatusOK, resp)
}

func HandleStream(c *gin.Context, fetch func(ctx context.Context) (io.ReadCloser, any, error), contentType func(any) string) {
	body, meta, err := fetch(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	defer body.Close()

	if contentType != nil && meta != nil {
		c.Header("Content-Type", contentType(meta))
	}
	io.Copy(c.Writer, body)
}

func HandleBatch[T any, R any](
	c *gin.Context,
	items []T,
	process func(T) (R, error),
	toResponse func(R) any,
	created bool,
) {
	var successes []R
	var failures []struct {
		Key   string `json:"key"`
		Error string `json:"error"`
	}

	for _, item := range items {
		res, err := process(item)
		if err != nil {
			key := extractKey(item)
			failures = append(failures, struct {
				Key   string `json:"key"`
				Error string `json:"error"`
			}{Key: key, Error: err.Error()})
			continue
		}
		successes = append(successes, res)
	}

	resp := struct {
		Successes []R `json:"successes"`
		Failures  []struct {
			Key   string `json:"key"`
			Error string `json:"error"`
		} `json:"failures,omitempty"`
	}{
		Successes: successes,
		Failures:  failures,
	}

	if len(failures) > 0 && len(successes) == 0 {
		RespondJSON(c, http.StatusBadRequest, resp)
		return
	}

	if len(failures) > 0 {
		RespondJSON(c, http.StatusMultiStatus, resp)
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	RespondJSON(c, status, resp)
}

func extractKey(item any) string {
	v := reflect.ValueOf(item)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return ""
	}
	for _, fieldName := range []string{"Name", "ID", "Hash", "Key", "Filename"} {
		f := v.FieldByName(fieldName)
		if f.IsValid() && f.CanInterface() {
			return fmt.Sprintf("%v", f.Interface())
		}
	}
	return ""
}
