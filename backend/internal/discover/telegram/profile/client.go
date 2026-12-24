package profile

import (
	"context"
	stderrors "errors"
	"fmt"
	"sync"
	"time"

	"server/internal/errors"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

var errSignedOut = stderrors.New("signed out of Telegram")

// isSignedOut tells whether a session does not work anymore.
func isSignedOut(err error) bool {
	return stderrors.Is(err, errSignedOut) || tgerr.Is(err, "AUTH_KEY_DUPLICATED") ||
		(auth.IsUnauthorized(err) && !tgerr.Is(err, "SESSION_PASSWORD_NEEDED"))
}

type telegramConnector struct {
	apiID   int
	apiHash string
}

func (c *telegramConnector) client(storage session.Storage, updates telegram.UpdateHandler) *telegram.Client {
	return telegram.NewClient(c.apiID, c.apiHash, telegram.Options{
		SessionStorage: storage,
		UpdateHandler:  updates,
		// Shown in the list of devices in Telegram.
		Device: telegram.DeviceConfig{DeviceModel: "Kartonko", SystemVersion: "Server", AppVersion: "1.0"},
	})
}

func (c *telegramConnector) login(ctx context.Context, storage session.Storage, show func(string), password func(context.Context, bool) (string, error)) (*tg.User, error) {
	dispatcher := tg.NewUpdateDispatcher()
	scanned := qrlogin.OnLoginToken(dispatcher)
	client := c.client(storage, dispatcher)
	var self *tg.User
	err := client.Run(ctx, func(ctx context.Context) error {
		_, err := client.QR().Auth(ctx, scanned, func(_ context.Context, token qrlogin.Token) error {
			show(token.URL())
			return nil
		})
		wrong := false
		for tgerr.Is(err, "SESSION_PASSWORD_NEEDED") || stderrors.Is(err, auth.ErrPasswordAuthNeeded) || stderrors.Is(err, auth.ErrPasswordInvalid) {
			entered, passwordErr := password(ctx, wrong)
			if passwordErr != nil {
				return passwordErr
			}
			_, err = client.Auth().Password(ctx, entered)
			wrong = true
		}
		if err != nil {
			return err
		}
		self, err = client.Self(ctx)
		return err
	})
	return self, err
}

func (c *telegramConnector) run(ctx context.Context, storage session.Storage, onUpdate func(tg.UpdatesClass), ready func(tg.Invoker)) error {
	client := c.client(storage, telegram.UpdateHandlerFunc(func(_ context.Context, updates tg.UpdatesClass) error {
		onUpdate(updates)
		return nil
	}))
	return client.Run(ctx, func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return err
		}
		if !status.Authorized {
			return errSignedOut
		}
		// Telegram sends updates only after this.
		if _, err := client.API().UpdatesGetState(ctx); err != nil {
			return err
		}
		ready(client)
		<-ctx.Done()
		return ctx.Err()
	})
}

// guard makes all requests of an account respect the limits of Telegram, and
// notices when the session has ended.
type guard struct {
	next tg.Invoker
	lost func()

	once sync.Once
	mu   sync.Mutex
	wait time.Time
}

func (g *guard) Invoke(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
	// The downloader waits by itself, and files have their own limit.
	_, isFile := input.(*tg.UploadGetFileRequest)
	if !isFile {
		g.mu.Lock()
		left := time.Until(g.wait)
		g.mu.Unlock()
		if left > 0 {
			return fmt.Errorf("%w: Telegram asks to wait %s", errors.ErrUnavailable, left.Round(time.Second))
		}
	}
	err := g.next.Invoke(ctx, input, output)
	if wait, ok := tgerr.AsFloodWait(err); ok && !isFile {
		g.mu.Lock()
		g.wait = time.Now().Add(wait)
		g.mu.Unlock()
	}
	if isSignedOut(err) {
		g.once.Do(func() { go g.lost() })
	}
	return err
}

// translate gives errors of Telegram a meaning for the API.
func translate(err error) error {
	switch {
	case err == nil, stderrors.Is(err, errors.ErrUnavailable), stderrors.Is(err, errors.ErrNotFound), stderrors.Is(err, errors.ErrBadRequest):
		return err
	case !isSignedOut(err) && tgerr.IsCode(err, 400, 403, 406):
		return fmt.Errorf("%w: the Telegram account cannot read this chat", errors.ErrNotFound)
	default:
		return fmt.Errorf("%w: %v", errors.ErrUnavailable, err)
	}
}
