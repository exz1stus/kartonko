package embeddings

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"server/internal/errors"

	"github.com/stretchr/testify/require"
)

func TestClientSkipsRequestsWhileOffline(t *testing.T) {
	requests := 0
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	address := server.Listener.Addr().String()
	t.Setenv("EMBEDDINGS_URL", "http://"+address)
	client := NewHTTPEmbeddingClient().(*httpEmbeddingClient)
	require.NoError(t, server.Listener.Close())
	require.ErrorIs(t, client.Delete(context.Background(), 1), errors.ErrEmbeddingsOffline)

	// Back online: the pause is still on, and then it works again.
	server.Listener = listen(t, address)
	server.Start()
	defer server.Close()
	require.ErrorIs(t, client.Delete(context.Background(), 1), errors.ErrEmbeddingsOffline)
	require.Zero(t, requests)
	client.offlineUntil.Store(time.Now().Add(-time.Second).UnixNano())
	require.NoError(t, client.Delete(context.Background(), 1))
	require.Equal(t, 1, requests)
}

func listen(t *testing.T, address string) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", address)
	require.NoError(t, err)
	return listener
}

func TestSlowServiceIsNotOffline(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	t.Setenv("EMBEDDINGS_URL", server.URL)
	err := NewHTTPEmbeddingClientWithTimeout(50*time.Millisecond).Delete(context.Background(), 1)
	require.Error(t, err)
	require.NotErrorIs(t, err, errors.ErrEmbeddingsOffline)
}
