// Package web finds images in feeds and on pages.
package web

import (
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"server/internal/fetch"

	"golang.org/x/net/html"
)

// Image is a link to an image. The size is 0 if it is not known.
type Image struct {
	URL           string
	Width, Height int
}

var imageExtensions = []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".bmp", ".jxl", ".heic", ".tiff"}

func looksLikeImage(address *url.URL) bool {
	return slices.Contains(imageExtensions, strings.ToLower(path.Ext(address.Path)))
}

// maxPixel is the size of images that only count visitors.
const maxPixel = 3

func attr(node *html.Node, name string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return attribute.Val
		}
	}
	return ""
}

func size(value string) int {
	number, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(value), "px"))
	if err != nil || number < 0 {
		return 0
	}
	return number
}

// linkAround returns the link that a node is inside of.
func linkAround(node *html.Node) *html.Node {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == "a" {
			return parent
		}
	}
	return nil
}

// largestSource reads a srcset, which lists the same image in several sizes.
func largestSource(srcset string) string {
	best, most := "", 0.0
	for candidate := range strings.SplitSeq(srcset, ", ") {
		fields := strings.Fields(strings.Trim(candidate, ", \n\t"))
		if len(fields) == 0 {
			continue
		}
		weight := 1.0
		if len(fields) > 1 {
			weight, _ = strconv.ParseFloat(strings.TrimRight(fields[1], "wx"), 64)
		}
		if weight > most {
			best, most = fields[0], weight
		}
	}
	return best
}

// imagesIn returns the images of a document. If a small image links to a large
// one, it only returns the large one.
func imagesIn(doc *html.Node, page *url.URL) []Image {
	type found struct {
		Image
		preview bool // Links to something else, which may be the real image.
	}
	var images []found
	direct := false // There are links to images with words instead of a preview.
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		switch node.Data {
		case "a":
			target := fetch.Resolve(page, attr(node, "href"))
			if target == nil || !looksLikeImage(target) {
				continue
			}
			preview := false
			for child := range node.Descendants() {
				preview = preview || child.Type == html.ElementNode && child.Data == "img"
			}
			direct = direct || !preview
			images = append(images, found{Image: Image{URL: target.String()}})
		case "img":
			link := linkAround(node)
			if link != nil {
				if target := fetch.Resolve(page, attr(link, "href")); target != nil && looksLikeImage(target) {
					continue
				}
			}
			source := largestSource(attr(node, "srcset"))
			for _, name := range []string{"data-src", "src"} {
				if source == "" {
					source = attr(node, name)
				}
			}
			address := fetch.Resolve(page, source)
			width, height := size(attr(node, "width")), size(attr(node, "height"))
			if source == "" || address == nil || width > 0 && width <= maxPixel || height > 0 && height <= maxPixel {
				continue
			}
			images = append(images, found{Image{address.String(), width, height}, link != nil})
		}
	}
	var result []Image
	for _, image := range images {
		if !(image.preview && direct) {
			result = append(result, image.Image)
		}
	}
	return unique(result)
}

func unique(images []Image) []Image {
	seen := make(map[string]bool, len(images))
	return slices.DeleteFunc(images, func(image Image) bool {
		known := seen[image.URL]
		seen[image.URL] = true
		return known
	})
}
