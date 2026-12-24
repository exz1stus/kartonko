package discover

import (
	"bytes"
	"context"
	stdimage "image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
	"time"

	"server/internal/errors"

	"github.com/stretchr/testify/require"
)

// fileProvider has one file for every item, and counts how often it is read.
type fileProvider struct {
	fakeProvider
	file  []byte
	reads int
}

func (p *fileProvider) Download(context.Context, *Item) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads++
	if p.file == nil {
		return nil, errors.ErrUnavailable
	}
	return p.file, nil
}

func picture(t *testing.T) []byte {
	t.Helper()
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, 60, 40))
	for y := range 40 {
		for x := range 60 {
			img.Set(x, y, color.RGBA{uint8(x * y / 10), uint8(x * 4), uint8(y * 6), 255})
		}
	}
	var data bytes.Buffer
	require.NoError(t, jpeg.Encode(&data, img, nil))
	return data.Bytes()
}

func TestReaderHashesPreviews(t *testing.T) {
	provider := &fileProvider{file: picture(t)}
	provider.page = &Page{Items: []Item{{ID: "1", MediaURL: "first"}}}
	reader := newReader()
	_, err := reader.page(t.Context(), provider, "a", "")
	require.NoError(t, err)
	key := cacheKey(provider, "a", "1")

	var sent bytes.Buffer
	require.NoError(t, reader.write(t.Context(), provider, "a", "1", false, &sent))
	require.Empty(t, reader.hashes.known, "originals are too expensive")

	sent.Reset()
	require.NoError(t, reader.write(t.Context(), provider, "a", "1", true, &sent))
	require.Equal(t, provider.file, sent.Bytes())
	require.Eventually(t, func() bool { _, ok := reader.hashes.get(key, "first"); return ok }, 5*time.Second, time.Millisecond)

	reads := provider.reads
	want, ok, err := reader.hash(t.Context(), provider, "a", "1")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, reads, provider.reads, "the hash is remembered")

	// After a restart, the browser still has the image, but the hash is gone.
	restarted := newReader()
	got, ok, err := restarted.hash(t.Context(), provider, "a", "1")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, want, got)
	require.Equal(t, reads+1, provider.reads)

	// The image of the post was replaced.
	provider.set(&Page{Items: []Item{{ID: "1", MediaURL: "second"}}}, nil)
	_, err = reader.refresh(t.Context(), provider, "a", "")
	require.NoError(t, err)
	_, _, err = reader.hash(t.Context(), provider, "a", "1")
	require.NoError(t, err)
	require.Equal(t, reads+2, provider.reads)
}

func TestReaderHashFailures(t *testing.T) {
	provider := &fileProvider{}
	reader := newReader()
	_, _, err := reader.hash(t.Context(), provider, "a", "1")
	require.Error(t, err)
	require.Empty(t, reader.hashes.known, "tried again later")

	provider.file = []byte("not an image")
	for range 2 {
		_, ok, err := reader.hash(t.Context(), provider, "a", "1")
		require.NoError(t, err)
		require.False(t, ok)
	}
	require.Equal(t, 2, provider.reads, "not tried again")
}

func TestHashFileRefusesHugeImages(t *testing.T) {
	var data bytes.Buffer
	require.NoError(t, png.Encode(&data, stdimage.NewGray(stdimage.Rect(0, 0, 10_000, 4_001))))
	_, err := hashFile(data.Bytes())
	require.ErrorContains(t, err, "too large")
}

func TestBoundedBuffer(t *testing.T) {
	buffer := &boundedBuffer{}
	for range 9 {
		n, err := buffer.Write(make([]byte, 1<<20))
		require.NoError(t, err, "sending the file goes on")
		require.Equal(t, 1<<20, n)
	}
	require.True(t, buffer.overflow)
	require.Zero(t, buffer.Len())
}
