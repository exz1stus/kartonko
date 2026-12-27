package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"server/internal/errors"
	"server/internal/fetch"
	"server/internal/testutil"

	"github.com/stretchr/testify/require"
)

const rssFeed = `<?xml version="1.0"?>
<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:atom="http://www.w3.org/2005/Atom">
<channel><title>Cats &amp; dogs</title><atom:link href="https://example.com/feed" rel="self"/><link>https://example.com</link>
<image><url>/icon.png</url></image>
<item><title>Old</title><guid>a</guid><link>https://example.com/a</link><pubDate>Mon, 30 Nov 2026 10:00:00 +0000</pubDate>
  <enclosure url="https://example.com/a.jpg?sig=1" type="image/jpeg" length="1"/><enclosure url="https://example.com/a.mp3" type="audio/mpeg"/></item>
<item><title>New &lt;b&gt;post&lt;/b&gt;</title><guid>b</guid><link>https://example.com/b/</link><pubDate>Tue, 01 Dec 2026 10:00:00 +0000</pubDate>
  <media:title>not the title</media:title><media:content url="https://example.com/b.png" medium="image" width="640" height="480"/>
  <description>&lt;p&gt;&lt;img src="inline.png" width="300" height="200"&gt;&lt;img src="/pixel.gif" width="1" height="1"&gt;&lt;/p&gt;</description></item>
<item><title>No date</title><guid>c</guid><content:encoded><![CDATA[<a href="https://example.com/large.jpg"><img src="https://example.com/small.jpg"></a>]]></content:encoded></item>
</channel></rss>`

const atomFeed = `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/"><title>Atom</title>
<entry><id>1</id><title>One</title><link rel="self" href="https://example.com/self"/><link href="/one"/><updated>2026-12-02T10:00:00Z</updated>
  <media:thumbnail url="https://example.com/t.jpg"/><content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><img src="x.webp"/></div></content></entry>
<entry><id>2</id><title>Two</title><link rel="enclosure" type="image/png" href="https://example.com/2.png"/><published>2026-12-01T10:00:00Z</published>
  <media:group><media:content url="https://example.com/s.jpg" width="100"/><media:content url="https://example.com/l.jpg" width="900"/></media:group></entry>
<entry><id>3</id><title>Three</title><media:thumbnail url="https://example.com/only.jpg"/></entry></feed>`

func links(images []Image) []string {
	var result []string
	for _, image := range images {
		result = append(result, image.URL)
	}
	return result
}

func parse(t *testing.T, data string) *feed {
	t.Helper()
	address, _ := url.Parse("https://example.com/feed")
	parsed, err := parseFeed([]byte(data), address)
	require.NoError(t, err)
	return parsed
}

func TestParseRSS(t *testing.T) {
	parsed := parse(t, rssFeed)
	require.Equal(t, "Cats & dogs", parsed.title)
	require.Equal(t, "https://example.com/icon.png", parsed.icon)
	require.Len(t, parsed.entries, 3)
	require.Equal(t, []string{"https://example.com/a.jpg?sig=1"}, links(parsed.entries[0].images))
	require.Equal(t, "New post", parsed.entries[1].caption)
	require.Equal(t, "https://example.com/b/", parsed.entries[1].link)
	require.Equal(t, []Image{{"https://example.com/b.png", 640, 480}, {"https://example.com/b/inline.png", 300, 200}}, parsed.entries[1].images)
	require.Equal(t, []string{"https://example.com/large.jpg"}, links(parsed.entries[2].images))
}

func TestParseAtom(t *testing.T) {
	entries := parse(t, atomFeed).entries
	require.Equal(t, "https://example.com/one", entries[0].link)
	require.Equal(t, []string{"https://example.com/x.webp"}, links(entries[0].images), "previews are only used without anything better")
	require.Equal(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), entries[0].postedAt)
	require.Equal(t, []string{"https://example.com/2.png", "https://example.com/l.jpg"}, links(entries[1].images))
	require.Equal(t, []string{"https://example.com/only.jpg"}, links(entries[2].images))
}

func TestPageOf(t *testing.T) {
	page := pageOf(parse(t, rssFeed).entries)
	require.Empty(t, page.Before)
	require.Equal(t, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), page.Until)
	var captions []string
	for _, item := range page.Items {
		captions = append(captions, item.Caption)
	}
	require.Equal(t, []string{"New post", "New post", "No date", "Old"}, captions, "newest first, and posts without a date keep their place")
	require.Equal(t, unknownSize, page.Items[3].Width)
	require.Equal(t, digest("a\nhttps://example.com/a.jpg"), page.Items[3].ID, "a new signature does not make a new item")
}

func TestLargestSource(t *testing.T) {
	require.Equal(t, "b.jpg", largestSource("a.jpg 480w, b.jpg 1200w, c.jpg 800w"))
	require.Equal(t, "b.jpg", largestSource("a.jpg, b.jpg 2x"))
	require.Equal(t, "", largestSource(""))
}

func TestFeedsAndPages(t *testing.T) {
	picture := testutil.MakeTestPNG(t, 20, 10)
	reads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`<html><head><title> My  blog </title><link rel="alternate" type="application/rss+xml" href="feed.xml">
				<meta property="og:image" content="/main.png"></head><body><img src="data:image/gif;base64,R0lGOD"><img src="/main.png"><img src="other.png"></body></html>`))
		case "/feed.xml":
			reads++
			w.Write([]byte(rssFeed))
		case "/main.png":
			w.Write(picture)
		case "/empty":
			w.Write([]byte("<p>nothing</p>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := fetch.NewUnrestricted()

	feeds := NewFeeds(client)
	info, err := feeds.Describe(t.Context(), server.URL+"/")
	require.NoError(t, err)
	require.Equal(t, "Cats & dogs", info.Title)
	page, err := feeds.Fetch(t.Context(), server.URL+"/", "")
	require.NoError(t, err)
	require.Len(t, page.Items, 4)
	require.Equal(t, 1, reads, "the feed is kept for a while")
	found, err := feeds.Find(t.Context(), server.URL+"/", page.Items[1].ID)
	require.NoError(t, err)
	require.Equal(t, page.Items[1], *found)
	fromPage, err := feeds.Key(t.Context(), server.URL+"/")
	require.NoError(t, err)
	direct, err := feeds.Key(t.Context(), server.URL+"/feed.xml")
	require.NoError(t, err)
	require.Equal(t, direct, fromPage)
	_, err = feeds.Describe(t.Context(), server.URL+"/empty")
	require.ErrorIs(t, err, errors.ErrNotFound)
	require.True(t, feeds.Secret("https://example.com/feed?token=1"))
	require.False(t, feeds.Secret("https://example.com/feed"))

	read, err := ReadPage(t.Context(), client, server.URL)
	require.NoError(t, err)
	require.Equal(t, "My blog", read.Title)
	require.Equal(t, server.URL+"/feed.xml", read.Feed)
	require.Equal(t, []string{server.URL + "/main.png", server.URL + "/other.png"}, links(read.Images))
	read, err = ReadPage(t.Context(), client, server.URL+"/main.png")
	require.NoError(t, err)
	require.Equal(t, []Image{{server.URL + "/main.png", 20, 10}}, read.Images)
	_, err = ReadPage(t.Context(), client, server.URL+"/empty")
	require.ErrorIs(t, err, errors.ErrNotFound)
}
