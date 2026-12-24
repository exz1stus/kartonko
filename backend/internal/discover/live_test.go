package discover

import (
	"context"
	stderrors "errors"
	"strings"
	"sync"
	"testing"
	"time"

	"server/internal/errors"

	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	Provider
	mu      sync.Mutex
	page    *Page
	err     error
	fetches int
	expired bool // Whether the first download fails.
	finds   int
}

func (*fakeProvider) Kind() string { return "fake" }

func (p *fakeProvider) set(page *Page, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.page, p.err = page, err
}

func (p *fakeProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fetches
}

func (p *fakeProvider) Fetch(context.Context, string, string) (*Page, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fetches++
	if p.err != nil {
		return nil, p.err
	}
	copied := *p.page
	return &copied, nil
}

func (p *fakeProvider) Find(_ context.Context, _, id string) (*Item, error) {
	p.finds++
	return &Item{ID: id, MediaURL: "new"}, nil
}

func (p *fakeProvider) Download(_ context.Context, item *Item) ([]byte, error) {
	if p.expired && item.MediaURL == "old" {
		return nil, errors.ErrNotFound
	}
	return []byte(item.MediaURL), nil
}

func next(t *testing.T, updates <-chan Update) Update {
	t.Helper()
	select {
	case update := <-updates:
		return update
	case <-time.After(5 * time.Second):
		t.Fatal("no update")
		return Update{}
	}
}

func TestLive(t *testing.T) {
	first := &Page{Items: []Item{{ID: "1", Caption: "first"}}}
	edited := &Page{Items: []Item{{ID: "1", Caption: "edited"}}}
	provider := &fakeProvider{page: first}
	live := newLive(newReader(), 10*time.Millisecond, 0)

	updates, stop := live.subscribe(provider, "a")
	require.Equal(t, Update{Page: first}, next(t, updates))
	late, stopLate := live.subscribe(provider, "a")
	require.Equal(t, Update{Page: first}, next(t, late), "the current state comes first")
	require.Len(t, live.feeds, 1, "users share one loop")

	before := provider.count()
	require.Eventually(t, func() bool { return provider.count() > before+2 }, 5*time.Second, time.Millisecond)
	require.Empty(t, updates, "nothing changed")

	provider.set(edited, nil)
	require.Equal(t, Update{Page: edited}, next(t, updates))
	require.Equal(t, Update{Page: edited}, next(t, late))

	provider.set(nil, stderrors.New("limited"))
	require.Equal(t, Update{Page: edited, Delayed: true}, next(t, updates))
	provider.set(edited, nil)
	require.Equal(t, Update{Page: edited}, next(t, updates))

	stopLate()
	require.Len(t, live.feeds, 1)
	stop()
	require.Empty(t, live.feeds)
	time.Sleep(50 * time.Millisecond)
	stopped := provider.count()
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, stopped, provider.count(), "nobody watches")
}

func TestLiveSlowsDownForManySources(t *testing.T) {
	live := newLive(newReader(), 3*time.Second, 500*time.Millisecond)
	require.Equal(t, 3*time.Second, live.pace())
	for i := range 20 {
		live.feeds[string(rune('a'+i))] = &feed{}
	}
	require.Equal(t, 10*time.Second, live.pace())
}

func TestReaderSharesPages(t *testing.T) {
	provider := &fakeProvider{page: &Page{}}
	reader := newReader()
	for range 3 {
		_, err := reader.page(t.Context(), provider, "a", "")
		require.NoError(t, err)
	}
	require.Equal(t, 1, provider.fetches)
	_, err := reader.page(t.Context(), provider, "b", "")
	require.NoError(t, err)
	require.Equal(t, 2, provider.fetches)
}

func TestReaderFindsExpiredAddress(t *testing.T) {
	provider := &fakeProvider{page: &Page{Items: []Item{{ID: "1", MediaURL: "old"}}}}
	reader := newReader()
	_, err := reader.page(t.Context(), provider, "a", "")
	require.NoError(t, err)

	var data strings.Builder
	require.NoError(t, reader.write(t.Context(), provider, "a", "1", false, &data))
	require.Equal(t, "old", data.String())
	require.Zero(t, provider.finds)

	provider.expired = true
	data.Reset()
	require.NoError(t, reader.write(t.Context(), provider, "a", "1", false, &data))
	require.Equal(t, "new", data.String())
	require.Equal(t, 1, provider.finds)
}
