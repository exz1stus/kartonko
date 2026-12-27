package fetch

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"server/internal/errors"

	"github.com/stretchr/testify/require"
)

func TestIsPublic(t *testing.T) {
	for address, public := range map[string]bool{
		"1.1.1.1": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.0.0.1": false, "172.17.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "224.0.0.1": false, "255.255.255.255": false,
		"::1": false, "::": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false,
		"64:ff9b::7f00:1": false, "2002:7f00:1::": false,
	} {
		require.Equal(t, public, isPublic(netip.MustParseAddr(address)), address)
	}
}

func TestGet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file":
			w.Write([]byte("12345"))
		case "/moved":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/scheme":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/broken":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	_, err := New().Get(t.Context(), server.URL+"/file", 10)
	require.ErrorIs(t, err, errors.ErrBadRequest, "the server is on a private address")

	client := NewUnrestricted()
	response, err := client.Get(t.Context(), server.URL+"/moved", 5)
	require.NoError(t, err)
	require.Equal(t, "12345", string(response.Data))
	require.Equal(t, "/file", response.URL.Path)

	for path, want := range map[string]error{
		"/scheme": errors.ErrUnavailable, "/loop": errors.ErrUnavailable, "/broken": errors.ErrUnavailable, "/missing": errors.ErrNotFound,
	} {
		_, err := client.Get(t.Context(), server.URL+path, 10)
		require.ErrorIs(t, err, want, path)
	}
	_, err = client.Get(t.Context(), server.URL+"/file", 4)
	require.ErrorIs(t, err, errors.ErrUnsupportedFormat)
	_, err = client.Get(t.Context(), "file:///etc/passwd", 10)
	require.ErrorIs(t, err, errors.ErrBadRequest)
}

func TestParse(t *testing.T) {
	address, err := Parse(" example.com/feed#top ")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/feed", address.String())
	for _, input := range []string{"", "ftp://example.com", "javascript://x", "http://", "https://a b"} {
		_, err := Parse(input)
		require.ErrorIs(t, err, errors.ErrBadRequest, input)
	}
}
