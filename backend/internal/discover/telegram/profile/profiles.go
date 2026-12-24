// Package profile reads the chats of Telegram accounts that users connected. It
// uses the same protocol as the Telegram apps (MTProto), so it sees what the
// account sees, including old messages and private chats. It only reads.
package profile

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"server/internal/errors"
	"server/internal/user"

	"github.com/gotd/td/session"
	"github.com/gotd/td/tg"
	"gorm.io/gorm"
)

const (
	connectTimeout = 20 * time.Second
	// idleAge is how long an unused connection stays open.
	idleAge = 10 * time.Minute
)

// Profile is the Telegram account of a user.
type Profile struct {
	UserID     uint   `gorm:"primaryKey;autoIncrement:false"`
	TelegramID int64  `gorm:"not null"`
	Name       string `gorm:"not null"`
	Username   string `gorm:"not null"`
	// Session gives full access to the account, so it is encrypted.
	Session   []byte `gorm:"not null"`
	CreatedAt time.Time

	User user.User `gorm:"constraint:OnDelete:CASCADE"`
}

func (Profile) TableName() string { return "telegram_profiles" }

// connector talks to Telegram. Tests replace it.
type connector interface {
	// login signs in to a new session. It calls show for every new code, and
	// password if the account has one, again with wrong set after a mistake.
	login(ctx context.Context, storage session.Storage, show func(url string), password func(ctx context.Context, wrong bool) (string, error)) (*tg.User, error)
	// run stays connected until the context ends. It calls ready once.
	run(ctx context.Context, storage session.Storage, onUpdate func(tg.UpdatesClass), ready func(tg.Invoker)) error
}

// Profiles has the accounts of all users. An account is only connected while
// somebody uses it.
type Profiles struct {
	db        *gorm.DB
	connector connector
	cipher    cipher.AEAD

	mu       sync.Mutex
	accounts map[uint]*account
	logins   map[uint]*login
}

// FromEnv returns nil if profiles are not set up.
func FromEnv(db *gorm.DB) (*Profiles, error) {
	id, hash, key := os.Getenv("TELEGRAM_API_ID"), os.Getenv("TELEGRAM_API_HASH"), os.Getenv("TELEGRAM_SESSION_KEY")
	if id == "" || hash == "" || key == "" {
		return nil, nil
	}
	apiID, err := strconv.Atoi(id)
	if err != nil {
		return nil, stderrors.New("TELEGRAM_API_ID is not a number")
	}
	return newProfiles(db, &telegramConnector{apiID, hash}, key)
}

func newProfiles(db *gorm.DB, connector connector, key string) (*Profiles, error) {
	secret, err := hex.DecodeString(key)
	if err != nil || len(secret) != 32 {
		return nil, stderrors.New("TELEGRAM_SESSION_KEY has to be 64 hexadecimal digits")
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Profiles{db: db, connector: connector, cipher: aead, accounts: map[uint]*account{}, logins: map[uint]*login{}}, nil
}

// encrypt binds the session to the user, so that swapping rows does not work.
func (p *Profiles) encrypt(userID uint, data []byte) []byte {
	nonce := make([]byte, p.cipher.NonceSize())
	_, _ = rand.Read(nonce) // Never fails.
	return p.cipher.Seal(nonce, nonce, data, binary.BigEndian.AppendUint64(nil, uint64(userID)))
}

func (p *Profiles) decrypt(userID uint, data []byte) ([]byte, error) {
	size := p.cipher.NonceSize()
	if len(data) < size {
		return nil, stderrors.New("the Telegram session is damaged")
	}
	plain, err := p.cipher.Open(nil, data[:size], data[size:], binary.BigEndian.AppendUint64(nil, uint64(userID)))
	if err != nil {
		return nil, stderrors.New("the Telegram session was stored with another TELEGRAM_SESSION_KEY")
	}
	return plain, nil
}

// storage lets the client read and update the session of a user.
type storage struct {
	profiles *Profiles
	profile  *Profile
}

func (s storage) LoadSession(ctx context.Context) ([]byte, error) {
	profile, err := s.profiles.Get(ctx, s.profile.UserID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, session.ErrNotFound
	}
	return s.profiles.decrypt(profile.UserID, profile.Session)
}

// StoreSession only updates, so that it cannot bring back a removed profile.
func (s storage) StoreSession(ctx context.Context, data []byte) error {
	return s.profiles.db.WithContext(ctx).Model(&Profile{}).
		Where("user_id = ? AND created_at = ?", s.profile.UserID, s.profile.CreatedAt).
		Update("session", s.profiles.encrypt(s.profile.UserID, data)).Error
}

// Get returns nil if the user did not connect an account.
func (p *Profiles) Get(ctx context.Context, userID uint) (*Profile, error) {
	var found []Profile
	if err := p.db.WithContext(ctx).Where("user_id = ?", userID).Limit(1).Find(&found).Error; err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// Disconnect signs out of the account and forgets it. Its sources stop being
// allowed, so the discover service removes them.
func (p *Profiles) Disconnect(ctx context.Context, userID uint) error {
	profile, err := p.Get(ctx, userID)
	if err != nil || profile == nil {
		return err
	}
	if account, err := p.account(ctx, userID); err != nil {
		log.Printf("sign out of Telegram for user %d: %v", userID, err)
	} else {
		ctx, cancel := context.WithTimeout(ctx, connectTimeout)
		if _, err := account.api.AuthLogOut(ctx); err != nil {
			log.Printf("sign out of Telegram for user %d: %v", userID, err)
		}
		cancel()
	}
	// Also if signing out failed: without the session nobody can use it.
	return p.remove(ctx, profile)
}

func (p *Profiles) remove(ctx context.Context, profile *Profile) error {
	if err := p.db.WithContext(ctx).Where("user_id = ? AND created_at = ?", profile.UserID, profile.CreatedAt).Delete(&Profile{}).Error; err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if account := p.accounts[profile.UserID]; account != nil && account.profile.CreatedAt.Equal(profile.CreatedAt) {
		account.stop()
		delete(p.accounts, profile.UserID)
	}
	return nil
}

// account returns the connected account of a user.
func (p *Profiles) account(ctx context.Context, userID uint) (*account, error) {
	p.mu.Lock()
	current := p.accounts[userID]
	p.mu.Unlock()
	if current == nil {
		profile, err := p.Get(ctx, userID)
		if err != nil {
			return nil, err
		}
		if profile == nil {
			return nil, fmt.Errorf("%w: no Telegram account is connected", errors.ErrPermissionDenied)
		}
		p.mu.Lock()
		if current = p.accounts[userID]; current == nil {
			current = p.start(profile)
			p.accounts[userID] = current
		}
		p.mu.Unlock()
	}
	current.touch()

	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: connecting to Telegram: %v", errors.ErrUnavailable, ctx.Err())
	case <-current.ready:
		return current, current.err
	}
}

func (p *Profiles) start(profile *Profile) *account {
	ctx, cancel := context.WithCancel(context.Background())
	a := newAccount(profile, cancel)
	go a.stopWhenIdle(ctx)
	go func() {
		defer cancel()
		err := p.connector.run(ctx, storage{p, profile}, a.onUpdate, func(invoker tg.Invoker) {
			a.api = tg.NewClient(&guard{next: invoker, lost: func() { p.lost(profile) }})
			close(a.ready)
		})
		p.mu.Lock()
		if p.accounts[profile.UserID] == a {
			delete(p.accounts, profile.UserID) // The next use connects again.
		}
		p.mu.Unlock()
		select {
		case <-a.ready:
		default:
			a.err = fmt.Errorf("%w: connecting to Telegram: %v", errors.ErrUnavailable, err)
			close(a.ready)
		}
		if isSignedOut(err) {
			p.lost(profile)
		}
	}()
	return a
}

// lost forgets an account whose session was ended in Telegram.
func (p *Profiles) lost(profile *Profile) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	log.Printf("the Telegram session of user %d has ended", profile.UserID)
	if err := p.remove(ctx, profile); err != nil {
		log.Printf("forget the Telegram session of user %d: %v", profile.UserID, err)
	}
}
