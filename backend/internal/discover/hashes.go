package discover

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	stdimage "image"
	"log"
	"sync"
	"time"

	"server/internal/access"
	"server/internal/image"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// maxHashes is how many items are remembered, in about 200 bytes each.
	maxHashes = 20_000
	// hashAge is how long the database keeps a hash.
	hashAge = 30 * 24 * time.Hour
	// hashWorkers is how many images are decoded at once, so that the feed never
	// takes all processors.
	hashWorkers = 2
	// hashDownloads is how many files one request may read again at once.
	hashDownloads = 4
	// Larger files are not hashed. Previews are far below that.
	maxHashedBytes  = 8 << 20
	maxHashedPixels = 40_000_000
)

// ItemHash is the perceptual hash of the file that an item had. Making it again
// after a restart would take a download. Sources can be private, so the item and
// the address of its file are only stored as digests.
type ItemHash struct {
	Item      string    `gorm:"primaryKey;size:64"`
	File      string    `gorm:"not null;size:64"`
	Hash      int64     `gorm:"not null"`
	Valid     bool      `gorm:"not null"` // Not set if the file cannot be hashed.
	CreatedAt time.Time `gorm:"not null;index"`
}

func (ItemHash) TableName() string { return "discover_item_hashes" }

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// hashes remembers the perceptual hashes of items that somebody has seen.
type hashes struct {
	flights singleflight.Group
	workers chan struct{}
	db      *gorm.DB // Nil to only remember them until a restart.

	mu      sync.Mutex
	known   map[string]ItemHash
	cleaned time.Time
}

func newHashes() *hashes {
	return &hashes{workers: make(chan struct{}, hashWorkers), known: map[string]ItemHash{}}
}

// get returns the hash of an item. An empty mediaURL accepts any file of it.
func (h *hashes) get(key, mediaURL string) (ItemHash, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.known[key]
	return entry, ok && (mediaURL == "" || entry.File == digest(mediaURL))
}

// load is get that also looks in the database.
func (h *hashes) load(ctx context.Context, key, mediaURL string) (ItemHash, bool) {
	if entry, ok := h.get(key, mediaURL); ok || h.db == nil {
		return entry, ok
	}
	var stored []ItemHash
	if err := h.db.WithContext(ctx).Where("item = ?", digest(key)).Limit(1).Find(&stored).Error; err != nil {
		log.Printf("read the hash of a feed image: %v", err)
	}
	if len(stored) == 0 {
		return ItemHash{}, false
	}
	h.remember(key, stored[0])
	return h.get(key, mediaURL)
}

func (h *hashes) remember(key string, entry ItemHash) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for old := range h.known {
		if len(h.known) < maxHashes {
			break
		}
		delete(h.known, old) // Any of them.
	}
	h.known[key] = entry
}

func (h *hashes) store(entry ItemHash) {
	if h.db == nil {
		return
	}
	now := time.Now()
	h.mu.Lock()
	clean := now.Sub(h.cleaned) > 24*time.Hour
	if clean {
		h.cleaned = now
	}
	h.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := h.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&entry).Error
	if err == nil && clean {
		err = h.db.WithContext(ctx).Where("created_at < ?", now.Add(-hashAge)).Delete(&ItemHash{}).Error
	}
	if err != nil {
		log.Printf("store the hash of a feed image: %v", err)
	}
}

// add hashes a file unless its hash is known.
func (h *hashes) add(key, mediaURL string, data []byte) {
	_, _, _ = h.flights.Do(key+" "+mediaURL, func() (any, error) {
		if _, ok := h.get(key, mediaURL); ok {
			return nil, nil
		}
		h.workers <- struct{}{}
		hash, err := hashFile(data)
		<-h.workers
		if err != nil {
			log.Printf("no perceptual hash of a feed image: %v", err)
		}
		entry := ItemHash{Item: digest(key), File: digest(mediaURL), Hash: hash, Valid: err == nil, CreatedAt: time.Now()}
		h.remember(key, entry)
		h.store(entry)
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
// preview was sent. Otherwise the preview is read again.
func (r *reader) hash(ctx context.Context, provider Provider, ref, itemID string) (hash int64, ok bool, err error) {
	key := cacheKey(provider, ref, itemID)
	r.mu.Lock()
	item, listed := r.items[key]
	r.mu.Unlock()
	mediaURL := ""
	if listed {
		mediaURL = item.value.MediaURL
	}
	if entry, ok := r.hashes.load(ctx, key, mediaURL); ok {
		return entry.Hash, entry.Valid, nil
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
	return entry.Hash, entry.Valid, nil
}

// Uploaded returns the IDs of images in the library of the user that items look
// the same as, by item ID. It may be wrong, and misses items whose file cannot be read now.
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
	return image.Lookalikes(access.As(ctx, userID), s.uploaded, hashes)
}
