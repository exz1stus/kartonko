package discover

import (
	"context"
	stderrors "errors"
	"io"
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
	hashes  *hashes

	mu    sync.Mutex
	pages map[string]cached[*Page]
	items map[string]cached[*Item]
	swept time.Time
}

func newReader() *reader {
	return &reader{hashes: newHashes(), pages: map[string]cached[*Page]{}, items: map[string]cached[*Item]{}}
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

// write sends the file of an item to w. After an error, w may have a part of the
// file. Previews are also hashed, which nobody waits for.
func (r *reader) write(ctx context.Context, provider Provider, ref, itemID string, preview bool, w io.Writer) error {
	if !preview {
		_, err := r.send(ctx, provider, ref, itemID, false, w)
		return err
	}
	file := &boundedBuffer{}
	mediaURL, err := r.send(ctx, provider, ref, itemID, true, io.MultiWriter(w, file))
	if err == nil && !file.overflow {
		go r.hashes.add(cacheKey(provider, ref, itemID), mediaURL, file.Bytes())
	}
	return err
}

// send writes the file of an item to w, looking up its address again if the
// known one has expired. It returns the address that worked.
func (r *reader) send(ctx context.Context, provider Provider, ref, itemID string, preview bool, w io.Writer) (mediaURL string, err error) {
	counted := &countingWriter{Writer: w}
	r.mu.Lock()
	entry, ok := r.items[cacheKey(provider, ref, itemID)]
	r.mu.Unlock()
	if ok && time.Since(entry.at) < itemAge {
		err := stream(ctx, provider, entry.value, preview, counted)
		if !stderrors.Is(err, errors.ErrNotFound) || counted.written > 0 {
			return entry.value.MediaURL, err
		}
	}
	item, err := r.current(ctx, provider, ref, itemID)
	if err != nil {
		return "", err
	}
	return item.MediaURL, stream(ctx, provider, item, preview, counted)
}

func stream(ctx context.Context, provider Provider, item *Item, preview bool, w io.Writer) error {
	if streamer, ok := provider.(Streamer); ok {
		return streamer.Stream(ctx, item, preview, w)
	}
	data, err := provider.Download(ctx, item)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

type countingWriter struct {
	io.Writer
	written int
}

func (w *countingWriter) Write(data []byte) (int, error) {
	n, err := w.Writer.Write(data)
	w.written += n
	return n, err
}

// current returns an item as it is right now.
func (r *reader) current(ctx context.Context, provider Provider, ref, itemID string) (*Item, error) {
	item, err := provider.Find(ctx, ref, itemID)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.items[cacheKey(provider, ref, itemID)] = cached[*Item]{item, time.Now()}
	r.mu.Unlock()
	return item, nil
}

// downloadCurrent returns the file that the item has right now.
func (r *reader) downloadCurrent(ctx context.Context, provider Provider, ref, itemID string) ([]byte, error) {
	item, err := r.current(ctx, provider, ref, itemID)
	if err != nil {
		return nil, err
	}
	return provider.Download(ctx, item)
}
