package http_integration_tests

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"server/internal/access"

	"github.com/stretchr/testify/require"
)

func TestImageEvents(t *testing.T) {
	ctx, cleanup := setupContext(t)
	defer cleanup()
	server := httptest.NewServer(ctx.Router)
	defer server.Close()
	// The server only closes when nobody listens any more.
	watching, leave := context.WithCancel(t.Context())
	defer leave()

	// Counts the events that somebody gets. 0 is not signed in.
	listen := func(userID uint64) <-chan struct{} {
		req, err := http.NewRequestWithContext(watching, http.MethodGet, server.URL+"/image/events", nil)
		require.NoError(t, err)
		if userID != 0 {
			req = WithTestUser(req, userID)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		require.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))
		events := make(chan struct{}, 10)
		go func() {
			defer res.Body.Close()
			for scanner := bufio.NewScanner(res.Body); scanner.Scan(); {
				if scanner.Text() == "event: change" {
					events <- struct{}{}
				}
			}
		}()
		return events
	}
	expect := func(events <-chan struct{}, what string) {
		t.Helper()
		select {
		case <-events:
		case <-time.After(5 * time.Second):
			t.Fatal("no event: " + what)
		}
	}
	owner, other, guest := listen(2), listen(3), listen(0)

	ctx.add("secret", 20, access.Private, 2)
	expect(owner, "own private image")

	img := ctx.add("shared", 30, access.Public, 2)
	expect(owner, "public image")
	expect(other, "public image")
	expect(guest, "public image")

	require.NoError(t, ctx.ImageService.Delete(t.Context(), 2, img.ID))
	expect(owner, "deleted image")
	expect(other, "deleted image")
	expect(guest, "deleted image")

	time.Sleep(100 * time.Millisecond)
	require.Empty(t, other, "nobody hears of private images of others")
	require.Empty(t, guest)
}
