package board

import "server/internal/access"

type BoardCreateRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
	// Private, unlisted or public. The default of the user if empty.
	Visibility access.Visibility `json:"visibility,omitempty"`
	// Search makes a smart board, which shows what matches among all images that its
	// owner.
	Search *Search `json:"search,omitempty"`
} // @name BoardPostRequest

type BoardPatchRequest struct {
	Name        *string            `json:"name,omitempty"`
	Description *string            `json:"description,omitempty"`
	Visibility  *access.Visibility `json:"visibility,omitempty"`
	// Search can only change on smart boards.
	Search *Search `json:"search,omitempty"`
} // @name BoardPatchRequest
