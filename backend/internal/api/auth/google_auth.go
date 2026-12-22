package auth

import (
	"crypto/rand"
	"encoding/json"
	stderrors "errors"
	"log"
	"net/http"
	"net/url"
	"server/internal/env"
	apierrors "server/internal/errors"
	userpkg "server/internal/user"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"gorm.io/gorm"
)

func googleRedirectURL() string {
	base := strings.TrimRight(env.GetEnvString("API_ORIGIN"), "/")
	return base + "/auth/google/callback"
}

func newGoogleOauthConfig() *oauth2.Config {
	cfg := &oauth2.Config{
		RedirectURL:  googleRedirectURL(),
		ClientID:     env.GetEnvString("GOOGLE_CLIENT_ID"),
		ClientSecret: env.GetEnvString("GOOGLE_CLIENT_SECRET"),
		Scopes: []string{
			"https://www.googleapis.com/auth/userinfo.email",
			"https://www.googleapis.com/auth/userinfo.profile",
		},
		Endpoint: google.Endpoint,
	}
	log.Printf("google oauth initialized: redirect_uri=%q", cfg.RedirectURL)
	return cfg
}

var (
	googleOauthConfig     *oauth2.Config
	googleOauthConfigOnce sync.Once
)

func GetGoogleAuthConfig() *oauth2.Config {
	googleOauthConfigOnce.Do(func() {
		googleOauthConfig = newGoogleOauthConfig()
	})
	return googleOauthConfig
}

const (
	oauthStateCookie    = "oauth_state"
	oauthRedirectCookie = "oauth_redirect"
	oauthCookieMaxAge   = 10 * 60
)

// setOauthCookie stores short-lived login state. SameSite=Lax still sends it on
// the top-level redirect back from Google.
func setOauthCookie(c *gin.Context, name, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/auth/google",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// isAllowedRedirect accepts only absolute URLs on the frontend's own origin.
func isAllowedRedirect(redirect, frontendOrigin string) bool {
	target, err := url.Parse(redirect)
	if err != nil {
		return false
	}
	origin, err := url.Parse(frontendOrigin)
	if err != nil || origin.Host == "" {
		return false
	}
	return target.User == nil && target.Scheme == origin.Scheme && target.Host == origin.Host
}

// GetGoogleLogin godoc
// @Summary Google OAuth login
// @Description Initiates Google OAuth login flow
// @Tags auth
// @Produce json
// @Param redirect query string false "Redirect URL after login"
// @Success 302 "Redirect to Google OAuth"
// @Router /auth/google [get]
// @ID GetGoogleLogin
func (h *Handler) GetGoogleLogin(c *gin.Context) {
	redirect := c.Query("redirect")
	if redirect != "" && !isAllowedRedirect(redirect, env.GetEnvString("FRONTEND_ORIGIN")) {
		c.JSON(http.StatusBadRequest, apierrors.ErrorResponse{Error: "redirect is not allowed"})
		return
	}

	state := rand.Text()
	setOauthCookie(c, oauthStateCookie, state, oauthCookieMaxAge)
	setOauthCookie(c, oauthRedirectCookie, url.QueryEscape(redirect), oauthCookieMaxAge)

	url := GetGoogleAuthConfig().AuthCodeURL(state)
	c.Redirect(http.StatusTemporaryRedirect, url)
}

type UserInfo struct {
	ID      string `json:"id"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

// GetGoogleCallback godoc
// @Summary Google OAuth callback
// @Description Handles Google OAuth callback
// @Tags auth
// @Produce json
// @Param code query string true "Authorization code"
// @Param state query string false "State parameter"
// @Success 200 {object} LoginResponse
// @Failure 400 {object} errors.ErrorResponse
// @Failure 500 {object} errors.ErrorResponse
// @Router /auth/google/callback [get]
// @ID GetGoogleCallback
func (h *Handler) GetGoogleCallback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")

	expectedState, err := c.Cookie(oauthStateCookie)
	if err != nil || expectedState == "" || state != expectedState {
		c.JSON(http.StatusBadRequest, apierrors.ErrorResponse{Error: "Invalid OAuth state, please log in again"})
		return
	}

	redirectURL := ""
	if raw, err := c.Cookie(oauthRedirectCookie); err == nil {
		// Checked again because a cookie is client-controlled.
		if value, err := url.QueryUnescape(raw); err == nil && isAllowedRedirect(value, env.GetEnvString("FRONTEND_ORIGIN")) {
			redirectURL = value
		}
	}
	setOauthCookie(c, oauthStateCookie, "", -1)
	setOauthCookie(c, oauthRedirectCookie, "", -1)

	config := GetGoogleAuthConfig()

	token, err := config.Exchange(c, code)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apierrors.ErrorResponse{Error: "Failed to exchange codes"})
		return
	}

	client := config.Client(c, token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v2/userinfo")
	if err != nil {
		c.JSON(http.StatusInternalServerError, apierrors.ErrorResponse{Error: "Failed to fetch user info"})
		return
	}

	defer resp.Body.Close()
	var userInfo UserInfo
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		c.JSON(http.StatusInternalServerError, apierrors.ErrorResponse{Error: "Failed to decode user info"})
		return
	}

	user, err := h.userService.GetByProviderID(c, userInfo.ID)
	if err != nil && !stderrors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusBadRequest, apierrors.ErrorResponse{Error: err.Error()})
		return
	}

	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		user, err = h.userService.CreateByGoogle(
			c,
			userInfo.Name,
			userInfo.Email,
			userInfo.ID,
			userInfo.Picture,
		)
		if err != nil {
			c.JSON(http.StatusBadRequest, apierrors.ErrorResponse{Error: err.Error()})
			return
		}
	}

	tokenString, err := GenerateJwtToken(user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, apierrors.ErrorResponse{Error: "failed to generate token"})
		return
	}

	setTokenCookie(tokenString, &c.Writer)

	if redirectURL != "" {
		c.Redirect(http.StatusTemporaryRedirect, redirectURL)
		return
	}

	res := &LoginResponse{
		Token: tokenString,
		User:  userpkg.NewUserData(user),
	}

	c.JSON(http.StatusOK, res)
}
