package telegram

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"server/internal/discover"
	"server/internal/errors"

	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	data, err := os.ReadFile("testdata/channel.html")
	require.NoError(t, err)
	page, err := NewChannels().parse(data)
	require.NoError(t, err)

	album := time.Date(2026, 12, 12, 7, 19, 36, 0, time.UTC)
	latest := time.Date(2026, 12, 13, 9, 55, 37, 0, time.UTC)
	require.Equal(t, "Wall & Papers", page.title)
	require.Equal(t, "https://cdn4.telesco.pe/file/icon.jpg", page.icon)
	require.Equal(t, "5996", page.Before)
	require.Equal(t, time.Date(2026, 12, 10, 11, 29, 2, 0, time.UTC), page.Since, "posts without images count")
	require.Equal(t, latest, page.Until)
	require.Equal(t, []discover.Item{
		{ID: "6010", URL: "https://t.me/wallpapers/6010", PostedAt: latest, Width: 800, Height: 400, MediaURL: "https://cdn4.telesco.pe/file/c.jpg"},
		{ID: "6002", URL: "https://t.me/wallpapers/6002", Caption: "#Tree\nSecond <line>", PostedAt: album, Width: 600, Height: 800, MediaURL: "https://cdn4.telesco.pe/file/a.jpg"},
		{ID: "6003", URL: "https://t.me/wallpapers/6003", Caption: "#Tree\nSecond <line>", PostedAt: album, Width: 540, Height: 800, MediaURL: "https://cdn4.telesco.pe/file/b.jpg"},
	}, page.Items)

	_, err = NewChannels().parse([]byte("<html><body>Something else</body></html>"))
	require.ErrorIs(t, err, errors.ErrUnavailable)
}

func TestChannelID(t *testing.T) {
	data, err := os.ReadFile("testdata/channel.html")
	require.NoError(t, err)
	page, err := NewChannels().parse(data)
	require.NoError(t, err)
	require.EqualValues(t, 1005640892, page.channelID)
	for _, token := range []string{"", "%", "bm8ganNvbg", "eyJjIjo1fQ"} {
		require.Zero(t, channelID(token), token)
	}
	// The bot sees the same channel as -100<id>.
	require.Equal(t, ChannelKey(1005640892), botChatKey(-1001005640892))
	require.Equal(t, GroupKey(1234), botChatKey(-1234))
}

func TestParseRef(t *testing.T) {
	for _, input := range []string{"wallpapers", " @Wallpapers ", "t.me/wallpapers", "https://t.me/s/wallpapers", "https://t.me/wallpapers/6002?single", "http://telegram.me/wallpapers?x=1"} {
		ref, err := NewChannels().ParseRef(input)
		require.NoError(t, err, input)
		require.Equal(t, "wallpapers", ref, input)
	}
	for _, input := range []string{"", "abc", "https://t.me/+MlMUsJCima9jNTY0", "https://t.me/c/123/4", "https://example.com/wallpapers", "../../etc", "wall papers", "name?before=1"} {
		_, err := NewChannels().ParseRef(input)
		require.ErrorIs(t, err, errors.ErrBadRequest, input)
	}
}

func TestIsMediaURL(t *testing.T) {
	for address, allowed := range map[string]bool{
		"https://cdn4.telesco.pe/file/a.jpg":      true,
		"http://cdn4.telesco.pe/file/a.jpg":       false,
		"https://cdn4.telesco.pe:8080/file/a.jpg": false,
		"https://eviltelesco.pe/a.jpg":            false,
		"https://telesco.pe.evil.com/a.jpg":       false,
		"https://telesco.pe@127.0.0.1/a.jpg":      false,
		"https://postgresql/":                     false,
	} {
		parsed, err := url.Parse(address)
		require.NoError(t, err)
		require.Equal(t, allowed, isMediaURL(parsed), address)
	}
}

func TestRequests(t *testing.T) {
	fixture, err := os.ReadFile("testdata/channel.html")
	require.NoError(t, err)
	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.String()
		switch r.URL.Path {
		case "/s/missing":
			http.Redirect(w, r, "/missing", http.StatusFound)
		case "/s/limited":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/gone.jpg":
			w.WriteHeader(http.StatusNotFound)
		case "/leave.jpg":
			http.Redirect(w, r, "http://localhost:1/secret", http.StatusFound)
		case "/photo.jpg":
			_, _ = w.Write([]byte("photo"))
		default:
			_, _ = w.Write(fixture)
		}
	}))
	defer server.Close()
	host, err := url.Parse(server.URL)
	require.NoError(t, err)
	channels := newChannels(server.URL, func(address *url.URL) bool {
		return address.Host == host.Host || isMediaURL(address)
	})
	ctx := t.Context()

	_, err = channels.Fetch(ctx, "wallpapers", "5996")
	require.NoError(t, err)
	require.Equal(t, "/s/wallpapers?before=5996", asked)
	_, err = channels.Fetch(ctx, "wallpapers", "1&x=2")
	require.ErrorIs(t, err, errors.ErrBadRequest)
	_, err = channels.Fetch(ctx, "missing", "")
	require.ErrorIs(t, err, errors.ErrNotFound)
	_, err = channels.Fetch(ctx, "limited", "")
	require.ErrorIs(t, err, errors.ErrUnavailable)

	info, err := channels.Describe(ctx, "wallpapers")
	require.NoError(t, err)
	require.Equal(t, "Wall & Papers", info.Title)
	require.NotNil(t, info.Icon)
	key, err := channels.Key(ctx, "wallpapers")
	require.NoError(t, err)
	require.Equal(t, "telegram:channel:1005640892", key)
	_, err = channels.Key(ctx, "missing")
	require.ErrorIs(t, err, errors.ErrNotFound)

	item, err := channels.Find(ctx, "wallpapers", "6003")
	require.NoError(t, err)
	require.Equal(t, "/s/wallpapers/6003", asked)
	require.Equal(t, "6003", item.ID)
	_, err = channels.Find(ctx, "wallpapers", "1")
	require.ErrorIs(t, err, errors.ErrNotFound)

	data, err := channels.Download(ctx, &discover.Item{MediaURL: server.URL + "/photo.jpg"})
	require.NoError(t, err)
	require.Equal(t, "photo", string(data))
	_, err = channels.Download(ctx, &discover.Item{MediaURL: server.URL + "/gone.jpg"})
	require.ErrorIs(t, err, errors.ErrNotFound)
	_, err = channels.Download(ctx, &discover.Item{MediaURL: server.URL + "/leave.jpg"})
	require.ErrorIs(t, err, errors.ErrUnavailable)
	_, err = channels.Download(ctx, &discover.Item{MediaURL: "http://localhost:1/secret"})
	require.ErrorIs(t, err, errors.ErrUnavailable)
}
