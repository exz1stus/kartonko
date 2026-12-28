package auth

import (
	goerrors "errors"
	"fmt"
	"server/internal/access"
	"server/internal/errors"
	"server/internal/user"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"gorm.io/gorm"
)

// SetUser makes the rest of the request run as a user.
func SetUser(c *gin.Context, user *user.User) {
	c.Set("user", user)
	c.Request = c.Request.WithContext(access.As(c.Request.Context(), user.ID))
	// Most handlers pass on the gin context, which has its own values.
	c.Set("viewer", access.Viewer{UserID: user.ID})
}

// Identify recognises the user on routes that work without one. AuthMiddleware
// refuses those whose token is wrong.
func (h *Handler) Identify(c *gin.Context) {
	if user, err := h.authenticate(c); err == nil {
		SetUser(c, user)
	}
	c.Next()
}

// AuthMiddleware needs a user.
func (h *Handler) AuthMiddleware(c *gin.Context) {
	if _, err := GetUserFromContext(c); err != nil {
		user, err := h.authenticate(c)
		if err != nil {
			// Clients must not think that they are logged out while it is down.
			if !goerrors.Is(err, errors.ErrDatabaseDown) {
				err = errors.WrapUnauthorized(err)
			}
			errors.RespondError(c, err)
			c.Abort()
			return
		}
		SetUser(c, user)
	}
	c.Next()
}

func (h *Handler) authenticate(c *gin.Context) (*user.User, error) {
	var tokenString string

	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		tokenString = strings.TrimPrefix(authHeader, "Bearer ")
	} else {
		cookie, err := c.Cookie("jwt")
		if err != nil {
			return nil, fmt.Errorf("Authorization token not found")
		}
		tokenString = cookie
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(h.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("Invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("Invalid token claims")
	}
	userID, ok := claims["userId"].(float64)
	if !ok {
		return nil, fmt.Errorf("Invalid token claims")
	}

	user, err := h.userService.Get(c, uint(userID))
	if goerrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("the account does not exist anymore")
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errors.ErrDatabaseDown, err)
	}
	return user, nil
}
