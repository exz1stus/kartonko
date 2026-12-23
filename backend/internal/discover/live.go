package discover

import (
	"context"
	"reflect"
	"sync"
	"time"
)

const (
	liveInterval = 3 * time.Second
	// liveSpacing limits the requests for all sources together, so watching
	// many of them makes each one slower.
	liveSpacing     = 500 * time.Millisecond
	liveMaxInterval = time.Minute
)

// Update is the current state of a source. Page is nil until the first
// successful read, and out of date while Delayed is set.
type Update struct {
	Page    *Page
	Delayed bool
}

// live watches the newest posts of sources. A source is read by one loop,
// however many users watch it, and only while somebody does.
type live struct {
	reader   *reader
	interval time.Duration
	spacing  time.Duration

	mu    sync.Mutex
	feeds map[string]*feed
}

type feed struct {
	cancel      context.CancelFunc
	last        *Update
	subscribers map[chan Update]struct{}
}

func newLive(reader *reader, interval, spacing time.Duration) *live {
	return &live{reader: reader, interval: interval, spacing: spacing, feeds: map[string]*feed{}}
}

// subscribe returns updates of a source, starting with the current state. The
// caller has to call stop. A slow reader misses all but the latest update.
func (l *live) subscribe(provider Provider, ref string) (updates <-chan Update, stop func()) {
	key := cacheKey(provider, ref, "")
	channel := make(chan Update, 1)

	l.mu.Lock()
	defer l.mu.Unlock()
	f, ok := l.feeds[key]
	if !ok {
		ctx, cancel := context.WithCancel(context.Background())
		f = &feed{cancel: cancel, subscribers: map[chan Update]struct{}{}}
		l.feeds[key] = f
		go l.run(ctx, f, provider, ref)
	}
	f.subscribers[channel] = struct{}{}
	if f.last != nil {
		channel <- *f.last
	}

	return channel, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(f.subscribers, channel)
		if len(f.subscribers) == 0 && l.feeds[key] == f {
			f.cancel()
			delete(l.feeds, key)
		}
	}
}

func (l *live) run(ctx context.Context, f *feed, provider Provider, ref string) {
	wait := l.interval
	for {
		page, err := l.reader.refresh(ctx, provider, ref, "")
		if ctx.Err() != nil {
			return
		}
		l.publish(f, page, err != nil)
		if err != nil {
			wait = min(wait*2, liveMaxInterval)
		} else {
			wait = l.pace()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// pace returns how long to wait between two reads of a source.
func (l *live) pace() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return max(l.interval, time.Duration(len(l.feeds))*l.spacing)
}

// publish sends an update to everybody if something changed.
func (l *live) publish(f *feed, page *Page, delayed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := Update{Page: page, Delayed: delayed}
	if delayed && f.last != nil {
		next.Page = f.last.Page
	}
	if f.last != nil && f.last.Delayed == next.Delayed && reflect.DeepEqual(f.last.Page, next.Page) {
		return
	}
	f.last = &next
	for channel := range f.subscribers {
		select {
		case <-channel: // Replace an update that was not read yet.
		default:
		}
		channel <- next
	}
}
