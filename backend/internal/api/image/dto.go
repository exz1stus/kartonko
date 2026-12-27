package image

import (
	"cmp"
	"server/internal/access"
	"server/internal/image"
	"server/internal/user"
)

type ImagePostRequest struct {
	Name     string   `json:"name"`
	Tags     []string `json:"tags"`
	ClientID string   `json:"client_id,omitempty"`
	// Similar images that the user says are different.
	NotDuplicateOf []uint `json:"not_duplicate_of,omitempty"`
	// Private, unlisted or public. The default of the user if empty.
	Visibility access.Visibility `json:"visibility,omitempty"`
} // @name ImagePostRequest

func (req ImagePostRequest) ToUploadRequest(user *user.User) image.UploadRequest {
	return image.UploadRequest{
		Name: req.Name,
		Tags: req.Tags,

		NotDuplicateOf: req.NotDuplicateOf,
		Visibility:     cmp.Or(req.Visibility, user.DefaultVisibility),
	}
}

type ImageResponse struct {
	ID              uint     `json:"id"`
	Hash            string   `json:"hash"`
	Filename        string   `json:"filename"`
	Tags            []string `json:"tags"`
	Format          string   `json:"format"`
	Width           uint     `json:"width"`
	Height          uint     `json:"height"`
	UserID          uint     `json:"user_id"`
	Uploaded        string   `json:"uploaded_at"`
	EmbeddingStatus string   `json:"embedding_status"`

	Visibility access.Visibility `json:"visibility"`
} // @name ImageMetadata

// DuplicateResponse is an existing image that a new one may be a copy of.
type DuplicateResponse struct {
	Image ImageResponse `json:"image"`
	// How much of the image is the same, from 0 to 1.
	Score float64 `json:"score"`
	// The image cannot be uploaded. Otherwise the user can say it is different.
	Certain bool `json:"certain"`
} // @name ImageDuplicate

type DuplicateErrorResponse struct {
	Error      string              `json:"error"`
	Duplicates []DuplicateResponse `json:"duplicates"`
} // @name ImageDuplicateError

func NewDuplicateResponses(duplicates []image.Duplicate) []DuplicateResponse {
	response := make([]DuplicateResponse, len(duplicates))
	for i, duplicate := range duplicates {
		response[i] = DuplicateResponse{
			Image:   NewImageResponse(duplicate.Image),
			Score:   duplicate.Score,
			Certain: duplicate.Certain(),
		}
	}
	return response
}

type ImagePostBatchRequest struct {
	Data       []ImagePostRequest `json:"data"`
	CommonTags []string           `json:"common_tags"`
} // @name ImagePostBatchRequest

type ImageError struct {
	Name  string `json:"name"`
	Error string `json:"error"`
} // @name ImageError

type ImagePostBatchResponse struct {
	Successes []ImageResponse        `json:"successes"`
	Failures  []ImageError           `json:"failures"`
	Results   []ImagePostBatchResult `json:"results"`
} // @name ImagePostBatchResponse

type ImagePostBatchResult struct {
	ClientID string         `json:"client_id"`
	Image    *ImageResponse `json:"image,omitempty"`
	Error    string         `json:"error,omitempty"`
	// Set if the image was rejected because it looks like these.
	Duplicates []DuplicateResponse `json:"duplicates,omitempty"`
} // @name ImagePostBatchResult
