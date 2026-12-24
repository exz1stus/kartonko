package profile

import (
	"context"
	stderrors "errors"
	"fmt"
	"log"
	"strings"
	"time"

	"server/internal/errors"

	"github.com/gotd/td/session"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

const (
	loginAge  = 5 * time.Minute
	maxLogins = 50 // Every one has a connection.
)

type LoginStatus string

const (
	LoginWaiting  LoginStatus = "waiting"  // For Telegram.
	LoginQR       LoginStatus = "qr"       // For the user to scan the code.
	LoginPassword LoginStatus = "password" // For the password of the account.
	LoginFailed   LoginStatus = "failed"
)

// Login is a sign-in that has not finished.
type Login struct {
	Status LoginStatus
	// URL is what the QR code contains. Whoever scans it signs in.
	URL string
	// WrongPassword is set after a mistake.
	WrongPassword bool
	Error         string
}

type login struct {
	Login    // Guarded by Profiles.mu.
	cancel   context.CancelFunc
	password chan string
}

// Login returns nil if the user is not signing in.
func (p *Profiles) Login(userID uint) *Login {
	p.mu.Lock()
	defer p.mu.Unlock()
	if current := p.logins[userID]; current != nil {
		state := current.Login
		return &state
	}
	return nil
}

// StartLogin begins to sign in, unless the user already does.
func (p *Profiles) StartLogin(ctx context.Context, userID uint) error {
	profile, err := p.Get(ctx, userID)
	if err != nil {
		return err
	}
	if profile != nil {
		return errors.WrapBadRequest(stderrors.New("a Telegram account is already connected"))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if current := p.logins[userID]; current != nil && current.Status != LoginFailed {
		return nil
	}
	if len(p.logins) >= maxLogins {
		return fmt.Errorf("%w: too many people are connecting Telegram, try again later", errors.ErrUnavailable)
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginAge)
	started := &login{Login: Login{Status: LoginWaiting}, cancel: cancel, password: make(chan string)}
	p.logins[userID] = started
	go p.login(ctx, userID, started)
	return nil
}

func (p *Profiles) login(ctx context.Context, userID uint, current *login) {
	defer current.cancel()
	set := func(state Login) {
		p.mu.Lock()
		defer p.mu.Unlock()
		current.Login = state
	}
	stored := &session.StorageMemory{}
	self, err := p.connector.login(ctx, stored,
		func(url string) { set(Login{Status: LoginQR, URL: url}) },
		func(ctx context.Context, wrong bool) (string, error) {
			set(Login{Status: LoginPassword, WrongPassword: wrong})
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case password := <-current.password:
				set(Login{Status: LoginWaiting})
				return password, nil
			}
		})
	if err == nil {
		err = p.save(userID, current, self, stored)
	}
	if err == nil || p.canceled(userID, current) {
		return
	}
	message := "Telegram did not sign in. Try again."
	switch wait, limited := tgerr.AsFloodWait(err); {
	case limited:
		message = fmt.Sprintf("Telegram asks to wait %s before trying again.", wait)
	case stderrors.Is(err, context.DeadlineExceeded):
		message = "This took too long. Try again."
	default:
		log.Printf("sign in to Telegram for user %d: %v", userID, err)
	}
	set(Login{Status: LoginFailed, Error: message})
	// Do not keep it if nobody looks.
	time.AfterFunc(loginAge, func() { p.endLogin(userID, current) })
}

func (p *Profiles) canceled(userID uint, current *login) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.logins[userID] != current
}

func (p *Profiles) save(userID uint, current *login, self *tg.User, stored *session.StorageMemory) error {
	data, err := stored.Bytes(nil)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.logins[userID] != current {
		return context.Canceled
	}
	err = p.db.Omit("User").Create(&Profile{
		UserID:     userID,
		TelegramID: self.ID,
		Name:       userTitle(self),
		Username:   self.Username,
		Session:    p.encrypt(userID, data),
		CreatedAt:  time.Now().UTC().Truncate(time.Microsecond), // As exact as the database.
	}).Error
	if err == nil {
		delete(p.logins, userID)
	}
	return err
}

// EnterPassword continues a login that waits for the password.
func (p *Profiles) EnterPassword(ctx context.Context, userID uint, password string) error {
	p.mu.Lock()
	current := p.logins[userID]
	waiting := current != nil && current.Status == LoginPassword
	p.mu.Unlock()
	if !waiting {
		return errors.WrapBadRequest(stderrors.New("Telegram is not waiting for a password"))
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	select {
	case current.password <- password:
		return nil
	case <-ctx.Done():
		return errors.WrapBadRequest(stderrors.New("Telegram is not waiting for a password"))
	}
}

func (p *Profiles) CancelLogin(userID uint) {
	p.mu.Lock()
	current := p.logins[userID]
	p.mu.Unlock()
	if current != nil {
		p.endLogin(userID, current)
	}
}

func (p *Profiles) endLogin(userID uint, current *login) {
	p.mu.Lock()
	defer p.mu.Unlock()
	current.cancel()
	if p.logins[userID] == current {
		delete(p.logins, userID)
	}
}

func userTitle(user *tg.User) string {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = fmt.Sprint(user.ID)
	}
	return name
}
