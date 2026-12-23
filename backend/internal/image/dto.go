package image

type UploadRequest struct {
	Name string
	Tags []string
	// NotDuplicateOf lists images that the user has seen and says are different.
	NotDuplicateOf []uint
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
} // @name ImagePatchRequest
