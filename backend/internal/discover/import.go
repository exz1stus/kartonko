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

// ReadLink returns the image at an address in a format that can be uploaded.
func (s *Service) ReadLink(ctx context.Context, address string) (image.Format, []byte, error) {
	parsed, err := fetch.Parse(address)
	if err != nil {
		return 0, nil, err
	}
	response, err := s.web.Get(ctx, parsed.String(), maxFileSize)
	if err != nil {
		return 0, nil, err
	}
	format, data, err := image.ToSupportedFormat(response.Data)
	if err != nil {
		return 0, nil, errors.ErrUnsupportedFormat
	}
	return format, data, nil
}

// LinkImport remembers that an image of the user is from the web.
func (s *Service) LinkImport(ctx context.Context, userID, imageID uint, link Link) error {
	address, err := fetch.Parse(link.URL)
	if err != nil {
		return err
	}
	page := address
	if link.PageURL != "" {
		if page, err = fetch.Parse(link.PageURL); err != nil {
			return err
		}
	}
	img, err := s.images.Get(ctx, imageID)
	if err != nil {
		return err
	}
	if img.UserID != userID {
		return errors.ErrPermissionDenied
	}
	title := []rune(cmp.Or(link.PageTitle, page.Hostname()))
	sum := sha256.Sum256([]byte(address.String()))
	return s.sources.record(ctx, &Record{UserID: userID, Status: Saved, ImageID: &img.ID, Origin: Origin{
		Provider: LinkKind, Ref: page.Hostname(), ItemID: hex.EncodeToString(sum[:16]),
		Title: string(title[:min(len(title), maxTitle)]), URL: page.String(),
		// The rest of the address may have a password.
		Public: address.User == nil && page.User == nil,
	}})
}
