package image

import (
	"context"
	"encoding/json"
	goerrors "errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"server/internal/api/auth"
	"server/internal/api/helpers"
	embeddings "server/internal/embedding"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/processing"
	"server/internal/tag"
	"server/internal/user"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const TimeFormat = time.RFC3339

type Handler struct {
	imageService  image.ImageService
	objectService image.ObjectService
	userService   user.UserService
	tagService    tag.TagService
	processing    processing.StatusReader
}

func NewImageHandler(
	imageService image.ImageService,
	objectService image.ObjectService,
	userService user.UserService,
	tagService tag.TagService,
	processing processing.StatusReader,
) *Handler {
	return &Handler{
		imageService:  imageService,
		objectService: objectService,
		userService:   userService,
		tagService:    tagService,
		processing:    processing,
	}
}

func getRawContentType(meta any) string {
	if img, ok := meta.(*image.ImageMetadata); ok {
		return img.ParseFormat().MIMEType()
	}
	return "application/octet-stream"
}

func handleThumbnail(c *gin.Context, fetch func(context.Context) (io.ReadCloser, any, error)) {
	helpers.HandleStream(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		body, meta, err := fetch(ctx)
		if err == nil {
			c.Header("Cache-Control", "public, max-age=300")
		}
		return body, meta, err
	}, getRawContentType)
}

func getFormatFromHeader(fileHeader *multipart.FileHeader) (image.Format, error) {
	format, err := image.FormatFromMIME(fileHeader.Header.Get("Content-Type"))
	if err != nil || !format.IsSupported() {
		return image.FormatInvalid, errors.ErrUnsupportedFormat
	}

	return format, nil
}

func getImageBytesFromHeader(fileHeader *multipart.FileHeader) ([]byte, error) {
	f, err := fileHeader.Open()
	if err != nil {
		return nil, fmt.Errorf("error opening uploaded file: %v", err)
	}
	defer f.Close()

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("error reading uploaded file: %v", err)
	}

	return data, nil
}

func HandleUpload(c *gin.Context, images image.ImageService, postRequest ImagePostRequest, fileHeader *multipart.FileHeader) (*image.ImageMetadata, error) {
	if err := isImageRequestValid(fileHeader); err != nil {
		return nil, errors.WrapBadRequest(err)
	}

	user, err := auth.GetUserFromContext(c)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnauthorized, err)
	}
	format, err := getFormatFromHeader(fileHeader)
	if err != nil {
		return nil, err
	}
	data, err := getImageBytesFromHeader(fileHeader)
	if err != nil {
		return nil, err
	}

	return images.Upload(c, user.ID, postRequest.ToUploadRequest(), format, data)
}

func HandleBatchUpload(c *gin.Context, images image.ImageService, metadata string, form *multipart.Form) (*ImagePostBatchResponse, error) {
	var batch ImagePostBatchRequest
	if err := json.Unmarshal([]byte(metadata), &batch); err != nil {
		return nil, errors.WrapBadRequest(err)
	}

	files := form.File["files"]
	if files == nil {
		return nil, errors.WrapBadRequest(fmt.Errorf("formData: no files attached"))
	}

	if len(batch.Data) != len(files) {
		return nil, errors.WrapBadRequest(fmt.Errorf("files and metadata items lenght are different"))
	}

	user, err := auth.GetUserFromContext(c)
	if err != nil {
		return nil, errors.ErrUnauthorized
	}

	response := &ImagePostBatchResponse{}

	for i, meta := range batch.Data {
		if i >= len(files) {
			response.Results = append(response.Results, ImagePostBatchResult{ClientID: meta.ClientID, Error: "No file provided for this metadata"})
			response.Failures = append(response.Failures, ImageError{
				Name:  meta.Name,
				Error: "No file provided for this metadata",
			})
			continue
		}

		if err := isImageRequestValid(files[i]); err != nil {
			response.Results = append(response.Results, ImagePostBatchResult{ClientID: meta.ClientID, Error: err.Error()})
			response.Failures = append(response.Failures, ImageError{
				Name:  meta.Name,
				Error: err.Error(),
			})
			continue
		}

		format, err := getFormatFromHeader(files[i])
		if err != nil {
			response.Results = append(response.Results, ImagePostBatchResult{ClientID: meta.ClientID, Error: err.Error()})
			response.Failures = append(response.Failures, ImageError{Name: meta.Name, Error: err.Error()})
			continue
		}
		data, err := getImageBytesFromHeader(files[i])
		if err != nil {
			response.Results = append(response.Results, ImagePostBatchResult{ClientID: meta.ClientID, Error: err.Error()})
			response.Failures = append(response.Failures, ImageError{Name: meta.Name, Error: err.Error()})
			continue
		}

		img, err := images.Upload(c, user.ID, meta.ToUploadRequest(), format, data)
		if err != nil {
			result := ImagePostBatchResult{ClientID: meta.ClientID, Error: err.Error()}
			var duplicate *image.DuplicateError
			if goerrors.As(err, &duplicate) {
				result.Duplicates = NewDuplicateResponses(duplicate.Duplicates)
			}
			response.Results = append(response.Results, result)
			response.Failures = append(response.Failures, ImageError{
				Name:  meta.Name,
				Error: err.Error(),
			})
			continue
		}

		imageResponse := NewImageResponse(img)
		response.Successes = append(response.Successes, imageResponse)
		response.Results = append(response.Results, ImagePostBatchResult{ClientID: meta.ClientID, Image: &imageResponse})
	}

	return response, nil
}

// GetImage godoc
// @Summary Gets image metadata by ID
// @Description Returns image metadata by its numeric ID
// @Tags images
// @Produce json
// @Param id path uint64 true "Image ID"
// @Success 200 {object} ImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/{id} [get]
// @ID GetImage
func (h *Handler) GetImage(c *gin.Context) {
	id, err := helpers.ParseID(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}

	item, err := h.imageService.Get(c, id)
	if err != nil {
		errors.RespondError(c, err)
		return
	}

	helpers.RespondJSON(c, http.StatusOK, NewImageResponse(item))
}

// GetImageByName godoc
// @Summary Gets image metadata by name
// @Description Returns image metadata by its name
// @Tags images
// @Produce json
// @Param name path string true "Image name"
// @Success 200 {object} ImageResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/name/{name} [get]
// @ID GetImageByName
func (h *Handler) GetImageByName(c *gin.Context) {
	img, err := h.imageService.GetByName(c, c.Param("name"))
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	helpers.RespondJSON(c, http.StatusOK, NewImageResponse(img))
}

// GetImageByHash godoc
// @Summary Gets image metadata by its unique hash
// @Description Returns image metadata by its hash
// @Tags images
// @Produce json
// @Param hash path string true "Image hash"
// @Success 200 {object} ImageResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/hash/{hash} [get]
// @ID GetImageByHash
func (h *Handler) GetImageByHash(c *gin.Context) {
	img, err := h.imageService.GetByHash(c, c.Param("hash"))
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	helpers.RespondJSON(c, http.StatusOK, NewImageResponse(img))
}

// GetRawImage godoc
// @Summary Gets raw image by ID
// @Description Returns the raw image file by its ID
// @Tags images
// @Produce application/octet-stream
// @Param id path uint64 true "Image ID"
// @Success 200 {file} binary "Raw image file"
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/{id}/raw [get]
// @ID GetRawImage
func (h *Handler) GetRawImage(c *gin.Context) {
	id, err := helpers.ParseID(c)
	if err != nil {
		errors.RespondError(c, err)
	}
	helpers.HandleStream(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		img, err := h.imageService.Get(c, id)
		if err != nil {
			return nil, nil, err
		}
		return h.objectService.GetRawImageByHash(ctx, img.Hash)
	}, getRawContentType)
}

// GetRawImageByName godoc
// @Summary Gets raw image by name
// @Description Returns the raw image file by its name
// @Tags images
// @Produce application/octet-stream
// @Param name path string true "Image name"
// @Success 200 {file} binary "Raw image file"
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/name/{name}/raw [get]
// @ID GetRawImageByName
func (h *Handler) GetRawImageByName(c *gin.Context) {
	name := c.Param("name")
	helpers.HandleStream(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		img, err := h.imageService.GetByName(c, name)
		if err != nil {
			return nil, nil, err
		}
		return h.objectService.GetRawImageByHash(ctx, img.Hash)
	}, getRawContentType)
}

// GetRawImageByHash godoc
// @Summary Gets raw image by hash
// @Description Returns the raw image file by its hash
// @Tags images
// @Produce application/octet-stream
// @Param hash path string true "Image hash"
// @Success 200 {file} binary "Raw image file"
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/hash/{hash}/raw [get]
// @ID GetRawImageByHash
func (h *Handler) GetRawImageByHash(c *gin.Context) {
	hash := c.Param("hash")
	helpers.HandleStream(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		return h.objectService.GetRawImageByHash(ctx, hash)
	}, getRawContentType)
}

// GetRawThumbnail godoc
// @Summary Gets raw image thumbnail by ID
// @Description Returns the raw thumbnail image file by its ID
// @Tags images
// @Produce application/octet-stream
// @Param id path uint64 true "Image ID thumbnail"
// @Success 200 {file} binary "Raw thumbnail image file"
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/{id}/thumb [get]
// @ID GetRawThumbnail
func (h *Handler) GetRawThumbnail(c *gin.Context) {
	id, err := helpers.ParseID(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	handleThumbnail(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		img, err := h.imageService.Get(c, id)
		if err != nil {
			return nil, nil, err
		}
		return h.objectService.GetRawThumbnailByHash(ctx, img.Hash)
	})
}

// GetRawThumbnailByName godoc
// @Summary Gets raw image thumbnail by name
// @Description Returns the raw thumbnail image file by its name
// @Tags images
// @Produce application/octet-stream
// @Param name path string true "Image thumbnail name"
// @Success 200 {file} binary "Raw thumbnail image file"
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/name/{name}/thumb [get]
// @ID GetRawThumbnailByName
func (h *Handler) GetRawThumbnailByName(c *gin.Context) {
	name := c.Param("name")
	handleThumbnail(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		img, err := h.imageService.GetByName(c, name)
		if err != nil {
			return nil, nil, err
		}
		return h.objectService.GetRawThumbnailByHash(ctx, img.Hash)
	})
}

// GetRawThumbnailByHash godoc
// @Summary Gets raw image thumbnail by hash
// @Description Returns the raw thumbnail image file by its hash
// @Tags images
// @Produce application/octet-stream
// @Param hash path string true "Image hash"
// @Success 200 {file} binary "Raw thumbnail image file"
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/hash/{hash}/thumb [get]
// @ID GetRawThumbnailByHash
func (h *Handler) GetRawThumbnailByHash(c *gin.Context) {
	hash := c.Param("hash")
	handleThumbnail(c, func(ctx context.Context) (io.ReadCloser, any, error) {
		return h.objectService.GetRawThumbnailByHash(ctx, hash)
	})
}

// GetImagesByQuery godoc
// @Summary Gets images by query
// @Description Returns a list of images matching the query parameters
// @Tags images
// @Produce json
// @Param prefix query string false "Filter by name prefix"
// @Param text query string false "Matches names, tags and image content, allowing typos and transliteration. Best match first"
// @Param semantic query string false "Description of the image content only. Best match first"
// @Param similar query string false "Vector of an image from POST /image/similar. Most similar first"
// @Param filter query string false "Expression of prefix:, tag:, user:, board:, format:, resolution: and semantic: filters with !, &, | and parentheses, such as (tag:cat | user:bob) !prefix:pin_"
// @Param tags query []string false "Comma separated or array" Example:"tags=animal,cat" or "tags=animal&tags=cat"
// @Param username query string false "Filter by username"
// @Param user_id query uint false "Filter by user ID"
// @Param cursor query int false "Pagination cursor"
// @Param limit query int false "Limit results" default(20)
// @Success 200 {array} ImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Router /image [get]
// @ID GetImagesByQuery
func (h *Handler) GetImagesByQuery(c *gin.Context) {
	helpers.WithQuery(c, h.newQueryFromContext, func(query *image.Query) error {
		images, err := h.imageService.Search(c, query)
		if err != nil {
			return err
		}
		RespondImages(c, images)
		return nil
	})
}

const (
	maxSimilarImageBytes  = 5 << 20
	maxSimilarImagePixels = 40_000_000
)

type SimilarImageResponse struct {
	// Similar is the value for the parameter of the same name.
	Similar string `json:"similar"`
} // @name SimilarImageResponse

// readSmallImage reads the file of a request that only looks at an image.
func readSmallImage(c *gin.Context) ([]byte, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSimilarImageBytes+(1<<16))
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		return nil, errors.WrapBadRequest(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, errors.WrapBadRequest(err)
	}
	width, height, err := image.GetDimensionsBytes(data)
	if err != nil || uint64(width)*uint64(height) > maxSimilarImagePixels {
		return nil, errors.ErrUnsupportedFormat
	}
	return data, nil
}

// PostImageDuplicates godoc
// @Summary Find existing copies of an image
// @Description Returns uploaded images that this one may be a copy of, even if it was recompressed, cropped or edited. Best match first. The image is not stored
// @Tags images
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "JPEG, PNG or GIF image"
// @Success 200 {array} DuplicateResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Router /image/duplicates [post]
// @ID PostImageDuplicates
func (h *Handler) PostImageDuplicates(c *gin.Context) {
	helpers.WithUser(c, func(*user.User) error {
		data, err := readSmallImage(c)
		if err != nil {
			return err
		}
		duplicates, err := h.imageService.FindDuplicates(c, data)
		if err != nil {
			return err
		}
		helpers.RespondJSON(c, http.StatusOK, NewDuplicateResponses(duplicates))
		return nil
	})
}

// PostSimilarImage godoc
// @Summary Prepare a search by image
// @Description Returns the vector of an image to search with. The image is not stored
// @Tags images
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "JPEG, PNG or GIF image"
// @Success 200 {object} SimilarImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Router /image/similar [post]
// @ID PostSimilarImage
func (h *Handler) PostSimilarImage(c *gin.Context) {
	data, err := readSmallImage(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	vector, err := h.imageService.Vector(c, data)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	helpers.RespondJSON(c, http.StatusOK, SimilarImageResponse{Similar: embeddings.EncodeVector(vector)})
}

// GetSimilarImage godoc
// @Summary Prepare a search by an uploaded image
// @Description Returns the vector of an uploaded image to search with. Not found while the image is still being processed
// @Tags images
// @Produce json
// @Param id path uint64 true "Image ID"
// @Success 200 {object} SimilarImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/{id}/similar [get]
// @ID GetSimilarImage
func (h *Handler) GetSimilarImage(c *gin.Context) {
	id, err := helpers.ParseID(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	vector, err := h.imageService.StoredVector(c, id)
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	helpers.RespondJSON(c, http.StatusOK, SimilarImageResponse{Similar: embeddings.EncodeVector(vector)})
}

// DeleteImage godoc
// @Summary Deletes an image by ID
// @Description Deletes an image by its ID (requires authentication)
// @Tags images
// @Security BearerAuth
// @Produce json
// @Param id path uint true "Image ID"
// @Success 204 "No Content"
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/{id} [delete]
// @ID DeleteImage
func (h *Handler) DeleteImage(c *gin.Context) {
	id, err := helpers.ParseID(c)
	if err != nil {
		errors.RespondError(c, err)
		return
	}

	helpers.WithUser(c, func(usr *user.User) error {
		if err := h.imageService.Delete(c, usr.ID, id); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// DeleteImageByName godoc
// @Summary Deletes an image by name
// @Description Deletes an image by its name (requires authentication)
// @Tags images
// @Security BearerAuth
// @Produce json
// @Param name path string true "Image name"
// @Success 204 "No Content"
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Router /image/name/{name} [delete]
// @ID DeleteImageByName
func (h *Handler) DeleteImageByName(c *gin.Context) {
	name := strings.ToLower(c.Param("name"))
	helpers.WithUser(c, func(usr *user.User) error {
		if err := h.imageService.DeleteByName(c, usr.ID, name); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// DeleteImagesByQuery godoc
// @Summary Deletes images by query
// @Description Deletes multiple images matching the query parameters (requires authentication)
// @Tags images
// @Security BearerAuth
// @Produce json
// @Param prefix query string false "Filter by name prefix"
// @Param tags query string false "JSON array of tags"
// @Param username query string false "Filter by username"
// @Param user_id query uint false "Filter by user ID"
// @Success 204 "No Content"
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Router /image [delete]
// @ID DeleteImagesByQuery
func (h *Handler) DeleteImagesByQuery(c *gin.Context) {
	helpers.WithUserAndQuery(c, h.newQueryFromContext, func(usr *user.User, query *image.Query) error {
		query.Limit = 0
		errs := h.imageService.DeleteByQuery(c, usr.ID, query)
		if errs != nil {
			hasPermissionError := false
			messages := make([]string, len(errs))
			for i, err := range errs {
				messages[i] = err.Error()
				if goerrors.Is(err, errors.ErrPermissionDenied) {
					hasPermissionError = true
				}
			}

			if hasPermissionError {
				c.JSON(http.StatusForbidden, gin.H{"errors": messages})
				return nil
			}
			c.JSON(http.StatusBadRequest, gin.H{"errors": messages})
			return nil
		}
		c.Status(http.StatusNoContent)
		return nil
	})
}

// PatchImage godoc
// @Summary Patches existing image metadata by ID
// @Tags images
// @Produce json
// @Param id path uint64 true "Image ID"
// @Param request body ImagePatchRequest true "Image patch request"
// @Success 200 {object} ImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 500 {object} errors.ErrorResponse
// @Router /image/{id} [patch]
// @ID PatchImage
func (h *Handler) PatchImage(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		id, err := helpers.ParseID(c)
		if err != nil {
			return err
		}

		var req image.ImagePatchRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			return errors.WrapBadRequest(err)
		}

		image, err := h.imageService.Update(c, user.ID, id, &req)
		if err != nil {
			return err
		}

		helpers.RespondJSON(c, http.StatusOK, NewImageResponse(image))
		return nil
	})
}

// PutImageFile godoc
// @Summary Replaces the file of an image
// @Description Keeps the ID, name, tags and boards. The old file is deleted. Allowed for the uploader and moderators.
// @Tags images
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param id path uint64 true "Image ID"
// @Param file formData file true "Image file"
// @Success 200 {object} ImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 403 {object} errors.ErrorResponse
// @Failure 404 {object} errors.ErrorResponse
// @Failure 500 {object} errors.ErrorResponse
// @Router /image/{id}/file [put]
// @ID PutImageFile
func (h *Handler) PutImageFile(c *gin.Context) {
	helpers.WithUser(c, func(user *user.User) error {
		id, err := helpers.ParseID(c)
		if err != nil {
			return err
		}
		fileHeader, err := c.FormFile("file")
		if err != nil {
			return errors.WrapBadRequest(err)
		}
		format, err := getFormatFromHeader(fileHeader)
		if err != nil {
			return err
		}
		data, err := getImageBytesFromHeader(fileHeader)
		if err != nil {
			return err
		}

		img, err := h.imageService.Replace(c, user.ID, id, format, data)
		if err != nil {
			return err
		}
		RespondImage(c, img)
		return nil
	})
}

// PostImage godoc
// @Summary Uploads a single image
// @Description Uploads an image with metadata (requires authentication)
// @Tags images
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "Image file"
// @Param name formData string false "Image name, unique if given"
// @Param tags formData []string false "Array of tags"
// @Param not_duplicate_of formData []uint false "IDs of similar images that are known to be different"
// @Success 201 {object} ImageResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 409 {object} DuplicateErrorResponse
// @Failure 429 {object} errors.ErrorResponse
// @Failure 500 {object} errors.ErrorResponse
// @Router /image [post]
// @ID PostImage
func (h *Handler) PostImage(c *gin.Context) {
	name := c.PostForm("name")
	tags := c.PostFormArray("tags")
	fileHeader, err := c.FormFile("file")
	if err != nil {
		errors.RespondError(c, errors.WrapBadRequest(err))
		return
	}

	var notDuplicateOf []uint
	for _, value := range c.PostFormArray("not_duplicate_of") {
		id, err := strconv.ParseUint(value, 10, strconv.IntSize)
		if err != nil {
			errors.RespondError(c, errors.WrapBadRequest(err))
			return
		}
		notDuplicateOf = append(notDuplicateOf, uint(id))
	}

	img, err := HandleUpload(c, h.imageService, ImagePostRequest{Name: name, Tags: tags, NotDuplicateOf: notDuplicateOf}, fileHeader)
	var duplicate *image.DuplicateError
	if goerrors.As(err, &duplicate) {
		c.JSON(http.StatusConflict, DuplicateErrorResponse{Error: err.Error(), Duplicates: NewDuplicateResponses(duplicate.Duplicates)})
		return
	}
	if err != nil {
		errors.RespondError(c, err)
		return
	}
	RespondImageCreated(c, img)
}

// PostImagesBatch godoc
// @Summary Uploads multiple images in batch
// @Description Uploads multiple images with metadata in a single request (requires authentication)
// @Description !!Swagger to openapi conversion doesn't support file arrays
// @Tags images
// @Security BearerAuth
// @Accept multipart/form-data
// @Produce json
// @Param metadata formData string true "Batch metadata (JSON)" Example({"data": [{"name": "img1", "tags": ["tag1"]}, {"name": "img2", "tags": ["tag2"]}], "common_tags": ["common"]})
// @Param files formData file true "Files to upload"
// @Success 201 {object} ImagePostBatchResponse
// @Success 207 {object} ImagePostBatchResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 401 {object} errors.ErrorResponse
// @Failure 500 {object} errors.ErrorResponse
// @Router /image/batch [post]
// @ID PostImagesBatch
func (h *Handler) PostImagesBatch(c *gin.Context) {
	formData := c.PostForm("metadata")
	form, err := c.MultipartForm()
	if err != nil {
		errors.RespondError(c, errors.WrapBadRequest(err))
		return
	}

	response, err := HandleBatchUpload(c, h.imageService, formData, form)
	if err != nil {
		errors.RespondError(c, err)
		return
	}

	if len(response.Failures) > 0 {
		c.JSON(http.StatusMultiStatus, response)
		return
	}
	c.JSON(http.StatusCreated, response)
}

func isImageRequestValid(fileHeader *multipart.FileHeader) error {
	imgFormat, err := image.FormatFromMIME(fileHeader.Header.Get("Content-Type"))
	if err != nil {
		return fmt.Errorf("image format parsing error: %w", err)
	}

	if !imgFormat.IsSupported() {
		return fmt.Errorf("unsupported image format: %s", imgFormat.String())
	}

	return nil
}

// ParseSimilar reads the vector of the image to compare with, if there is one.
func ParseSimilar(c *gin.Context) ([]float32, error) {
	value := c.Query("similar")
	if value == "" {
		return nil, nil
	}
	vector, err := embeddings.DecodeVector(value)
	if err != nil {
		return nil, err
	}
	return vector, nil
}

func (h *Handler) newQueryFromContext(c *gin.Context) (*image.Query, error) {
	cursor, limit, err := helpers.GetCursorLimit(c)
	if err != nil {
		return nil, err
	}

	prefix := c.Query("prefix")
	text := strings.TrimSpace(c.Query("text"))
	username := c.Query("username")
	userIDStr := c.Query("user_id")

	filters, err := image.ParseFilters(c.Query("filter"))
	if err != nil {
		return nil, err
	}

	similar, err := ParseSimilar(c)
	if err != nil {
		return nil, err
	}

	builder := image.NewQueryBuilder().
		Prefix(prefix).
		Text(text).
		Semantic(strings.TrimSpace(c.Query("semantic"))).
		Similar(similar).
		Filters(filters).
		Cursor(cursor).
		Limit(limit)

	// Support both comma-separated (CSV) and repeated query parameters
	// OpenAPI spec specifies collectionFormat: csv for tags parameter
	tagsParam := c.Query("tags")
	var tags []string
	if tagsParam != "" {
		// Split by comma for CSV format
		tags = strings.Split(tagsParam, ",")
		// Trim whitespace from each tag
		for i := range tags {
			tags[i] = strings.TrimSpace(tags[i])
		}
	} else {
		// Fallback to repeated query parameters (e.g., ?tags=cat&tags=dog)
		tags = c.QueryArray("tags")
	}

	var filtered []string
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)

		if tag == "" {
			continue
		}

		filtered = append(filtered, tag)
	}

	if len(filtered) > 0 {
		builder.Tags(filtered)
	}

	if userIDStr != "" {
		userID64, err := strconv.ParseUint(userIDStr, 10, 64)
		userID := uint(userID64)
		if err != nil {
			return nil, errors.WrapBadRequest(err)
		}
		user, err := h.userService.Get(c, userID)
		if err != nil {
			return nil, err
		}
		builder.User(user)
	} else if username != "" {
		user, err := h.userService.GetByUsername(c, username)
		if err != nil {
			return nil, err
		}
		builder.User(user)
	}

	return builder.Build(), nil
}
