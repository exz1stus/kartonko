package dav

import (
	"crypto/rand"
	"encoding/xml"
	stderrors "errors"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/webdav"
)

const (
	aliasTime     = time.Hour
	temporaryTime = 15 * time.Minute
	// sentSizeTime is how long an upload has the size of the file that was sent.
	sentSizeTime = time.Minute
	// editTime is how long after a deletion a new version is expected.
	editTime = time.Minute

	maxTemporaryBytes   = 200 << 20 // Of all users together.
	maxTemporaryOfUser  = 100 << 20
	maxRememberedOfUser = 2000
)

var errFull = stderrors.New("too many temporary files")

// memory knows what clients expect to find for a while, although it is not there:
//
//   - Names that they used, because the real name of an image, board or tag can be
//     a different one. They would think that an upload failed otherwise.
//   - Temporary files. Many programs save by writing one and then renaming it.
//
// It is lost when the server restarts, which does no harm.
type memory struct {
	mu    sync.Mutex
	items map[place]remembered
}

type place struct {
	userID uint
	path   string
}

type remembered struct {
	expires time.Time

	folder string // The real path of a folder.

	imageID uint
	// sent is the size of the uploaded file. Clients compare it, but the image can
	// have been converted. It counts until sentUntil, and only for this hash.
	sent      int64
	sentUntil time.Time
	hash      string

	// takenOff is the image that was deleted here, until editUntil. Some programs
	// delete a file before they save a new version of it.
	takenOff  uint
	editUntil time.Time

	temporary bool
	data      []byte
	changed   time.Time
}

func (m *memory) get(userID uint, name string) (remembered, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[place{userID, name}]
	return item, ok && time.Now().Before(item.expires)
}

func (m *memory) set(userID uint, name string, item remembered) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	count, own, all := 0, len(item.data), len(item.data)
	for at, other := range m.items {
		if now.After(other.expires) {
			delete(m.items, at)
			continue
		}
		if at == (place{userID, name}) {
			continue
		}
		all += len(other.data)
		if at.userID == userID {
			count++
			own += len(other.data)
		}
	}
	if count >= maxRememberedOfUser || own > maxTemporaryOfUser || all > maxTemporaryBytes {
		return errFull
	}
	item.expires = now.Add(aliasTime)
	if item.temporary {
		item.expires, item.changed = now.Add(temporaryTime), now
	}
	m.items[place{userID, name}] = item
	return nil
}

// temporaryIn returns the temporary files in a folder by their name.
func (m *memory) temporaryIn(userID uint, folder string) map[string]remembered {
	m.mu.Lock()
	defer m.mu.Unlock()
	files := map[string]remembered{}
	for at, item := range m.items {
		if at.userID == userID && item.temporary && path.Dir(at.path) == folder && time.Now().Before(item.expires) {
			files[path.Base(at.path)] = item
		}
	}
	return files
}

func (m *memory) forget(userID uint, name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, place{userID, name})
}

// real replaces the name of a folder that the client knows by another one.
func (m *memory) real(userID uint, name string) string {
	parts := strings.SplitN(name, "/", 4) // The first one is empty.
	if len(parts) < 3 {
		return name
	}
	item, ok := m.get(userID, strings.Join(parts[:3], "/"))
	if !ok || item.folder == "" {
		return name
	}
	return strings.Join(append([]string{item.folder}, parts[3:]...), "/")
}

// freeLocks gives everybody the locks they ask for. Windows and macOS only write
// with one. Nothing needs them, because an image is always saved as a whole, and
// real ones would stay behind when a client disappears.
type freeLocks struct{}

func (freeLocks) Confirm(time.Time, string, string, ...webdav.Condition) (func(), error) {
	return func() {}, nil
}

func (freeLocks) Create(time.Time, webdav.LockDetails) (string, error) {
	return "opaquelocktoken:" + rand.Text(), nil
}

func (freeLocks) Refresh(_ time.Time, _ string, duration time.Duration) (webdav.LockDetails, error) {
	return webdav.LockDetails{Root: "/", Duration: duration, ZeroDepth: true}, nil
}

func (freeLocks) Unlock(time.Time, string) error { return nil }

// DeadProps and Patch accept the dates and attributes that Windows and macOS set
// after an upload, and drop them.
func (f *file) DeadProps() (map[xml.Name]webdav.Property, error) { return nil, nil }

func (f *file) Patch(patches []webdav.Proppatch) ([]webdav.Propstat, error) {
	accepted := webdav.Propstat{Status: http.StatusOK}
	for _, patch := range patches {
		accepted.Props = append(accepted.Props, patch.Props...)
	}
	return []webdav.Propstat{accepted}, nil
}
