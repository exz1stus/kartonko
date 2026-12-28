package dav

import (
	"context"
	stderrors "errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"time"

	"server/internal/access"
	"server/internal/board"
	"server/internal/image"
	"server/internal/storage"
	"server/internal/tag"
	"server/internal/user"

	"golang.org/x/net/webdav"
	"gorm.io/gorm"
)

const (
	allImages = "All images"
	myImages  = "My images"
	boards    = "Boards"
	tags      = "Tags"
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

func imageNodes(images []*image.ImageMetadata) []*node {
	nodes := make([]*node, len(images))
	entries := make([]entry, len(images))
	for i, img := range images {
		entries[i] = entry{name: img.Filename, id: img.ID, extension: "." + img.ParseFormat().String()}
	}
	for i, name := range uniqueNames(entries) {
		nodes[i] = &node{name: name, changed: images[i].UpdatedAt, img: images[i]}
	}
	return nodes
}

func (f *fileSystem) boardNode(b *board.Board) *node {
	return &node{name: b.Slug, changed: b.UpdatedAt, list: func(ctx context.Context) ([]*node, error) {
		// The slug is the key to an unlisted board, and it is in the path.
		items, err := f.boards.ListImages(ctx, b.ID, b.Slug, &image.Query{}, "")
		images := make([]*image.ImageMetadata, len(items))
		for i := range items {
			images[i] = &items[i].Image
		}
		return imageNodes(images), err
	}}
}

func (f *fileSystem) listAll(ctx context.Context) ([]*node, error) {
	return f.search(ctx, &image.Query{})
}

func (f *fileSystem) listMine(ctx context.Context) ([]*node, error) {
	viewer := &user.User{Model: gorm.Model{ID: access.From(ctx).UserID}}
	return f.search(ctx, &image.Query{User: viewer})
}

// listTags leaves out tags without images that the viewer can find.
func (f *fileSystem) listTags(ctx context.Context) ([]*node, error) {
	found, err := f.tags.SearchPrefix(ctx, "", true, 0, -1) // -1 is no limit.
	if err != nil {
		return nil, err
	}
	found = slices.DeleteFunc(found, func(t tag.Tag) bool { return t.ImageCount == 0 })
	entries := make([]entry, len(found))
	for i, t := range found {
		entries[i] = entry{name: t.Name, id: t.ID}
	}
	nodes := make([]*node, len(found))
	for i, name := range uniqueNames(entries) {
		query := &image.Query{Tags: []string{found[i].Name}}
		nodes[i] = &node{name: name, changed: found[i].UpdatedAt, list: func(ctx context.Context) ([]*node, error) {
			return f.search(ctx, query)
		}}
	}
	return nodes, nil
}

func (f *fileSystem) search(ctx context.Context, query *image.Query) ([]*node, error) {
	files, err := f.images.Files(ctx, query)
	images := make([]*image.ImageMetadata, len(files))
	for i := range files {
		images[i] = &files[i]
	}
	return imageNodes(images), err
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
	folder, base := path.Split(name)
	switch folder = path.Clean(folder); {
	case name == "/":
		now := time.Now() // These folders have no date, and Windows does not like year 1.
		return &node{name: "/", changed: now, list: func(context.Context) ([]*node, error) {
			return []*node{
				{name: allImages, changed: now, list: f.listAll},
				{name: myImages, changed: now, list: f.listMine},
				{name: boards, changed: now, list: f.listBoards},
				{name: tags, changed: now, list: f.listTags},
			}, nil
		}}, nil
	case folder == "/"+boards:
		// Not from the list, which has no unlisted boards of others.
		b, err := f.boards.GetBySlug(ctx, base)
		if err != nil {
			return nil, err
		}
		return f.boardNode(b), nil
	}

	// The name of a file depends on the others in its folder.
	parent, err := f.find(ctx, folder)
	if err != nil {
		return nil, err
	}
	if !parent.IsDir() {
		return nil, fs.ErrNotExist
	}
	if _, err := f.open(ctx, folder, parent); err != nil {
		return nil, err
	}
	if found, ok := f.known[name]; ok {
		return found, nil
	}
	return nil, fs.ErrNotExist
}

// open lists a folder and remembers what is in it.
func (f *fileSystem) open(ctx context.Context, name string, folder *node) ([]*node, error) {
	nodes, err := folder.list(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		f.known[path.Join(name, n.name)] = n
	}
	return nodes, nil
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
	nodes, err := f.fs.open(f.ctx, f.path, f.node)
	if err != nil {
		return nil, err
	}
	infos := make([]fs.FileInfo, len(nodes))
	for i, n := range nodes {
		infos[i] = n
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
