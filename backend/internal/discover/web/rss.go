package web

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"server/internal/discover"
	"server/internal/errors"
	"server/internal/fetch"

	"golang.org/x/sync/singleflight"
)

const (
	maxFeed = 10 << 20
	// feedAge is how long a feed is kept. The live feed asks every 3 seconds, which
	// the owners of websites would not like.
	feedAge = 5 * time.Minute
	// unknownSize stands for the sides of an image that the feed does not tell.
	unknownSize = 800
)

// Feeds reads RSS and Atom feeds. A ref is the address of a feed, or of a page
// that names its feed.
type Feeds struct {
	client  *fetch.Client
	flights singleflight.Group

	mu     sync.Mutex
	loaded map[string]*loadedFeed
}

type loadedFeed struct {
	discover.Info
	discover.Page
	address string // Of the feed itself.
	at      time.Time
}

func NewFeeds(client *fetch.Client) *Feeds {
	return &Feeds{client: client, loaded: map[string]*loadedFeed{}}
}

func (*Feeds) Kind() string { return "rss" }

func (*Feeds) ParseRef(input string) (string, error) {
	address, err := fetch.Parse(input)
	if err != nil {
		return "", err
	}
	address.Host = strings.ToLower(address.Host)
	return address.String(), nil
}

// Secret tells whether the address has something that can be a password.
func (*Feeds) Secret(ref string) bool {
	address, err := url.Parse(ref)
	return err != nil || address.User != nil || address.RawQuery != ""
}

func (f *Feeds) Key(ctx context.Context, ref string) (string, error) {
	loaded, err := f.load(ctx, ref)
	if err != nil {
		return "", err
	}
	return "rss:" + loaded.address, nil
}

func (f *Feeds) Describe(ctx context.Context, ref string) (*discover.Info, error) {
	loaded, err := f.load(ctx, ref)
	if err != nil {
		return nil, err
	}
	return &loaded.Info, nil
}

// Fetch has a single page, because feeds only have their newest posts.
func (f *Feeds) Fetch(ctx context.Context, ref, before string) (*discover.Page, error) {
	if before != "" {
		return &discover.Page{}, nil
	}
	loaded, err := f.load(ctx, ref)
	if err != nil {
		return nil, err
	}
	return &loaded.Page, nil
}

func (f *Feeds) Find(ctx context.Context, ref, itemID string) (*discover.Item, error) {
	loaded, err := f.load(ctx, ref)
	if err != nil {
		return nil, err
	}
	for _, item := range loaded.Items {
		if item.ID == itemID {
			return &item, nil
		}
	}
	return nil, errors.ErrNotFound
}

func (f *Feeds) Download(ctx context.Context, item *discover.Item) ([]byte, error) {
	response, err := f.client.Get(ctx, item.MediaURL, MaxFile)
	if err != nil {
		return nil, err
	}
	return response.Data, nil
}

func (f *Feeds) load(ctx context.Context, ref string) (*loadedFeed, error) {
	f.mu.Lock()
	known := f.loaded[ref]
	f.mu.Unlock()
	if known != nil && time.Since(known.at) < feedAge {
		return known, nil
	}
	loaded, err, _ := f.flights.Do(ref, func() (any, error) {
		loaded, err := f.read(ctx, ref)
		if err != nil {
			return nil, err
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		for key, old := range f.loaded {
			if time.Since(old.at) > feedAge {
				delete(f.loaded, key)
			}
		}
		f.loaded[ref] = loaded
		return loaded, nil
	})
	if err != nil {
		return nil, err
	}
	return loaded.(*loadedFeed), nil
}

func (f *Feeds) read(ctx context.Context, ref string) (*loadedFeed, error) {
	response, err := f.client.Get(ctx, ref, maxFeed)
	if err != nil {
		return nil, err
	}
	parsed, err := parseFeed(response.Data, response.URL)
	if stderrors.Is(err, errNoFeed) {
		// It may be the page that the feed belongs to.
		doc, base, pageErr := parseHTML(response)
		if pageErr != nil {
			return nil, pageErr
		}
		address := feedOf(doc, base)
		if address == "" {
			return nil, fmt.Errorf("%w: there is no RSS or Atom feed at this address", errors.ErrNotFound)
		}
		if response, err = f.client.Get(ctx, address, maxFeed); err != nil {
			return nil, err
		}
		if parsed, err = parseFeed(response.Data, response.URL); err != nil {
			return nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
		}
	}
	if err != nil {
		return nil, err
	}
	loaded := &loadedFeed{address: response.URL.String(), at: time.Now()}
	loaded.Title = cmp.Or(plainText(parsed.title), response.URL.Hostname())
	if parsed.icon != "" {
		loaded.Icon = &discover.Item{MediaURL: parsed.icon}
	}
	loaded.Page = pageOf(parsed.entries)
	return loaded, nil
}

func pageOf(entries []entry) discover.Page {
	// Without any times, a fixed one keeps the feed from changing all the time.
	fillTimes(entries, time.Unix(0, 0).UTC())
	slices.SortStableFunc(entries, func(a, b entry) int { return b.postedAt.Compare(a.postedAt) })
	page := discover.Page{}
	if len(entries) > 0 {
		page.Until, page.Since = entries[0].postedAt, entries[len(entries)-1].postedAt
	}
	seen := map[string]int{}
	for _, entry := range entries {
		for _, image := range entry.images {
			item := discover.Item{
				ID: itemID(entry.id, image.URL, seen), URL: cmp.Or(entry.link, image.URL), Caption: entry.caption,
				PostedAt: entry.postedAt, Width: image.Width, Height: image.Height, MediaURL: image.URL,
			}
			if item.Width == 0 || item.Height == 0 {
				item.Width, item.Height = unknownSize, unknownSize
			}
			page.Items = append(page.Items, item)
		}
	}
	return page
}

// itemID leaves out the query of the address, which often has a signature that
// changes. seen tells images apart that only differ in it.
func itemID(entryID, address string, seen map[string]int) string {
	path, _, _ := strings.Cut(address, "?")
	key := entryID + "\n" + path
	seen[key]++
	if seen[key] > 1 {
		key = fmt.Sprintf("%s\n%d", key, seen[key])
	}
	return digest(key)
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}
