package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIsAllowedRedirect(t *testing.T) {
	const origin = "https://kartonko.lol"
	tests := map[string]bool{
		"https://kartonko.lol":            true,
		"https://kartonko.lol/upload?a=b": true,
		"http://kartonko.lol/":            false,
		"https://evil.com/":               false,
		"https://kartonko.lol.evil.com/":  false,
		"https://kartonko.lol@evil.com/":  false,
		"https://user@kartonko.lol/":      false,
		"//evil.com":                      false,
		"/upload":                         false,
		"javascript:alert(1)":             false,
	}
	for redirect, want := range tests {
		require.Equal(t, want, isAllowedRedirect(redirect, origin), redirect)
	}
}

func oauthRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv("FRONTEND_ORIGIN", "http://localhost")
	t.Setenv("API_ORIGIN", "http://localhost:3000")
	t.Setenv("GOOGLE_CLIENT_ID", "id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "secret")
	h := &Handler{}
	r := gin.New()
	r.GET("/auth/google", h.GetGoogleLogin)
	r.GET("/auth/google/callback", h.GetGoogleCallback)
	return r
}

func TestGoogleLoginUsesRandomStateCookie(t *testing.T) {
	r := oauthRouter(t)
	login := func() (string, string) {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/google?redirect="+url.QueryEscape("http://localhost/upload"), nil))
		require.Equal(t, http.StatusTemporaryRedirect, rec.Code)
		location, err := url.Parse(rec.Header().Get("Location"))
		require.NoError(t, err)
		cookies := map[string]string{}
		for _, cookie := range rec.Result().Cookies() {
			cookies[cookie.Name] = cookie.Value
		}
		require.Equal(t, url.QueryEscape("http://localhost/upload"), cookies[oauthRedirectCookie])
		return location.Query().Get("state"), cookies[oauthStateCookie]
	}
	state, cookie := login()
	require.NotEmpty(t, state)
	require.Equal(t, state, cookie)
	second, _ := login()
	require.NotEqual(t, state, second)
}

func TestGoogleLoginRejectsForeignRedirect(t *testing.T) {
	rec := httptest.NewRecorder()
	oauthRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/google?redirect=https://evil.com", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGoogleCallbackRejectsBadState(t *testing.T) {
	r := oauthRouter(t)
	for name, cookie := range map[string]string{"missing cookie": "", "mismatch": "other"} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/auth/google/callback?code=x&state=abc", nil)
			if cookie != "" {
				req.AddCookie(&http.Cookie{Name: oauthStateCookie, Value: cookie})
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusBadRequest, rec.Code)
		})
	}
}
