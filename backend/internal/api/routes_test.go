package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestOnlyOwnExtensionIsAllowed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("FRONTEND_ORIGIN", "https://kartonko.lol")
	t.Setenv("API_ORIGIN", "https://api.kartonko.lol")

	api := &Api{}
	pass := func(c *gin.Context) {}
	api.InitRoutes(pass, pass)
	api.router.POST("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	for origin, status := range map[string]int{
		"https://kartonko.lol": http.StatusOK,
		extensionOrigin:        http.StatusOK,
		"chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": http.StatusForbidden,
		"https://evil.example":                                http.StatusForbidden,
	} {
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		req.Header.Set("Origin", origin)
		res := httptest.NewRecorder()
		api.router.ServeHTTP(res, req)
		if res.Code != status {
			t.Errorf("origin %q: got %d, want %d", origin, res.Code, status)
		}
	}
}
