// Package dav shows the images as a folder over WebDAV, which file managers can
// open. What they change goes through the same services as on the website, which
// check whether the user may do that.
package dav

import (
	stderrors "errors"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"server/internal/access"
	"server/internal/board"
	"server/internal/discover"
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
	allowed = "OPTIONS, PROPFIND, GET, HEAD, PUT, MKCOL, DELETE, COPY, MOVE, PROPPATCH, LOCK, UNLOCK"
)

type Handler struct {
	users   user.UserService
	images  image.ImageService
	boards  board.BoardService
	tags    tag.TagService
	objects image.ObjectService
	storage storage.Storage
	inbox   *discover.Service
	memory  *memory
}

func NewHandler(users user.UserService, images image.ImageService, boards board.BoardService, tags tag.TagService, objects image.ObjectService, storage storage.Storage, inbox *discover.Service) *Handler {
	return &Handler{users, images, boards, tags, objects, storage, inbox, &memory{items: map[place]remembered{}}}
}

func (h *Handler) RegisterRoutes(r gin.IRouter) {
	for _, path := range []string{prefix, prefix + "/*path"} {
		r.Handle(http.MethodOptions, path, options)
		for _, method := range strings.Split(allowed, ", ")[1:] {
			r.Handle(method, path, h.serve)
		}
	}
}

func options(c *gin.Context) {
	c.Header("Allow", allowed)
	c.Header("DAV", "1, 2") // 2 is locking, without which macOS does not write.
	c.Header("MS-Author-Via", "DAV")
	c.Status(http.StatusOK)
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
	c.Request = c.Request.WithContext(access.As(c.Request.Context(), viewer.ID))
	files := &fileSystem{Handler: h, viewer: viewer, known: map[string]*node{}}
	if files.write(c) {
		return
	}
	files.sentSizes = c.Request.Method == "PROPFIND" && c.GetHeader("Depth") == "0"
	if method := c.Request.Method; method == http.MethodGet || method == http.MethodHead {
		// Otherwise it follows from the name, which is chosen by the client.
		if found, err := files.find(c.Request.Context(), strings.TrimPrefix(c.Request.URL.Path, prefix)); err == nil && !found.IsDir() {
			contentType, _ := found.ContentType(c)
			c.Header("Content-Type", contentType)
			c.Header("X-Content-Type-Options", "nosniff")
		}
	}
	server := webdav.Handler{
		Prefix:     prefix,
		FileSystem: files,
		LockSystem: freeLocks{},
		Logger: func(r *http.Request, err error) {
			if err != nil && !stderrors.Is(err, fs.ErrNotExist) {
				log.Printf("dav: %s %s: %v", r.Method, r.URL.Path, err)
			}
		},
	}
	server.ServeHTTP(c.Writer, c.Request)
}
