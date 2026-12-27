// Package telegram reads public Telegram channels from their web preview at
// t.me/s/<channel>, which needs no account. Its photos are at most 800px.
package telegram

import (
	"cmp"
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"server/internal/discover"
	"server/internal/errors"
)

const (
	maxPageSize  = 5 << 20
	maxImageSize = 20 << 20
	timeout      = 15 * time.Second
	userAgent    = "Mozilla/5.0"
)

// mediaHosts are the domains that photos may be downloaded from.
var mediaHosts = []string{"telesco.pe", "cdn-telegram.org"}

var (
	channelName = regexp.MustCompile(`^[a-z][a-z0-9_]{3,31}$`)
	postID      = regexp.MustCompile(`^[0-9]{1,18}$`)
)

type Channels struct {
	baseURL    string
	allowMedia func(*url.URL) bool
	pages      *http.Client
	media      *http.Client
}

func NewChannels() *Channels {
	return newChannels("https://t.me", isMediaURL)
}

func newChannels(baseURL string, allowMedia func(*url.URL) bool) *Channels {
	return &Channels{
		baseURL:    baseURL,
		allowMedia: allowMedia,
		pages: &http.Client{
			Timeout: timeout,
			// Telegram redirects if a channel does not exist or has no preview.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		media: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 || !allowMedia(req.URL) {
					return stderrors.New("redirect is not allowed")
				}
				return nil
			},
		},
	}
}

func isMediaURL(address *url.URL) bool {
	if address.Scheme != "https" || address.Port() != "" {
		return false
	}
	for _, host := range mediaHosts {
		if address.Hostname() == host || strings.HasSuffix(address.Hostname(), "."+host) {
			return true
		}
	}
	return false
}

func (*Channels) Kind() string { return "telegram_channel" }

// ParseRef accepts a name, @name, and links to a channel or one of its posts.
func (*Channels) ParseRef(input string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(input))
	name = strings.TrimPrefix(strings.TrimPrefix(name, "https://"), "http://")
	for _, host := range []string{"t.me/", "www.t.me/", "telegram.me/"} {
		if path, isLink := strings.CutPrefix(name, host); isLink {
			name, _, _ = strings.Cut(strings.TrimPrefix(path, "s/"), "/")
			name, _, _ = strings.Cut(name, "?")
			break
		}
	}
	name = strings.TrimPrefix(name, "@")
	if !channelName.MatchString(name) {
		return "", errors.WrapBadRequest(fmt.Errorf("not a public Telegram channel: %q", input))
	}
	return name, nil
}

// Key reads the ID of the channel, because its name can change and the other
// providers only have the ID.
func (c *Channels) Key(ctx context.Context, ref string) (string, error) {
	page, err := c.load(ctx, ref, "", "")
	if err != nil {
		return "", err
	}
	if page.channelID == 0 {
		return "", nil // Only posts have it.
	}
	return ChannelKey(page.channelID), nil
}

func (c *Channels) Describe(ctx context.Context, ref string) (*discover.Info, error) {
	page, err := c.load(ctx, ref, "", "")
	if err != nil {
		return nil, err
	}
	info := &discover.Info{Title: cmp.Or(page.title, ref)}
	if page.icon != "" {
		info.Icon = &discover.Item{MediaURL: page.icon}
	}
	return info, nil
}

func (c *Channels) Fetch(ctx context.Context, ref, before string) (*discover.Page, error) {
	if before != "" && !postID.MatchString(before) {
		return nil, errors.WrapBadRequest(fmt.Errorf("invalid cursor %q", before))
	}
	page, err := c.load(ctx, ref, "", before)
	if err != nil {
		return nil, err
	}
	return &page.Page, nil
}

func (c *Channels) Find(ctx context.Context, ref, itemID string) (*discover.Item, error) {
	if !postID.MatchString(itemID) {
		return nil, errors.ErrNotFound
	}
	// This page has the posts around the requested one.
	page, err := c.load(ctx, ref, itemID, "")
	if err != nil {
		return nil, err
	}
	for _, item := range page.Items {
		if item.ID == itemID {
			return &item, nil
		}
	}
	return nil, errors.ErrNotFound
}

func (c *Channels) Download(ctx context.Context, item *discover.Item) ([]byte, error) {
	address, err := url.Parse(item.MediaURL)
	if err != nil || !c.allowMedia(address) {
		return nil, fmt.Errorf("%w: unexpected image address", errors.ErrUnavailable)
	}
	status, data, err := get(ctx, c.media, item.MediaURL, maxImageSize)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		return data, nil
	case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return nil, errors.ErrNotFound
	default:
		return nil, fmt.Errorf("%w: image status %d", errors.ErrUnavailable, status)
	}
}

func (c *Channels) load(ctx context.Context, ref, around, before string) (*parsedPage, error) {
	address := c.baseURL + "/s/" + url.PathEscape(ref)
	if around != "" {
		address += "/" + around
	}
	if before != "" {
		address += "?before=" + before
	}
	status, data, err := get(ctx, c.pages, address, maxPageSize)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusOK:
	case status == http.StatusNotFound, status >= 300 && status < 400:
		return nil, fmt.Errorf("%w: channel %s does not exist or has no public preview", errors.ErrNotFound, ref)
	default:
		return nil, fmt.Errorf("%w: status %d", errors.ErrUnavailable, status)
	}
	return c.parse(data)
}

func get(ctx context.Context, client *http.Client, address string, limit int64) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	if int64(len(data)) > limit {
		return 0, nil, fmt.Errorf("%w: response is too large", errors.ErrUnavailable)
	}
	return res.StatusCode, data, nil
}
