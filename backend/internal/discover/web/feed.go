package web

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"server/internal/fetch"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	mediaRSS   = "http://search.yahoo.com/mrss/"
	contentRSS = "http://purl.org/rss/1.0/modules/content/"
	maxCaption = 2000 // Characters.
)

// element is any part of a feed. Feeds mix several formats, so their elements
// are looked up by name instead of being mapped to a type for each format.
type element struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []element  `xml:",any"`
}

func (e *element) attr(name string) string {
	for _, attribute := range e.Attrs {
		if attribute.Name.Local == name {
			return attribute.Value
		}
	}
	return ""
}

// text returns the text of the first child that has one of the names. Names with
// a space begin with their namespace; others only match elements without a known
// extension.
func (e *element) text(names ...string) string {
	for _, name := range names {
		for i := range e.Children {
			if text := strings.TrimSpace(e.Children[i].Text); e.Children[i].is(name) && text != "" {
				return text
			}
		}
	}
	return ""
}

func (e *element) is(name string) bool {
	if space, local, ok := strings.Cut(name, " "); ok {
		return e.XMLName.Space == space && e.XMLName.Local == local
	}
	return e.XMLName.Local == name && e.XMLName.Space != mediaRSS && e.XMLName.Space != contentRSS
}

func (e *element) all(name string) []*element {
	var found []*element
	for i := range e.Children {
		if e.Children[i].is(name) {
			found = append(found, &e.Children[i])
		}
	}
	return found
}

type feed struct {
	title   string
	icon    string
	entries []entry
}

type entry struct {
	id       string
	link     string
	caption  string
	postedAt time.Time // Zero if the feed does not tell.
	images   []Image
}

var errNoFeed = fmt.Errorf("not a feed")

// parseFeed reads RSS, RDF and Atom.
func parseFeed(data []byte, address *url.URL) (*feed, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	decoder.Entity = xml.HTMLEntity
	decoder.CharsetReader = charset.NewReaderLabel
	var root element
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("%w: %v", errNoFeed, err)
	}
	channel := &root
	var posts []*element
	switch root.XMLName.Local {
	case "rss", "RDF":
		if channels := root.all("channel"); len(channels) > 0 {
			channel = channels[0]
		}
		posts = append(channel.all("item"), root.all("item")...)
	case "feed":
		posts = root.all("entry")
	default:
		return nil, errNoFeed
	}

	result := &feed{title: channel.text("title")}
	icon := channel.text("logo", "icon")
	for _, picture := range channel.all("image") {
		icon = cmp.Or(picture.text("url"), icon)
	}
	if icon != "" {
		if link := fetch.Resolve(address, icon); link != nil {
			result.icon = link.String()
		}
	}
	for _, post := range posts {
		result.entries = append(result.entries, parseEntry(post, address))
	}
	return result, nil
}

func parseEntry(post *element, address *url.URL) entry {
	base := address
	parsed := entry{caption: plainText(post.text("title"))}
	for _, link := range post.all("link") {
		if rel := link.attr("rel"); rel != "" && rel != "alternate" {
			continue
		}
		if target := fetch.Resolve(address, cmp.Or(link.attr("href"), strings.TrimSpace(link.Text))); target != nil {
			parsed.link, base = target.String(), target
			break
		}
	}
	parsed.id = cmp.Or(post.text("guid", "id"), parsed.link, parsed.caption)
	parsed.postedAt = parseTime(post.text("pubDate", "published", "date", "updated"))

	var images, previews []Image
	add := func(to *[]Image, link string, width, height int) {
		if target := fetch.Resolve(base, link); link != "" && target != nil {
			*to = append(*to, Image{target.String(), width, height})
		}
	}
	for _, file := range append(post.all("enclosure"), post.all("link")...) {
		link := cmp.Or(file.attr("url"), file.attr("href"))
		if (file.is("enclosure") || file.attr("rel") == "enclosure") && isImage(file, link) {
			add(&images, link, 0, 0)
		}
	}
	for _, file := range post.all(mediaRSS + " content") {
		if isImage(file, file.attr("url")) {
			add(&images, file.attr("url"), size(file.attr("width")), size(file.attr("height")))
		}
	}
	for _, group := range post.all(mediaRSS + " group") {
		// A group has the same image in several sizes.
		var best *element
		for _, file := range group.all(mediaRSS + " content") {
			if isImage(file, file.attr("url")) && (best == nil || size(file.attr("width")) > size(best.attr("width"))) {
				best = file
			}
		}
		if best != nil {
			add(&images, best.attr("url"), size(best.attr("width")), size(best.attr("height")))
		}
		for _, preview := range group.all(mediaRSS + " thumbnail") {
			add(&previews, preview.attr("url"), size(preview.attr("width")), size(preview.attr("height")))
		}
	}
	for _, preview := range post.all(mediaRSS + " thumbnail") {
		add(&previews, preview.attr("url"), size(preview.attr("width")), size(preview.attr("height")))
	}
	for _, name := range []string{contentRSS + " encoded", "content", "description", "summary"} {
		for _, body := range post.all(name) {
			if doc, err := html.Parse(strings.NewReader(body.markup())); err == nil {
				images = append(images, imagesIn(doc, base)...)
			}
		}
	}
	if len(images) == 0 && len(previews) > 0 {
		images = previews[:1]
	}
	parsed.images = unique(images)
	return parsed
}

// markup returns the HTML of a text, which is escaped or, in Atom, part of the XML.
func (e *element) markup() string {
	if len(e.Children) == 0 {
		return e.Text
	}
	var result strings.Builder
	var write func(*element)
	write = func(part *element) {
		if part.is("img") || part.is("a") {
			result.WriteString("<" + part.XMLName.Local)
			for _, attribute := range part.Attrs {
				result.WriteString(" " + attribute.Name.Local + `="` + html.EscapeString(attribute.Value) + `"`)
			}
			result.WriteString(">")
		}
		for i := range part.Children {
			write(&part.Children[i])
		}
		if part.is("a") {
			result.WriteString("</a>")
		}
	}
	write(e)
	return result.String()
}

func isImage(file *element, link string) bool {
	if kind := file.attr("type"); kind != "" {
		return strings.HasPrefix(kind, "image/")
	}
	if medium := file.attr("medium"); medium != "" {
		return medium == "image"
	}
	address, err := url.Parse(link)
	return err == nil && looksLikeImage(address)
}

func plainText(markup string) string {
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return markup
	}
	var result strings.Builder
	for node := range doc.Descendants() {
		if node.Type == html.TextNode {
			result.WriteString(node.Data)
		}
	}
	text := []rune(strings.TrimSpace(result.String()))
	return string(text[:min(len(text), maxCaption)])
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	if parsed, err := mail.ParseDate(value); err == nil {
		return parsed.UTC()
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", time.DateOnly, "Mon, 2 Jan 2006 15:04 MST"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

// fillTimes gives entries without a time that of the one before, so that they
// keep their place. fallback is for a feed without any times.
func fillTimes(entries []entry, fallback time.Time) {
	last := fallback
	if i := slices.IndexFunc(entries, func(e entry) bool { return !e.postedAt.IsZero() }); i >= 0 {
		last = entries[i].postedAt
	}
	for i := range entries {
		if entries[i].postedAt.IsZero() {
			entries[i].postedAt = last
		}
		last = entries[i].postedAt
	}
}
