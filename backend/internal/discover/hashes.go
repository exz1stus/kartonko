package discover

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	stdimage "image"
	"log"
	"sync"

	"server/internal/image"

	"golang.org/x/sync/singleflight"
)

const (
	// maxHashes is how many items are remembered, in about 200 bytes each.
	maxHashes = 20_000
	// hashWorkers is how many images are decoded at once, so that the feed never
	// takes all processors.
	hashWorkers = 2
	// hashDownloads is how many files one request may read again at once.
	hashDownloads = 4
	// Larger files are not hashed. Previews are far below that.
	maxHashedBytes  = 8 << 20
	maxHashedPixels = 40_000_000
)

// itemHash is the perceptual hash of the file that an item had.
type itemHash struct {
	mediaURL string
	hash     int64
	ok       bool // Not set if the file cannot be hashed.
}

// hashes remembers the perceptual hashes of items that somebody has seen.
type hashes struct {
	flights singleflight.Group
	workers chan struct{}

	mu    sync.Mutex
	known map[string]itemHash
}

func newHashes() *hashes {
	return &hashes{workers: make(chan struct{}, hashWorkers), known: map[string]itemHash{}}
}

// get returns the hash of an item. An empty mediaURL accepts any file of it.
func (h *hashes) get(key, mediaURL string) (itemHash, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.known[key]
	return entry, ok && (mediaURL == "" || entry.mediaURL == mediaURL)
}

// add hashes a file unless its hash is known.
func (h *hashes) add(key, mediaURL string, data []byte) {
	_, _, _ = h.flights.Do(key+" "+mediaURL, func() (any, error) {
		if _, ok := h.get(key, mediaURL); ok {
			return nil, nil
		}
		h.workers <- struct{}{}
		defer func() { <-h.workers }()
		hash, err := hashFile(data)
		if err != nil {
			log.Printf("no perceptual hash of a feed image: %v", err)
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		for old := range h.known {
			if len(h.known) < maxHashes {
				break
			}
			delete(h.known, old) // Any of them: a lost hash is only made again.
		}
		h.known[key] = itemHash{mediaURL, hash, err == nil}
		return nil, nil
	})
}

func hashFile(data []byte) (int64, error) {
	config, _, err := stdimage.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	// A small file can have a size that takes all memory.
	if config.Width*config.Height > maxHashedPixels {
		return 0, fmt.Errorf("%dx%d is too large", config.Width, config.Height)
	}
	return image.PerceptualHash(data)
}

// boundedBuffer keeps what is written, or nothing if it is too much.
type boundedBuffer struct {
	bytes.Buffer
	overflow bool
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	if b.overflow || b.Len()+len(data) > maxHashedBytes {
		b.overflow = true
		b.Buffer = bytes.Buffer{}
		return len(data), nil
	}
	return b.Buffer.Write(data)
}

// hash returns the perceptual hash of an item. That is usually known since the
// preview was sent. Otherwise the preview is read again, for example after a
// restart, when browsers still have the image.
func (r *reader) hash(ctx context.Context, provider Provider, ref, itemID string) (hash int64, ok bool, err error) {
	key := cacheKey(provider, ref, itemID)
	r.mu.Lock()
	item, listed := r.items[key]
	r.mu.Unlock()
	mediaURL := ""
	if listed {
		mediaURL = item.value.MediaURL
	}
	if entry, ok := r.hashes.get(key, mediaURL); ok {
		return entry.hash, entry.ok, nil
	}
	file := &boundedBuffer{}
	mediaURL, err = r.send(ctx, provider, ref, itemID, true, file)
	if err != nil {
		return 0, false, err
	}
	if file.overflow {
		return 0, false, nil
	}
	r.hashes.add(key, mediaURL, file.Bytes())
	entry, _ := r.hashes.get(key, mediaURL)
	return entry.hash, entry.ok, nil
}

// Uploaded returns the IDs of uploaded images that items look the same as, by
// item ID. It may be wrong, and misses items whose file cannot be read now.
func (s *Service) Uploaded(ctx context.Context, userID, sourceID uint, itemIDs []string) (map[string]uint, error) {
	source, provider, err := s.open(ctx, userID, sourceID)
	if err != nil {
		return nil, err
	}
	var (
		wait   sync.WaitGroup
		mu     sync.Mutex
		hashes = make(map[string]int64, len(itemIDs))
		slots  = make(chan struct{}, hashDownloads)
	)
	for _, id := range itemIDs {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			hash, ok, err := s.reader.hash(ctx, provider, source.Ref, id)
			if err != nil {
				if !stderrors.Is(err, context.Canceled) {
					log.Printf("compare a feed image with the uploaded ones: %v", err)
				}
				return
			}
			if ok {
				mu.Lock()
				hashes[id] = hash
				mu.Unlock()
			}
		})
	}
	wait.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return image.Lookalikes(ctx, s.uploaded, hashes)
}
