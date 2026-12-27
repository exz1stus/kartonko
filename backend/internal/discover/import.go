package discover

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"

	"server/internal/errors"
	"server/internal/fetch"
	"server/internal/image"
)

// LinkKind is the provider of images that were added by their address.
const LinkKind = "url"

const maxTitle = 300 // Characters.

// Link is an image on the web.
type Link struct {
	URL string
	// PageURL and PageTitle tell where the user found it. Both may be empty.
	PageURL   string
	PageTitle string
}

// Import adds an image by its address, like Save does with an item of a source.
func (s *Service) Import(ctx context.Context, userID uint, link Link, req image.UploadRequest) (img *image.ImageMetadata, existing bool, err error) {
	address, err := fetch.Parse(link.URL)
	if err != nil {
		return nil, false, err
	}
	page := address
	if link.PageURL != "" {
		if page, err = fetch.Parse(link.PageURL); err != nil {
			return nil, false, err
		}
	}
	response, err := s.web.Get(ctx, address.String(), maxFileSize)
	if err != nil {
		return nil, false, err
	}
	format, data, err := image.ToSupportedFormat(response.Data)
	if err != nil {
		return nil, false, errors.ErrUnsupportedFormat
	}
	title := []rune(cmp.Or(link.PageTitle, page.Hostname()))
	sum := sha256.Sum256([]byte(address.String()))
	record := &Record{UserID: userID, Origin: Origin{
		Provider: LinkKind, Ref: page.Hostname(), ItemID: hex.EncodeToString(sum[:16]),
		Title: string(title[:min(len(title), maxTitle)]), URL: page.String(),
		// The rest of the address may have a password.
		Public: address.User == nil && page.User == nil,
	}}
	return s.save(ctx, record, req, format, data)
}
