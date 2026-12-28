// Package dav shows the images as a read-only folder over WebDAV, which file
// managers can open.
package dav

import (
	stderrors "errors"
	"io/fs"
	"log"
	"net/http"

	"server/internal/access"
	"server/internal/board"
	"server/internal/errors"
	"server/internal/image"
	"server/internal/storage"
	"server/internal/tag"
	"server/internal/user"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/webdav"
	"gorm.io/gorm"
)

const (
	prefix  = "/dav"
	allowed = "OPTIONS, PROPFIND, GET, HEAD"
)

type Handler struct {
	users   user.UserService
	images  image.ImageService
	boards  board.BoardService
	tags    tag.TagService
	objects image.ObjectService
	storage storage.Storage
	locks   webdav.LockSystem // Required by the library, but nothing is ever locked.
}

func NewHandler(users user.UserService, images image.ImageService, boards board.BoardService, tags tag.TagService, objects image.ObjectService, storage storage.Storage) *Handler {
	return &Handler{users, images, boards, tags, objects, storage, webdav.NewMemLS()}
}

func (h *Handler) RegisterRoutes(r gin.IRouter) {
	for _, path := range []string{prefix, prefix + "/*path"} {
		r.Handle(http.MethodOptions, path, options)
		for _, method := range []string{"PROPFIND", http.MethodGet, http.MethodHead} {
			r.Handle(method, path, h.serve)
		}
		for _, method := range []string{http.MethodPut, http.MethodPost, http.MethodDelete, "PROPPATCH", "MKCOL", "COPY", "MOVE", "LOCK", "UNLOCK"} {
			r.Handle(method, path, refuse)
		}
	}
}

// options leaves out class 2, which is locking. Clients then know that they
// cannot write.
func options(c *gin.Context) {
	c.Header("Allow", allowed)
	c.Header("DAV", "1")
	c.Header("MS-Author-Via", "DAV")
	c.Status(http.StatusOK)
}

func refuse(c *gin.Context) {
	c.Header("Allow", allowed)
	c.Status(http.StatusMethodNotAllowed)
}

func (h *Handler) serve(c *gin.Context) {
	// The password is enough to find the user, so a new username changes nothing.
	_, password, _ := c.Request.BasicAuth()
	viewer, err := h.users.GetByFolderPassword(c, password)
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		// Always asked for, because file managers only send it if they have to.
		c.Header("WWW-Authenticate", `Basic realm="Kartonko", charset="UTF-8"`)
		c.Status(http.StatusUnauthorized)
		return
	}
	if err != nil {
		errors.RespondError(c, err)
		return
	}

	// Without a depth, everything on every board would be listed.
	if depth := c.GetHeader("Depth"); c.Request.Method == "PROPFIND" && depth != "0" && depth != "1" {
		c.Data(http.StatusForbidden, "application/xml; charset=utf-8",
			[]byte(`<?xml version="1.0" encoding="UTF-8"?><D:error xmlns:D="DAV:"><D:propfind-finite-depth/></D:error>`))
		return
	}

	// Cloudflare would keep files that end in .jpg for everybody otherwise.
	c.Header("Cache-Control", "private, no-cache")
	server := webdav.Handler{
		Prefix:     prefix,
		FileSystem: &fileSystem{Handler: h, known: map[string]*node{}},
		LockSystem: h.locks,
		Logger: func(r *http.Request, err error) {
			if err != nil && !stderrors.Is(err, fs.ErrNotExist) {
				log.Printf("dav: %s %s: %v", r.Method, r.URL.Path, err)
			}
		},
	}
	server.ServeHTTP(c.Writer, c.Request.WithContext(access.As(c.Request.Context(), viewer.ID)))
}
