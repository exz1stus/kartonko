package image

import "server/internal/access"

type UploadRequest struct {
	Name string
	Tags []string
	// NotDuplicateOf lists images that the user has seen and says are different.
	NotDuplicateOf []uint
	// Visibility is private if it is empty.
	Visibility access.Visibility
	// Synced is set for images that are added without the user.
	Synced bool
}

type UploadBatchRequest struct {
	Data       []UploadRequest
	CommonTags []string
}

type ImageError struct {
	Name  string
	Error string
}

type ImagePatchRequest struct {
	Filename *string  `json:"filename,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	// Visibility is private, unlisted or public.
	Visibility *access.Visibility `json:"visibility,omitempty"`
} // @name ImagePatchRequest
