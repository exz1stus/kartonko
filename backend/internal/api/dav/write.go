package dav

import (
	"context"
	stderrors "errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"server/internal/board"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/ranking"
	"server/internal/tag"
	"server/internal/user"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// maxFileBytes is what nginx allows too.
const maxFileBytes = 50 << 20

var (
	errExists       = stderrors.New("there is something with this name")
	errNoFolder     = stderrors.New("there is no such folder")
	errOnlyWebsite  = errors.WrapPermissionDenied(stderrors.New("this is only possible on the website"))
	errNotYours     = errors.WrapPermissionDenied(stderrors.New("this belongs to somebody else"))
	errNoImage      = errors.WrapError(errors.ErrUnsupportedFormat, stderrors.New("only images can be stored"))
	errOtherServer  = stderrors.New("the destination is on another server")
	errPrecondition = stderrors.New("the file has changed")
)

// write handles the methods that change something, and tells if it was one.
func (f *fileSystem) write(c *gin.Context) bool {
	ctx, name := c.Request.Context(), strings.TrimPrefix(c.Request.URL.Path, prefix)
	created := true
	var err error
	switch c.Request.Method {
	case http.MethodPut:
		created, err = f.handlePut(c, name)
	case http.MethodDelete:
		created, err = false, f.remove(ctx, name)
	case "MKCOL":
		if c.Request.ContentLength > 0 {
			c.Status(http.StatusUnsupportedMediaType)
			return true
		}
		err = f.makeFolder(ctx, name)
	case "COPY", "MOVE":
		var to string
		if to, err = destination(c.Request); err == nil {
			created, err = f.transfer(ctx, name, to, c.Request.Method == "MOVE", c.GetHeader("Overwrite") != "F")
		}
	case "LOCK":
		// Locking something new creates an empty file, which the upload follows.
		if _, findErr := f.find(ctx, name); !stderrors.Is(findErr, fs.ErrNotExist) {
			return false
		}
		if _, err = f.put(ctx, name, nil); err == nil {
			return false
		}
	default:
		return false
	}

	if err != nil {
		status := statusOf(err)
		if status == http.StatusInternalServerError {
			log.Printf("dav: %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
			err = errors.ErrInternalServer
		}
		c.String(status, err.Error())
		return true
	}
	if created {
		c.Status(http.StatusCreated)
	} else {
		c.Status(http.StatusNoContent)
	}
	return true
}

func statusOf(err error) int {
	var tooLarge *http.MaxBytesError
	is := func(targets ...error) bool {
		return slices.ContainsFunc(targets, func(target error) bool { return stderrors.Is(err, target) })
	}
	switch {
	case stderrors.As(err, &tooLarge):
		return http.StatusRequestEntityTooLarge
	case is(fs.ErrNotExist, gorm.ErrRecordNotFound, errors.ErrNotFound):
		return http.StatusNotFound
	case is(fs.ErrPermission, errors.ErrPermissionDenied):
		return http.StatusForbidden
	case is(errors.ErrUnsupportedFormat):
		return http.StatusUnsupportedMediaType
	case is(errExists, errPrecondition):
		return http.StatusPreconditionFailed
	case is(errNoFolder, errors.ErrDuplicateName, errors.ErrDuplicateHash, errors.ErrDuplicateImage, errors.ErrSimilarImage, errors.ErrAlreadyExists):
		return http.StatusConflict
	case is(errors.ErrBadRequest):
		return http.StatusBadRequest
	case is(errors.ErrUploadRateLimited):
		return http.StatusTooManyRequests
	case is(errFull):
		return http.StatusInsufficientStorage
	case is(errOtherServer):
		return http.StatusBadGateway
	}
	return http.StatusInternalServerError
}

func destination(r *http.Request) (string, error) {
	to, err := url.Parse(r.Header.Get("Destination"))
	if err != nil || to.Path == "" {
		return "", errors.WrapBadRequest(stderrors.New("the destination is missing"))
	}
	// Without the port, which nginx does not pass on.
	host := url.URL{Host: r.Host}
	name, ok := strings.CutPrefix(to.Path, prefix+"/")
	if to.Host != "" && !strings.EqualFold(to.Hostname(), host.Hostname()) || !ok {
		return "", errOtherServer
	}
	return name, nil
}

func (f *fileSystem) handlePut(c *gin.Context, name string) (created bool, err error) {
	if c.GetHeader("Content-Range") != "" {
		return false, errors.WrapBadRequest(stderrors.New("a file can only be saved as a whole"))
	}
	if onlyNew, match := c.GetHeader("If-None-Match") == "*", c.GetHeader("If-Match"); onlyNew || match != "" {
		existing, err := f.find(c.Request.Context(), name)
		if err != nil && !stderrors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		if onlyNew && existing != nil {
			return false, errExists
		}
		if match != "" && (existing == nil || match != "*" && existing.img != nil && !strings.Contains(match, existing.img.Hash)) {
			return false, errPrecondition
		}
	}
	data, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxFileBytes))
	if err != nil {
		return false, err
	}
	return f.put(c.Request.Context(), name, data)
}

// put saves a file: it uploads a new image, or replaces the file of one that is
// there.
func (f *fileSystem) put(ctx context.Context, name string, data []byte) (created bool, err error) {
	name = f.real(name)
	existing, err := f.find(ctx, name)
	if err != nil && !stderrors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if existing != nil && existing.IsDir() {
		return false, errExists
	}
	if existing != nil && existing.img != nil {
		if len(data) == 0 {
			return false, nil // Some clients empty a file before they write to it.
		}
		return false, f.replace(ctx, name, existing.img, data)
	}

	folder, base := path.Split(name)
	parent, err := f.folder(ctx, folder)
	if err != nil {
		return false, err
	}
	if err := f.mayAdd(parent); err != nil {
		return false, err
	}
	switch {
	case isTemporary(base), len(data) == 0 && isImage(base):
		return existing == nil, f.memory.set(f.viewer.ID, name, remembered{temporary: true, data: data})
	case !isImage(base):
		return false, errNoImage
	}
	return true, f.upload(ctx, name, parent, data)
}

func (f *fileSystem) replace(ctx context.Context, name string, img *image.ImageMetadata, data []byte) error {
	if !user.CanEdit(f.viewer.ID, f.viewer.Privilege, img.UserID) {
		return errNotYours
	}
	format, converted, err := image.ToSupportedFormat(data)
	if err != nil {
		return err
	}
	replaced, err := f.images.Replace(ctx, f.viewer.ID, img.ID, format, converted)
	if err != nil {
		return err
	}
	return f.sent(name, replaced, data)
}

func (f *fileSystem) upload(ctx context.Context, name string, parent *node, data []byte) error {
	format, converted, err := image.ToSupportedFormat(data)
	if err != nil {
		return err
	}
	base := path.Base(name)
	req := image.UploadRequest{
		Name:       ranking.SanitizeName(strings.TrimSuffix(base, path.Ext(base))),
		Visibility: f.viewer.DefaultVisibility,
	}
	if parent.tag != nil {
		req.Tags = []string{parent.tag.Name}
	}
	img, err := f.uploadUnderFreeName(ctx, req, format, converted)

	var duplicate *image.DuplicateError
	switch {
	case stderrors.As(err, &duplicate) && f.isEdit(name, duplicate.Duplicates):
		before, _ := f.memory.get(f.viewer.ID, name)
		img, err = f.images.Replace(ctx, f.viewer.ID, before.takenOff, format, converted)
	// An image that is there already is used instead of a second one.
	case duplicate != nil && duplicate.Duplicates[0].Certain():
		img, err = duplicate.Duplicates[0].Image, nil
	case stderrors.Is(err, errors.ErrDuplicateHash):
		img, err = f.images.GetByHash(ctx, image.HashBytes(converted))
	}
	if err != nil {
		return err
	}
	if err := f.addTo(ctx, parent, img); err != nil {
		return err
	}
	return f.sent(name, img, data)
}

// isEdit tells if the image that was just taken off here is among those that a new
// file looks like.
func (f *fileSystem) isEdit(name string, lookalikes []image.Duplicate) bool {
	before, ok := f.memory.get(f.viewer.ID, name)
	return ok && time.Now().Before(before.editUntil) && slices.ContainsFunc(lookalikes, func(d image.Duplicate) bool {
		return d.Image.ID == before.takenOff && user.CanEdit(f.viewer.ID, f.viewer.Privilege, d.Image.UserID)
	})
}

// uploadUnderFreeName adds a number to the name if the user has used it already.
// Phones and browsers give many files the same one.
func (f *fileSystem) uploadUnderFreeName(ctx context.Context, req image.UploadRequest, format image.Format, data []byte) (*image.ImageMetadata, error) {
	name := req.Name
	for number := 2; ; number++ {
		img, err := f.images.Upload(ctx, f.viewer.ID, req, format, data)
		if !stderrors.Is(err, errors.ErrDuplicateName) || number > 1000 {
			return img, err
		}
		req.Name = name + "_" + strconv.Itoa(number)
	}
}

// sent remembers which image a file became.
func (f *fileSystem) sent(name string, img *image.ImageMetadata, data []byte) error {
	return f.memory.set(f.viewer.ID, name, remembered{
		imageID: img.ID, hash: img.Hash, sent: int64(len(data)), sentUntil: time.Now().Add(sentSizeTime),
	})
}

// folder finds the folder that something new goes to.
func (f *fileSystem) folder(ctx context.Context, name string) (*node, error) {
	parent, err := f.find(ctx, name)
	if stderrors.Is(err, fs.ErrNotExist) || err == nil && !parent.IsDir() {
		return nil, errNoFolder
	}
	return parent, err
}

func (f *fileSystem) mayEditBoard(b *board.Board) bool {
	return !b.Smart() && user.CanEdit(f.viewer.ID, f.viewer.Privilege, b.UserID)
}

// mayAdd tells early if images cannot be put in a folder, so that none is uploaded
// for nothing.
func (f *fileSystem) mayAdd(folder *node) error {
	switch {
	case folder.board != nil && f.mayEditBoard(folder.board), folder.tag != nil, folder.name == myImages && folder.board == nil:
		return nil
	case folder.board != nil && !folder.board.Smart():
		return errNotYours
	}
	return errOnlyWebsite
}

// addTo puts an image in a folder.
func (f *fileSystem) addTo(ctx context.Context, folder *node, img *image.ImageMetadata) error {
	switch {
	case folder.board != nil:
		_, err := f.boards.AddImage(ctx, folder.board.ID, img.ID, f.viewer.ID)
		if stderrors.Is(err, errors.ErrAlreadyExists) {
			return nil
		}
		return err
	case folder.tag != nil:
		return f.setTag(ctx, img, folder.tag, true)
	case img.UserID != f.viewer.ID:
		return errors.ErrDuplicateImage // It is in "All images", but never in "My images".
	}
	return nil
}

// mayTake tells if an image can be taken out of a folder.
func (f *fileSystem) mayTake(folder *node, img *image.ImageMetadata) error {
	switch {
	case folder.board != nil && folder.board.Smart(), folder.board == nil && folder.tag == nil:
		return errOnlyWebsite
	case folder.board != nil && !f.mayEditBoard(folder.board),
		folder.tag != nil && !user.CanEdit(f.viewer.ID, f.viewer.Privilege, img.UserID):
		return errNotYours
	}
	return nil
}

func (f *fileSystem) takeFrom(ctx context.Context, folder *node, img *image.ImageMetadata) error {
	if err := f.mayTake(folder, img); err != nil {
		return err
	}
	if folder.board != nil {
		return f.boards.RemoveImage(ctx, folder.board.ID, img.ID, f.viewer.ID)
	}
	return f.setTag(ctx, img, folder.tag, false)
}

func (f *fileSystem) setTag(ctx context.Context, img *image.ImageMetadata, t *tag.Tag, on bool) error {
	if !user.CanEdit(f.viewer.ID, f.viewer.Privilege, img.UserID) {
		return errNotYours
	}
	img, err := f.images.Get(ctx, img.ID) // With its tags, which are saved all at once.
	if err != nil {
		return err
	}
	names := []string{} // Nil would keep them.
	for _, other := range img.Tags {
		if other.Name != t.Name {
			names = append(names, other.Name)
		}
	}
	if on == (len(names) < len(img.Tags)) {
		return nil
	}
	if on {
		names = append(names, t.Name)
	}
	_, err = f.images.Update(ctx, f.viewer.ID, img.ID, &image.ImagePatchRequest{Tags: names})
	return err
}

// remove takes an image off a board or removes a tag. It never deletes one from
// the server, because a file manager does not say what else would be lost.
func (f *fileSystem) remove(ctx context.Context, name string) error {
	name = f.real(name)
	found, err := f.find(ctx, name)
	if err != nil {
		return err
	}
	if found.IsDir() {
		return errOnlyWebsite
	}
	if found.img != nil {
		parent, err := f.folder(ctx, path.Dir(name))
		if err != nil {
			return err
		}
		if err := f.takeFrom(ctx, parent, found.img); err != nil {
			return err
		}
		return f.memory.set(f.viewer.ID, name, remembered{takenOff: found.img.ID, editUntil: time.Now().Add(editTime)})
	}
	f.memory.forget(f.viewer.ID, name)
	return nil
}

func (f *fileSystem) makeFolder(ctx context.Context, name string) error {
	name = f.real(name)
	if _, err := f.find(ctx, name); err == nil {
		return errExists
	} else if !stderrors.Is(err, fs.ErrNotExist) {
		return err
	}
	folder, base := path.Split(name)
	switch path.Clean(folder) {
	case "/" + boards:
		b, err := f.boards.Create(ctx, f.viewer.ID, &board.BoardCreateRequest{Name: base, Visibility: f.viewer.DefaultVisibility})
		if err != nil {
			return err
		}
		return f.renamed(name, b.Slug)
	case "/" + tags:
		tagName := ranking.SanitizeName(base)
		if tagName == "" {
			return errors.WrapBadRequest(stderrors.New("a tag needs Latin letters or digits"))
		}
		exists, err := f.tags.ExistsByName(ctx, tagName)
		if err == nil && !exists {
			_, err = f.tags.Create(ctx, &tag.TagPostRequest{Name: tagName}, f.viewer.ID)
		}
		if err != nil {
			return err
		}
		return f.renamed(name, tagName)
	}
	return errOnlyWebsite
}

// renamed remembers that a folder has another name than the client gave it.
func (f *fileSystem) renamed(name, base string) error {
	if path.Base(name) == base {
		f.memory.forget(f.viewer.ID, name)
		return nil
	}
	return f.memory.set(f.viewer.ID, name, remembered{folder: path.Join(path.Dir(name), base)})
}

// transfer copies or moves something. Images stay what they are: they are put on a
// board, get a tag or a name.
func (f *fileSystem) transfer(ctx context.Context, from, to string, move, overwrite bool) (created bool, err error) {
	from, to = f.real(from), f.real(to)
	source, err := f.find(ctx, from)
	if err != nil {
		return false, err
	}
	if from == to {
		return false, fs.ErrPermission
	}
	existing, err := f.find(ctx, to)
	if err != nil && !stderrors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if existing != nil && (!overwrite || existing.IsDir()) {
		return false, errExists
	}
	if source.IsDir() {
		if !move {
			return false, errOnlyWebsite
		}
		return true, f.renameFolder(ctx, source, from, to)
	}
	if source.img == nil {
		// A program has written a temporary file, and now it gets its real name.
		if created, err = f.put(ctx, to, source.temporary); err == nil && move {
			f.memory.forget(f.viewer.ID, from)
		}
		return created, err
	}
	if existing != nil && (existing.img == nil || existing.img.ID != source.img.ID) {
		// The other image would be lost.
		return false, errors.ErrDuplicateName
	}
	if !isImage(path.Base(to)) {
		return false, errNoImage
	}

	oldFolder, err := f.folder(ctx, path.Dir(from))
	if err != nil {
		return false, err
	}
	if path.Dir(from) == path.Dir(to) {
		if !move {
			return false, errors.ErrDuplicateImage
		}
		return existing == nil, f.rename(ctx, source.img, from, to)
	}
	newFolder, err := f.folder(ctx, path.Dir(to))
	if err != nil {
		return false, err
	}
	if err := f.mayAdd(newFolder); err != nil {
		return false, err
	}
	// Nothing can be taken out of the other folders, so the image stays there too.
	take := move && (oldFolder.tag != nil || oldFolder.board != nil && !oldFolder.board.Smart())
	if take {
		if err := f.mayTake(oldFolder, source.img); err != nil {
			return false, err
		}
	}
	if err := f.addTo(ctx, newFolder, source.img); err != nil {
		return false, err
	}
	if take {
		if err := f.takeFrom(ctx, oldFolder, source.img); err != nil {
			return false, err
		}
		f.memory.forget(f.viewer.ID, from)
	}
	return existing == nil, f.memory.set(f.viewer.ID, to, remembered{imageID: source.img.ID})
}

// rename gives an image another name, everywhere.
func (f *fileSystem) rename(ctx context.Context, img *image.ImageMetadata, from, to string) error {
	base := path.Base(to)
	format, err := image.FormatFromExtension(path.Ext(base))
	if err != nil || format != img.ParseFormat() {
		return errors.WrapBadRequest(stderrors.New("a new name does not change the format of an image"))
	}
	name := ranking.SanitizeName(strings.TrimSuffix(base, path.Ext(base)))
	if name == "" {
		return errors.WrapBadRequest(stderrors.New("a name needs Latin letters or digits"))
	}
	if _, err := f.images.Update(ctx, f.viewer.ID, img.ID, &image.ImagePatchRequest{Filename: &name}); err != nil {
		return err
	}
	f.memory.forget(f.viewer.ID, from)
	return f.memory.set(f.viewer.ID, to, remembered{imageID: img.ID})
}

func (f *fileSystem) renameFolder(ctx context.Context, source *node, from, to string) error {
	if path.Dir(from) != path.Dir(to) {
		return errOnlyWebsite
	}
	base := path.Base(to)
	switch {
	case source.board != nil:
		b, err := f.boards.Update(ctx, f.viewer.ID, source.board.ID, &board.BoardPatchRequest{Name: &base})
		if err != nil {
			return err
		}
		return f.renamed(to, b.Slug)
	case source.tag != nil:
		name := ranking.SanitizeName(base)
		t, err := f.tags.Update(ctx, f.viewer.ID, source.tag.ID, &tag.TagPatchRequest{Name: &name})
		if err != nil {
			return err
		}
		return f.renamed(to, t.Name)
	}
	return errOnlyWebsite
}
