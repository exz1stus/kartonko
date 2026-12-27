package image

import (
	"context"
	"sync"

	"server/internal/access"
)

// Changes tells who looks at a gallery that images were added, changed or
// deleted. It does not say which ones, so everybody asks again for what they may
// see. It only knows about changes made by this process.
type Changes struct {
	mu      sync.Mutex
	viewers map[chan struct{}]uint
}

func NewChanges() *Changes {
	return &Changes{viewers: make(map[chan struct{}]uint)}
}

// Watch returns a channel that gets a value after changes. Those that happen
// before it is read count as one. The user ID is 0 for somebody who is not
// signed in. Call stop when done.
func (c *Changes) Watch(userID uint) (changed <-chan struct{}, stop func()) {
	viewer := make(chan struct{}, 1)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.viewers[viewer] = userID
	return viewer, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.viewers, viewer)
	}
}

// announce tells one user, or everybody if the ID is 0.
func (c *Changes) announce(userID uint) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for viewer, id := range c.viewers {
		if userID != 0 && id != userID {
			continue
		}
		select {
		case viewer <- struct{}{}:
		default: // Has not read the last one yet.
		}
	}
}

// announcing is an ImageService that tells Changes what it did.
type announcing struct {
	ImageService
	changes *Changes
}

// Announce makes a service tell others about its changes.
func Announce(service ImageService, changes *Changes) ImageService {
	return announcing{service, changes}
}

func (s announcing) Upload(ctx context.Context, userID uint, req UploadRequest, format Format, data []byte) (*ImageMetadata, error) {
	img, err := s.ImageService.Upload(ctx, userID, req, format, data)
	if err != nil {
		return img, err
	}
	if img.Visibility == access.Public {
		s.changes.announce(0)
	} else {
		s.changes.announce(img.UserID)
	}
	return img, nil
}

func (s announcing) Update(ctx context.Context, userID, imageID uint, req *ImagePatchRequest) (*ImageMetadata, error) {
	img, err := s.ImageService.Update(ctx, userID, imageID, req)
	return img, s.done(err)
}

func (s announcing) Replace(ctx context.Context, userID, imageID uint, format Format, data []byte) (*ImageMetadata, error) {
	img, err := s.ImageService.Replace(ctx, userID, imageID, format, data)
	return img, s.done(err)
}

func (s announcing) Delete(ctx context.Context, userID, id uint) error {
	return s.done(s.ImageService.Delete(ctx, userID, id))
}

func (s announcing) DeleteByName(ctx context.Context, userID uint, name string) error {
	return s.done(s.ImageService.DeleteByName(ctx, userID, name))
}

func (s announcing) DeleteByQuery(ctx context.Context, userID uint, query *Query) []error {
	errs := s.ImageService.DeleteByQuery(ctx, userID, query)
	s.changes.announce(0) // Some may be deleted even if others failed.
	return errs
}

func (s announcing) done(err error) error {
	if err == nil {
		s.changes.announce(0)
	}
	return err
}
