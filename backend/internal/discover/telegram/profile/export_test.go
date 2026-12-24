package profile

import (
	"context"

	"github.com/gotd/td/session"
	"github.com/gotd/td/tg"
	"gorm.io/gorm"
)

// The tests are in another package, because the database imports this one.

type FakeTelegram struct {
	Login    func(ctx context.Context, show func(string), password func(context.Context, bool) (string, error)) (*tg.User, error)
	Invoker  tg.Invoker
	Update   func(tg.UpdatesClass) // Set once connected.
	Sessions []string              // That were used to connect.
}

func (f *FakeTelegram) login(ctx context.Context, storage session.Storage, show func(string), password func(context.Context, bool) (string, error)) (*tg.User, error) {
	if err := storage.StoreSession(ctx, []byte("secret session")); err != nil {
		return nil, err
	}
	return f.Login(ctx, show, password)
}

func (f *FakeTelegram) run(ctx context.Context, storage session.Storage, onUpdate func(tg.UpdatesClass), ready func(tg.Invoker)) error {
	data, err := storage.LoadSession(ctx)
	if err != nil {
		return err
	}
	f.Sessions = append(f.Sessions, string(data))
	f.Update = onUpdate
	ready(f.Invoker)
	<-ctx.Done()
	return ctx.Err()
}

func NewTestProfiles(db *gorm.DB, telegram *FakeTelegram, key string) (*Profiles, error) {
	return newProfiles(db, telegram, key)
}
