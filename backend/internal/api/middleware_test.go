package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func TestSameOriginIsAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(cors.New(cors.Config{
		AllowOrigins:               []string{"https://kartonko.lol"},
		AllowOriginWithContextFunc: isSameOrigin,
	}))
	r.PATCH("/", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, test := range []struct {
		origin, forwardedHost string
		status                int
	}{
		{"https://kartonko.lol", "", http.StatusOK},
		{"http://localhost", "localhost", http.StatusOK},
		{"http://localhost:3000", "localhost:3000", http.StatusOK},
		{"https://evil.example", "localhost", http.StatusForbidden},
		{"https://evil.example", "", http.StatusForbidden},
		{"null", "", http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodPatch, "/", nil)
		req.Header.Set("Origin", test.origin)
		if test.forwardedHost != "" {
			req.Header.Set("X-Forwarded-Host", test.forwardedHost)
		}
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		if res.Code != test.status {
			t.Errorf("origin %q at %q: got %d, want %d", test.origin, test.forwardedHost, res.Code, test.status)
		}
	}
}
