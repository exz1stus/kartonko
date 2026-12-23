package discover

import (
	"context"
	stderrors "errors"
	"fmt"
	"log"

	"server/internal/errors"
	"server/internal/image"

	"gorm.io/gorm"
)

const maxSources = 20

type Service struct {
	providers map[string]Provider
	sources   *repository
	images    image.ImageService
	reader    *reader
	live      *live
}

func NewService(db *gorm.DB, images image.ImageService, providers ...Provider) *Service {
	reader := newReader()
	service := &Service{
		providers: make(map[string]Provider, len(providers)),
		sources:   &repository{db},
		images:    images,
		reader:    reader,
		live:      newLive(reader, liveInterval),
	}
	for _, provider := range providers {
		service.providers[provider.Kind()] = provider
	}
	return service
}

func (s *Service) Sources(ctx context.Context, userID uint) ([]Source, error) {
	return s.sources.sources(ctx, userID)
}

// Follow adds a source to those of a user, or returns it if it is there.
func (s *Service) Follow(ctx context.Context, userID uint, kind, input string) (*Source, error) {
	provider, ok := s.providers[kind]
	if !ok {
		return nil, errors.WrapBadRequest(fmt.Errorf("unknown provider %q", kind))
	}
	ref, err := provider.ParseRef(input)
	if err != nil {
		return nil, err
	}
	followed, err := s.sources.sources(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, source := range followed {
		if source.Provider == kind && source.Ref == ref {
			return &source, nil
		}
	}
	if len(followed) >= maxSources {
		return nil, errors.WrapBadRequest(fmt.Errorf("you can follow up to %d sources", maxSources))
	}
	title, err := provider.Title(ctx, ref)
	if err != nil {
		return nil, err
	}
	source := &Source{UserID: userID, Provider: kind, Ref: ref, Title: title}
	return source, s.sources.addSource(ctx, source)
}

func (s *Service) Unfollow(ctx context.Context, userID, sourceID uint) error {
	if _, err := s.sources.source(ctx, userID, sourceID); err != nil {
		return err
	}
	return s.sources.deleteSource(ctx, sourceID)
}

func (s *Service) open(ctx context.Context, userID, sourceID uint) (*Source, Provider, error) {
	source, err := s.sources.source(ctx, userID, sourceID)
	if err != nil {
		return nil, nil, err
	}
	provider, ok := s.providers[source.Provider]
	if !ok {
		return nil, nil, fmt.Errorf("%w: provider %s is not available", errors.ErrUnavailable, source.Provider)
	}
	return source, provider, nil
}

// SavedPage is a page together with the images its items were saved as.
type SavedPage struct {
	*Page
	Saved map[string]uint // Image IDs by item ID.
}

func (s *Service) withSaved(ctx context.Context, source *Source, page *Page) (*SavedPage, error) {
	ids := make([]string, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
	}
	saved, err := s.sources.savedImages(ctx, source.Provider, source.Ref, ids)
	if err != nil {
		return nil, err
	}
	return &SavedPage{page, saved}, nil
}

// Page returns the posts before a cursor, or the newest without one.
func (s *Service) Page(ctx context.Context, userID, sourceID uint, before string) (*SavedPage, error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	page, err := s.reader.page(ctx, provider, source.Ref, before)
	if err != nil {
		return nil, err
	}
	return s.withSaved(ctx, source, page)
}

// Watch follows the newest posts of a source until stop is called.
func (s *Service) Watch(ctx context.Context, userID, sourceID uint) (watch *Watch, stop func(), err error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, nil, err
	}
	updates, stop := s.live.subscribe(provider, source.Ref)
	return &Watch{Updates: updates, service: s, source: source}, stop, nil
}

type Watch struct {
	Updates <-chan Update
	service *Service
	source  *Source
}

func (w *Watch) WithSaved(ctx context.Context, page *Page) (*SavedPage, error) {
	return w.service.withSaved(ctx, w.source, page)
}

func (s *Service) Raw(ctx context.Context, userID, sourceID uint, itemID string) ([]byte, error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	return s.reader.download(ctx, provider, source.Ref, itemID)
}

// Save uploads an item as it is now. If the same image is already uploaded, it
// returns that one and existing is true. It fails with an image.DuplicateError
// if the user has to decide.
func (s *Service) Save(ctx context.Context, userID, sourceID uint, itemID string, req image.UploadRequest) (img *image.ImageMetadata, existing bool, err error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, false, err
	}
	data, err := s.reader.downloadCurrent(ctx, provider, source.Ref, itemID)
	if err != nil {
		return nil, false, err
	}
	format, data, err := image.ToSupportedFormat(data)
	if err != nil {
		return nil, false, err
	}

	img, err = s.images.Upload(ctx, userID, req, format, data)
	var duplicate *image.DuplicateError
	switch {
	case stderrors.Is(err, errors.ErrDuplicateHash):
		existing = true
		img, err = s.images.GetByHash(ctx, image.HashBytes(data))
	case stderrors.As(err, &duplicate) && duplicate.Duplicates[0].Certain():
		existing = true
		img, err = duplicate.Duplicates[0].Image, nil
	}
	if err != nil {
		return nil, false, err
	}

	save := &Save{Provider: source.Provider, Ref: source.Ref, ItemID: itemID, ImageID: img.ID}
	if err := s.sources.addSave(ctx, save); err != nil {
		// The image itself is saved. Only its mark is missing.
		log.Printf("remember saved item %s of %s: %v", itemID, source.Ref, err)
	}
	return img, existing, nil
}
