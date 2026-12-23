package discover

import (
	"context"
	stderrors "errors"
	"sync"
	"time"

	"server/internal/errors"

	"golang.org/x/sync/singleflight"
)

const (
	// pageAge is how long a page is shared between the users of a source.
	pageAge = 3 * time.Second
	// itemAge is how long the address of an image is remembered.
	itemAge      = 30 * time.Minute
	fetchTimeout = 20 * time.Second
)

type cached[T any] struct {
	value T
	at    time.Time
}

// reader keeps many users of one source from causing as many requests.
type reader struct {
	flights singleflight.Group

	mu    sync.Mutex
	pages map[string]cached[*Page]
	items map[string]cached[*Item]
	swept time.Time
}

func newReader() *reader {
	return &reader{pages: map[string]cached[*Page]{}, items: map[string]cached[*Item]{}}
}

func cacheKey(provider Provider, ref, id string) string {
	return provider.Kind() + "/" + ref + "/" + id
}

func (r *reader) page(ctx context.Context, provider Provider, ref, before string) (*Page, error) {
	key := cacheKey(provider, ref, before)
	r.mu.Lock()
	entry, ok := r.pages[key]
	r.mu.Unlock()
	if ok && time.Since(entry.at) < pageAge {
		return entry.value, nil
	}
	return r.refresh(ctx, provider, ref, before)
}

// refresh is page without the cache.
func (r *reader) refresh(ctx context.Context, provider Provider, ref, before string) (*Page, error) {
	key := cacheKey(provider, ref, before)
	// Others may wait for the same request, so it goes on if this user leaves.
	result := r.flights.DoChan(key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
		defer cancel()
		page, err := provider.Fetch(ctx, ref, before)
		if err != nil {
			return nil, err
		}
		now := time.Now()
		r.mu.Lock()
		defer r.mu.Unlock()
		r.sweep(now)
		r.pages[key] = cached[*Page]{page, now}
		for i := range page.Items {
			item := &page.Items[i]
			r.items[cacheKey(provider, ref, item.ID)] = cached[*Item]{item, now}
		}
		return page, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-result:
		if result.Err != nil {
			return nil, result.Err
		}
		return result.Val.(*Page), nil
	}
}

func (r *reader) sweep(now time.Time) {
	if now.Sub(r.swept) < time.Minute {
		return
	}
	r.swept = now
	for key, entry := range r.pages {
		if now.Sub(entry.at) > pageAge {
			delete(r.pages, key)
		}
	}
	for key, entry := range r.items {
		if now.Sub(entry.at) > itemAge {
			delete(r.items, key)
		}
	}
}

// download returns the file of an item, looking up its address again if the
// known one has expired.
func (r *reader) download(ctx context.Context, provider Provider, ref, itemID string) ([]byte, error) {
	r.mu.Lock()
	entry, ok := r.items[cacheKey(provider, ref, itemID)]
	r.mu.Unlock()
	if ok && time.Since(entry.at) < itemAge {
		data, err := provider.Download(ctx, entry.value)
		if !stderrors.Is(err, errors.ErrNotFound) {
			return data, err
		}
	}
	return r.downloadCurrent(ctx, provider, ref, itemID)
}

// downloadCurrent returns the file that the item has right now.
func (r *reader) downloadCurrent(ctx context.Context, provider Provider, ref, itemID string) ([]byte, error) {
	item, err := provider.Find(ctx, ref, itemID)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.items[cacheKey(provider, ref, itemID)] = cached[*Item]{item, time.Now()}
	r.mu.Unlock()
	return provider.Download(ctx, item)
}
