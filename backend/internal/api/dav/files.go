package dav

import (
	"context"
	stderrors "errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"server/internal/board"
	"server/internal/image"
	"server/internal/storage"

	"golang.org/x/net/webdav"
	"gorm.io/gorm"
)

const (
	allImages = "All images"
	boards    = "Boards"
)

// fileSystem serves one request. It remembers what it has listed, because the
// library asks for every file of a folder again.
type fileSystem struct {
	*Handler
	known map[string]*node
}

// node is a file or a folder.
type node struct {
	name    string
	changed time.Time
	img     *image.ImageMetadata                       // Nil for folders.
	list    func(ctx context.Context) ([]*node, error) // Nil for files.
}

func (n *node) Name() string       { return n.name }
func (n *node) ModTime() time.Time { return n.changed }
func (n *node) IsDir() bool        { return n.img == nil }
func (n *node) Sys() any           { return nil }

func (n *node) Size() int64 {
	if n.IsDir() {
		return 0
	}
	return n.img.FileSize
}

func (n *node) Mode() fs.FileMode {
	if n.IsDir() {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

func (n *node) ETag(context.Context) (string, error) {
	if n.IsDir() {
		return "", webdav.ErrNotImplemented
	}
	return `"` + n.img.Hash + `"`, nil
}

func (n *node) ContentType(context.Context) (string, error) {
	if n.IsDir() {
		return "", webdav.ErrNotImplemented
	}
	if n.img.ParseFormat() == image.FormatJPEG {
		return "image/jpeg", nil // Format.MIMEType says image/jpg.
	}
	return n.img.ParseFormat().MIMEType(), nil
}

func imageNode(img *image.ImageMetadata) *node {
	return &node{name: fileName(img), changed: img.UpdatedAt, img: img}
}

func (f *fileSystem) boardNode(b *board.Board) *node {
	return &node{name: b.Slug, changed: b.UpdatedAt, list: func(ctx context.Context) ([]*node, error) {
		return f.boardImages(ctx, b, &image.Query{})
	}}
}

func (f *fileSystem) boardImages(ctx context.Context, b *board.Board, query *image.Query) ([]*node, error) {
	// The slug is the key to an unlisted board, and it is in the path.
	items, err := f.boards.ListImages(ctx, b.ID, b.Slug, query, "")
	nodes := make([]*node, len(items))
	for i := range items {
		nodes[i] = imageNode(&items[i].Image)
	}
	return nodes, err
}

func (f *fileSystem) listAll(ctx context.Context) ([]*node, error) {
	images, err := f.images.Files(ctx)
	nodes := make([]*node, len(images))
	for i := range images {
		nodes[i] = imageNode(&images[i])
	}
	return nodes, err
}

func (f *fileSystem) listBoards(ctx context.Context) ([]*node, error) {
	list, err := f.boards.List(ctx, "", 0, 0, 0)
	nodes := make([]*node, len(list))
	for i := range list {
		nodes[i] = f.boardNode(&list[i])
	}
	return nodes, err
}

// find returns what is at a path.
func (f *fileSystem) find(ctx context.Context, name string) (*node, error) {
	name = path.Clean("/" + name)
	found, ok := f.known[name]
	if !ok {
		var err error
		if found, err = f.lookUp(ctx, name); err != nil {
			return nil, notFound(name, err)
		}
		f.known[name] = found
	}
	if !found.IsDir() && found.img.FileSize == 0 {
		// The worker has not come to it yet, see image.BackfillFileSizes.
		info, err := f.storage.Stat(ctx, storage.ImageKey(found.img.Hash, found.img.ParseFormat().String()))
		if err != nil {
			// The library leaves files with this kind of error out of a folder.
			return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
		}
		found.img.FileSize = info.Size
	}
	return found, nil
}

func (f *fileSystem) lookUp(ctx context.Context, name string) (*node, error) {
	now := time.Now() // These folders have no date, and Windows does not like year 1.
	root := &node{name: "/", changed: now}
	folders := []*node{{name: allImages, changed: now, list: f.listAll}, {name: boards, changed: now, list: f.listBoards}}
	root.list = func(context.Context) ([]*node, error) { return folders, nil }

	parts := strings.Split(strings.Trim(name, "/"), "/")
	switch {
	case name == "/":
		return root, nil
	case len(parts) == 1 && parts[0] == allImages:
		return folders[0], nil
	case len(parts) == 1 && parts[0] == boards:
		return folders[1], nil
	case len(parts) == 2 && parts[0] == allImages:
		id, ok := imageID(parts[1])
		if !ok {
			return nil, fs.ErrNotExist
		}
		img, err := f.images.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		return named(parts[1], imageNode(img))
	case len(parts) >= 2 && len(parts) <= 3 && parts[0] == boards:
		b, err := f.boards.GetBySlug(ctx, parts[1])
		if err != nil {
			return nil, err
		}
		if len(parts) == 2 {
			return f.boardNode(b), nil
		}
		id, ok := imageID(parts[2])
		if !ok {
			return nil, fs.ErrNotExist
		}
		nodes, err := f.boardImages(ctx, b, &image.Query{IDs: []uint{id}})
		if err != nil {
			return nil, err
		}
		return named(parts[2], nodes...)
	}
	return nil, fs.ErrNotExist
}

// named returns the node with a name. An image keeps its ID when it is renamed,
// but it is no longer at the old path.
func named(name string, nodes ...*node) (*node, error) {
	for _, n := range nodes {
		if n.name == name {
			return n, nil
		}
	}
	return nil, fs.ErrNotExist
}

func notFound(name string, err error) error {
	if stderrors.Is(err, gorm.ErrRecordNotFound) || stderrors.Is(err, fs.ErrNotExist) {
		return &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return err
}

func (f *fileSystem) Stat(ctx context.Context, name string) (fs.FileInfo, error) {
	found, err := f.find(ctx, name)
	if err != nil {
		return nil, err // Not found itself, which is a nil *node.
	}
	return found, nil
}

func (f *fileSystem) OpenFile(ctx context.Context, name string, flag int, _ fs.FileMode) (webdav.File, error) {
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0 {
		return nil, fs.ErrPermission
	}
	found, err := f.find(ctx, name)
	if err != nil {
		return nil, err
	}
	return &file{node: found, ctx: ctx, fs: f, path: path.Clean("/" + name)}, nil
}

func (f *fileSystem) Mkdir(context.Context, string, fs.FileMode) error { return fs.ErrPermission }
func (f *fileSystem) RemoveAll(context.Context, string) error          { return fs.ErrPermission }
func (f *fileSystem) Rename(context.Context, string, string) error     { return fs.ErrPermission }

// file is an open node. The image is only downloaded when it is read, because
// listing a folder opens every file.
type file struct {
	*node
	ctx    context.Context
	fs     *fileSystem
	path   string
	offset int64
	body   io.ReadCloser
}

func (f *file) Stat() (fs.FileInfo, error) { return f.node, nil }
func (f *file) Write([]byte) (int, error)  { return 0, fs.ErrPermission }

// Readdir always returns everything, which is all that the library asks for.
func (f *file) Readdir(int) ([]fs.FileInfo, error) {
	if !f.IsDir() {
		return nil, fs.ErrInvalid
	}
	nodes, err := f.list(f.ctx)
	if err != nil {
		return nil, err
	}
	infos := make([]fs.FileInfo, len(nodes))
	for i, n := range nodes {
		infos[i] = n
		f.fs.known[path.Join(f.path, n.name)] = n
	}
	return infos, nil
}

func (f *file) Read(p []byte) (int, error) {
	if f.IsDir() {
		return 0, fs.ErrInvalid
	}
	if f.offset >= f.Size() {
		return 0, io.EOF
	}
	if f.body == nil {
		// By hash, because a board can have unlisted images of others.
		body, _, err := f.fs.objects.GetRawImageByHash(f.ctx, f.img.Hash)
		if err != nil {
			return 0, err
		}
		f.body = body
		// Images are small enough to skip the start instead of asking for a range.
		if _, err := io.CopyN(io.Discard, body, f.offset); err != nil {
			return 0, err
		}
	}
	n, err := f.body.Read(p)
	f.offset += int64(n)
	return n, err
}

func (f *file) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += f.offset
	case io.SeekEnd:
		offset += f.Size()
	}
	if offset < 0 {
		return 0, fs.ErrInvalid
	}
	if offset != f.offset {
		f.offset = offset
		return offset, f.Close()
	}
	return offset, nil
}

func (f *file) Close() error {
	if f.body == nil {
		return nil
	}
	body := f.body
	f.body = nil
	return body.Close()
}
