package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	userpkg "server/internal/user"
	mocks "server/internal/user/mocks"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestAuthMiddleware_TellsLoggedOutFromDatabaseDown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "secret")
	t.Setenv("JWT_COOKIE_MAX_AGE_HOURS", "1")
	token, err := GenerateJwtToken(1)
	require.NoError(t, err)

	for name, test := range map[string]struct {
		token  string
		err    error
		status int
	}{
		"known user":    {token, nil, http.StatusOK},
		"deleted user":  {token, gorm.ErrRecordNotFound, http.StatusUnauthorized},
		"database down": {token, fmt.Errorf("dial tcp: connection refused"), http.StatusServiceUnavailable},
		"wrong token":   {"wrong", nil, http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			users := mocks.NewMockUserService(t)
			users.EXPECT().Get(mock.Anything, uint(1)).Return(&userpkg.User{}, test.err).Maybe()
			h := NewAuthHandler("secret", users)

			r := gin.New()
			r.GET("/", h.Identify, h.AuthMiddleware, func(c *gin.Context) { c.Status(http.StatusOK) })
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{Name: "jwt", Value: test.token})
			res := httptest.NewRecorder()
			r.ServeHTTP(res, req)
			require.Equal(t, test.status, res.Code, res.Body.String())
		})
	}
}
