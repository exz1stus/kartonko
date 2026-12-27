// Package access decides who can see images and boards. The viewer travels in
// the context, and the repositories apply the rules, so that no request can
// forget them. A context without a viewer only sees what is public.
package access

import (
	"context"

	"server/internal/errors"
)

type Visibility string

const (
	// Private is only for the owner. Moderators do not see it either.
	Private Visibility = "private"
	// Unlisted is for everybody who knows the link, but appears nowhere.
	Unlisted Visibility = "unlisted"
	Public   Visibility = "public"
)

// Parse accepts an empty value as Public, because the site is for sharing.
func Parse(value string) (Visibility, error) {
	switch v := Visibility(value); v {
	case "":
		return Public, nil
	case Private, Unlisted, Public:
		return v, nil
	default:
		return "", errors.ErrInvalidVisibility
	}
}

// viewerKey is a string, because gin only looks up those among its own values.
// auth.SetUser sets it there.
const viewerKey = "viewer"

// Viewer is who asks. The zero value is somebody who is not signed in.
type Viewer struct {
	UserID uint
	// System sees everything. It is for work that no user asked for.
	System bool
}

// As returns a context in which a user asks.
func As(ctx context.Context, userID uint) context.Context {
	return context.WithValue(ctx, viewerKey, Viewer{UserID: userID})
}

// System returns a context that sees everything.
func System(ctx context.Context) context.Context {
	return context.WithValue(ctx, viewerKey, Viewer{System: true})
}

func From(ctx context.Context) Viewer {
	viewer, _ := ctx.Value(viewerKey).(Viewer)
	return viewer
}

// Listed is the SQL condition for rows of a table that the viewer may find.
func Listed(ctx context.Context, table string) (condition string, args []any) {
	return visible(ctx, table, Public)
}

// Linked is the condition for rows that the viewer may open with their link.
func Linked(ctx context.Context, table string) (condition string, args []any) {
	return visible(ctx, table, Public, Unlisted)
}

func visible(ctx context.Context, table string, to ...Visibility) (string, []any) {
	viewer := From(ctx)
	switch {
	case viewer.System:
		return "(1 = 1)", nil
	case viewer.UserID == 0:
		return "(" + table + ".visibility IN ?)", []any{to}
	default:
		return "(" + table + ".visibility IN ? OR " + table + ".user_id = ?)", []any{to, viewer.UserID}
	}
}
