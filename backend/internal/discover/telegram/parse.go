package telegram

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"server/internal/discover"
	"server/internal/errors"

	"golang.org/x/net/html"
)

// photoSize is the longest side of the photos in the preview.
const photoSize = 800

var (
	backgroundURL = regexp.MustCompile(`background-image:\s*url\(['"]?([^'")]+)`)
	paddingTop    = regexp.MustCompile(`padding-top:\s*([\d.]+)%`)
)

type parsedPage struct {
	discover.Page
	title string
	icon  string
	// channelID is 0 if the page does not tell.
	channelID int64
}

func (c *Channels) parse(data []byte) (*parsedPage, error) {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	page := &parsedPage{}
	seen := make(map[string]bool)
	known := false // Whether this looks like a channel at all.
	for node := range doc.Descendants() {
		switch {
		case hasClass(node, "tgme_channel_info_header_title"):
			page.title = strings.TrimSpace(text(node))
			known = true
		case page.icon == "" && node.Data == "img" && hasClass(node.Parent, "tgme_page_photo_image"):
			page.icon = attr(node, "src")
		case hasClass(node, "tme_no_messages_found"):
			known = true
		case hasClass(node, "js-messages_more"):
			if before := attr(node, "data-before"); before != "" {
				page.Before = before
			}
		case attr(node, "data-post") != "":
			known = true
			c.addPost(page, node, seen)
			if page.channelID == 0 {
				page.channelID = channelID(attr(node, "data-view"))
			}
		}
	}
	if !known {
		return nil, fmt.Errorf("%w: the Telegram page has changed", errors.ErrUnavailable)
	}
	// Telegram has the newest at the end. Images of one post stay in order.
	slices.SortStableFunc(page.Items, func(a, b discover.Item) int { return b.PostedAt.Compare(a.PostedAt) })
	return page, nil
}

// channelID reads the token with which the page counts views of a post. It is
// base64 of JSON with the negative ID of the channel.
func channelID(token string) int64 {
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(token, "="))
	if err != nil {
		return 0
	}
	var view struct {
		Channel int64 `json:"c"`
	}
	if json.Unmarshal(data, &view) != nil || view.Channel >= 0 {
		return 0
	}
	return -view.Channel
}

func (c *Channels) addPost(page *parsedPage, post *html.Node, seen map[string]bool) {
	var photos []*html.Node
	var caption string
	var posted time.Time
	for node := range post.Descendants() {
		switch {
		case hasClass(node, "tgme_widget_message_photo_wrap"):
			photos = append(photos, node)
		case caption == "" && hasClass(node, "js-message_text"):
			caption = strings.TrimSpace(text(node))
		case node.Data == "time" && attr(node, "datetime") != "":
			// Quoted posts have no date, so the last one is that of the post.
			if parsed, err := time.Parse(time.RFC3339, attr(node, "datetime")); err == nil {
				posted = parsed.UTC()
			}
		}
	}
	if posted.IsZero() {
		return
	}
	if page.Since.IsZero() || posted.Before(page.Since) {
		page.Since = posted
	}
	if posted.After(page.Until) {
		page.Until = posted
	}
	for _, photo := range photos {
		if item, ok := c.photo(photo); ok && !seen[item.ID] {
			seen[item.ID] = true
			item.Caption, item.PostedAt = caption, posted
			page.Items = append(page.Items, item)
		}
	}
}

func (c *Channels) photo(node *html.Node) (discover.Item, bool) {
	link, _, _ := strings.Cut(attr(node, "href"), "?")
	id := link[strings.LastIndex(link, "/")+1:]
	match := backgroundURL.FindStringSubmatch(attr(node, "style"))
	if !postID.MatchString(id) || !strings.HasPrefix(link, "https://t.me/") || match == nil {
		return discover.Item{}, false
	}
	address := match[1]
	if strings.HasPrefix(address, "//") {
		address = "https:" + address
	}
	if parsed, err := url.Parse(address); err != nil || !c.allowMedia(parsed) {
		return discover.Item{}, false
	}
	width, height := size(node)
	return discover.Item{ID: id, URL: link, Width: width, Height: height, MediaURL: address}, true
}

// size returns dimensions with the right proportions. The page does not have
// the real ones.
func size(photo *html.Node) (width, height int) {
	ratio := 1.0 // Width by height.
	// Photos in an album have it as an attribute, others as a percentage.
	if value, err := strconv.ParseFloat(attr(photo, "data-ratio"), 64); err == nil {
		ratio = value
	} else {
		for node := range photo.Descendants() {
			if match := paddingTop.FindStringSubmatch(attr(node, "style")); match != nil {
				if percent, err := strconv.ParseFloat(match[1], 64); err == nil {
					ratio = 100 / percent
				}
				break
			}
		}
	}
	if !(ratio >= 0.05 && ratio <= 20) {
		ratio = 1
	}
	if ratio >= 1 {
		return photoSize, int(math.Round(photoSize / ratio))
	}
	return int(math.Round(photoSize * ratio)), photoSize
}

func attr(node *html.Node, name string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return attribute.Val
		}
	}
	return ""
}

func hasClass(node *html.Node, class string) bool {
	return node.Type == html.ElementNode && slices.Contains(strings.Fields(attr(node, "class")), class)
}

func text(node *html.Node) string {
	var result strings.Builder
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			result.WriteString(child.Data)
		} else if child.Data == "br" {
			result.WriteByte('\n')
		}
	}
	return result.String()
}
