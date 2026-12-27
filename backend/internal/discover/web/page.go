package web

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"server/internal/errors"
	"server/internal/fetch"
	"server/internal/image"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	// MaxFile is the size of the largest image that is read.
	MaxFile       = 30 << 20
	maxPageImages = 100
)

// Page is what an address leads to.
type Page struct {
	URL    string
	Title  string
	Images []Image // The most important first.
	// Feed is the address of the feed of the page, if it has one.
	Feed string
}

// ReadPage finds the images at an address. The address of an image is a page
// with that image.
func ReadPage(ctx context.Context, client *fetch.Client, address string) (*Page, error) {
	parsed, err := fetch.Parse(address)
	if err != nil {
		return nil, err
	}
	response, err := client.Get(ctx, parsed.String(), MaxFile)
	if err != nil {
		return nil, err
	}
	if _, _, err := image.ToSupportedFormat(response.Data); err == nil {
		width, height, _ := image.GetDimensionsBytes(response.Data)
		return &Page{
			URL: response.URL.String(), Title: response.URL.Hostname(),
			Images: []Image{{response.URL.String(), int(width), int(height)}},
		}, nil
	}
	doc, base, err := parseHTML(response)
	if err != nil {
		return nil, err
	}

	page := &Page{URL: response.URL.String(), Feed: feedOf(doc, base)}
	var main []Image // What the page wants to be shown for it elsewhere.
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		switch node.Data {
		case "title":
			if page.Title == "" && node.FirstChild != nil {
				page.Title = strings.Join(strings.Fields(node.FirstChild.Data), " ")
			}
		case "meta":
			name := strings.ToLower(cmp.Or(attr(node, "property"), attr(node, "name")))
			if slices.Contains([]string{"og:image", "og:image:url", "twitter:image", "twitter:image:src"}, name) && attr(node, "content") != "" {
				if address := fetch.Resolve(base, attr(node, "content")); address != nil {
					main = append(main, Image{URL: address.String()})
				}
			}
		}
	}
	page.Title = cmp.Or(page.Title, response.URL.Hostname())
	page.Images = unique(append(main, imagesIn(doc, base)...))
	page.Images = page.Images[:min(len(page.Images), maxPageImages)]
	if len(page.Images) == 0 && page.Feed == "" {
		return nil, fmt.Errorf("%w: there are no images at this address", errors.ErrNotFound)
	}
	return page, nil
}

// parseHTML also returns the address that links are relative to.
func parseHTML(response *fetch.Response) (*html.Node, *url.URL, error) {
	reader, err := charset.NewReader(bytes.NewReader(response.Data), "text/html")
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	doc, err := html.Parse(reader)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
	base := response.URL
	for node := range doc.Descendants() {
		if node.Type == html.ElementNode && node.Data == "base" {
			if address := fetch.Resolve(base, attr(node, "href")); address != nil {
				base = address
			}
			break
		}
	}
	return doc, base, nil
}

func feedOf(doc *html.Node, base *url.URL) string {
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.Data != "link" || !strings.EqualFold(attr(node, "rel"), "alternate") {
			continue
		}
		kind := strings.ToLower(attr(node, "type"))
		if kind != "application/rss+xml" && kind != "application/atom+xml" {
			continue
		}
		if address := fetch.Resolve(base, attr(node, "href")); address != nil {
			return address.String()
		}
	}
	return ""
}
