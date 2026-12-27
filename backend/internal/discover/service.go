package discover

import (
	"cmp"
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"log"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"server/internal/access"
	"server/internal/board"
	"server/internal/errors"
	"server/internal/fetch"
	"server/internal/image"
	"server/internal/storage"

	"gorm.io/gorm"
)

const (
	maxSources  = 20
	maxFeedName = 40 // Characters.
)

type Service struct {
	providers map[string]Provider
	sources   *repository
	images    image.ImageService
	boards    board.BoardService
	files     storage.Storage // For images that wait for a decision.
	web       *fetch.Client
	uploaded  image.ImageRepository
	reader    *reader
	live      *live
	keys      *keys
	syncing   runs
}

func NewService(db *gorm.DB, images image.ImageService, boards board.BoardService, files storage.Storage, web *fetch.Client, providers ...Provider) *Service {
	reader := newReader()
	reader.hashes.db = db
	service := &Service{
		providers: make(map[string]Provider, len(providers)),
		sources:   &repository{db},
		images:    images,
		boards:    boards,
		files:     files,
		web:       web,
		uploaded:  image.NewImageRepository(db),
		reader:    reader,
		live:      newLive(reader, liveInterval, liveSpacing),
		keys:      &keys{tried: map[string]time.Time{}},
	}
	for _, provider := range providers {
		service.providers[provider.Kind()] = provider
	}
	return service
}

// Providers returns the kinds of sources that a user can add.
func (s *Service) Providers(ctx context.Context, userID uint) ([]string, error) {
	kinds := []string{}
	for _, kind := range slices.Sorted(maps.Keys(s.providers)) {
		if personal, ok := s.providers[kind].(Personal); ok {
			if offered, err := personal.Offered(ctx, userID); err != nil {
				return nil, err
			} else if !offered {
				continue
			}
		}
		kinds = append(kinds, kind)
	}
	return kinds, nil
}

// FeedName is empty if the user did not choose one.
func (s *Service) FeedName(ctx context.Context, userID uint) (string, error) {
	return s.sources.feedName(ctx, userID)
}

func (s *Service) RenameFeed(ctx context.Context, userID uint, name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > maxFeedName {
		return "", errors.WrapBadRequest(fmt.Errorf("the name can have up to %d characters", maxFeedName))
	}
	return name, s.sources.setFeedName(ctx, userID, name)
}

// Sources returns what a user follows. Those they may not see anymore are removed.
func (s *Service) Sources(ctx context.Context, userID uint) ([]Source, error) {
	sources, err := s.sources.sources(ctx, userID)
	if err != nil {
		return nil, err
	}
	allowed := make([]Source, 0, len(sources))
	for _, source := range sources {
		ok, err := s.allowed(ctx, &source)
		if err != nil {
			return nil, err
		}
		if ok {
			allowed = append(allowed, source)
		} else if err := s.unfollow(ctx, &source); err != nil {
			return nil, err
		}
	}
	s.fillKeys(ctx, allowed)
	s.markDuplicates(allowed)
	return allowed, nil
}

func (s *Service) allowed(ctx context.Context, source *Source) (bool, error) {
	if private, ok := s.providers[source.Provider].(Private); ok {
		return private.Allowed(ctx, source.Ref, source.UserID)
	}
	return true, nil
}

// Follow adds a source to those of a user, or returns the one that is there and
// shows the same, even if it was added through another provider.
func (s *Service) Follow(ctx context.Context, userID uint, kind, input string) (*Source, error) {
	provider, ok := s.providers[kind]
	if !ok {
		return nil, errors.WrapBadRequest(fmt.Errorf("unknown provider %q", kind))
	}
	ref, err := provider.ParseRef(input)
	if err != nil {
		return nil, err
	}
	if ok, err := s.allowed(ctx, &Source{UserID: userID, Provider: kind, Ref: ref}); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("%w: this source is not yours to add", errors.ErrPermissionDenied)
	}
	return s.add(ctx, userID, kind, ref, func() (string, error) {
		info, err := provider.Describe(ctx, ref)
		if err != nil {
			return "", err
		}
		return info.Title, nil
	})
}

func (s *Service) add(ctx context.Context, userID uint, kind, ref string, title func() (string, error)) (*Source, error) {
	followed, err := s.Sources(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, source := range followed {
		if source.Provider == kind && source.Ref == ref {
			return &source, nil
		}
	}
	key, err := s.providers[kind].Key(ctx, ref)
	if err != nil {
		return nil, err
	}
	for _, source := range followed {
		if key != "" && source.Key == key && source.DuplicateOf == 0 {
			return &source, nil
		}
	}
	if len(followed) >= maxSources {
		return nil, errors.WrapBadRequest(fmt.Errorf("you can follow up to %d sources", maxSources))
	}
	name, err := title()
	if err != nil {
		return nil, err
	}
	source := &Source{UserID: userID, Provider: kind, Ref: ref, Title: name, Key: key}
	return source, s.sources.addSource(ctx, source)
}

// Connect is Follow for a source that is known to exist and to be allowed.
func (s *Service) Connect(ctx context.Context, userID uint, kind, ref, title string) (*Source, error) {
	return s.add(ctx, userID, kind, ref, func() (string, error) { return title, nil })
}

func (s *Service) Followed(ctx context.Context, kind, ref string) (bool, error) {
	count, err := s.sources.followers(ctx, kind, ref)
	return count > 0, err
}

// Disconnect removes a source from everybody who follows it.
func (s *Service) Disconnect(ctx context.Context, kind, ref string) error {
	if err := s.sources.deleteRef(ctx, kind, ref); err != nil {
		return err
	}
	return s.forget(ctx, kind, ref)
}

func (s *Service) Rename(ctx context.Context, kind, ref, title string) error {
	return s.sources.rename(ctx, kind, ref, title)
}

// Move changes the ref of a source.
func (s *Service) Move(ctx context.Context, kind, from, to string) error {
	return s.sources.move(ctx, kind, from, to)
}

func (s *Service) Unfollow(ctx context.Context, userID, sourceID uint) error {
	source, err := s.sources.source(ctx, userID, sourceID)
	if err != nil {
		return err
	}
	return s.unfollow(ctx, source)
}

func (s *Service) unfollow(ctx context.Context, source *Source) error {
	end, err := s.syncing.interrupt(ctx, source.ID)
	if err != nil {
		return err
	}
	defer end()
	if err := s.sources.deleteSource(ctx, source.ID); err != nil {
		return err
	}
	return s.forget(ctx, source.Provider, source.Ref)
}

// forget tells the provider if nobody follows a source anymore.
func (s *Service) forget(ctx context.Context, kind, ref string) error {
	private, ok := s.providers[kind].(Private)
	if !ok {
		return nil
	}
	if followed, err := s.Followed(ctx, kind, ref); err != nil || followed {
		return err
	}
	return private.Forget(ctx, ref)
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
	if ok, err := s.allowed(ctx, source); err != nil {
		return nil, nil, err
	} else if !ok {
		return nil, nil, fmt.Errorf("%w: you are no longer a member of %s", errors.ErrPermissionDenied, source.Title)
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
	saved, err := s.sources.savedImages(ctx, source, ids)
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

// SourceUpdate is an update of one of several sources.
type SourceUpdate struct {
	Update
	SourceID uint
}

// Watch follows the newest posts of sources until the context ends.
func (s *Service) Watch(ctx context.Context, userID uint, sourceIDs []uint) (*Watch, error) {
	watch := &Watch{service: s, userID: userID, sources: make(map[uint]*Source, len(sourceIDs))}
	providers := make(map[uint]Provider, len(sourceIDs))
	var gone error
	for _, id := range sourceIDs {
		source, provider, err := s.open(ctx, userID, id)
		if isGone(err) {
			gone = err
			continue // The other sources still work.
		}
		if err != nil {
			return nil, err
		}
		watch.sources[id], providers[id] = source, provider
	}
	if len(watch.sources) == 0 && gone != nil {
		return nil, gone
	}
	merged := make(chan SourceUpdate)
	watch.Updates = merged
	for id, source := range watch.sources {
		updates, stop := s.live.subscribe(providers[id], source.Ref)
		go func() {
			defer stop()
			for {
				select {
				case <-ctx.Done():
					return
				case update := <-updates:
					select {
					case <-ctx.Done():
						return
					case merged <- SourceUpdate{update, id}:
					}
				}
			}
		}()
	}
	return watch, nil
}

type Watch struct {
	Updates <-chan SourceUpdate
	service *Service
	userID  uint
	sources map[uint]*Source
}

// isGone tells whether a user no longer has a source.
func isGone(err error) bool {
	return stderrors.Is(err, errors.ErrPermissionDenied) || stderrors.Is(err, gorm.ErrRecordNotFound)
}

// WithSaved returns the page of an update, or nil if the user lost access to the
// source since the watch began.
func (w *Watch) WithSaved(ctx context.Context, update SourceUpdate) (*SavedPage, error) {
	source, _, err := w.service.open(ctx, w.userID, update.SourceID)
	if isGone(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if source.Ref != w.sources[update.SourceID].Ref {
		return nil, fmt.Errorf("%w: the source has moved", errors.ErrUnavailable)
	}
	return w.service.withSaved(ctx, source, update.Page)
}

// Icon returns the picture of a source.
func (s *Service) Icon(ctx context.Context, userID, sourceID uint) ([]byte, error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	info, err := provider.Describe(ctx, source.Ref)
	if err != nil {
		return nil, err
	}
	if info.Icon == nil {
		return nil, errors.ErrNotFound
	}
	return provider.Download(ctx, info.Icon)
}

// WriteFile sends the file of an item to w, or a small version of it if preview
// is set and there is one. After an error, w may have a part of the file.
func (s *Service) WriteFile(ctx context.Context, userID, sourceID uint, itemID string, preview bool, w io.Writer) error {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return err
	}
	return s.reader.write(ctx, provider, source.Ref, itemID, preview, w)
}

// Save uploads an item as it is now. If the same image is already there, it
// returns that one and existing is true. It fails with an image.DuplicateError
// if the user has to decide. Usual is the visibility if the request has none and
// the source is not secret.
func (s *Service) Save(ctx context.Context, userID, sourceID uint, itemID string, req image.UploadRequest, usual access.Visibility) (img *image.ImageMetadata, existing bool, err error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, false, err
	}
	req.Visibility = s.visibility(source, req.Visibility, usual)
	item, err := s.reader.current(ctx, provider, source.Ref, itemID)
	if err != nil {
		return nil, false, err
	}
	data, err := provider.Download(ctx, item)
	if err != nil {
		return nil, false, err
	}
	format, data, err := image.ToSupportedFormat(data)
	if err != nil {
		return nil, false, err
	}
	record := &Record{UserID: userID, Origin: s.origin(source, item)}
	return s.save(ctx, record, req, format, data)
}

// Link remembers that an image of the user is an item of a source, for those
// that were uploaded in another way than Save.
func (s *Service) Link(ctx context.Context, userID, sourceID uint, itemID string, imageID uint) error {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return err
	}
	img, err := s.images.Get(ctx, imageID)
	if err != nil {
		return err
	}
	if img.UserID != userID {
		return errors.ErrPermissionDenied
	}
	item, err := s.reader.current(ctx, provider, source.Ref, itemID)
	if err != nil {
		return err
	}
	return s.sources.record(ctx, &Record{UserID: userID, Origin: s.origin(source, item), Status: Saved, ImageID: &img.ID})
}

// save uploads an image and remembers where it came from.
func (s *Service) save(ctx context.Context, record *Record, req image.UploadRequest, format image.Format, data []byte) (img *image.ImageMetadata, existing bool, err error) {
	img, err = s.images.Upload(ctx, record.UserID, req, format, data)
	var duplicate *image.DuplicateError
	switch {
	case stderrors.Is(err, errors.ErrDuplicateHash):
		existing = true
		img, err = s.images.GetByHash(access.As(ctx, record.UserID), image.HashBytes(data))
	case stderrors.As(err, &duplicate) && duplicate.Duplicates[0].Certain():
		existing = true
		img, err = duplicate.Duplicates[0].Image, nil
	}
	if err != nil {
		return nil, false, err
	}

	record.Status, record.Reason, record.ImageID, record.Pending = Saved, "", &img.ID, nil
	if err := s.sources.record(ctx, record); err != nil {
		// The image itself is saved. Only its origin is missing.
		log.Printf("remember saved item %s of a source: %v", record.ItemID, err)
	}
	return img, existing, nil
}

// Secret tells whether a source is not for everybody, such as a private chat.
func (s *Service) Secret(source *Source) bool {
	_, private := s.providers[source.Provider].(Private)
	_, personal := s.providers[source.Provider].(Personal)
	discreet, ok := s.providers[source.Provider].(Discreet)
	return private || personal || ok && discreet.Secret(source.Ref)
}

// visibility is what the user chose, or else their default. Images of a secret
// source are only shared if the user says so.
func (s *Service) visibility(source *Source, chosen, usual access.Visibility) access.Visibility {
	if chosen == "" && s.Secret(source) {
		return access.Private
	}
	return cmp.Or(chosen, usual)
}

// origin describes an item. Only what everybody can open is public.
func (s *Service) origin(source *Source, item *Item) Origin {
	origin := Origin{
		Provider: source.Provider, Ref: source.Ref, ItemID: item.ID,
		Title: source.Title, URL: item.URL, Caption: item.Caption,
	}
	origin.Public = !s.Secret(source)
	if !item.PostedAt.IsZero() {
		origin.PostedAt = &item.PostedAt
	}
	return origin
}

// Origins returns where an image came from. Others than the owner only see what
// is public.
func (s *Service) Origins(ctx context.Context, imageID uint) ([]Record, error) {
	if _, err := s.images.Get(ctx, imageID); err != nil {
		return nil, err
	}
	return s.sources.origins(ctx, imageID)
}
