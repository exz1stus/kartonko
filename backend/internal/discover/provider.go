// Package discover shows images from other services, so that users can pick the
// ones to save. Nothing is stored before that: sources are read live.
package discover

import (
	"context"
	"io"
	"time"
)

// Provider reads images from one kind of source, such as Telegram channels.
// A ref names a source within its provider.
type Provider interface {
	// Kind is the name of the provider in the API and the database.
	Kind() string
	// ParseRef turns what a user typed into a ref, without checking that the
	// source exists. It fails with errors.ErrBadRequest.
	ParseRef(input string) (string, error)
	// Key names what a ref stands for, so that the same channel is recognised if
	// it was also added through another provider. Empty if it is not known.
	Key(ctx context.Context, ref string) (string, error)
	// Describe returns errors.ErrNotFound if the source does not exist.
	Describe(ctx context.Context, ref string) (*Info, error)
	// Fetch returns the posts before a cursor, or the newest without one.
	Fetch(ctx context.Context, ref, before string) (*Page, error)
	// Find returns one image as it is now, or errors.ErrNotFound.
	Find(ctx context.Context, ref, itemID string) (*Item, error)
	// Download returns the file of an item. It fails with errors.ErrNotFound if
	// the address of the item has expired.
	Download(ctx context.Context, item *Item) ([]byte, error)
}

// Private is a Provider whose sources are not for everybody.
type Private interface {
	Provider
	// Allowed tells whether a user may see a source that they follow.
	Allowed(ctx context.Context, ref string, userID uint) (bool, error)
	// Forget is called when nobody follows a source anymore.
	Forget(ctx context.Context, ref string) error
}

// Personal is a Provider that has nothing to offer to some users.
type Personal interface {
	Provider
	// Offered tells whether a user can add sources of this provider.
	Offered(ctx context.Context, userID uint) (bool, error)
}

// Discreet is a Provider with some sources that are not for everybody, although
// it cannot tell who may see them.
type Discreet interface {
	Provider
	Secret(ref string) bool
}

// Streamer is a Provider that sends files while it receives them, and has small
// versions of them.
type Streamer interface {
	Provider
	// Stream is Download into w. With preview set, it sends a version that is
	// large enough for a grid, if there is one.
	Stream(ctx context.Context, item *Item, preview bool, w io.Writer) error
}

// Info is what a source says about itself.
type Info struct {
	Title string
	Icon  *Item // Only for Download. Nil if the source has no icon.
}

// Item is one image. A post with several images has several items.
type Item struct {
	ID       string
	URL      string // Address of the post for people.
	Caption  string
	PostedAt time.Time
	Width    int
	Height   int
	MediaURL string // Known only to the provider, and may expire.
}

// Page is a range of posts. Since and Until also count the posts without
// images, so an item that is missing from the range was deleted.
type Page struct {
	Items  []Item // Newest first.
	Before string // Cursor for older posts, empty at the end.
	Since  time.Time
	Until  time.Time
}
