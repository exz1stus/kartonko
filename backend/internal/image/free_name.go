package image

import (
	"context"
	stderrors "errors"
	"strconv"

	"server/internal/errors"
)

// UploadUnderFreeName uploads an image, and adds a number to its name if the user
// has used that already. Phones and browsers give many files the same one.
func UploadUnderFreeName(ctx context.Context, images ImageService, userID uint, req UploadRequest, format Format, data []byte) (*ImageMetadata, error) {
	name := req.Name
	for number := 2; ; number++ {
		img, err := images.Upload(ctx, userID, req, format, data)
		if name == "" || number > 1000 || !stderrors.Is(err, errors.ErrDuplicateName) {
			return img, err
		}
		req.Name = name + "_" + strconv.Itoa(number)
	}
}
