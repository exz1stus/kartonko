package profile

import (
	"context"
	"sync"
	"time"

	"server/internal/discover"

	"github.com/gotd/td/tg"
)

const (
	// pageAge is how long a page is used if Telegram does not tell about
	// changes, which it may leave out for large channels.
	pageAge  = time.Minute
	chatsAge = time.Minute
	// maxFiles and maxPages only keep a long session from growing forever.
	maxFiles     = 5000
	maxPages     = 500
	maxDownloads = 4
	maxPreviews  = 8
)

type pageKey struct {
	chat   chatRef
	before string
}

type cachedPage struct {
	page *discover.Page
	at   time.Time
}

// account is a connected profile. The feed asks for the newest page every few
// seconds, which Telegram would soon refuse, so pages are kept until Telegram
// tells that something changed.
type account struct {
	profile *Profile
	stop    context.CancelFunc
	// ready is closed when api or err is set.
	ready     chan struct{}
	api       *tg.Client
	err       error
	downloads chan struct{}
	previews  chan struct{}

	mu      sync.Mutex
	used    time.Time
	changes int // Counts updates, so that a page read meanwhile is not kept.
	pages   map[pageKey]cachedPage
	// files has the current location of images by discover.Item.MediaURL.
	files   map[string]file
	chats   []Chat
	chatsAt time.Time
}

func newAccount(profile *Profile, stop context.CancelFunc) *account {
	return &account{
		profile:   profile,
		stop:      stop,
		ready:     make(chan struct{}),
		downloads: make(chan struct{}, maxDownloads),
		previews:  make(chan struct{}, maxPreviews),
		used:      time.Now(),
		pages:     map[pageKey]cachedPage{},
		files:     map[string]file{},
	}
}

func (a *account) touch() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.used = time.Now()
}

func (a *account) stopWhenIdle(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.mu.Lock()
			idle := time.Since(a.used) > idleAge
			a.mu.Unlock()
			if idle {
				a.stop()
			}
		}
	}
}

func (a *account) onUpdate(updates tg.UpdatesClass) {
	channels, others := changed(updates)
	if len(channels) == 0 && !others {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.changes++
	for key := range a.pages {
		if key.chat.isChannel() && channels[key.chat.id] || !key.chat.isChannel() && others {
			delete(a.pages, key)
		}
	}
}

// changed returns the channels and supergroups with other messages than before,
// and whether other chats have some. Telegram does not say in which of those a
// message was deleted.
func changed(updates tg.UpdatesClass) (channels map[int64]bool, others bool) {
	var list []tg.UpdateClass
	switch updates := updates.(type) {
	case *tg.Updates:
		list = updates.Updates
	case *tg.UpdatesCombined:
		list = updates.Updates
	case *tg.UpdateShort:
		list = []tg.UpdateClass{updates.Update}
	default: // Short forms of messages in other chats.
		return nil, true
	}
	channels = map[int64]bool{}
	message := func(message tg.MessageClass) {
		if message, ok := message.AsNotEmpty(); ok {
			if peer, ok := message.GetPeerID().(*tg.PeerChannel); ok {
				channels[peer.ChannelID] = true
			}
		}
	}
	for _, update := range list {
		switch update := update.(type) {
		case *tg.UpdateNewChannelMessage:
			message(update.Message)
		case *tg.UpdateEditChannelMessage:
			message(update.Message)
		case *tg.UpdateDeleteChannelMessages:
			channels[update.ChannelID] = true
		case *tg.UpdateChannelTooLong:
			channels[update.ChannelID] = true
		case *tg.UpdateNewMessage, *tg.UpdateEditMessage, *tg.UpdateDeleteMessages:
			others = true
		}
	}
	return channels, others
}

func (a *account) page(key pageKey, fetch func() (*discover.Page, error)) (*discover.Page, error) {
	a.mu.Lock()
	known, ok := a.pages[key]
	changes := a.changes
	a.mu.Unlock()
	if ok && time.Since(known.at) < pageAge {
		return known.page, nil
	}
	page, err := fetch()
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.changes == changes {
		if len(a.pages) >= maxPages {
			clear(a.pages)
		}
		a.pages[key] = cachedPage{page, time.Now()}
	}
	return page, nil
}

// file is where Telegram has an image.
type file struct {
	full    tg.InputFileLocationClass
	preview tg.InputFileLocationClass // Nil if there is no smaller one.
}

func (a *account) file(mediaURL string) (file, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	found, ok := a.files[mediaURL]
	return found, ok
}

func (a *account) setFile(mediaURL string, location file) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.files) >= maxFiles {
		clear(a.files) // They are looked up again.
	}
	a.files[mediaURL] = location
}
